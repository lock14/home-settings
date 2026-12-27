#!/usr/bin/env bash
# Standalone static analysis, ShellCheck, Python 3.9+ AST, and documentation linter runner.

set -euo pipefail

TESTS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "$TESTS_DIR/.." && pwd)"
cd "$REPO_DIR"

unset TMUX TMUX_PANE NVIM_IDE_SOCKET NVIM_IDE_PANE IDE_SESSION PYTHONPYCACHEPREFIX GOROOT
if [ -z "${COLORTERM:-}" ]; then
    export COLORTERM="truecolor"
fi

if [ "${1:-}" = "-h" ] || [ "${1:-}" = "--help" ]; then
    cat <<'EOF'
Usage: tests/lint.sh

Run Zsh syntax validation, Bash syntax validation, ShellCheck static analysis,
Python 3.9+ AST compatibility checks, and documentation hygiene checks.
EOF
    exit 0
fi

if [ "$#" -gt 0 ]; then
    echo "Error: Unknown argument: $1" >&2
    exit 1
fi

echo "Checking zsh syntax..."
for zf in \
    dotfiles/.aliases \
    dotfiles/.zsh-functions \
    dotfiles/.zshenv-addendum \
    dotfiles/.zshrc-addendum \
    dotfiles/.zsh-completions \
    dotfiles/.p10k.zsh \
    tests/test-zsh.zsh \
    dotfiles/.config/shell/*.zsh \
    dotfiles/.config/shell/*/*.zsh; do
    [ -f "$zf" ] || continue
    zsh -n "$zf"
done

echo "Checking bash script syntax with 'bash -n'..."
bash_files=(
    dotfiles/.aliases
    dotfiles/.bashrc-addendum
    dotfiles/.environment-variables
    setup.sh
)
for sf in \
    setup/lib/*.sh \
    setup/modules/*.sh \
    tests/*.sh \
    dotfiles/.config/shell/*.sh \
    dotfiles/.config/shell/*/*.sh; do
    [ -f "$sf" ] && bash_files+=("$sf")
