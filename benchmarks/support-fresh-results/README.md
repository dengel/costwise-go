# Fresh support routing trial

The category rule scored 23/24 in its live run and used 35.3% less estimated inference cost than all-mini. The prespecified replay scored 22/24, exactly the expected score from assigning mini to 12 tickets uniformly at random. Ticket SF04 explains the difference. Both the fixed-economy and category runs sent it to nano. Nano returned billing in the first run and technical in the second. Only the latter matched the label.

| Stored run | Lookup | History | Correct | Estimated cost |
|---|---:|---:|---:|---:|
| [1 · fixed nano](fixed-economy-v1.json) | 10/12 | 10/12 | 20/24 | $0.000407 |
| [2 · category](category-v1.json) | 11/12 | 12/12 | 23/24 | $0.000991 |
| [3 · fixed mini](fixed-v1.json) | 12/12 | 12/12 | 24/24 | $0.001531 |

| Ticket | Expected | Nano | Category | Mini |
|---|---|---|---|---|
| SF03 | delivery | access | access | delivery |
| SF04 | technical | billing | technical | technical |
| SF16 | delivery | billing | delivery | delivery |
| SF18 | technical | access | technical | technical |

All 72 primary requests completed and returned usage. There were zero fallbacks and zero provider errors. The three runs together cost an estimated $0.002929 under the recorded price schedule. The exact mean estimated cost of the uniform random allocation was $0.000969. Under the recorded fixed outputs, escalating the histories corrected two of nano’s four errors. The remaining two occurred on direct requests. This one balanced synthetic workload supplies no observed advantage in ticket selection over random allocation with the same number of premium calls.

The [workload and plan](../README.md#prospective-support-comparison) were frozen at commit `201686e` before inference. The stored runs record canonical dataset digest `77029af4104407cd648af5761ca15b2a9bbc7770542b150da9fd4c4cf949469c`, exact-match-v1, model snapshots, per-attempt usage, outputs and request settings.
