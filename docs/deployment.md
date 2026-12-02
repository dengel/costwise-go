# Deploy and release Costwise

Costwise serves a read-only dashboard and JSON exports. Evaluations run through the CLI and write to SQLite. Run a single application instance on a host with persistent local storage. For a shared deployment, place the dashboard behind an authenticated TLS proxy and restrict direct access to the service port. Anyone who can reach the dashboard can read prompts, outputs and experiment history.

## Local deployment

Run `docker compose up --build -d` from the repository root and open the loopback dashboard on port 8080. The image runs as UID/GID 10001, and Compose mounts the named evaluations volume at `/data`. On a bind mount, give that identity write access to the directory so SQLite can create journals. Inspect startup errors with `docker compose logs costwise`.

The default fixture provider works offline after image build. For live CLI runs, mount a versioned model/pricing configuration read-only in the container and pass `OPENAI_API_KEY` only to the evaluation process through your secret manager. The run snapshot stores the pricing configuration, prompts and outputs. The API key is read separately from the environment. The provider uses a fixed HTTPS endpoint, bounded request duration and response decoding, and refuses redirects. A transport failure can leave billing unknown.

| Setting | Scope and default |
|---|---|
| `COSTWISE_PORT` | Compose host port, 8080. Publication uses 127.0.0.1. |
| `COSTWISE_ADDR` | HTTP listener. Native default 127.0.0.1:8080. The image listens on :8080 inside the container. |
| `COSTWISE_DB` | Native default ./costwise.db. The image uses /data/costwise.db. |
| `OPENAI_API_KEY` | Needed only for an explicit OpenAI evaluation configuration. |

## Back up and restore

Finish any active CLI evaluation and stop all processes using the database before copying its directory. With the Compose service stopped, `docker compose cp costwise:/data/. ./costwise-backup/` copies the volume contents to a host backup directory. Protect backups like the raw evaluation data. Restart with `docker compose start`.

Verify a restore using a **fresh Compose project** and an empty named volume. Use `docker compose -p costwise-restore create`, copy the backup contents with `docker compose -p costwise-restore cp ./costwise-backup/. costwise:/data/`, then start that project with a separate host port (set `COSTWISE_PORT` consistently before create and start). Ensure the restored files are writable by UID 10001. Open a known experiment and compare a saved run’s JSON with its pre-backup export. Keep the original volume until verification succeeds. Ordinary `docker compose down` preserves history. The `--volumes` option deletes the project’s named volumes.

## Release and rollback

1. Merge reviewed changes into main and verify passing Go and Compose checks. Confirm the dashboard starts with no API key and experiment history survives container recreation.
2. Tag the reviewed commit with a new `vMAJOR.MINOR.PATCH` version and push the tag when a release is authorized. The release workflow reruns vet, race tests and the Compose smoke test, then publishes the tested Linux amd64 image to GHCR. The job summary records the registry digest. Package publication requires GitHub Actions permission to write repository packages.
3. Deploy the image by digest with persistent storage, loopback or private network access, and a backup made before the rollout. Verify dashboard, run export and experiment history before routing shared traffic.
4. Keep the previous image digest and its matching database backup. Roll back the image if the data format remains compatible. Otherwise restore the matching backup to a separate volume and verify its contents before switching traffic. Track new runs written since the backup separately.

The packaged service has no application-level authentication or tenant isolation. The release workflow publishes images; deployment to a hosting account is a separate operator action.