done
for bf in bin/*; do
    [ -f "$bf" ] || continue
    first=""
    IFS= read -r first < "$bf" || first=""
    case "$first" in
        '#!'*python*) continue ;;
    esac
    bash_files+=("$bf")
done

bash -n "${bash_files[@]}"

echo "Checking POSIX sh script syntax with '/bin/sh -n'..."
sh_files=()
for sf in "${bash_files[@]}"; do
    first=""
    IFS= read -r first < "$sf" || first=""
    case "$first" in
        '#!/bin/sh'|'#!/bin/sh '*|'#!/usr/bin/env sh'|'#!/usr/bin/env sh '*)
            sh_files+=("$sf")
            ;;
    esac
done
for sf in "${sh_files[@]}"; do
    /bin/sh -n "$sf"
done

echo "Checking embedded POSIX sh commands in .tmux.conf and 75-ai-hooks.sh..."
SHELLCHECK_BIN="$(command -v shellcheck 2>/dev/null || true)"
if [ -z "$SHELLCHECK_BIN" ] && [ -x "${XDG_DATA_HOME:-$HOME/.local/share}/mise/shims/shellcheck" ]; then
    SHELLCHECK_BIN="${XDG_DATA_HOME:-$HOME/.local/share}/mise/shims/shellcheck"
fi
export SHELLCHECK_BIN
python3 -B - "$REPO_DIR" <<'PY'
from __future__ import annotations

import ast
import os
import re
import subprocess
import sys
from pathlib import Path

repo = Path(sys.argv[1])
errors: list[str] = []
sc_bin = os.environ.get("SHELLCHECK_BIN", "")


def check_posix(label: str, cmd: str, sc_exclude: str = "") -> None:
    r = subprocess.run(["/bin/sh", "-n", "-c", cmd], capture_output=True, text=True)
    if r.returncode != 0:
        errors.append(f"{label}: /bin/sh -n failed: {r.stderr.strip()}")
        return
    if sc_bin:
        sc_cmd = [sc_bin, "-s", "sh", "--severity=warning"]
        if sc_exclude:
            sc_cmd.extend(["-e", sc_exclude])
        sc_cmd.append("-")
        r2 = subprocess.run(sc_cmd, input=cmd, capture_output=True, text=True)
        if r2.returncode != 0:
            errors.append(f"{label}: shellcheck -s sh failed:\n{r2.stdout.strip()}")


def neutralize_tmux_formats(cmd: str) -> str:
    out: list[str] = []
    i = 0
    n = len(cmd)
    while i < n:
        if cmd[i : i + 2] == "#{":
            depth = 1
            j = i + 2
            while j < n and depth > 0:
                if cmd[j : j + 2] == "#{":
                    depth += 1
                    j += 2
                elif cmd[j] == "}":
                    depth -= 1
                    j += 1
                else:
                    j += 1
            out.append("TMUX_FMT")
            i = j
        else:
            out.append(cmd[i])
            i += 1
    return "".join(out)


tmux_text = (repo / "dotfiles/.tmux.conf").read_text(encoding="utf-8")
found_copy_cmd = False
tmux_checked = 0
for lineno, raw in enumerate(tmux_text.splitlines(), 1):
    s = raw.strip()
    if not s or s.startswith("#"):
        continue
    m_cc = re.match(r"^set\s+-s\s+copy-command\s+'(.*)'$", s)
    if m_cc:
        found_copy_cmd = True
        check_posix(f"dotfiles/.tmux.conf:{lineno} copy-command", m_cc.group(1))
        tmux_checked += 1
        continue
    m_if = re.search(r"\bif-shell\s+'([^']+)'", s)
    if m_if:
        check_posix(f"dotfiles/.tmux.conf:{lineno} if-shell", neutralize_tmux_formats(m_if.group(1)))
        tmux_checked += 1
    m_menu = re.search(r"run-shell(?:\s+-b)?\s+'\\''(.+?)'\\''", s)
    if m_menu:
        check_posix(
            f"dotfiles/.tmux.conf:{lineno} display-menu run-shell",
            neutralize_tmux_formats(m_menu.group(1)),
        )
        tmux_checked += 1
        continue
    m_rs_sq = re.search(r"run-shell(?:\s+-b)?\s+'((?:[^'\\]|\\.)+)'", s)
    if m_rs_sq:
        check_posix(f"dotfiles/.tmux.conf:{lineno} run-shell", neutralize_tmux_formats(m_rs_sq.group(1)))
        tmux_checked += 1
        continue
    m_rs_dq = re.search(r'run-shell(?:\s+-b)?\s+"((?:[^"\\]|\\.)+)"', s)
    if m_rs_dq:
        unesc = m_rs_dq.group(1).replace('\\"', '"')
        check_posix(f"dotfiles/.tmux.conf:{lineno} run-shell", neutralize_tmux_formats(unesc))
        tmux_checked += 1

if not found_copy_cmd:
    errors.append("dotfiles/.tmux.conf: missing set -s copy-command")
if tmux_checked < 60:
    errors.append(f"dotfiles/.tmux.conf: expected >=60 embedded POSIX commands, found {tmux_checked}")

hook_checked = 0
ai_hooks_dir = repo / "libexec" / "ai_hooks_lib"
for py_file in sorted(ai_hooks_dir.glob("*.py")):
    tree = ast.parse(py_file.read_text(encoding="utf-8"), filename=str(py_file))
    for node in ast.walk(tree):
        if isinstance(node, ast.Constant) and isinstance(node.value, str) and "ide state " in node.value:
            check_posix(
                f"{py_file.relative_to(repo)} hook ({node.value[:40]}...)",
                node.value,
                sc_exclude="SC1010",
            )
            hook_checked += 1
if hook_checked < 8:
    errors.append(f"libexec/ai_hooks_lib: expected >=8 POSIX hook commands, found {hook_checked}")

if errors:
    for err in errors:
        print(f"Error: {err}", file=sys.stderr)
    sys.exit(1)
PY

if [ -n "$SHELLCHECK_BIN" ]; then
    echo "Running shellcheck on bash/sh scripts (info-level on repo scripts, SC2154 enforced on executables and tests)..."
    jobs="$(getconf _NPROCESSORS_ONLN 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null || echo 4)"
    case "$jobs" in
        ''|*[!0-9]*|0) jobs=4 ;;
    esac
    [ "$jobs" -gt 8 ] && jobs=8

    strict_sh_files=(setup.sh)
    for sf in setup/lib/*.sh setup/modules/*.sh; do
        [ -f "$sf" ] && strict_sh_files+=("$sf")
    done
    for bf in bin/*; do
        [ -f "$bf" ] || continue
        first=""
        IFS= read -r first < "$bf" || first=""
        case "$first" in
            '#!'*python*) continue ;;
        esac
        strict_sh_files+=("$bf")
    done

    sourced_sh_files=(
        dotfiles/.aliases
        dotfiles/.bashrc-addendum
        dotfiles/.environment-variables
    )
    for sf in dotfiles/.config/shell/*.sh dotfiles/.config/shell/*/*.sh; do
        [ -f "$sf" ] && sourced_sh_files+=("$sf")
    done

    test_sh_files=()
    for sf in tests/*.sh; do
        [ -f "$sf" ] && test_sh_files+=("$sf")
    done

    printf '%s\0' "${strict_sh_files[@]}" | xargs -0 -n 1 -P "$jobs" "$SHELLCHECK_BIN" --severity=info -e SC2148
    printf '%s\0' "${sourced_sh_files[@]}" | xargs -0 -n 1 -P "$jobs" "$SHELLCHECK_BIN" --severity=info -e SC2148,SC2154
    printf '%s\0' "${test_sh_files[@]}" | xargs -0 -n 1 -P "$jobs" "$SHELLCHECK_BIN" --severity=warning -e SC2148
elif [ "${CI:-}" = "true" ] || [ "${STRICT_LINT:-0}" = "1" ]; then
    echo "Error: shellcheck not found in PATH (required in CI / STRICT_LINT mode)." >&2
    exit 1
else
    echo "shellcheck not found in PATH (skipped shellcheck static analysis)."
fi

echo "Checking Python module and embedded AST syntax..."
python3 -B "$TESTS_DIR/lint/lint_python.py" "$REPO_DIR"

PYRIGHT_BIN="$(command -v pyright 2>/dev/null || true)"
if [ -z "$PYRIGHT_BIN" ] && [ -x "${XDG_DATA_HOME:-$HOME/.local/share}/mise/shims/pyright" ]; then
    PYRIGHT_BIN="${XDG_DATA_HOME:-$HOME/.local/share}/mise/shims/pyright"
fi
if [ -n "$PYRIGHT_BIN" ]; then
    echo "Running pyright type checking..."
    "$PYRIGHT_BIN" -p "$REPO_DIR/pyrightconfig.json"
elif [ "${CI:-}" = "true" ] || [ "${STRICT_LINT:-0}" = "1" ]; then
    echo "Error: pyright not found in PATH (required in CI / STRICT_LINT mode)." >&2
    exit 1
else
    echo "pyright not found in PATH (skipped Python type checking)."
fi

GO_BIN="$(command -v go 2>/dev/null || true)"
if [ -z "$GO_BIN" ] && [ -x "${XDG_DATA_HOME:-$HOME/.local/share}/mise/shims/go" ]; then
    GO_BIN="${XDG_DATA_HOME:-$HOME/.local/share}/mise/shims/go"
fi
if [ -f "$REPO_DIR/go.mod" ]; then
    if [ -n "$GO_BIN" ]; then
        echo "Checking Go formatting (gofmt -s)..."
        GOFMT_BIN="$(command -v gofmt 2>/dev/null || true)"
        if [ -z "$GOFMT_BIN" ]; then
            GOFMT_BIN="$(dirname "$GO_BIN")/gofmt"
        fi
        if [ -x "$GOFMT_BIN" ]; then
            unfmt="$("$GOFMT_BIN" -s -l cmd internal)"
            if [ -n "$unfmt" ]; then
                echo "Error: Unformatted Go files (run 'make format'):" >&2
                printf '%s\n' "$unfmt" >&2
                exit 1
            fi
        elif [ "${CI:-}" = "true" ] || [ "${STRICT_LINT:-0}" = "1" ]; then
            echo "Error: gofmt not found (required in CI / STRICT_LINT mode)." >&2
            exit 1
        else
            echo "gofmt not found in PATH (skipped Go format check)."
        fi

        echo "Checking Go module integrity and go vet..."
        env -u GOROOT "$GO_BIN" mod verify
        env -u GOROOT "$GO_BIN" vet ./...

        REVIVE_BIN="$(command -v revive 2>/dev/null || true)"
        if [ -z "$REVIVE_BIN" ]; then
            GO_PATH_DIR="$(env -u GOROOT "$GO_BIN" env GOPATH 2>/dev/null || true)"
            if [ -n "$GO_PATH_DIR" ] && [ -x "$GO_PATH_DIR/bin/revive" ]; then
                REVIVE_BIN="$GO_PATH_DIR/bin/revive"
            elif [ -x "${XDG_DATA_HOME:-$HOME/.local/share}/go/bin/revive" ]; then
                REVIVE_BIN="${XDG_DATA_HOME:-$HOME/.local/share}/go/bin/revive"
            fi
        fi
        if [ -n "$REVIVE_BIN" ] && [ -f "$REPO_DIR/revive.toml" ]; then
            echo "Running revive static analysis..."
            env -u GOROOT "$REVIVE_BIN" -config "$REPO_DIR/revive.toml" -formatter friendly -set_exit_status ./...
        elif [ "${CI:-}" = "true" ] || [ "${STRICT_LINT:-0}" = "1" ]; then
            echo "Error: revive not found in PATH (required in CI / STRICT_LINT mode)." >&2
            exit 1
        else
            echo "revive not found in PATH (skipped Go revive analysis)."
        fi
    elif [ "${CI:-}" = "true" ] || [ "${STRICT_LINT:-0}" = "1" ]; then
        echo "Error: go not found in PATH (required in CI / STRICT_LINT mode)." >&2
        exit 1
    else
        echo "go not found in PATH (skipped Go static analysis)."
    fi
fi

echo "Checking documentation hygiene and links..."
python3 -B "$TESTS_DIR/lint/lint_docs.py" "$REPO_DIR"

echo "Checking cross-layer keybinding parity..."
python3 -B "$TESTS_DIR/lint/lint_keybinds.py" "$REPO_DIR"

echo "Checking CI and Security workflow governance and Go version parity..."
python3 -B "$TESTS_DIR/lint/lint_workflows.py" "$REPO_DIR"

echo "Checking derived theme assets and standalone fallback sync..."
"$REPO_DIR/bin/theme" --check-assets

echo "Checking for hardcoded personal home paths..."
if grep -rnE '(/home/|/Users/)[a-zA-Z0-9_-]+' cmd/ internal/ libexec/ setup/ bin/ dotfiles/ tests/ .agents/ .github/ | grep -vE '/home/user([^a-zA-Z0-9_-]|$)'; then
    echo "Error: Hardcoded personal home path detected above." >&2
    exit 1
fi

echo "All lint checks passed."
