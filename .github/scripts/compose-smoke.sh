#!/usr/bin/env bash
set -euo pipefail
export COMPOSE_PROJECT_NAME="costwise_ci_${GITHUB_RUN_ID}_${GITHUB_RUN_ATTEMPT}"
export COSTWISE_PORT=18080
url="http://127.0.0.1:${COSTWISE_PORT}"
work=$(mktemp -d)
cleanup() {
  if [[ $? -ne 0 ]]; then docker compose logs; fi
  docker compose down --volumes
}
trap cleanup EXIT
ready() {
  for _ in {1..45}; do
    if curl -fsS "$url/" -o "$work/dashboard"; then return 0; fi
    sleep 1
  done
  return 1
}
docker compose up --build -d
ready
grep -Fq '53.3% cost savings' "$work/dashboard"
docker compose exec -T costwise costwise experiment -name "Persistence check" -trials 3
curl -fsS "$url/experiments/1" -o "$work/report"
grep -Fq '6 completed runs' "$work/report"
grep -Fq 'Consistent regression' "$work/report"
curl -fsS "$url/api/runs" -o "$work/before"
docker compose up --force-recreate -d
ready
curl -fsS "$url/api/runs" -o "$work/after"
cmp "$work/before" "$work/after"
curl -fsS "$url/experiments/1" -o "$work/reopened"
cmp "$work/report" "$work/reopened"
