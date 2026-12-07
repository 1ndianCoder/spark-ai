"""Spark AI: turn liked answers (ratings.jsonl) into MLX training files (train/valid.jsonl)."""
import json, random, sys, pathlib

src, out, min_n = pathlib.Path(sys.argv[1]), pathlib.Path(sys.argv[2]), int(sys.argv[3])
rows = []
for line in src.read_text().splitlines() if src.exists() else []:
    try:
        r = json.loads(line)
    except ValueError:
        continue
    if r.get("good") and r.get("prompt", "").strip() and r.get("answer", "").strip():
        rows.append({"messages": [
            {"role": "user", "content": r["prompt"].strip()},
            {"role": "assistant", "content": r["answer"].strip()},
        ]})
print(f"{len(rows)} liked answers")
if len(rows) < min_n:
    sys.exit(f"Not enough yet: need at least {min_n} liked answers (thumbs up). Keep rating!")
random.seed(7)
random.shuffle(rows)
n_valid = max(1, len(rows) // 10)
out.mkdir(parents=True, exist_ok=True)
for name, part in (("valid", rows[:n_valid]), ("train", rows[n_valid:] or rows[:n_valid])):
    (out / f"{name}.jsonl").write_text("".join(json.dumps(r) + "\n" for r in part))
print(f"train {len(rows) - n_valid}, valid {n_valid}")
