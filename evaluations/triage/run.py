"""Rank two local findings, replaying each scenario in both event orders."""

import argparse
import hashlib
import json
from pathlib import Path
import subprocess
from urllib.request import urlopen

import numpy as np
import onnxruntime as rt
from tokenizers import Tokenizer


ROOT = Path(__file__).resolve().parent
MODEL = "Xenova/flan-t5-small"
REVISION = "311454e83bc784267fd7eef5940ee854144abbec"
FILES = {
    "tokenizer.json": "d7af4599a1914d04aaf44839418757f40ccca4c78033edeba369484978378335",
    "onnx/encoder_model_quantized.onnx": "968ce399b8dcdfd4c36833db51e9f78f327f7272ee9e2777fc2b3c8693208e90",
    "onnx/decoder_model_quantized.onnx": "7f090cbd1281a9c896a070b424ceb18df45da6e78d16895a14c72387708db216",
}
PROMPT = (
    "A deployment has two symptoms. Which should the maintainer investigate first? "
    "Prefer a specific blocker over a general symptom.\n"
    "A: {a}\nB: {b}\nAnswer A or B:"
)


def verify(cache, download):
    for name, checksum in FILES.items():
        path = cache / name
        if not path.exists() and download:
            with urlopen(f"https://huggingface.co/{MODEL}/resolve/{REVISION}/{name}", timeout=120) as response:
                data = response.read()
            if hashlib.sha256(data).hexdigest() != checksum:
                raise ValueError(f"Unexpected download digest: {name}")
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(data)
        if not path.exists():
            raise FileNotFoundError(f"Missing {path}; use --download to populate the cache")
        if hashlib.sha256(path.read_bytes()).hexdigest() != checksum:
            raise ValueError(f"Unexpected cache digest: {name}")


class Ranker:
    def __init__(self, cache):
        opts = rt.SessionOptions()
        opts.intra_op_num_threads = 1
        opts.inter_op_num_threads = 1

        def session(name):
            path = cache / "onnx" / f"{name}_model_quantized.onnx"
            return rt.InferenceSession(str(path), opts, providers=["CPUExecutionProvider"])

        self.encoder = session("encoder")
        self.decoder = session("decoder")
        self.tokenizer = Tokenizer.from_file(str(cache / "tokenizer.json"))

    def choose(self, prompt):
        tokens = np.array([self.tokenizer.encode(prompt).ids], dtype=np.int64)
        mask = np.ones_like(tokens)
        hidden, = self.encoder.run(["last_hidden_state"], {"input_ids": tokens, "attention_mask": mask})
        ids = [0]  # T5 decoder start
        for _ in range(8):
            logits, = self.decoder.run(["logits"], {
                "input_ids": np.array([ids], dtype=np.int64),
                "encoder_attention_mask": mask,
                "encoder_hidden_states": hidden,
            })
            ids.append(int(np.argmax(logits[0, -1])))
            if ids[-1] == 1:  # EOS
                break
        return self.tokenizer.decode(ids[1:]).strip(), tokens.size, len(ids) - 1


def evaluate(cli, ranker):
    cases = json.loads((ROOT / "scenarios.json").read_text(encoding="utf-8"))
    rows = []
    for case in cases:
        expected = case["first_check"]
        for order, events in (("original", case["events"]), ("reversed", case["events"][::-1])):
            report = subprocess.run(
                [cli, "diagnose", "--file", "-", "--json"], input="\n".join(events),
                capture_output=True, text=True, check=True, timeout=15,
            )
            findings = json.loads(report.stdout)["findings"]
            ids = [f["id"] for f in findings]
            if len(set(ids)) != 2 or len(ids) != 2 or expected not in ids:
                raise ValueError(f"Invalid candidate set for {case['name']}: {ids}")
            prompt = PROMPT.format(a=findings[0]["issue"], b=findings[1]["issue"])
            answer, inputs, outputs = ranker.choose(prompt)
            rows.append({
                "name": case["name"], "order": order, "expected": expected,
                "first": ids[0], "workload_first": next((i for i in ids if not i.startswith("HELM")), ids[0]),
                "prompt": prompt, "answer": answer, "model": dict(zip("AB", ids)).get(answer),
                "input_tokens": inputs, "output_tokens": outputs,
            })
    return {
        "model": MODEL, "revision": REVISION, "trials": len(rows),
        "correct": {k: sum(row[k] == row["expected"] for row in rows)
                    for k in ("first", "workload_first", "model")},
        "input_tokens": sum(row["input_tokens"] for row in rows),
        "output_tokens": sum(row["output_tokens"] for row in rows),
        "results": rows,
    }


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cli", type=Path, required=True)
    parser.add_argument("--cache", type=Path, required=True)
    parser.add_argument("--download", action="store_true", help="download missing model files")
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    verify(args.cache, args.download)
    results = evaluate(args.cli.resolve(strict=True), Ranker(args.cache))
    args.output.write_text(json.dumps(results, indent=2) + "\n", encoding="utf-8")
    print({k: v for k, v in results.items() if k != "results"})
