# Costwise Go

Costwise compares the cost and quality of two routing policies on the same tasks. Costwise is an independent, local Go application with SQLite persistence. All tasks, model outputs, usage values, and prices in the demonstration are simulated.

## Start locally

From a Git checkout, run `go run .` with the prerequisites below. If using the local Apple Silicon distribution, start its prebuilt binary:

```sh
./costwise-macos-arm64
```

Open http://127.0.0.1:8080. First startup evaluates and saves a demonstration pair. Restarting preserves history and does not duplicate the startup pair. Stop the server with Ctrl-C.

To run from source, install Go 1.27.4 or later and a C compiler for the CGO SQLite driver, then run `go run .`. The first source build downloads the dependency pinned in go.mod and go.sum. Running the included binary needs no credentials, compiler, or network service.

## Run and inspect evaluations

Run `./costwise-macos-arm64 run` from the same directory to append a fresh pair. Pass a single policy such as `run category-v1` to append one run. When using Go directly, the equivalent command is `go run . run`. Refresh the dashboard and select any compatible baseline and candidate. Expand a task to inspect its answer, model, routing reason, and estimated execution cost.

The environment variable `COSTWISE_DB` selects the SQLite file (default ./costwise.db relative to the process working directory). `COSTWISE_ADDR` selects the HTTP bind address (default 127.0.0.1:8080). The server is intended for trusted local use.

| REST endpoint | Response |
|---|---|
| GET /api/runs | Complete stored runs, newest first |
| GET /api/runs/{id} | One JSON run snapshot with configuration, timestamp and task evidence |

## Load a dataset

Run both policies on the four-task support dataset with `./costwise-macos-arm64 run -dataset support-v1`. The default remains `sample-v1`. To use a file, pass its path, for example `./costwise-macos-arm64 run -dataset datasets/support-v1.json category-v1`. Flags precede policy names. Copy a supplied JSON file to create another dataset. Give it a name and positive version, unique task IDs, lookup or reasoning categories, and nonempty prompts, expected answers and mock model outputs. Exports include a SHA-256 digest of the parsed dataset. Different fixture revisions cannot be compared.

To exercise cancellation, run `./costwise-macos-arm64 run -dataset support-v1 -task-delay 2s fixed-v1` and press Ctrl-C after two tasks. Refresh the dashboard and open the incomplete run to inspect its saved results. Each task commits independently. The run stays incomplete until finalization, including after a process crash. Rerunning the command creates a new trial. Startup still creates its initial demo pair atomically.

Each new task records a numeric exact-match metric, simulated tokens and cost, and measured local execution time in nanoseconds. This timing covers the mock routing and scoring path and excludes optional pacing, database writes and network calls. Historical Phase 1 runs remain readable and comparable with one another. They lack dataset digests and timing measurements.

## Demonstration result

| Simulated policy | Passes | Estimated execution cost |
|---|---:|---:|
| Fixed premium | 6 / 6 | $0.000552 |
| Category routing | 5 / 6 | $0.000258 |

The candidate saves $0.000294 (53.3%) and regresses on T03. It routes lookup tasks to economy, which returns P for potassium. The reference answer is K. Both policies route reasoning tasks to premium. This fixture illustrates a trade-off on six tasks. It supplies no evidence of real provider performance.

## Architecture and arithmetic

```text
CLI / first startup → routing + fixture lookup → exact-match scoring → SQLite
Browser / REST      ← comparison and recorded attempt evidence     ← SQLite
```

The Go standard library handles HTTP, HTML rendering, signals, and JSON. The single third-party Go dependency supplies SQLite through database/sql. CLI evaluations append task results to their run snapshots as they finish. Each snapshot stores task inputs, output, scoring and policy identifiers, model selection, per-attempt usage, and pricing. Readers compare runs by task ID and verify matching dataset, scorer, mode, prompts, and expected answers.

The deterministic fixture estimates input and output tokens separately by rounding byte length divided by four upward. Each attempt multiplies their sum by the model's simulated price in integer microdollars per token. Savings subtract candidate cost from baseline cost. Missing estimates suppress the savings figure. Exact string equality determines a pass and incurs zero judge cost.

## Validation and next phase

Run `go test -race ./...` and `go vet ./...`. The tests cover comparisons, pricing, missing estimates, regression visibility, transactional rollback, reopening SQLite, idempotent seeding, REST responses, and dashboard rendering. GitHub Actions runs both checks on pushes and pull requests.

Phase 2 supports local JSON datasets and per-task checkpoints. The store still reads complete snapshots and rewrites a run's JSON on each task append. Larger datasets warrant indexed per-task rows and paginated history. Phase 3 should add provider interfaces, configurable versioned pricing and fallback accounting.
