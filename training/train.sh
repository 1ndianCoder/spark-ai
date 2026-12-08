#!/bin/bash
# Spark AI: real training (a LoRA fine-tune with Apple MLX) on the answers you gave a thumbs up.
# Everything stays on this Mac. The result is a new model, "spark-trained", in Spark's model menu.
#   ./train.sh            train if there are enough liked answers (default 50)
#   MIN=10 ./train.sh     train with fewer (works, but learns less)
set -euo pipefail
DIR="$HOME/.ollama/spark-training"
PY="$DIR/venv/bin/python"
BASE="${BASE:-mlx-community/gemma-4-e2b-it-4bit}"
NAME="${NAME:-spark-trained}"
MIN="${MIN:-50}"
RATINGS="${RATINGS:-$DIR/ratings.jsonl}"
HERE="$(cd "$(dirname "$0")" && pwd)"
export MLX_MPI_LIBNAME=/nonexistent   # Anaconda ships a different MPI that crashes MLX; training runs on one Mac anyway
[ -x "$PY" ] || { echo "Training tools aren't installed: python3 -m venv $DIR/venv && $DIR/venv/bin/pip install mlx-lm"; exit 1; }

RUN="$DIR/run-$(date +%Y%m%d-%H%M)"
mkdir -p "$RUN"
# your thumbs-up answers, plus Spark's starter examples (seed.jsonl) if they're there
cat "$RATINGS" "$DIR/seed.jsonl" 2>/dev/null > "$RUN/all.jsonl" || true
"$PY" "$HERE/prepare.py" "$RUN/all.jsonl" "$RUN/data" "$MIN"
N=$(wc -l < "$RUN/data/train.jsonl")
ITERS="${ITERS:-$(( N * 5 / 2 < 50 ? 50 : (N * 5 / 2 > ${ITERS_MAX:-600} ? ${ITERS_MAX:-600} : N * 5 / 2) ))}"   # about 2.5 passes: more starts memorising (tested)

echo ">>> training on $N examples for $ITERS steps (this is the slow part)"
"$PY" -m mlx_lm lora --model "$BASE" --train --data "$RUN/data" --adapter-path "$RUN/adapter" \
  --iters "$ITERS" --batch-size 1 --num-layers 8 --learning-rate 1e-5 --mask-prompt \
  --steps-per-report 10 --steps-per-eval 50 --max-seq-length 2048 --grad-checkpoint

echo ">>> merging the new knowledge into the model"
"$PY" -m mlx_lm fuse --model "$BASE" --adapter-path "$RUN/adapter" --save-path "$RUN/fused" --dequantize

"$PY" "$HERE/fix_shared.py" "$RUN/fused"
echo ">>> adding it to Spark as $NAME"
printf 'FROM %s\n' "$RUN/fused" > "$RUN/Modelfile"
ollama create "$NAME" -f "$RUN/Modelfile" --quantize nvfp4
rm -rf "$RUN/fused"   # Ollama has its own copy now
echo ">>> done: pick \"$NAME\" in Spark's model menu"
