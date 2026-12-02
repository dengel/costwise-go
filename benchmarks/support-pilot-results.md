# Live support routing pilot

Routing the ten direct lookup tickets to nano saved an estimated **33.3%** over fixed mini. Both policies returned the same expected labels on all 20 synthetic tickets in one paired trial.

| Policy | Lookup | Ticket history | Input tokens | Output tokens | Estimated cost |
|---|---:|---:|---:|---:|---:|
| Fixed mini | 10/10 | 10/10 | 1,102 | 80 | $0.001189 |
| Nano lookup, mini history | 10/10 | 10/10 | 1,102 | 80 | $0.000793 |

All 40 requests returned usage. There were zero fallbacks, changed answers or regressions. Total estimated cost was $0.001982. Costwise rounds each attempt to a whole microdollar, using provider-reported tokens and configured prices. These are estimates of execution cost. One small paired trial cannot establish equivalent accuracy on production tickets.

## Reproduction details

The runner used v0.2.0 with two request overrides: standard service tier and a maximum of 128 completion tokens per request. It mounted the merged support-pilot-v1.json fixture at runtime. The canonical dataset SHA-256 was `829846f606f2fa756146b6864b0d80355cbec097620edc9b531e9f3645a17f75`. Scoring used exact-match-v1. The provider reported model snapshots `gpt-5.4-mini-2026-03-17` and `gpt-5.4-nano-2026-03-17`.

The December 1, 2026 price configuration used input, cached input, and output rates per million tokens of $0.75, $0.075, and $4.50 for mini and $0.20, $0.02, and $1.25 for nano. [Mini model documentation](https://developers.openai.com/api/docs/models/gpt-5.4-mini) · [Nano model documentation](https://developers.openai.com/api/docs/models/gpt-5.4-nano)
