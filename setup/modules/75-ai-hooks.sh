#!/bin/bash
# Stage 75: Idempotent AI CLI lifecycle hooks (agy, claude, and codex) for ide state reporting.

set -euo pipefail

MODULE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SETUP_DIR="$(cd "$MODULE_DIR/.." && pwd)"
REPO_DIR="$(cd "$SETUP_DIR/.." && pwd)"

# shellcheck source=/dev/null
. "$SETUP_DIR/lib/log.sh"
# shellcheck source=/dev/null
. "$SETUP_DIR/lib/os.sh"

DRY_RUN="${DRY_RUN:-false}"
MODE="install"
if [ "${1:-}" = "--uninstall" ]; then
    MODE="uninstall"
fi

PY_BIN=""
if [ -x /usr/bin/python3 ] && /usr/bin/python3 -B -S -c 'import sys; sys.exit(0 if sys.version_info >= (3, 9) else 1)' >/dev/null 2>&1; then
    PY_BIN="/usr/bin/python3"
elif command -v python3 >/dev/null 2>&1; then
    PY_BIN="python3"
else
    echo "  Skipping AI CLI lifecycle hooks (python3 not found)."
    exit 0
fi

if [ "$MODE" = "uninstall" ]; then
    echo "  Removing managed AI CLI lifecycle hooks..."
else
    echo "  Configuring AI CLI lifecycle hooks (agy, claude, codex)..."
fi

PYTHONSAFEPATH=1 "$PY_BIN" -B -S -c '
import sys
if sys.path[:1] == [""]:
    sys.path.pop(0)
sys.path.insert(0, sys.argv[1])
from ai_hooks_lib.reconcile import main
raise SystemExit(main(sys.argv[2:]))
' "$REPO_DIR/libexec" "$HOME" "$MODE" "$DRY_RUN"
