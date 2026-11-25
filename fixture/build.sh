#!/usr/bin/env bash
# Builds the static binaries the fixture images copy in. Run from the repo root.
set -euo pipefail
mkdir -p fixture/bin
CGO_ENABLED=0 GOOS=linux go build -trimpath -o fixture/bin/fakeupstream ./cmd/fakeupstream
CGO_ENABLED=0 GOOS=linux go build -trimpath -o fixture/bin/budgetproof ./cmd/budgetproof
