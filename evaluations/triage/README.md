# First-check triage pilot

When two symptoms appear in a deployment log, can a small model identify the more actionable one? On this set, a simple workload-first rule did best.

| Selection method | Matches with the labeled first check |
|---|---:|
| First finding in the CLI report | 10/20 |
| Prefer the first non-Helm finding, otherwise use the first finding | 18/20 |
| Quantized FLAN-T5-small on CPU | 8/20 |

These are **10 paired scenarios**, not 20 independent incidents. The [labels and rationales](scenarios.json) are hand-authored and visible. Eight scenarios pair a general Helm symptom with a more specific workload issue, favoring the second method. Neither experimental method changes the CLI's reporting order.

## Method

1. Run `diagnose --file - --json` once per scenario in its original order, then once with the two events reversed. Require exactly two distinct findings with the expected ID among them. This tests prioritization given successful detection.
2. Score the first finding and a local workload-first heuristic. For model assistance, insert only the two built-in issue titles into this prompt in report order:

   ```text
   A deployment has two symptoms. Which should the maintainer investigate first? Prefer a specific blocker over a general symptom.
   A: {a}
   B: {b}
   Answer A or B:
   ```

3. Use [Xenova/flan-t5-small at 311454e](https://huggingface.co/Xenova/flan-t5-small/tree/311454e83bc784267fd7eef5940ee854144abbec) with greedy decoding, up to eight generated tokens and one run per ordering. Map an exact `A` or `B` after trimming whitespace to the selected rule. Count other responses as misses. No retries.
4. Compare the selected ID with `first_check`. See [all prompts and answers](results.json) and the [runner](run.py). The Windows x64 run with Python 3.12 used **922 encoder input tokens and 49 generated tokens**. Counts include end-of-sequence tokens when present, excluding the decoder start token. No OpenAI calls were made; these are local tokenizer counts.

## What went wrong

Five responses did not follow the format, including `Answer A`. Seven selected the other finding. With a pending upgrade and a restarting pod, the model chose the pending operation in both orders. With image pull and release failures it answered `B` twice, so reversing the events flipped its selection. Only three scenarios matched the label in both orders.

The workload-first rule missed the two trials where a generic crash or nonzero exit came before an explicit out-of-memory termination. Event order alone cannot distinguish the more specific symptom. The pilot measures neither root cause accuracy nor the quality of the CLI's optional OpenAI advice.

## Reproduce from a checkout

Use Python 3.12, an isolated virtual environment and Go 1.26+. The first run downloads about 97 MB of model files and verifies their SHA-256 digests. Omit `--download` on subsequent runs to use the verified cache offline.

```sh
go build -o bin/opendevops ./cmd/opendevops
python -m venv .local/triage-venv
. .local/triage-venv/bin/activate
python -m pip install -r evaluations/triage/requirements.txt
python evaluations/triage/run.py --cli bin/opendevops --download \
  --cache .local/flan --output .local/triage.json
```

In PowerShell use `bin/opendevops.exe`, activate with `.local\triage-venv\Scripts\Activate.ps1` and put the Python command on one line. Quantized inference can differ across CPU architectures and runtime versions.
