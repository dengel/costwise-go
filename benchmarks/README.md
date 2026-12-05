# Support routing pilot

This synthetic dataset contains 10 direct requests and 10 ticket histories. Route the unresolved issue to billing, access, delivery or technical support. The category is assigned before execution and describes the task form. Both policies see the same prompts. Expected labels are used only by the scorer.

Use one paired trial with fixed-v1 as baseline and category-v1 as candidate. The primary outcomes are total estimated execution cost from reported token usage and the count of baseline passes that become candidate failures. Report both pass counts by category, each changed answer, unknown usage and fallbacks. Keep pricing version and resolved model identifiers with the report. One pilot provides descriptive evidence on these 20 tasks.

The scheduled workload is 40 primary requests with up to 10 additional fallback attempts. The CLI has no hard dollar cap. Confirm model access, pricing, and spending controls before running.

## Held-out support benchmark

[Support holdout v1](support-holdout-v1.json) contains 40 new synthetic tickets: 10 direct lookups and 30 histories. Each of the four support queues is the expected destination on 10 tickets. Histories include stale handoffs, crossed messages, conditional offers and resolved side issues. The outstanding request can occur before or after the distracting detail.

**Evaluation plan.** Freeze this file before inference. Use the same prompt, standard service tier, 128-token completion limit and exact-match scorer for all three policies. Run each ticket once with fixed GPT-5.4 nano, fixed GPT-5.4 mini and category routing (nano for lookups, mini for histories). Keep expected labels out of provider requests. Save the dataset digest, model snapshots and price configuration. Score the returned string against the expected lowercase label, including case and whitespace.

Report results separately for the 10 lookups and 30 histories. List every disagreement by task ID with the expected label and each policy's output, including ties where both answers are wrong. For mini versus nano, give both counts: mini correct and nano wrong, and nano correct and mini wrong. For each alternative to fixed nano, divide the difference in total estimated cost by the net gain in correct answers. If the gain is zero or negative, report the cost difference and pass counts directly. Disclose fallbacks, provider errors and unknown usage. Only compute cost differences with complete usage coverage.

This file defines a prospective comparison. Model execution is a separate step.

## Prospective support comparison

[Support fresh v1](support-fresh-v1.json) has 24 new synthetic English tickets. There are three tickets per queue in each of two groups, direct requests and histories. Labels and task forms were assigned by the author. The balanced mix defines this benchmark’s workload.

Freeze this file, the pinned study configuration, and the following rule in Git before the first provider call. Give every history to mini and every lookup to nano. Category metadata is available before inference. Use exact-match-v1 and one pass per policy, in fixed-economy, category, fixed-premium order. Use the recorded standard service tier, 128-token completion cap and historical prices for comparability.

```sh
go run . study -dataset benchmarks/support-fresh-v1.json -config configs/support-study-v1.json
```

Report all three observed scores and costs, task IDs with changed answers, provider errors, fallbacks, and unknown costs. The primary selection comparison uses the two fixed runs. Replay the category assignment on their recorded outputs, then subtract the mean correct count for a uniformly random assignment of exactly 12 premium slots. Every ticket has a 1/2 probability of receiving mini, so the random mean is the average of the two fixed scores. A positive difference favors category selection on these tickets. Also report the corresponding expected random cost when coverage is complete. Provider errors or fallback invalidate the fixed-output allocation comparison. Preserve the original run IDs and report any interruption before starting a separate trial.

A complete trial schedules 72 primary requests with up to 12 category fallbacks. The earlier 40-ticket holdout remains available for historical regression checks. Interpret the new result as one descriptive comparison on 24 synthetic tickets.

[First live trial, task disagreements and saved run snapshots](support-fresh-results/README.md)
