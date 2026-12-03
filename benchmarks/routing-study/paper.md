# When does model routing earn its cost?

Daniel Engel

Working paper, December 2026

A support ticket reads, “The mobile app shows Tuesday’s appointments one day early.” The task is to choose a queue. The expected answer is technical. GPT-5.4 mini chose technical. GPT-5.4 nano chose delivery. On three fresh attempts, each model gave its original answer every time. The ticket was short, direct and easy for a routing rule to underestimate.

We built Costwise to ask how much it costs to get a classification right. In a first live pilot, routing simple tickets to nano saved 33.3% against using mini throughout. But nano alone got every pilot ticket right for less. That prompted a harder question. When a stronger model really does help, can a simple rule identify *which tickets* deserve it?

On a frozen holdout of 40 tickets, mini corrected four errors made by nano. A rule that escalated every ticket history to mini corrected three. That sounds promising until we account for the fact that 30 of the 40 tickets were histories. Giving mini 30 tickets at random would also have corrected three errors on average, assuming the recorded answers held. The category rule was also the most expensive allocation at that call count. For engineers choosing a policy, the relevant comparisons are the cheapest fixed model, the strongest fixed model, and a selection rule with the same escalation allowance.

## Study design

The task was to route the currently unresolved issue to one of four queues: billing, access, delivery or technical. The inputs were synthetic and labeled before inference. All responses came from live OpenAI calls. Each policy saw the same prompts and was scored by exact string equality. The first 20 tickets informed the design of a separate 40-ticket holdout, whose labels, routing categories and evaluation plan were committed before running it.[^design]

Each dataset was evaluated once with mini throughout, nano throughout, and nano for direct lookups plus mini for ticket histories. The router used the supplied task category, so classification of the incoming task type incurred no model call. A deployed service would need that metadata or a way to produce it. The snapshots were GPT-5.4 mini and nano dated March 17, 2026, with standard service tier and a 128-token completion cap. Costs are estimates from provider-reported tokens and the recorded price schedule. Costwise rounds each request to a whole microdollar before summing. There were no fallbacks or missing usage records.[^rates]

## The workload changed the policy ranking

![Observed cost and accuracy in the pilot and holdout](cost-quality.png)

*Figure 1. Each point represents one policy run on the same tickets as the other points in its panel. Cost is normalized per ticket. The pilot and holdout have different mixes of ticket types.*

| Dataset and policy | Lookup correct | History correct | Total correct | Estimated run cost |
|---|---:|---:|---:|---:|
| Pilot, nano | 10/10 | 10/10 | 20/20 | $0.000320 |
| Pilot, category rule | 10/10 | 10/10 | 20/20 | $0.000793 |
| Pilot, mini | 10/10 | 10/10 | 20/20 | $0.001189 |
| Holdout, nano | 9/10 | 27/30 | 36/40 | $0.000766 |
| Holdout, category rule | 9/10 | 30/30 | 39/40 | $0.002420 |
| Holdout, mini | 10/10 | 30/30 | 40/40 | $0.002842 |

In the pilot the router bought mini for half the tickets. On the holdout it bought mini for three quarters. The savings against all-mini fell from 33.3% to 14.8%. This reflects both the change in mix and differences in the ticket texts. It is not an estimate of how much savings would fall on a production queue.

On the holdout, switching from nano to the router bought three additional correct labels for $0.001654, or $0.000551 each. Switching from nano directly to mini bought four for $0.002076, or $0.000519 each. Once the router was in place, the incremental cost of correcting the final ticket was $0.000422. These are observed marginal inference costs. They exclude integration, monitoring, latency penalties and the downstream cost of sending a customer to the wrong queue.

## Did the router select better than chance?

The saved fixed-model runs give us both models’ answers and costs for every holdout ticket. We replayed every way to assign exactly 30 tickets to mini and 10 to nano, weighting assignments equally. There are 847,660,528 such assignments. Dynamic programming counted their exact joint distribution of correct answers and rounded cost, with no new API calls. Using the category rule’s actual assignment in this replay reproduced its observed score and cost.

| Correct out of 40 | 36 | 37 | 38 | 39 | 40 |
|---|---:|---:|---:|---:|---:|
| Share of random assignments | 0.2% | 3.9% | 21.4% | 44.4% | 30.0% |

