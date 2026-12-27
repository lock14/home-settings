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

if [ "${RUN_ONLINE_CHECKS:-0}" = "1" ]; then
    GOVULNCHECK_BIN="$(command -v govulncheck 2>/dev/null || true)"
    if [ -z "$GOVULNCHECK_BIN" ]; then
        GO_PATH_DIR="$(env -u GOROOT "$GO_BIN" env GOPATH 2>/dev/null || true)"
        if [ -n "$GO_PATH_DIR" ] && [ -x "$GO_PATH_DIR/bin/govulncheck" ]; then
            GOVULNCHECK_BIN="$GO_PATH_DIR/bin/govulncheck"
        elif [ -x "${XDG_DATA_HOME:-$HOME/.local/share}/go/bin/govulncheck" ]; then
            GOVULNCHECK_BIN="${XDG_DATA_HOME:-$HOME/.local/share}/go/bin/govulncheck"
        fi
    fi
    if [ -n "$GOVULNCHECK_BIN" ]; then
        echo "Running govulncheck vulnerability scan..."
        env -u GOROOT "$GOVULNCHECK_BIN" ./...
        echo "PASS: govulncheck passed with zero vulnerabilities."
    elif [ "${STRICT_TESTS:-0}" = "1" ]; then
        echo "FAIL: govulncheck not found in PATH (required when RUN_ONLINE_CHECKS=1 and STRICT_TESTS=1)" >&2
        exit 1
    else
        echo "SKIP: govulncheck not found in PATH"
    fi
fi
