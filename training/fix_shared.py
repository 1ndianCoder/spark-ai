"""Spark AI: Gemma 4 layers that share the key/value cache (the last num_kv_shared_layers) never
use their own k/v weights, so MLX drops them. Ollama still expects them, so add placeholders."""
import sys, json, glob, os, re
import numpy as np
from safetensors import safe_open
from safetensors.numpy import save_file

d = sys.argv[1]
cfg = json.load(open(os.path.join(d, "config.json")))
# MLX trains the text part only: drop the audio and vision towers it didn't keep
with_towers = set()
for f in glob.glob(os.path.join(d, "*.safetensors")):
    with safe_open(f, "np") as s:
        for k in s.keys():
            for t in ("audio", "vision"):
                if t + "_tower" in k or "embed_" + t in k:
                    with_towers.add(t)
for t in ("audio", "vision"):
    if t not in with_towers and cfg.get(t + "_config") is not None:
        cfg[t + "_config"] = None
json.dump(cfg, open(os.path.join(d, "config.json"), "w"), indent=2)
tc = cfg.get("text_config", cfg)
n, shared, types = tc["num_hidden_layers"], tc.get("num_kv_shared_layers", 0), tc["layer_types"]
have, prefix = set(), None
for f in glob.glob(os.path.join(d, "*.safetensors")):
    with safe_open(f, "np") as s:
        for k in s.keys():
            have.add(k)
            m = re.match(r"(.*layers\.)0\.self_attn\.q_proj\.weight$", k)
            if m:
                prefix = m.group(1)
hidden, kv = tc["hidden_size"], tc["num_key_value_heads"]
add = {}
for i in range(n - shared, n):
    hd = tc["global_head_dim"] if types[i] == "full_attention" else tc["head_dim"]
    p = f"{prefix}{i}.self_attn."
    for name, arr in ((p + "k_proj.weight", np.zeros((kv * hd, hidden), np.float16)),
                      (p + "v_proj.weight", np.zeros((kv * hd, hidden), np.float16)),
                      (p + "k_norm.weight", np.ones((hd,), np.float16))):
        if name not in have:
            add[name] = arr
if add:
    out = os.path.join(d, "model-shared-kv.safetensors")
    save_file(add, out, metadata={"format": "pt"})
    idx = os.path.join(d, "model.safetensors.index.json")
    if os.path.exists(idx):
        j = json.load(open(idx))
        j["weight_map"].update({k: os.path.basename(out) for k in add})
        json.dump(j, open(idx, "w"), indent=2)
print(f"added {len(add)} placeholder weights")
