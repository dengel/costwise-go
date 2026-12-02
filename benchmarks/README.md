# Support routing pilot

This synthetic dataset contains 10 direct requests and 10 ticket histories. Route the unresolved issue to billing, access, delivery or technical support. The category is assigned before execution and describes the task form. Both policies see the same prompts. Expected labels are used only by the scorer.

Use one paired trial with fixed-v1 as baseline and category-v1 as candidate. The primary outcomes are total estimated execution cost from reported token usage and the count of baseline passes that become candidate failures. Report both pass counts by category, each changed answer, unknown usage and fallbacks. Keep pricing version and resolved model identifiers with the report. One pilot provides descriptive evidence on these 20 tasks.

The scheduled workload is 40 primary requests with up to 10 additional fallback attempts. The CLI has no hard dollar cap. Confirm model access, pricing, and spending controls before running.