The expected score was 39/40. A random assignment tied or beat the observed router 74.4% of the time. Mini’s four original wins were spread across one of ten lookups and three of thirty histories. Each group therefore had the same observed 10% nano error rate. Escalating the larger group captured exactly its share of errors.

Equal call counts do not imply equal dollar costs. Random assignment averaged $0.002323, with a central 95% range of $0.002293–$0.002356. The router cost $0.002420, 4.2% above the random mean. It sent the tickets with the largest recorded mini-versus-nano cost premiums to mini. Its allocation was the unique maximum. Consequently **every** same-count random assignment fit within the router’s observed budget. Requiring exactly the same expenditure leaves only the observed assignment and yields no independent comparator.

This distribution describes possible assignments of the recorded answers. It is neither a confidence interval for a future workload nor a set of fresh model invocations. The distinction matters when a model can answer the same ticket differently.

## Which errors repeated?

We revisited all four original mini–nano disagreements and four originally correct controls. The controls were the first jointly correct lookup and first three jointly correct histories by ticket ID, matching the disagreement group’s one-to-three category mix. Each model received each unchanged prompt three more times with its snapshot pinned and the same response cap. Model batches ran in alternating order across three rounds (mini/nano, nano/mini, mini/nano). The 48 fresh calls cost an estimated $0.002190. These are diagnostic repeats on eight existing tickets, excluded from the original accuracy estimates.

| Ticket and unresolved issue | Expected queue | Mini, fresh correct | Nano, fresh correct |
|---|---|---:|---:|
| SH05: appointment shown one day early | Technical | 3/3 | 0/3 |
| SH23: replacement shipment never collected | Delivery | 2/3 | 2/3 |
| SH31: removed employee’s seat still billed | Billing | 3/3 | 0/3 |
| SH38: customer number opens wrong record | Technical | 3/3 | 0/3 |
| Four originally correct controls | Various | 12/12 | 12/12 |

The persistent disagreements are useful debugging cases. On SH31 and SH38, nano repeatedly selected access. Access featured in each history, but the unresolved problems were a charge and a search defect. On SH05, nano repeatedly chose delivery even though the reported defect was in the calendar display. Those outcomes suggest looking at *what the system is doing wrong* when assigning a queue. They do not reveal the model’s internal reasoning.

SH23 changes the interpretation of the initial score. In the original pass, mini correctly chose delivery and nano chose billing. On the fresh attempts both sometimes chose billing, apparently a plausible competing label because the thread mentioned an unaccepted refund. The original pass records a real disagreement. The repeats show why counting it as a dependable mini advantage would be unwarranted.

## What I would deploy

For this holdout, all-mini bought the highest observed accuracy, and its price premium over routing was less than half a mill for all 40 tickets. A team paying people to repair queue assignments would have little reason to optimize away that amount without first measuring the downstream consequences. All-nano remains a useful baseline wherever inference cost matters and classification errors are inexpensive to reverse.

The next deployment decision needs representative tickets, independently checked labels, and the actual frequency and cost of misroutes. This study used short synthetic English prompts and one task per request. Ticket type was available for free, evaluation labels came from the benchmark authors, and only four of the 40 holdout tickets separated the fixed models in the first pass. Repetition measures stability on those inputs. It adds no independent customers, queues or business outcomes.

The practical test for a new routing rule is to freeze it, give it an escalation budget, and ask which errors it buys back on fresh tickets. Here, sending histories to mini bought accuracy. We found no evidence that history alone allocated that spend better than chance on the recorded outcomes.

[^design]: Daniel Engel, [Support routing evaluation plan and fixtures](https://github.com/dengel/costwise-go/tree/48e91a3/benchmarks). Pilot and holdout comprise 60 distinct tickets. The counterfactual and repeat diagnostic were designed after inspecting the holdout results.

[^rates]: OpenAI, [GPT-5.4 mini](https://developers.openai.com/api/docs/models/gpt-5.4-mini) and [GPT-5.4 nano](https://developers.openai.com/api/docs/models/gpt-5.4-nano). December 1 study rates per million input, cached input and output tokens were $0.75/$0.075/$4.50 for mini and $0.20/$0.02/$1.25 for nano. The same schedule was used for the repeats.
