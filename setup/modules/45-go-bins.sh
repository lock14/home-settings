#!/bin/bash
# Stage 45: Build local Go CLI binaries (.build/ide) and link directly into ~/.local/bin.

set -euo pipefail

MODULE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SETUP_DIR="$(cd "$MODULE_DIR/.." && pwd)"
REPO_DIR="$(cd "$SETUP_DIR/.." && pwd)"

# shellcheck source=/dev/null
. "$SETUP_DIR/lib/symlink.sh"

DRY_RUN="${DRY_RUN:-false}"
GO_BIN="$(command -v go 2>/dev/null || true)"
if [ -z "$GO_BIN" ] && [ -x "${XDG_DATA_HOME:-$HOME/.local/share}/mise/shims/go" ]; then
    GO_BIN="${XDG_DATA_HOME:-$HOME/.local/share}/mise/shims/go"
fi

if [ ! -f "$REPO_DIR/go.mod" ]; then
    exit 0
fi

if [ -z "$GO_BIN" ]; then
    echo "  Go toolchain not found on PATH; skipping native Go CLI build."
    exit 0
fi

echo "  Building native Go CLI binaries into $REPO_DIR/.build..."

if [ "$DRY_RUN" = true ]; then
    echo "  [DryRun] (cd $REPO_DIR && $GO_BIN build -trimpath -o $REPO_DIR/.build/ide ./cmd/ide)"
    echo "  [DryRun] ln -sf $REPO_DIR/.build/ide $HOME/.local/bin/ide"
    exit 0
fi

if [ "${HOME_SETTINGS_PRESERVE_BUILD:-0}" = "1" ] && [ -x "$REPO_DIR/.build/ide" ]; then
    link_file "$REPO_DIR/.build/ide" "$HOME/.local/bin/ide"
    echo "  Linked preserved $REPO_DIR/.build/ide -> $HOME/.local/bin/ide"
    exit 0
fi

mkdir -p "$REPO_DIR/.build"
TMP_BIN="$REPO_DIR/.build/.ide.$$.tmp"
trap 'rm -f "$TMP_BIN" 2>/dev/null || true' EXIT INT TERM
if (
    cd "$REPO_DIR"
    env -u GOROOT "$GO_BIN" build -trimpath -o "$TMP_BIN" ./cmd/ide
); then
    chmod +x "$TMP_BIN"
    mv -f "$TMP_BIN" "$REPO_DIR/.build/ide"
    printf 'plain\n' > "$REPO_DIR/.build/.ide.mode"
    trap - EXIT INT TERM
else
    exit 1
fi
link_file "$REPO_DIR/.build/ide" "$HOME/.local/bin/ide"
echo "  Built and linked $REPO_DIR/.build/ide -> $HOME/.local/bin/ide"
