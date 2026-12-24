#!/usr/bin/env bash
# The release program: scripts/build.sh [where to put it]
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
out="${1:-.release/bin/lsgr}"
mkdir -p "$(dirname "$out")"
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X github.com/Maderaojen/foruli/internal/cli.version=$(cat VERSION)" -o "$out" ./cmd/lsgr
