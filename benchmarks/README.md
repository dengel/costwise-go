# Support routing pilot

This synthetic dataset contains 10 direct requests and 10 ticket histories. Route the unresolved issue to billing, access, delivery or technical support. The category is assigned before execution and describes the task form. Both policies see the same prompts. Expected labels are used only by the scorer.

Use one paired trial with fixed-v1 as baseline and category-v1 as candidate. The primary outcomes are total estimated execution cost from reported token usage and the count of baseline passes that become candidate failures. Report both pass counts by category, each changed answer, unknown usage and fallbacks. Keep pricing version and resolved model identifiers with the report. One pilot provides descriptive evidence on these 20 tasks.

The scheduled workload is 40 primary requests with up to 10 additional fallback attempts. The CLI has no hard dollar cap. Confirm model access, pricing, and spending controls before running.

## Held-out support benchmark

[Support holdout v1](support-holdout-v1.json) contains 40 new synthetic tickets: 10 direct lookups and 30 histories. Each of the four support queues is the expected destination on 10 tickets. Histories include stale handoffs, crossed messages, conditional offers and resolved side issues. The outstanding request can occur before or after the distracting detail.

**Evaluation plan.** Freeze this file before inference. Use the same prompt, standard service tier, 128-token completion limit and exact-match scorer for all three policies. Run each ticket once with fixed GPT-5.4 nano, fixed GPT-5.4 mini and category routing (nano for lookups, mini for histories). Keep expected labels out of provider requests. Save the dataset digest, model snapshots and price configuration. Score the returned string against the expected lowercase label, including case and whitespace.

Report results separately for the 10 lookups and 30 histories. List every disagreement by task ID with the expected label and each policy's output, including ties where both answers are wrong. For mini versus nano, give both counts: mini correct and nano wrong, and nano correct and mini wrong. For each alternative to fixed nano, divide the difference in total estimated cost by the net gain in correct answers. If the gain is zero or negative, report the cost difference and pass counts directly. Disclose fallbacks, provider errors and unknown usage. Only compute cost differences with complete usage coverage.

This file defines a prospective comparison. Model execution is a separate step.
