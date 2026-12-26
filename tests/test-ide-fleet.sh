#!/usr/bin/env bash
# Test suite for bin/ide multi-session fleet switcher, AI lifecycle state machine, and context dispatch

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# shellcheck source=/dev/null
. "$SCRIPT_DIR/tests/test-helper.sh"

echo "========================================"
echo "Running IDE Fleet & Lifecycle Tests"
echo "========================================"

if ! command -v python3 >/dev/null 2>&1; then
    skip "IDE fleet Python integration suite" "python3 not installed" "python3"
    test_summary
    exit 0
fi

# Keep outer tmux/nvim environment isolated so tests never touch the live host multiplexer
fleet_out_file="$(mktemp "${TMPDIR:-/tmp}/ide-fleet-runner.XXXXXX")"
trap 'rm -f "$fleet_out_file"; _hs_cleanup_test_runtime_dir' EXIT

fleet_rc=0
TMUX="" TMUX_PANE="" NVIM_IDE_SOCKET="" NVIM_IDE_PANE="" IDE_SESSION="" \
    PYTHONPATH="$SCRIPT_DIR/tests/py" \
    python3 -B "$SCRIPT_DIR/tests/py/ide_fleet/runner.py" >"$fleet_out_file" 2>&1 || fleet_rc=$?

case_count=0
while IFS= read -r line; do
    case "$line" in
        CASE_PASS:*)
            case_count=$((case_count + 1))
            pass "${line#CASE_PASS:}"
            ;;
        CASE_FAIL:*)
            case_count=$((case_count + 1))
            rest="${line#CASE_FAIL:}"
            c_name="${rest%%|*}"
            c_msg="${rest#*|}"
            fail "$c_name" "$c_msg"
            ;;
        CASE_SKIP:*)
            case_count=$((case_count + 1))
            rest="${line#CASE_SKIP:}"
            s_name="${rest%%|*}"
            rem="${rest#*|}"
            s_reason="${rem%%|*}"
            s_key="${rem#*|}"
            skip "$s_name" "$s_reason" "$s_key"
            ;;
    esac
done < "$fleet_out_file"

if [ "$fleet_rc" -ne 0 ] && [ "$case_count" -eq 0 ]; then
    fail "ide_fleet test runner" "$(cat "$fleet_out_file")"
elif [ "$fleet_rc" -ne 0 ] && [ "$TESTS_FAILED" -eq 0 ]; then
    fail "ide_fleet test runner exited $fleet_rc" "$(tail -n 30 "$fleet_out_file")"
fi

if [ "$TESTS_FAILED" -gt 0 ]; then
    echo "--- ide_fleet failure log ---"
    grep -vE '^CASE_(PASS|FAIL|SKIP):' "$fleet_out_file" || true
fi

test_summary
