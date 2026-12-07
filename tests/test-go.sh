#!/usr/bin/env bash
# Go package unit tests (with race detector when supported).

set -euo pipefail

TESTS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "$TESTS_DIR/.." && pwd)"
cd "$REPO_DIR"

GO_BIN="$(command -v go 2>/dev/null || true)"
if [ -z "$GO_BIN" ] && [ -x "${XDG_DATA_HOME:-$HOME/.local/share}/mise/shims/go" ]; then
    GO_BIN="${XDG_DATA_HOME:-$HOME/.local/share}/mise/shims/go"
fi

if [ -z "$GO_BIN" ]; then
    if [ "${CI:-}" = "true" ] || [ "${STRICT_LINT:-0}" = "1" ]; then
        echo "FAIL: go toolchain not found in PATH (required in CI / STRICT_LINT mode)" >&2
        exit 1
    fi
    echo "SKIP: go toolchain not found in PATH"
    exit 0
fi

echo "Running Go unit tests (-race -shuffle=on)..."
env -u GOROOT "$GO_BIN" test -race -shuffle=on -count=1 ./...
echo "PASS: Go unit tests passed."
