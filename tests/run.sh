#!/usr/bin/env bash
# Standalone parallel and targeted test suite runner for home-settings.

set -euo pipefail

TESTS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "$TESTS_DIR/.." && pwd)"
cd "$REPO_DIR"

# Force 24-bit TrueColor and isolate tests from any caller tmux, Python cache, or IDE Editor RPC session
unset TMUX TMUX_PANE NVIM_IDE_SOCKET NVIM_IDE_PANE IDE_SESSION PYTHONPYCACHEPREFIX GOROOT
if [ -z "${COLORTERM:-}" ]; then
    export COLORTERM="truecolor"
fi

SUITE_SPECS=(
    "go:bash:tests/test-go.sh"
    "py:bash:tests/test-py.sh"
    "system-setup:bash:tests/test-system-setup.sh"
    "dotfiles:bash:tests/test-dotfiles.sh"
    "bin:bash:tests/test-bin.sh"
    "theme:bash:tests/test-theme.sh"
    "ide-fleet:bash:tests/test-ide-fleet.sh"
    "env:bash:tests/test-env.sh"
    "zsh:zsh:tests/test-zsh.zsh"
    "completions:bash:tests/test-completions.sh"
    "vim:bash:tests/test-vim.sh"
    "fonts:bash:tests/test-fonts.sh"
)

usage() {
    cat <<'EOF'
Usage: tests/run.sh [OPTIONS] [SUITE...]

Run all or selected home-settings test suites in isolated sandboxes.

Options:
  -l, --list    List available test suite names
  -h, --help    Show this help message and exit

Examples:
  ./tests/run.sh                 # Run all 12 suites in parallel
  ./tests/run.sh system-setup    # Run a single suite with live output
  ./tests/run.sh vim theme       # Run selected suites in parallel
EOF
}

resolve_suite_spec() {
    local query="$1"
    query="${query#tests/}"
    query="${query#test-}"
    query="${query%.sh}"
    query="${query%.zsh}"
    local spec name
    for spec in "${SUITE_SPECS[@]}"; do
        name="${spec%%:*}"
        if [ "$name" = "$query" ]; then
            printf '%s\n' "$spec"
            return 0
        fi
    done
    return 1
}

SELECTED_SPECS=()
while [ $# -gt 0 ]; do
    case "$1" in
        -h|--help)
            usage
            exit 0
            ;;
        -l|--list)
            for spec in "${SUITE_SPECS[@]}"; do
                printf '%s\n' "${spec%%:*}"
            done
            exit 0
            ;;
        -*)
            echo "Error: Unknown option: $1" >&2
            usage >&2
            exit 1
            ;;
        *)
            if matched="$(resolve_suite_spec "$1")"; then
                SELECTED_SPECS+=("$matched")
            else
                echo "Error: Unknown test suite '$1'. Run './tests/run.sh --list' to view suites." >&2
                exit 1
            fi
            shift
            ;;
    esac
done

if [ "${#SELECTED_SPECS[@]}" -eq 0 ]; then
    SELECTED_SPECS=("${SUITE_SPECS[@]}")
fi

# Pre-build native Go CLI once before launching suites so parallel workers never
# race on cold auto-builds or test against a stale .build/ide binary.
# Default to plain mode for fast E2E runs and live workstation symlinks; pass
# IDE_TEST_RACE=1 (when CGO_ENABLED=1) to instrument .build/ide with -race.
if [ -f "$REPO_DIR/go.mod" ]; then
    GO_BIN="$(command -v go 2>/dev/null || true)"
    if [ -z "$GO_BIN" ] && [ -x "${XDG_DATA_HOME:-$HOME/.local/share}/mise/shims/go" ]; then
        GO_BIN="${XDG_DATA_HOME:-$HOME/.local/share}/mise/shims/go"
    fi
    if [ -n "$GO_BIN" ]; then
        IDE_TEST_RACE="${IDE_TEST_RACE:-0}"
        if [ "$IDE_TEST_RACE" = "1" ]; then
            cgo_enabled="$(env -u GOROOT "$GO_BIN" env CGO_ENABLED 2>/dev/null || echo 0)"
            if [ "$cgo_enabled" != "1" ]; then
                echo "Warning: IDE_TEST_RACE=1 requires CGO_ENABLED=1; falling back to plain .build/ide." >&2
                IDE_TEST_RACE="0"
            fi
        fi
        desired_ide_mode="plain"
        go_build_flags=(-trimpath)
        if [ "$IDE_TEST_RACE" = "1" ]; then
            desired_ide_mode="race"
            export GORACE="${GORACE:-atexit_sleep_ms=0}"
            go_build_flags=(-race -trimpath)
        fi
        current_ide_mode=""
        if [ -f "$REPO_DIR/.build/.ide.mode" ]; then
            current_ide_mode="$(cat "$REPO_DIR/.build/.ide.mode" 2>/dev/null || true)"
        fi
        need_go_build=0
        if [ ! -x "$REPO_DIR/.build/ide" ] || [ "$current_ide_mode" != "$desired_ide_mode" ]; then
            need_go_build=1
        elif [ -n "$(find "$REPO_DIR/go.mod" "$REPO_DIR/cmd" "$REPO_DIR/internal" -type f -newer "$REPO_DIR/.build/ide" 2>/dev/null)" ]; then
            need_go_build=1
        fi
        if [ "$need_go_build" -eq 1 ]; then
            mkdir -p "$REPO_DIR/.build"
            tmp_ide="$REPO_DIR/.build/.ide.$$.tmp"
            if env -u GOROOT "$GO_BIN" build "${go_build_flags[@]}" -o "$tmp_ide" ./cmd/ide; then
                chmod +x "$tmp_ide"
                mv -f "$tmp_ide" "$REPO_DIR/.build/ide"
                printf '%s\n' "$desired_ide_mode" > "$REPO_DIR/.build/.ide.mode"
            else
                rm -f "$tmp_ide"
                exit 1
            fi
        fi
    fi
fi

# Prevent parallel setup/uninstall test suites from clobbering or deleting the shared .build/ide binary mid-run.
export HOME_SETTINGS_PRESERVE_BUILD=1

if [ "${#SELECTED_SPECS[@]}" -eq 1 ]; then
    spec="${SELECTED_SPECS[0]}"
    rest="${spec#*:}"
    runner="${rest%%:*}"
    script="${rest#*:}"
    exec "$runner" "$script"
fi

tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT INT TERM
export IDE_TEST_PARALLEL=1

pids=()
for spec in "${SELECTED_SPECS[@]}"; do
    name="${spec%%:*}"
    rest="${spec#*:}"
    runner="${rest%%:*}"
    script="${rest#*:}"
    (
        set +e
        "$runner" "$script" > "$tmpdir/$name.out" 2>&1
        echo $? > "$tmpdir/$name.rc"
    ) &
    pids+=("$!")
done

for pid in "${pids[@]}"; do
    wait "$pid" || true
done

failed=0
for spec in "${SELECTED_SPECS[@]}"; do
    name="${spec%%:*}"
    cat "$tmpdir/$name.out"
    rc="$(cat "$tmpdir/$name.rc" 2>/dev/null || echo 1)"
    if [ "$rc" -ne 0 ]; then
        failed=1
    fi
done

if [ "$failed" -ne 0 ]; then
    exit 1
fi

echo "All tests passed successfully."
