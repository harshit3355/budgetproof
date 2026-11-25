#!/usr/bin/env bash
# Runs the harness against one LiteLLM image and config, then tears down.
#   scripts/run.sh <label> <image@digest> [config] [scenarios] [repeats]
# Writes reports/<label>.json, reports/<label>.md and reports/<label>.litellm.log.
# The fixture keeps no volumes (Postgres runs on tmpfs), so teardown leaves nothing behind.
set -uo pipefail
cd "$(dirname "$0")/.."
label=$1 image=$2 config=${3:-litellm.yaml} scenarios=${4:-all} repeats=${5:-5}
case "$image" in *1.107.0*) echo "refusing LiteLLM 1.107.0: compromised release (BerriAI/litellm#47826)" >&2; exit 2;; esac
./fixture/build.sh || exit 1
export LITELLM_IMAGE=$image LITELLM_CONFIG=$config
dc=(docker compose -f fixture/compose.yaml)
"${dc[@]}" down --remove-orphans >/dev/null 2>&1
if ! "${dc[@]}" up -d --build db redis toxiproxy fake litellm; then
  "${dc[@]}" logs --no-color litellm | tail -50
  exit 1
fi
"${dc[@]}" --profile run run --rm --build harness run -label "$label" -scenarios "$scenarios" -repeats "$repeats" -out "/reports/$label"
status=$?
"${dc[@]}" logs --no-color litellm > "reports/$label.litellm.log" 2>&1
"${dc[@]}" down --remove-orphans >/dev/null 2>&1
exit $status
