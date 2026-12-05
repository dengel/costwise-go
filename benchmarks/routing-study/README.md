# Study materials

Read the [working paper](paper.md). The [observation table](observations.csv) contains one row per request, including the original model outputs, resolved model snapshots, usage and rounded cost. Runs 3–5 are the pilot, 6–8 are the holdout and 9–14 are fresh diagnostic runs. The original prompts and expected answers are in the [pilot](../support-pilot-v1.json) and [holdout](../support-holdout-v1.json) datasets. Diagnostic tasks reuse the corresponding holdout prompts unchanged.

Run `python3 counterfactual.py` from this directory to reproduce the distribution and list diagnostic outputs. The script uses Python's standard library and does not contact any provider.
