#!/usr/bin/env bash
# Native Python unittest suite (tests/py/).

set -euo pipefail

TESTS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "$TESTS_DIR/.." && pwd)"
cd "$REPO_DIR"

echo "Running Python unit tests..."
PYTHONPATH="$REPO_DIR/tests/py" python3 -B -m unittest -v tests/py/test_*.py
echo "PASS: Python unit tests passed."
