# Costwise Go

**What does a cheaper model get wrong?** Costwise runs two routing policies on the same tasks, measures the difference in execution cost, and shows which answers changed. It runs locally with Go and SQLite. The built-in demo needs no API key.

## Live pilot: support ticket routing

**Routing cut estimated execution cost by 33.3% in one paired trial.** Both policies classified all 20 synthetic support tickets correctly. The baseline sent every ticket to GPT-5.4 mini. The candidate sent the 10 direct lookups to GPT-5.4 nano and kept the 10 ticket histories on mini.

| Policy | Correct labels | Estimated execution cost |
|---|---:|---:|
| Mini on every ticket | 20/20 | $0.001189 |
| Nano for lookups, mini for histories | 20/20 | $0.000793 |

All 40 live requests returned token usage. Each policy used 1,102 input tokens and 80 output tokens, so model choice accounted for the savings. Costwise estimated each run’s cost from those counts and the configured prices. Neither policy needed a fallback. The accuracy result applies to this set of tickets. [Pilot dataset](benchmarks/support-pilot-v1.json) · [Benchmark report](https://github.com/dengel/costwise-go/blob/5b3bcc8/benchmarks/support-pilot-results.md)

![Live Costwise dashboard showing $0.000396 estimated savings, 20 of 20 passes for each policy, and zero regressions.](docs/images/live-support-pilot.jpg)

## Try the offline demo

A fresh install opens a six-task simulated comparison. Category routing saves 53.3% in this fixture and introduces one regression: the economy model answers `P` for potassium, while the baseline correctly answers `K`. [View the simulated dashboard](docs/images/run-comparison.jpg).

From the repository root with Docker Compose v2 installed, run `docker compose up --build`. Open [the dashboard](http://127.0.0.1:8080). To use a different local port, run `COSTWISE_PORT=8085 docker compose up --build`. The named volume retains runs and experiments when containers are recreated. From another terminal, run `docker compose exec costwise costwise experiment -name "Lookup routing" -trials 3`.

To run directly from source with Go 1.27.4 or later and a C compiler installed, run:

```sh
go run .
```

Open [the local dashboard](http://127.0.0.1:8080). Select **T03** to inspect the answers, then **Frontier** to see why both policies earn a point: one costs less and the other passes one more task. First startup saves the sample runs in SQLite. Restarting preserves the history. If you have the local Apple Silicon distribution, you can also start it with `./costwise-macos-arm64`.

## How a task becomes a comparison

```mermaid
flowchart TD
    dataset["Versioned dataset"] --> route["Apply a routing policy to each task"]
    config["Model tiers and versioned prices"] --> route
    route --> attempt["Call the chosen model through the mock or OpenAI provider"]
    attempt -->|Eligible economy failure| fallback["Try premium once"]
    attempt --> evidence["Score the final answer and record every attempt"]
    fallback --> evidence
    evidence --> db[("SQLite run snapshots")]
    db --> dashboard["Compare matched tasks, costs and pass rates"]
    db --> export["Export run evidence as JSON"]
```

The scorer checks the final output against the task’s expected answer. When a call falls back to premium, both attempts contribute usage and timing to the same task. The dashboard compares completed runs with matching tasks, dataset revisions, scoring rules, and execution modes.

## Run and inspect evaluations

Run `go run . run` from the same directory to append a fresh pair. Pass a single policy such as `run category-v1` to append one run. Refresh the dashboard and select any compatible baseline and candidate. Expand a task to inspect its answer, model, routing reason, and estimated execution cost.

The environment variable `COSTWISE_DB` selects the SQLite file (default ./costwise.db relative to the process working directory). `COSTWISE_ADDR` selects the HTTP bind address (default 127.0.0.1:8080). The server is intended for trusted local use.

| REST endpoint | Response |
|---|---|
| GET /api/runs | Complete stored runs, newest first |
| GET /api/runs/{id} | One JSON run snapshot with configuration, timestamp and task evidence |

## Load a dataset

Run both policies on the four-task support dataset with `go run . run -dataset support-v1`. The default remains `sample-v1`. To use a file, pass its path, for example `go run . run -dataset datasets/support-v1.json category-v1`. Flags precede policy names. Copy a supplied JSON file to create another dataset. Give it a name and positive version, unique task IDs, lookup or reasoning categories, and nonempty prompts and expected answers. The mock provider also requires both `premium` and `economy` fixture outputs on every task. For OpenAI runs and experiments, the following is a complete dataset file.

```json
{"name":"support-labels","version":1,"tasks":[
  {"id":"S01","category":"lookup","prompt":"Classify this ticket as billing or access: I was charged twice. Return only the label.","expected":"billing"}
]}
```

Exports include a SHA-256 digest of the parsed dataset. Different fixture revisions cannot be compared.

To exercise cancellation, run `go run . run -dataset support-v1 -task-delay 2s fixed-v1` and press Ctrl-C after two tasks. Refresh the dashboard and open the incomplete run to inspect its saved results. Each task commits independently. The run stays incomplete until finalization, including after a process crash. Rerunning the command creates a new trial. Startup still creates its initial demo pair atomically.

Each new task records a numeric exact-match metric, simulated tokens and cost, and measured local execution time in nanoseconds. This timing covers the mock routing and scoring path and excludes optional pacing, database writes and network calls. Historical Phase 1 runs remain readable and comparable with one another. They lack dataset digests and timing measurements.

## Storage and scoring

The Go standard library handles HTTP, HTML rendering, signals, and JSON. The single third-party Go dependency supplies SQLite through database/sql. CLI evaluations append task results to their run snapshots as they finish. Each snapshot stores task inputs, output, scoring and policy identifiers, model selection, per-attempt usage, and pricing. Readers compare runs by task ID and verify matching dataset, scorer, mode, prompts, and expected answers.

The deterministic fixture estimates input and output tokens separately by rounding byte length divided by four upward. Each attempt multiplies their sum by the model's simulated price in integer microdollars per token. Savings subtract candidate cost from baseline cost. Missing estimates suppress the savings figure. Exact string equality determines a pass and incurs zero judge cost.

## Validation

Run `go test -race ./...` and `go vet ./...`. The tests cover comparisons, pricing, missing estimates, regression visibility, transactional rollback, reopening SQLite, idempotent seeding, REST responses, and dashboard rendering. GitHub Actions runs both checks on pushes and pull requests.

## Routing and pricing

Run `go run . run -dataset fallback-v1 -config configs/mock-v1.json fixed-v1 category-v1`. Open the first task in the dashboard. The category policy selects economy, records a simulated service failure, then succeeds on premium. Both attempts appear in the task and its cost calculation. Try `complexity-v1` to route reasoning tasks and lookup prompts over 40 words to premium. These complexity labels are deterministic heuristics.

A configuration specifies a version, provider, and a model for each tier. Rates are integer micro-USD per **1,000 tokens**, with separate input, cached input, and output rates. For example, $1 per million tokens is 1,000 in these units. Cost applies the cached rate only to the cached subset of input tokens and rounds once per attempt. The complete configuration is saved with each run. Older snapshots retain their original pricing.

For live execution, copy configs/mock-v1.json, set provider to `openai`, choose two Chat Completions model IDs available to your account, supply the applicable rates and a new version, and set `OPENAI_API_KEY` in the environment. Run `go run . run -config path/to/config.json -dataset support-v1`. This sends prompts to OpenAI and can incur charges. Reported token counts and estimated costs have separate fields. Missing usage suppresses comparison savings. Fallback is limited to one different premium model after an economy HTTP 429 or 5xx response. Authentication failures, ambiguous transport errors, and incorrect answers finish the task without a retry.

## Reading the analytics

Open the dashboard and select a baseline and candidate. **Task results** reports matched improvements and regressions, pass-rate change in percentage points, and separate 95% Wilson score intervals. These intervals assume binomial sampling. A small curated fixture illustrates the calculation and cannot establish how a policy performs on real workloads.

**Frontier** plots one completed run per point. The horizontal axis uses micro-USD of estimated execution cost per task; the vertical axis uses pass rate. A run is dominated if another compatible run is at least as good on both measures and strictly better on one. Equal points share membership. Selecting the baseline point keeps the current candidate so the comparison still shows the changed tasks.

**Run history** charts cost, savings relative to the selected baseline, pass rate and latency against UTC start time. All charts use the existing dataset, task, scorer and mode compatibility checks. Latency sums recorded attempt durations per task, including fallback, and averages across tasks. Runs with partial cost or timing coverage stay in the table with an unknown value. Missing measurements are omitted from the corresponding plots. Historical timing reflects the instrumentation in use when each run was recorded.

The six-task sample places fixed and category routing on the frontier at 92 and 43 micro-USD per task respectively. T03 explains the one-task difference. Repeated executions remain separate observations. History currently reads full snapshots into memory; indexed summaries and pagination are outstanding for larger histories. Phase 5 introduces experiment management, repeated trials and regression tracking.

## Compare three routing policies

From the repository root run `go run . study` for a six-task offline comparison. It saves three runs in SQLite, prints each policy’s score and estimated cost, and lists each task whose output changed. The fixed economy policy uses economy throughout, including on provider errors. Category routing keeps its usual premium fallback.

The report also replays the category rule on the two fixed-model output sets. It compares that result with the exact expected score of assigning the same number of premium calls uniformly at random. The replay uses the saved outputs, so its score can differ from the separately executed category run. Provider errors or fallbacks suppress the replay.

To run the frozen historical holdout against the live provider, set `OPENAI_API_KEY` and run:

```sh
go run . study -config configs/support-study-v1.json -dataset benchmarks/support-holdout-v1.json
```

The configuration pins both study model snapshots, standard service tier (`default`), a 128-token completion cap and the historical price schedule. Each saved run includes the request settings. The 40-ticket example makes 120 primary requests and can incur charges. Existing configurations may omit the optional `request` object to use provider defaults.

## Named experiments

Run a matched baseline and candidate three times, then open **Experiments** in the dashboard to revisit the results.

```sh
go run . experiment -name "Lookup routing" -dataset sample-v1 -trials 3 \
  -baseline fixed-v1 -candidate category-v1
```

Each trial runs the baseline and then the candidate on the same loaded dataset and provider configuration. The CLI accepts the same dataset files and optional `-config` as the run command. A live configuration invokes the provider for every trial. Each invocation creates a new experiment ID and preserves earlier history.

The report shows observed pass-rate and execution-cost ranges across completed pairs, savings for each pair, and per-task regressions. A flaky result means the same policy both passed and failed that task across observed pairs. Known-cost counts indicate coverage. Interrupted pairs remain inspectable and contribute no paired statistics.

The default deterministic example creates six runs over six unique tasks. T03 regresses in all three pairs, each saving 53.3% in simulated execution cost. Repetition checks reproducibility. It does not increase the number of independent tasks.

Experiment creation currently uses the CLI and runs sequentially. Phase 6 covers packaging, deployment and operational readiness.

## Deployment and releases

The [deployment guide](docs/deployment.md) covers configuration, trusted access, SQLite backups, container upgrades, tagged image releases and rollback.
