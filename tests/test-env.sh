#!/usr/bin/env bash
# Test suite for environment variables and bash configurations

# shellcheck disable=SC2030,SC2031
set -euo pipefail
export MISE_YES=1

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=/dev/null
. "$SCRIPT_DIR/tests/test-helper.sh"

echo "========================================"
echo "Running Environment & Bash Tests"
echo "========================================"

_expand_ps1_for_test() {
    if [ "${BASH_VERSINFO[0]:-0}" -gt 4 ] || { [ "${BASH_VERSINFO[0]:-0}" -eq 4 ] && [ "${BASH_VERSINFO[1]:-0}" -ge 4 ]; }; then
        eval 'printf "%s" "${PS1@P}"'
    else
        python3 -c 'import re, sys; s = sys.argv[1]; print("UNESCAPED_INJECTION" if re.search(r"(?<!\\\\)\$\(", s) else s.replace("\\\\$", "$").replace("\\\\`", "`").replace("\\\\", "\\"), end="")' "$PS1"
    fi
}

_resolve_ps1_for_test() {
    local s="${1:-$PS1}"
    s="${s//\$\{_HS_PS1_OS_ICON\}/${_HS_PS1_OS_ICON:-}}"
    s="${s//\$\{_HS_PS1_BRANCH\}/${_HS_PS1_BRANCH:-}}"
    s="${s//\$\{_HS_PS1_PR_NUM\}/${_HS_PS1_PR_NUM:-}}"
    s="${s//\$\{_HS_PS1_PR_URL\}/${_HS_PS1_PR_URL:-}}"
    printf '%s' "$s"
}

_run_timeout() {
    run_with_timeout "$@"
}

# Test 1: Bash syntax checks
echo -e "\n[1/4] Checking script syntax with 'bash -n'..."
for f in "$SCRIPT_DIR/dotfiles/.bashrc-addendum" "$SCRIPT_DIR/dotfiles/.environment-variables" "$SCRIPT_DIR/dotfiles/.aliases" "$SCRIPT_DIR"/dotfiles/.config/shell/*.sh; do
    if bash -n "$f"; then
        pass "Syntax valid: $(basename "$f")"
    else
        fail "Syntax check failed: $(basename "$f")" "bash -n returned non-zero"
    fi
done

# Test 2: Verify environment-variables PATH configuration
echo -e "\n[2/4] Testing dotfiles/.environment-variables exports..."
OLD_HOME="$HOME"
OLD_PATH="$PATH"
OLD_XDG_DATA_HOME="${XDG_DATA_HOME:-}"
OLD_XDG_CACHE_HOME="${XDG_CACHE_HOME:-}"
TEMP_HOME=$(mktemp -d)

cleanup_env_test() {
    chmod -R u+w "$TEMP_HOME" 2>/dev/null || true
    rm -rf "$TEMP_HOME"
    export HOME="$OLD_HOME"
    export PATH="$OLD_PATH"
    if [ -n "$OLD_XDG_DATA_HOME" ]; then export XDG_DATA_HOME="$OLD_XDG_DATA_HOME"; else unset XDG_DATA_HOME; fi
    if [ -n "$OLD_XDG_CACHE_HOME" ]; then export XDG_CACHE_HOME="$OLD_XDG_CACHE_HOME"; else unset XDG_CACHE_HOME; fi
    export COLORTERM="truecolor"
}
trap 'cleanup_env_test; _hs_cleanup_test_runtime_dir' EXIT

export HOME="$TEMP_HOME"
unset GOPATH XDG_DATA_HOME XDG_CACHE_HOME SVN_EDITOR COLORTERM BAT_THEME BAT_OPTS LSCOLORS EZA_COLORS EXA_COLORS FZF_DEFAULT_OPTS JQ_COLORS _ZO_ECHO _ZO_RESOLVE_SYMLINKS _ZO_FZF_OPTS
# shellcheck source=/dev/null
source "$SCRIPT_DIR/dotfiles/.environment-variables"

if [[ ":$PATH:" == *":$HOME/.local/bin:"* ]]; then
    pass "\$HOME/.local/bin present in PATH"
else
    fail "\$HOME/.local/bin in PATH" "Expected $HOME/.local/bin in PATH, got: $PATH"
fi

if [[ ":$PATH:" != *":$HOME/software/bin:"* ]]; then
    pass "\$HOME/software/bin is cleanly excluded from standard PATH"
else
    fail "\$HOME/software/bin in PATH" "\$HOME/software/bin should not be in standard PATH"
fi

if [ "${COLORTERM:-}" = "truecolor" ]; then
    pass "COLORTERM is set to truecolor"
else
    fail "COLORTERM export" "Expected truecolor, got: ${COLORTERM:-}"
fi

if [ "${BAT_THEME:-}" = "Solarized-Dark-TrueColor" ]; then
    pass "BAT_THEME is set to Solarized-Dark-TrueColor"
else
    fail "BAT_THEME export" "Expected Solarized-Dark-TrueColor, got: ${BAT_THEME:-}"
fi

if [[ "${BAT_OPTS:-}" == *"--italic-text=always"* ]]; then
    pass "BAT_OPTS is configured with --italic-text=always"
else
    fail "BAT_OPTS export" "Expected --italic-text=always in BAT_OPTS, got: ${BAT_OPTS:-}"
fi

if (unset IDE_AI_CLI && . "$SCRIPT_DIR/dotfiles/.environment-variables" && [ "${IDE_AI_CLI:-}" = "agy" ]); then
    pass "IDE_AI_CLI defaults to 'agy' in .environment-variables"
else
    fail "IDE_AI_CLI export" "Expected 'agy', got: ${IDE_AI_CLI:-}"
fi

if (IDE_AI_CLI="claude" && . "$SCRIPT_DIR/dotfiles/.environment-variables" && [ "$IDE_AI_CLI" = "claude" ]); then
    pass "IDE_AI_CLI preserves caller override (claude / codex)"
else
    fail "IDE_AI_CLI override" "Expected IDE_AI_CLI override to be preserved"
fi

SSH_TEST_OUT="$(
    SSH_TEST_HOME="$(mktemp -d /tmp/hs-ssh.XXXXXX)"
    trap 'rm -rf "$SSH_TEST_HOME"' EXIT
    export HOME="$SSH_TEST_HOME"
    export XDG_CONFIG_HOME="$SSH_TEST_HOME/.config"
    SSH_AUTH_SOCK="/tmp/keep-default-$$.sock"
    . "$SCRIPT_DIR/dotfiles/.environment-variables"
    [ "$SSH_AUTH_SOCK" = "/tmp/keep-default-$$.sock" ] || { echo "default override failed: $SSH_AUTH_SOCK"; exit 1; }
    mkdir -p "$HOME/.ssh"
    ln -sf "/tmp/missing-target-$$.sock" "$HOME/.ssh/ssh_auth_sock"
    . "$SCRIPT_DIR/dotfiles/.environment-variables"
    [ "$SSH_AUTH_SOCK" = "$HOME/.ssh/ssh_auth_sock" ] || { echo "dangling fallback failed: $SSH_AUTH_SOCK"; exit 1; }

    # Verify lone .environment-variables and lone .bashrc-addendum fallbacks (without .config/shell/env-defaults.sh)
    LONE_HOME="$SSH_TEST_HOME/lone"
    mkdir -p "$LONE_HOME/.ssh" "$LONE_HOME/.config"
    ln -sf "/tmp/missing-lone-$$.sock" "$LONE_HOME/.ssh/ssh_auth_sock"
    cp "$SCRIPT_DIR/dotfiles/.environment-variables" "$LONE_HOME/.environment-variables"
    lone_ev_sock="$(HOME="$LONE_HOME" XDG_CONFIG_HOME="$LONE_HOME/.config" _HS_SHELL_DIR="" SSH_AUTH_SOCK="" sh -c '. "$1" && printf "%s" "$SSH_AUTH_SOCK"' _ "$LONE_HOME/.environment-variables")"
    [ "$lone_ev_sock" = "$LONE_HOME/.ssh/ssh_auth_sock" ] || { echo "lone .environment-variables failed: $lone_ev_sock"; exit 1; }
    rm -f "$LONE_HOME/.environment-variables"
    cp "$SCRIPT_DIR/dotfiles/.bashrc-addendum" "$LONE_HOME/.bashrc-addendum"
    lone_bash_sock="$(HOME="$LONE_HOME" XDG_CONFIG_HOME="$LONE_HOME/.config" _HS_SHELL_DIR="" SSH_AUTH_SOCK="" bash --norc --noprofile -c '. "$1" && printf "%s" "$SSH_AUTH_SOCK"' _ "$LONE_HOME/.bashrc-addendum")"
    [ "$lone_bash_sock" = "$LONE_HOME/.ssh/ssh_auth_sock" ] || { echo "lone .bashrc-addendum failed: $lone_bash_sock"; exit 1; }

    if command -v python3 >/dev/null 2>&1; then
        SCRIPT_ENV_PATH="$SCRIPT_DIR/dotfiles/.environment-variables" python3 - "$HOME/.ssh" <<'PY'
from __future__ import annotations

import os
import socket
import subprocess
import sys

ssh_dir = sys.argv[1]
real_sock = os.path.join(ssh_dir, "ephem.sock")
live_other = os.path.join(ssh_dir, "other.sock")
s1 = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
s2 = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
try:
    s1.bind(real_sock)
    s2.bind(live_other)
    sym = os.path.join(ssh_dir, "ssh_auth_sock")
    if os.path.lexists(sym):
        os.unlink(sym)
    os.symlink(os.path.join(ssh_dir, "dead.sock"), sym)
    env = {**os.environ, "SSH_AUTH_SOCK": live_other}
    out_live = subprocess.check_output(
        ["sh", "-c", '. "$1" && printf "%s" "$SSH_AUTH_SOCK"', "_", os.environ["SCRIPT_ENV_PATH"]],
        env=env,
        text=True,
    )
    assert out_live == live_other, f"expected {live_other!r}, got {out_live!r}"
    os.unlink(sym)
    os.symlink(real_sock, sym)
    out = subprocess.check_output(
        ["sh", "-c", '. "$1" && printf "%s" "$SSH_AUTH_SOCK"', "_", os.environ["SCRIPT_ENV_PATH"]],
        env=env,
        text=True,
    )
    assert out == sym, f"expected {sym!r}, got {out!r}"
finally:
    s1.close()
    s2.close()
PY
    fi
    echo "SSH_SOCK_OK"
)" 2>&1 || true
if grep -Fq "SSH_SOCK_OK" <<< "$SSH_TEST_OUT"; then
    pass "SSH_AUTH_SOCK pins to \$HOME/.ssh/ssh_auth_sock across env-defaults.sh, lone .environment-variables, and lone .bashrc-addendum while preserving live custom sockets"
else
    fail "SSH_AUTH_SOCK symlink pinning" "SSH_AUTH_SOCK checks failed: $SSH_TEST_OUT"
fi

if [ -n "${LSCOLORS:-}" ] && [ "${LSCOLORS:-}" = "exgxfxdxcxfxfxegedabagacad" ]; then
    pass "LSCOLORS configured with Solarized Dark palette for macOS BSD ls parity"
else
    fail "LSCOLORS export" "Expected exgxfxdxcxfxfxegedabagacad in LSCOLORS, got: ${LSCOLORS:-}"
fi

if [ -n "${EZA_COLORS:-}" ] && [ "${EXA_COLORS:-}" = "${EZA_COLORS:-}" ] && \
   [[ "${EZA_COLORS}" == *"Su=38;2;131;148;150"* ]] && \
   [[ "${EZA_COLORS}" == *"ff=38;2;131;148;150"* ]] && \
   [[ "${EZA_COLORS}" == *"sn=38;2;131;148;150"* ]] && \
   [[ "${EZA_COLORS}" == *"do=38;2;131;148;150"* ]] && \
   [[ "${EZA_COLORS}" == *"sc=38;2;131;148;150"* ]] && \
   [[ "${EZA_COLORS}" == *"hd=4;38;2;147;161;161"* ]] && \
   [[ "${EZA_COLORS}" == *"co=38;2;203;75;22"* ]] && \
   [[ "${EZA_COLORS}" == *"cr=38;2;211;54;130"* ]] && \
   [[ "${EZA_COLORS}" == *"Gm=38;2;133;153;0"* ]] && \
   [[ "${EZA_COLORS}" == *"Gd=38;2;181;137;0"* ]] && \
   [[ "${EZA_COLORS}" == *"gm=38;2;181;137;0"* ]] && \
   [[ "${EZA_COLORS}" != *"1;38;2;181;137;0"* ]]; then
    pass "EZA_COLORS and EXA_COLORS configured with Solarized Dark palette (unbolded, Base0 documents/code, Base1 header, Orange archives, Magenta crypto, Green main branch, Yellow modified)"
else
    fail "EZA_COLORS export" "Expected Solarized Dark in EZA_COLORS with unbolded codes, got: ${EZA_COLORS:-}"
fi

if command -v nvim >/dev/null 2>&1; then
    if [ "${EDITOR:-}" = "nvim" ]; then
        pass "EDITOR is set to nvim (nvim detected)"
    else
        fail "EDITOR export" "Expected nvim, got: ${EDITOR:-}"
    fi
elif command -v vim >/dev/null 2>&1; then
    if [ "${EDITOR:-}" = "vim" ]; then
        pass "EDITOR is set to vim (fallback when nvim is absent)"
    else
        fail "EDITOR export" "Expected vim, got: ${EDITOR:-}"
    fi
else
    if [ "${EDITOR:-}" = "vi" ]; then
        pass "EDITOR is set to vi (fallback when nvim and vim are absent)"
    else
        fail "EDITOR export" "Expected vi, got: ${EDITOR:-}"
    fi
fi

if [ "${GOPATH:-}" = "$TEMP_HOME/.local/share/go" ] && [[ ":$PATH:" == *":$TEMP_HOME/.local/share/go/bin:"* ]]; then
    pass "GOPATH and \$GOPATH/bin set cleanly to XDG location ($TEMP_HOME/.local/share/go)"
else
    fail "GOPATH export" "Expected $TEMP_HOME/.local/share/go, got GOPATH=${GOPATH:-}, PATH=$PATH"
fi

if [ "${GOCACHE:-}" = "$TEMP_HOME/.cache/go-build" ]; then
    pass "GOCACHE set cleanly to XDG location ($TEMP_HOME/.cache/go-build)"
else
    fail "GOCACHE export" "Expected $TEMP_HOME/.cache/go-build, got GOCACHE=${GOCACHE:-}"
fi

if [ "${ELAN_HOME:-}" = "$TEMP_HOME/.local/share/elan" ] && [[ ":$PATH:" == *":$TEMP_HOME/.local/share/elan/bin:"* ]]; then
    pass "ELAN_HOME and \$ELAN_HOME/bin set cleanly to XDG location ($TEMP_HOME/.local/share/elan)"
else
    fail "ELAN_HOME export" "Expected $TEMP_HOME/.local/share/elan, got ELAN_HOME=${ELAN_HOME:-}, PATH=$PATH"
fi

if [[ "${FZF_DEFAULT_OPTS:-}" == *"#002B36"* ]] && [[ "${FZF_DEFAULT_OPTS:-}" == *"#839496"* ]]; then
    pass "FZF_DEFAULT_OPTS configured with Solarized Dark palette"
else
    fail "FZF_DEFAULT_OPTS export" "Expected Solarized Dark palette in FZF_DEFAULT_OPTS, got: ${FZF_DEFAULT_OPTS:-}"
fi

if [ -n "${JQ_COLORS:-}" ] && \
   [ "${JQ_COLORS}" = "38;2;211;54;130:38;2;211;54;130:38;2;211;54;130:38;2;211;54;130:38;2;42;161;152:38;2;131;148;150:38;2;131;148;150:38;2;133;153;0" ]; then
    pass "JQ_COLORS configured with authentic 24-bit TrueColor Solarized Dark palette"
else
    fail "JQ_COLORS export" "Expected Solarized Dark TrueColor in JQ_COLORS, got: ${JQ_COLORS:-}"
fi

if [ "${_ZO_ECHO:-}" = "1" ] && [ "${_ZO_RESOLVE_SYMLINKS:-}" = "1" ] && \
   [[ "${_ZO_FZF_OPTS:-}" == *"--preview="* ]] && [[ "${_ZO_FZF_OPTS:-}" == *"eza"* ]]; then
    pass "Zoxide environment variables configured (_ZO_ECHO=1, _ZO_RESOLVE_SYMLINKS=1, _ZO_FZF_OPTS eza preview)"
else
    fail "Zoxide environment variables" "Expected _ZO_ECHO=1, _ZO_RESOLVE_SYMLINKS=1, and _ZO_FZF_OPTS with eza preview"
fi

if [ "${LESS:-}" = "-R" ] && [ "${GROFF_NO_SGR:-}" = "1" ] && \
   [ -n "${LESS_TERMCAP_mb:-}" ] && [ -n "${LESS_TERMCAP_md:-}" ] && \
   [ -n "${LESS_TERMCAP_so:-}" ] && [ -n "${LESS_TERMCAP_us:-}" ]; then
    pass "Solarized Dark LESS_TERMCAP_* manpage colors and GROFF_NO_SGR=1 exported in .environment-variables"
else
    fail "LESS_TERMCAP in .environment-variables" "Expected LESS=-R, GROFF_NO_SGR=1, and LESS_TERMCAP_* in .environment-variables"
fi

if command -v rg >/dev/null 2>&1 || command -v fd >/dev/null 2>&1; then
    if [ -n "${FZF_DEFAULT_COMMAND:-}" ] && [ -n "${FZF_CTRL_T_COMMAND:-}" ]; then
        pass "FZF_DEFAULT_COMMAND and FZF_CTRL_T_COMMAND cleanly configured ($FZF_DEFAULT_COMMAND)"
    else
        fail "FZF commands" "Expected non-empty FZF_DEFAULT_COMMAND and FZF_CTRL_T_COMMAND"
    fi
fi

if [ -z "${SVN_EDITOR:-}" ]; then
    pass "Legacy SVN_EDITOR is cleanly omitted"
else
    fail "SVN_EDITOR" "SVN_EDITOR should not be exported"
fi

# Test fallback to vi when nvim and vim are absent
MOCK_BIN=$(mktemp -d)
touch "$MOCK_BIN/vi" && chmod +x "$MOCK_BIN/vi"
OLD_MOCK_PATH="$PATH"
export PATH="$MOCK_BIN"
# shellcheck source=/dev/null
. "$SCRIPT_DIR/dotfiles/.environment-variables"
if [ "${EDITOR:-}" = "vi" ]; then
    pass "EDITOR falls back to vi when nvim and vim are absent"
else
    fail "EDITOR fallback to vi" "Expected vi, got ${EDITOR:-}"
fi
export PATH="$OLD_MOCK_PATH"
rm -rf "$MOCK_BIN"

# Test 3: Verify bashrc-addendum sourcing & standalone server fallback mode
echo -e "\n[3/4] Testing dotfiles/.bashrc-addendum (full workstation & standalone server modes)..."
cp "$SCRIPT_DIR/dotfiles/.environment-variables" "$HOME/.environment-variables"

# shellcheck source=/dev/null
source "$SCRIPT_DIR/dotfiles/.bashrc-addendum"

if [ "${EDITOR:-}" = "vim" ] || [ "${EDITOR:-}" = "nvim" ] || [ "${EDITOR:-}" = "vi" ]; then
    pass "bashrc-addendum sourced .environment-variables when present"
else
    fail "bashrc-addendum sourcing" ".environment-variables was not sourced (EDITOR=${EDITOR:-})"
fi

# Test standalone server mode in a fresh empty HOME with zero sibling dotfiles
STANDALONE_HOME=$(mktemp -d)
STANDALONE_HOME="$(cd -P "$STANDALONE_HOME" && pwd)"
(
    export HOME="$STANDALONE_HOME"
    unset EDITOR VISUAL COLORTERM LS_COLORS LSCOLORS HISTSIZE HISTFILESIZE HISTCONTROL LESS_TERMCAP_md LESS_TERMCAP_us GROFF_NO_SGR JQ_COLORS _ZO_ECHO _ZO_RESOLVE_SYMLINKS _ZO_FZF_OPTS SSH_CLIENT SSH_TTY SSH_CONNECTION
    shopt -s expand_aliases
    # shellcheck source=/dev/null
    source "$SCRIPT_DIR/dotfiles/.bashrc-addendum"

    if [ "${COLORTERM:-}" = "truecolor" ] && [ -n "${EDITOR:-}" ] && [ "${VISUAL:-}" = "${EDITOR:-}" ] && \
       [ "${GOPATH:-}" = "$STANDALONE_HOME/.local/share/go" ] && [ "${GOCACHE:-}" = "$STANDALONE_HOME/.cache/go-build" ] && \
       [ "${HISTSIZE:-}" = "50000" ] && [ "${HISTFILESIZE:-}" = "100000" ] && \
       [[ "${HISTCONTROL:-}" == *"ignoreboth"* ]] && [ "${GROFF_NO_SGR:-}" = "1" ] && \
       [ -n "${LESS_TERMCAP_md:-}" ] && [ -n "${LESS_TERMCAP_us:-}" ] && \
       [ -n "${JQ_COLORS:-}" ] && [ "${_ZO_ECHO:-}" = "1" ] && [ "${_ZO_RESOLVE_SYMLINKS:-}" = "1" ] && [ -n "${_ZO_FZF_OPTS:-}" ]; then
        echo "PASS:Standalone .bashrc-addendum exports COLORTERM, EDITOR/VISUAL, XDG GOPATH/GOCACHE, history settings, JQ_COLORS, Zoxide vars, and Solarized LESS_TERMCAP manpage colors"
    else
        echo "FAIL:Standalone env fallback:Missing expected exports (COLORTERM=${COLORTERM:-}, EDITOR=${EDITOR:-}, GOPATH=${GOPATH:-}, HISTSIZE=${HISTSIZE:-})"
    fi

    if [[ "${LS_COLORS:-}" == *"di=34:"* ]] && [[ "${LS_COLORS:-}" == *"ln=36:"* ]] && \
       [[ "${LS_COLORS:-}" == *"ex=32:"* ]] && [[ "${LS_COLORS:-}" == *"*.tar=91:"* ]] && \
       [[ "${LS_COLORS:-}" == *"*.png=95:"* ]] && [[ "${LS_COLORS:-}" == *"*.key=35:"* ]] && \
       [[ "${LS_COLORS:-}" == *"*.pem=35:"* ]] && [[ "${LS_COLORS:-}" == *"*.txt=00:"* ]] && \
       [ "${LSCOLORS:-}" = "exgxfxdxcxfxfxegedabagacad" ]; then
        echo "PASS:Standalone .bashrc-addendum configures calibrated inline Solarized Dark LS_COLORS and LSCOLORS"
    else
        echo "FAIL:Standalone LS_COLORS:Unexpected LS_COLORS or LSCOLORS in standalone mode"
    fi

    if alias gcommit >/dev/null 2>&1 && alias gamend >/dev/null 2>&1 && \
       [[ "$(alias gpush 2>/dev/null)" == *"git push -u origin HEAD"* ]] && \
       [[ "$(alias gpushf 2>/dev/null)" == *"git push -u --force-with-lease origin HEAD"* ]] && \
       alias gup >/dev/null 2>&1 && ! alias gfetch >/dev/null 2>&1 && \
       alias gprune >/dev/null 2>&1 && alias gpurge >/dev/null 2>&1 && \
       alias guser-branch >/dev/null 2>&1 && alias ll >/dev/null 2>&1 && \
       alias ds >/dev/null 2>&1 && alias tf >/dev/null 2>&1 && ! alias tealdeer >/dev/null 2>&1 && \
       alias ide2 >/dev/null 2>&1 && alias ide3 >/dev/null 2>&1 && \
       alias idek >/dev/null 2>&1 && alias qide >/dev/null 2>&1 && \
       alias update >/dev/null 2>&1 && alias grep >/dev/null 2>&1 && \
       declare -F gsync >/dev/null 2>&1 && declare -F v >/dev/null 2>&1 && \
       declare -F icd >/dev/null 2>&1 && declare -F _terraform_bash_complete >/dev/null 2>&1; then
        echo "PASS:Standalone .bashrc-addendum defines Git workflow aliases (gcommit, gamend, gup, gprune, gpurge, guser-branch), ds/tf/IDE/update shortcuts, ls/grep aliases, gsync, icd(), RPC-aware v(), and _terraform_bash_complete"
    else
        echo "FAIL:Standalone aliases/gsync:Missing expected standalone aliases (including tf), gsync, icd(), v(), or _terraform_bash_complete"
    fi

    # Test Bash terraform and tf tab completion (dynamic COMP_LINE/COMP_POINT, PTY space/slash/colon escaping, custom COMP_WORDBREAKS, Bash 3.2 fallback, and broken-shim/binary-absent fallback)
    TF_COMP_DIR="$STANDALONE_HOME/tf_comp_test"
    mkdir -p "$TF_COMP_DIR/bin" "$TF_COMP_DIR/broken_bin" "$TF_COMP_DIR/envs/prod/vars_sub" "$TF_COMP_DIR/my dir/sub" "$TF_COMP_DIR/a:b/sub" "$TF_COMP_DIR/dir=1/sub"
    touch "$TF_COMP_DIR/vars.tfvars" "$TF_COMP_DIR/prod vars.tfvars" "$TF_COMP_DIR/snap:1.tfplan" "$TF_COMP_DIR/envs/prod/sub vars.tfvars" "$TF_COMP_DIR/dir=1/main.tf"
    cat > "$TF_COMP_DIR/bin/terraform" <<'TFMOCK'
#!/bin/sh
case "${COMP_LINE:-}" in
    "terraform pl") printf "plan\n" ;;
    "terraform -chdir=envs pl") printf "plan\n" ;;
    "terraform state ") printf "list\nmv\nrm\nshow\n" ;;
    "terraform init -") printf "%s\n" "-upgrade" "-reconfigure" ;;
esac
TFMOCK
    cat > "$TF_COMP_DIR/broken_bin/terraform" <<'TFBROKEN'
#!/bin/sh
[ "${MISE_NOT_FOUND_AUTO_INSTALL:-}" = "false" ] || exit 99
exit 1
TFBROKEN
    chmod +x "$TF_COMP_DIR/bin/terraform" "$TF_COMP_DIR/broken_bin/terraform"
    tf_reg="$(complete -p terraform tf 2>/dev/null || true)"
    tf_c1="$(PATH="$TF_COMP_DIR/bin:/usr/bin:/bin"; COMP_LINE="tf pl"; COMP_POINT=5; COMP_WORDS=(tf pl); COMP_CWORD=1; _terraform_bash_complete; printf '%s' "${COMPREPLY[*]}")"
    tf_c2="$(PATH="$TF_COMP_DIR/bin:/usr/bin:/bin"; unset COMP_LINE COMP_POINT; COMP_WORDS=(tf state ""); COMP_CWORD=2; _terraform_bash_complete; printf '%s' "${COMPREPLY[*]}")"
    tf_c2b="$(PATH="$TF_COMP_DIR/bin:/usr/bin:/bin"; unset COMP_LINE COMP_POINT; COMP_WORDS=(tf -chdir "=" envs pl); COMP_CWORD=4; _terraform_bash_complete; printf '%s' "${COMPREPLY[*]}")"
    tf_c3="$(cd "$TF_COMP_DIR" && PATH="/usr/bin:/bin" && COMP_WORDS=(tf -chdir "=" "envs/"); COMP_CWORD=3; _terraform_bash_complete; printf '%s' "${COMPREPLY[*]}")"
    tf_c4="$(cd "$TF_COMP_DIR" && PATH="/usr/bin:/bin" && COMP_WORDS=(terraform plan -var-file "=" "vars."); COMP_CWORD=4; _terraform_bash_complete; printf '%s' "${COMPREPLY[*]}")"
    tf_c5="$(PATH="/usr/bin:/bin"; unset COMP_LINE COMP_POINT; COMP_WORDS=(tf pl); COMP_CWORD=1; _terraform_bash_complete; printf '%s' "${COMPREPLY[*]}")"
    tf_c6="$(PATH="$TF_COMP_DIR/broken_bin:/usr/bin:/bin"; unset COMP_LINE COMP_POINT; COMP_WORDS=(tf pl); COMP_CWORD=1; _terraform_bash_complete; printf '%s' "${COMPREPLY[*]}")"
    tf_c7="$(PATH="$TF_COMP_DIR/bin:/usr/bin:/bin"; unset COMP_LINE COMP_POINT; COMP_WORDS=(tf plan -o); COMP_CWORD=2; _terraform_bash_complete; printf '%s' "${COMPREPLY[*]}")"
    tf_c8="$(PATH="$TF_COMP_DIR/bin:/usr/bin:/bin"; unset COMP_LINE COMP_POINT; COMP_WORDS=(tf -chdir "=" envs plan -o); COMP_CWORD=5; _terraform_bash_complete; printf '%s' "${COMPREPLY[*]}")"
    tf_c9="$(PATH="$TF_COMP_DIR/bin:/usr/bin:/bin"; unset COMP_LINE COMP_POINT; COMP_WORDS=(tf apply -auto); COMP_CWORD=2; _terraform_bash_complete; printf '%s' "${COMPREPLY[*]}")"
    tf_c10="$(PATH="$TF_COMP_DIR/bin:/usr/bin:/bin"; unset COMP_LINE COMP_POINT; COMP_WORDS=(tf plan -- -o); COMP_CWORD=3; _terraform_bash_complete; printf '%s' "${COMPREPLY[*]:-}")"
    tf_c11="$(PATH="/usr/bin:/bin"; unset COMP_LINE COMP_POINT; COMP_WORDS=(tf apply -auto); COMP_CWORD=2; _terraform_bash_complete; printf '%s' "${COMPREPLY[*]}")"
    tf_c12="$(PATH="/usr/bin:/bin"; unset COMP_LINE COMP_POINT; COMP_WORDS=(tf providers mirror -lock-file "=" f); COMP_CWORD=5; _terraform_bash_complete; printf '%s' "${COMPREPLY[*]}")"
    tf_c13="$(PATH="/usr/bin:/bin"; unset COMP_LINE COMP_POINT; COMP_WORDS=(tf providers schema -var-); COMP_CWORD=3; _terraform_bash_complete; printf '%s' "${COMPREPLY[*]}")"
    tf_c14="$(PATH="/usr/bin:/bin"; unset COMP_LINE COMP_POINT; COMP_WORDS=(tf providers envs/prod -t); COMP_CWORD=3; _terraform_bash_complete; printf '%s' "${COMPREPLY[*]}")"
    tf_pty_ok="ok"
    if command -v python3 >/dev/null 2>&1; then
        tf_pty_ok="$(TF_COMP_DIR="$TF_COMP_DIR" BASHRC_ADD="$SCRIPT_DIR/dotfiles/.bashrc-addendum" TEST_BASH_BIN="$BASH" python3 - <<'PY'
import fcntl, os, pty, select, struct, subprocess, termios, time

wdir = os.environ["TF_COMP_DIR"]
brc = os.environ["BASHRC_ADD"]
rc_file = os.path.join(wdir, "rc.bash")
with open(rc_file, "w", encoding="utf-8") as fh:
    fh.write(f"source {brc!r}\nPS1='READY> '\nPROMPT_COMMAND=''\nbind 'set enable-bracketed-paste off'\n")

def _attach_ctty():
    os.setsid()
    try:
        fcntl.ioctl(0, termios.TIOCSCTTY, 0)
    except OSError:
        try:
            fcntl.ioctl(0, termios.TIOCSCTTY, 1)
        except OSError:
            pass

def run_pty_group(extra_env, cases, init_cmd=""):
    mfd, sfd = pty.openpty()
    fcntl.ioctl(sfd, termios.TIOCSWINSZ, struct.pack("HHHH", 40, 200, 0, 0))
    proc = subprocess.Popen(
        [os.environ.get("TEST_BASH_BIN") or "bash", "--noprofile", "--rcfile", rc_file, "-i"],
        stdin=sfd,
        stdout=sfd,
        stderr=sfd,
        cwd=wdir,
        preexec_fn=_attach_ctty,
        close_fds=True,
        env={
            "HOME": wdir,
            "INPUTRC": "/dev/null",
            "PATH": f"{wdir}/bin:/usr/bin:/bin",
            "TERM": "xterm-256color",
            **extra_env,
        },
    )
    os.close(sfd)
    rx_buf = ""

    def read_until(marker, timeout=5.0):
        nonlocal rx_buf
        end = time.monotonic() + timeout
        while marker not in rx_buf and time.monotonic() < end:
            r, _, _ = select.select([mfd], [], [], 0.03)
            if r:
                try:
                    chunk = os.read(mfd, 8192).decode("utf-8", "replace")
                except OSError:
                    break
                if not chunk:
                    break
                rx_buf += chunk
        pos = rx_buf.find(marker)
        if pos != -1:
            end_pos = pos + len(marker)
            taken = rx_buf[:end_pos]
            rx_buf = rx_buf[end_pos:]
            return taken, True
        taken = rx_buf
        rx_buf = ""
        return taken, False

    errs = []
    try:
        init_out, ok_init = read_until("READY> ", timeout=15.0)
        if not ok_init:
            errs.append(f"initial prompt timeout: {init_out!r}")
        else:
            if init_cmd:
                os.write(mfd, init_cmd.encode() + b"\n")
                cmd_out, ok_cmd = read_until("\r\nREADY> ", timeout=5.0)
                if not ok_cmd:
                    errs.append(f"init_cmd prompt timeout: {cmd_out!r}")
            if not errs:
                for idx, (typed, expected_tmpl) in enumerate(cases):
                    marker = f"<<<END{idx}>>>"
                    expected = expected_tmpl.replace("<<<END", marker)
                    os.write(mfd, typed.encode() + marker.encode() + b"\x15\n")
                    out, ok_step = read_until("\r\nREADY> ", timeout=5.0)
                    if not ok_step:
                        errs.append(f"timeout on {typed!r}: {out!r}")
                        break
                    if expected not in out:
                        errs.append(f"{expected!r} not in {out!r}")
        try:
            os.write(mfd, b"\x15exit\n")
        except OSError:
            pass
    finally:
        os.close(mfd)
        try:
            proc.wait(timeout=2)
        except Exception:
            proc.kill()
            proc.wait()
    return errs

bad = []
bad.extend(run_pty_group({}, [
    ("tf -chdir=en\t", "tf -chdir=envs/<<<END"),
    ("tf -chdir=my\t", "tf -chdir=my\\ dir/<<<END"),
    ("tf -chdir=a:\t", "tf -chdir=a:b/<<<END"),
    ("tf -chdir=a:b/\t", "tf -chdir=a:b/sub/<<<END"),
    ("tf -chdir=dir=1/\t", "tf -chdir=dir=1/sub/<<<END"),
    ("tf plan -out=dir=1/ma\t", "tf plan -out=dir=1/main.tf <<<END"),
    ("tf plan -out=snap:\t", "tf plan -out=snap:1.tfplan <<<END"),
    ("tf plan -var-file=prod\t", "tf plan -var-file=prod\\ vars.tfvars <<<END"),
    ("tf -chdir=envs/prod plan -var-file=sub\t", "tf -chdir=envs/prod plan -var-file=sub\\ vars.tfvars <<<END"),
    ("tf -chdir=envs/prod plan -var-file=vars\t", "tf -chdir=envs/prod plan -var-file=vars_sub/<<<END"),
    ("tf plan -o\t", "tf plan -out=<<<END"),
    ("tf -chdir=envs/prod plan -o\t", "tf -chdir=envs/prod plan -out=<<<END"),
    ("tf -chdir=a:b plan -o\t", "tf -chdir=a:b plan -out=<<<END"),
    ("tf -chdir=dir=1 plan -o\t", "tf -chdir=dir=1 plan -out=<<<END"),
    ("tf plan -var=foo=-- -o\t", "tf plan -var=foo=-- -out=<<<END"),
    ("tf apply -auto\t", "tf apply -auto-approve <<<END"),
    ("tf destroy -auto\t", "tf destroy -auto-approve <<<END"),
    ("tf fmt -r\t", "tf fmt -recursive <<<END"),
    ("tf validate -no-t\t", "tf validate -no-tests <<<END"),
    ("tf plan -lock=f\t", "tf plan -lock=false <<<END"),
    ("tf providers mirror -lock-file=f\t", "tf providers mirror -lock-file=false <<<END"),
]))
bad.extend(run_pty_group(
    {},
    [
        ("tf -chdir=my\t", "tf -chdir=my\\ dir/<<<END"),
        ("tf plan -out=en\t", "tf plan -out=envs/<<<END"),
        ("tf plan -lock=f\t", "tf plan -lock=false <<<END"),
    ],
    init_cmd="COMP_WORDBREAKS=${COMP_WORDBREAKS//=}",
))
bad.extend(run_pty_group({"_HS_TF_FORCE_BASH32": "1"}, [
    ("tf -chdir=my\t", "tf -chdir=my\\ dir/ <<<END"),
    ("tf plan -var-file=prod\t", "tf plan -var-file=prod\\ vars.tfvars <<<END"),
    ("tf apply -auto\t", "tf apply -auto-approve <<<END"),
]))
print("ok" if not bad else "; ".join(bad))
PY
)"
    fi
    rm -rf "$TF_COMP_DIR"
    if [[ "$tf_reg" == *"_terraform_bash_complete terraform"* ]] && \
       [[ "$tf_reg" == *"_terraform_bash_complete tf"* ]] && \
       [ "$tf_c1" = "plan" ] && \
       [ "$tf_c2" = "list mv rm show" ] && \
       [ "$tf_c2b" = "plan" ] && \
       [ "$tf_c3" = "envs/prod" ] && \
       [ "$tf_c4" = "vars.tfvars" ] && \
       [ "$tf_c5" = "plan" ] && \
       [ "$tf_c6" = "plan" ] && \
       [ "$tf_c7" = "-out=" ] && \
       [ "$tf_c8" = "-out=" ] && \
       [ "$tf_c9" = "-auto-approve" ] && \
       [ -z "$tf_c10" ] && \
       [ "$tf_c11" = "-auto-approve" ] && \
       [ "$tf_c12" = "false" ] && \
       [ "$tf_c13" = "-var-file=" ] && \
       [ "$tf_c14" = "-test-directory=" ] && \
       [ "$tf_pty_ok" = "ok" ]; then
        echo "PASS:Bash _terraform_bash_complete registers terraform and tf and completes subcommands, plan/apply/destroy/fmt/validate/providers flags, -lock=false/-lock-file=false values, PTY space/colon-escaped -chdir=/-var-file= paths (including custom COMP_WORDBREAKS and Bash 3.2 fallback), and broken-shim/binary-absent fallback"
    else
        echo "FAIL:Bash _terraform_bash_complete:reg='${tf_reg//$'\n'/ | }' c1='$tf_c1' c2='$tf_c2' c2b='$tf_c2b' c3='$tf_c3' c4='$tf_c4' c5='$tf_c5' c6='$tf_c6' c7='$tf_c7' c8='$tf_c8' c9='$tf_c9' c10='$tf_c10' c11='$tf_c11' c12='$tf_c12' c13='$tf_c13' c14='$tf_c14' pty='$tf_pty_ok'"
    fi

    if command -v nvim >/dev/null 2>&1; then
        bash_test_sock="/tmp/nvim-ide-bash-test-$$.sock"
        rm -f "$bash_test_sock"
        (cd "$SCRIPT_DIR" && exec nvim --clean --headless --listen "$bash_test_sock" </dev/null >/dev/null 2>&1) &
        bash_nvim_pid=$!
        if wait_for_nvim_socket "$bash_test_sock" 30; then
            ver_out="$(TMUX="" NVIM_IDE_SOCKET="$bash_test_sock" v --version 2>/dev/null | head -n 1 || true)"
            bash_stale_srv="$STANDALONE_HOME/stale-srv-cwd"
            mkdir -p "$bash_stale_srv"
            _run_timeout 5 nvim --headless --server "$bash_test_sock" --remote-expr "luaeval('(function() vim.fn.chdir(\"$bash_stale_srv\"); vim.env.PWD = \"$SCRIPT_DIR\" end)()')" </dev/null >/dev/null 2>&1 || true
            rmdir "$bash_stale_srv" 2>/dev/null || true
            (cd "$SCRIPT_DIR/setup/modules" && TMUX="" NVIM_IDE_SOCKET="$bash_test_sock" v +2 "00-packages.sh" >/dev/null 2>&1) || true
            bash_remote_state="$(_run_timeout 5 nvim --headless --server "$bash_test_sock" --remote-expr 'expand("%:p") . "|" . line(".") . "|" . luaeval("(vim.uv or vim.loop).cwd() or \"nil\"")' </dev/null 2>/dev/null || true)"
            kill "$bash_nvim_pid" 2>/dev/null || true
            wait "$bash_nvim_pid" 2>/dev/null || true
            rm -f "$bash_test_sock"
            if [ "$bash_remote_state" = "$SCRIPT_DIR/setup/modules/00-packages.sh|2|$SCRIPT_DIR" ] && [[ "$ver_out" == NVIM* ]]; then
                echo "PASS:Standalone .bashrc-addendum v() heals stale server CWD and resolves relative paths and +line arguments over RPC, and passes --version to local nvim"
            else
                echo "FAIL:Standalone v() RPC:Expected '$SCRIPT_DIR/setup/modules/00-packages.sh|2|$SCRIPT_DIR' and NVIM version, got state='$bash_remote_state' ver='$ver_out'"
            fi
        else
            kill "$bash_nvim_pid" 2>/dev/null || true
            wait "$bash_nvim_pid" 2>/dev/null || true
            rm -f "$bash_test_sock"
        fi

        if command -v tmux >/dev/null 2>&1; then
            multisess_dir="$(mktemp -d /tmp/hs-ms.XXXXXX)"
            multisess_dir="$(cd -P "$multisess_dir" && pwd -P)"
            bg_nvim_sock="$multisess_dir/bg-nvim.sock"
            (cd "$SCRIPT_DIR" && exec nvim --clean --headless --listen "$bg_nvim_sock" </dev/null >/dev/null 2>&1) &
            bg_nvim_pid=$!
            wait_for_nvim_socket "$bg_nvim_sock" 30 || true
            TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="" TMUX_PANE="" tmux -f /dev/null new-session -d -s bg_sess -c "$SCRIPT_DIR" "sleep 120"
            bg_pane="$(TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="" TMUX_PANE="" tmux list-panes -t '=bg_sess:' -F '#{pane_id}' | head -n 1)"
            TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="" TMUX_PANE="" tmux set-option -t '=bg_sess:' @ide_socket "$bg_nvim_sock"
            TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="" TMUX_PANE="" tmux set-option -t '=bg_sess:' @ide_initial_root "$SCRIPT_DIR/setup/modules"
            TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="" TMUX_PANE="" tmux new-session -d -s fg_sess -c "/tmp" "sleep 120"
            TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="" TMUX_PANE="" tmux set-option -t '=fg_sess:' @ide_socket "$multisess_dir/wrong-fg.sock"
            TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="" TMUX_PANE="" tmux set-option -t '=fg_sess:' @ide_initial_root "/tmp"
            tmux_env="$(TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="" TMUX_PANE="" tmux display-message -p -t '=bg_sess:' '#{socket_path},#{pid},0')"
            (cd "$SCRIPT_DIR/setup/modules" && TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="$tmux_env" TMUX_PANE="$bg_pane" NVIM_IDE_SOCKET="" IDE_SESSION="" v +3 "10-dotfiles.sh" >/dev/null 2>&1) || true
            bg_remote_state="$(_run_timeout 5 nvim --headless --server "$bg_nvim_sock" --remote-expr 'expand("%:p") . "|" . line(".")' </dev/null 2>/dev/null || true)"
            ext_check_file="$multisess_dir/ext-check.txt"
            printf 'before_edit\n' > "$ext_check_file"
            python3 -c 'import os, sys, time; t = time.time() - 10; os.utime(sys.argv[1], (t, t))' "$ext_check_file"
            (cd "$multisess_dir" && TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="$tmux_env" TMUX_PANE="$bg_pane" NVIM_IDE_SOCKET="" IDE_SESSION="" v "$ext_check_file" >/dev/null 2>&1) || true
            printf 'after_edit\n' > "$ext_check_file"
            (cd "$multisess_dir" && TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="$tmux_env" TMUX_PANE="$bg_pane" NVIM_IDE_SOCKET="" IDE_SESSION="" v >/dev/null 2>&1) || true
            bg_checktime_line="$(_run_timeout 5 nvim --headless --server "$bg_nvim_sock" --remote-expr 'getline(1)' </dev/null 2>/dev/null || true)"
            icd_reset_pwd="$(cd "$SCRIPT_DIR" && TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="$tmux_env" TMUX_PANE="$bg_pane" IDE_INITIAL_ROOT="" IDE_SESSION="" icd --reset >/dev/null 2>&1 && pwd || true)"
            sid_reset_pwd="$(cd "$SCRIPT_DIR" && TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="${tmux_env%,0},\$0" TMUX_PANE="" IDE_INITIAL_ROOT="" IDE_SESSION="" icd --reset >/dev/null 2>&1 && pwd || true)"
            bad_pid_target="$(TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="${tmux_env%%,*},999999,0" TMUX_PANE="$bg_pane" _ide_tmux_target || echo "rejected")"
            kill "$bg_nvim_pid" 2>/dev/null || true
            wait "$bg_nvim_pid" 2>/dev/null || true
            TMUX="" TMUX_PANE="" tmux -S "$multisess_dir/tmux-$(id -u)/default" kill-server >/dev/null 2>&1 || true
            rm -rf "$multisess_dir"
            if [ "$bg_remote_state" = "$SCRIPT_DIR/setup/modules/10-dotfiles.sh|3" ] && [ "$bg_checktime_line" = "after_edit" ] && [ "$icd_reset_pwd" = "$SCRIPT_DIR/setup/modules" ] && [ "$sid_reset_pwd" = "$SCRIPT_DIR/setup/modules" ] && [ "$bad_pid_target" = "rejected" ]; then
                echo "PASS:Standalone .bashrc-addendum v() and icd() target caller TMUX_PANE or \$0 session ID, trigger checktime on external edits, and verify server PID in multi-session tmux"
            else
                echo "FAIL:Standalone v()/icd() multi-session targeting:Expected '$SCRIPT_DIR/setup/modules/10-dotfiles.sh|3', 'after_edit', '$SCRIPT_DIR/setup/modules', and 'rejected', got state='$bg_remote_state' checktime='$bg_checktime_line' pwd='$icd_reset_pwd' sid_pwd='$sid_reset_pwd' bad_pid='$bad_pid_target'"
            fi
        fi
    fi

    # Test Solarized Dark PS1 shelf prompt states (local vs SSH, clean vs dirty git, detached HEAD, non-git dir, TERM=linux fallback, exit status 0 vs non-zero)
    export SOLARIZED_PROMPT_UID=1000
    cd "$STANDALONE_HOME"
    true
    _solarized_bash_prompt
    ps1_nongit_ok="$(_resolve_ps1_for_test)"

    MOCK_REPO="$STANDALONE_HOME/repo"
    mkdir -p "$MOCK_REPO"
    cd "$MOCK_REPO"
    git init -b main >/dev/null 2>&1
    git config user.email "test@example.com"
    git config user.name "Test User"
    git config commit.gpgsign false
    echo "init" > README.md
    git add README.md && git commit -m "initial" >/dev/null 2>&1
    short_sha=$(git rev-parse --short HEAD)

    true
    _solarized_bash_prompt
    ps1_clean_ok="$(_resolve_ps1_for_test)"

    git checkout --detach HEAD >/dev/null 2>&1
    true
    _solarized_bash_prompt
    ps1_detached_ok="$(_resolve_ps1_for_test)"
    git checkout main >/dev/null 2>&1

    cd "$MOCK_REPO/.git"
    true
    _solarized_bash_prompt
    ps1_dotgit_dir="$(_resolve_ps1_for_test)"
    cd "$MOCK_REPO"

    git checkout -q -b 'feat/$(echo_INJECTED)'
    true
    _solarized_bash_prompt
    ps1_branch_escaped="$(_expand_ps1_for_test)"
    git checkout -q main
    git branch -D 'feat/$(echo_INJECTED)' >/dev/null 2>&1

    OSTYPE=darwin23 _solarized_bash_prompt
    ps1_macos="$(_resolve_ps1_for_test)"

    COLORTERM="" TERM=xterm-256color _solarized_bash_prompt
    ps1_16color_utf8="$(_resolve_ps1_for_test)"

    TERM=linux _solarized_bash_prompt
    ps1_linux_vt="$(_resolve_ps1_for_test)"

    export SSH_CONNECTION="192.0.2.1 54321 192.0.2.2 22"
    echo "dirty" >> README.md
    false || _solarized_bash_prompt
    ps1_ssh_dirty_err="$(_resolve_ps1_for_test)"

    SOLARIZED_PROMPT_UID=0 _solarized_bash_prompt
    ps1_root="$(_resolve_ps1_for_test)"

    expected_host_os_icon="$(_solarized_detect_os_icon)"

    if [[ "$ps1_clean_ok" == *"48;2;7;54;66m"* ]] && \
       [[ "$ps1_clean_ok" == *"38;2;131;148;150m\\]${expected_host_os_icon}"* ]] && \
       [[ "$ps1_clean_ok" == *"38;2;101;123;131m\\]"* ]] && \
       [[ "$ps1_clean_ok" == *"38;2;38;139;210m\\]\\w"* ]] && \
       [[ "$ps1_clean_ok" == *"38;2;133;153;0m\\]  main"* ]] && \
       [[ "$ps1_clean_ok" == *"38;2;7;54;66m\\]"* ]] && \
       [[ "$ps1_clean_ok" != *"❯"* ]] && \
       [[ "$ps1_clean_ok" != *"│"* ]] && \
       [[ "$ps1_clean_ok" != *"\\u@\\h"* ]] && \
       [[ "$ps1_macos" == *"38;2;131;148;150m\\]"* ]] && \
       [[ "$ps1_16color_utf8" == *"\\e[40m\\]"* ]] && \
       [[ "$ps1_16color_utf8" == *"\\e[90m\\]"* ]] && \
       [[ "$ps1_16color_utf8" == *"\\e[0m\\e[30m\\]"* ]] && \
       [[ "$ps1_nongit_ok" == *"48;2;7;54;66m"* ]] && \
       [[ "$ps1_nongit_ok" == *"38;2;38;139;210m\\]\\w \\["* ]] && \
       [[ "$ps1_nongit_ok" != *""* ]] && \
       [[ "$ps1_nongit_ok" != *"\\u@\\h"* ]] && \
       [[ "$ps1_nongit_ok" != *"❯"* ]] && \
       [[ "$ps1_dotgit_dir" != *""* ]] && \
       [[ "$ps1_branch_escaped" == *'feat/$(echo_INJECTED)'* ]] && \
       [[ "$ps1_detached_ok" == *"38;2;133;153;0m\\]  ${short_sha}"* ]] && \
       [[ "$ps1_linux_vt" == *"\\e[40m\\]"* ]] && \
       [[ "$ps1_linux_vt" == *"\\e[90m\\]>"* ]] && \
       [[ "$ps1_linux_vt" == *"\\e[32m\\]>"* ]] && \
       [[ "$ps1_linux_vt" != *""* ]] && \
       [[ "$ps1_linux_vt" != *""* ]] && \
       [[ "$ps1_linux_vt" != *""* ]] && \
       [[ "$ps1_linux_vt" != *""* ]] && \
       [[ "$ps1_ssh_dirty_err" == *"38;2;131;148;150m\\]${expected_host_os_icon}"* ]] && \
       [[ "$ps1_ssh_dirty_err" == *"38;2;147;161;161m\\]\\u@\\h"* ]] && \
       [[ "$ps1_ssh_dirty_err" == *"38;2;181;137;0m\\]  main*"* ]] && \
       [[ "$ps1_ssh_dirty_err" == *"38;2;220;50;47m\\]"* ]] && \
       [[ "$ps1_ssh_dirty_err" != *"38;2;7;54;66m\\]"* ]] && \
       [[ "$ps1_ssh_dirty_err" != *"❯"* ]] && \
       [[ "$ps1_ssh_dirty_err" != *"│"* ]] && \
       [[ "$ps1_root" == *"38;2;220;50;47m\\]\\u@\\h"* ]]; then
        echo 'PASS:Standalone _solarized_bash_prompt renders Base02 (#073642) shelf, Base00 (#657B83) \uE0B1 () directional chevrons, dynamic Base02/Red \uE0B0 () end-cap, Base0 OS icon + Base1 host in SSH, Blue dir, Green/Yellow \uF1D3/\uF126 ( ) git status, TERM=linux fallback, and zero box-drawing bars (│)'
    else
        echo "FAIL:Standalone PS1 shelf prompt:Unexpected PS1 sequences (clean=$ps1_clean_ok | nongit=$ps1_nongit_ok | dotgit=$ps1_dotgit_dir | escaped=$ps1_branch_escaped | detached=$ps1_detached_ok | linux=$ps1_linux_vt | ssh_dirty=$ps1_ssh_dirty_err | root=$ps1_root)"
    fi

    mock_os_release="$STANDALONE_HOME/mock-os-release"

    echo 'ID=ubuntu' > "$mock_os_release"
    os_ubuntu=$(OSTYPE=linux-gnu SOLARIZED_PROMPT_OS_RELEASE="$mock_os_release" _solarized_detect_os_icon)

    echo 'ID=debian' > "$mock_os_release"
    os_debian=$(OSTYPE=linux-gnu SOLARIZED_PROMPT_OS_RELEASE="$mock_os_release" _solarized_detect_os_icon)

    echo 'ID=fedora' > "$mock_os_release"
    os_fedora=$(OSTYPE=linux-gnu SOLARIZED_PROMPT_OS_RELEASE="$mock_os_release" _solarized_detect_os_icon)

    echo 'ID=arch' > "$mock_os_release"
    os_arch=$(OSTYPE=linux-gnu SOLARIZED_PROMPT_OS_RELEASE="$mock_os_release" _solarized_detect_os_icon)

    echo 'ID=rocky' > "$mock_os_release"
    os_rocky=$(OSTYPE=linux-gnu SOLARIZED_PROMPT_OS_RELEASE="$mock_os_release" _solarized_detect_os_icon)

    echo 'ID=almalinux' > "$mock_os_release"
    os_alma=$(OSTYPE=linux-gnu SOLARIZED_PROMPT_OS_RELEASE="$mock_os_release" _solarized_detect_os_icon)

    echo 'ID=pop' > "$mock_os_release"
    os_pop=$(OSTYPE=linux-gnu SOLARIZED_PROMPT_OS_RELEASE="$mock_os_release" _solarized_detect_os_icon)

    echo 'ID=alpine' > "$mock_os_release"
    os_alpine=$(OSTYPE=linux-gnu SOLARIZED_PROMPT_OS_RELEASE="$mock_os_release" _solarized_detect_os_icon)

    echo 'ID=nixos' > "$mock_os_release"
    os_nixos=$(OSTYPE=linux-gnu SOLARIZED_PROMPT_OS_RELEASE="$mock_os_release" _solarized_detect_os_icon)

    echo 'ID=custom_distro' > "$mock_os_release"
    os_unknown=$(OSTYPE=linux-gnu SOLARIZED_PROMPT_OS_RELEASE="$mock_os_release" _solarized_detect_os_icon)

    printf 'ID=elementary\nID_LIKE=ubuntu\n' > "$mock_os_release"
    os_idlike=$(OSTYPE=linux-gnu SOLARIZED_PROMPT_OS_RELEASE="$mock_os_release" _solarized_detect_os_icon)

    os_darwin=$(OSTYPE=darwin23 _solarized_detect_os_icon)
    os_freebsd=$(OSTYPE=freebsd14 _solarized_detect_os_icon)
    os_override=$(SOLARIZED_PROMPT_OS_ICON='⭐' _solarized_detect_os_icon)
    _HS_PROMPT_OS_ICON='🎆' _solarized_bash_prompt
    ps1_holiday_icon="$(_resolve_ps1_for_test)"

    if [ "$os_ubuntu" = "" ] && \
       [ "$os_debian" = "" ] && \
       [ "$os_fedora" = "" ] && \
       [ "$os_arch" = "" ] && \
       [ "$os_rocky" = "" ] && \
       [ "$os_alma" = "" ] && \
       [ "$os_pop" = "" ] && \
       [ "$os_alpine" = "" ] && \
       [ "$os_nixos" = "" ] && \
       [ "$os_unknown" = "" ] && \
       [ "$os_idlike" = "" ] && \
       [ "$os_darwin" = "" ] && \
       [ "$os_freebsd" = "" ] && \
       [ "$os_override" = "⭐" ] && \
       [[ "$ps1_holiday_icon" == *"🎆"* ]]; then
        echo 'PASS:_solarized_detect_os_icon accurately resolves Ubuntu (), Debian (), Fedora (), Arch (), Rocky (), AlmaLinux (), Pop!_OS (), Alpine (), NixOS (), macOS (), FreeBSD (), ID_LIKE inheritance, generic Linux fallback (), and _HS_PROMPT_OS_ICON holiday emblems'
    else
        echo "FAIL:_solarized_detect_os_icon:Unexpected icon resolutions (ubuntu=$os_ubuntu debian=$os_debian fedora=$os_fedora arch=$os_arch rocky=$os_rocky alma=$os_alma pop=$os_pop alpine=$os_alpine nixos=$os_nixos unknown=$os_unknown idlike=$os_idlike darwin=$os_darwin freebsd=$os_freebsd override=$os_override holiday=$ps1_holiday_icon)"
    fi

    # Test VCS remote host icons (GitHub \uF113 , GitLab \uF296 , Bitbucket \uF171 , generic Git \uF1D3 , tracked branch remote, inline comments, linked worktree, and TERM=linux)
    unset SSH_CONNECTION
    git checkout -- README.md
    git remote add origin "https://github.com/octocat/Hello-World.git"
    true
    _solarized_bash_prompt
    ps1_gh_clean="$(_resolve_ps1_for_test)"

    echo "dirty" >> README.md
    true
    _solarized_bash_prompt
    ps1_gh_dirty="$(_resolve_ps1_for_test)"
    git checkout -- README.md

    TERM=linux _solarized_bash_prompt
    ps1_gh_linux="$(_resolve_ps1_for_test)"

    git remote set-url origin "git@gitlab.com:gitlab-org/gitlab.git"
    true
    _solarized_bash_prompt
    ps1_gl_clean="$(_resolve_ps1_for_test)"

    git remote set-url origin "https://bitbucket.org/atlassian/stash.git"
    true
    _solarized_bash_prompt
    ps1_bb_clean="$(_resolve_ps1_for_test)"

    git remote remove origin
    cat > "$STANDALONE_HOME/.gitconfig" <<'EOF'
[url "https://github.com/"]
	insteadOf = gh:
[url "https://gitlab.com/"]
	insteadOf = forge:
[includeIf "gitdir:~/repo/"]
	path = ~/work-includeif.cfg
EOF
    cat > "$STANDALONE_HOME/work-includeif.cfg" <<'EOF'
[url "https://[::1]/bitbucket/"]
	insteadOf = bb6:
EOF
    cat > "$STANDALONE_HOME/included-remotes.cfg" <<'EOF'
[remote "corp/gitlab"]
	url = \
		https://gitlab.com/corp/service.git ; gitlab instance
EOF
    cat >> "$MOCK_REPO/.git/config" <<'EOF'
[include]
	path = ../../included-remotes.cfg
[url "https://github.com/"]
	insteadOf = forge:
[remote "origin"] # primary remote with inline comment
	url = https://git.example.com/team/project.git # mirror of github (inline comment must be ignored)
[remote "upstream"]
	url = https://gitlab.com/team/project.git ; upstream gitlab
EOF
    true
    _solarized_bash_prompt
    ps1_generic_comment="$(_resolve_ps1_for_test)"

    git config branch.main.remote "corp/gitlab"
    true
    _solarized_bash_prompt
    ps1_tracked_upstream="$(_resolve_ps1_for_test)"
    git config --unset branch.main.remote

    git config remote.origin.url "gh:lock14/home-settings.git"
    true
    _solarized_bash_prompt
    ps1_insteadof_gh="$(_resolve_ps1_for_test)"

    git config remote.origin.url "forge:lock14/home-settings.git"
    true
    _solarized_bash_prompt
    ps1_insteadof_override="$(_resolve_ps1_for_test)"

    git config remote.origin.url "bb6:atlassian/stash.git"
    true
    _solarized_bash_prompt
    ps1_includeif_bb6="$(_resolve_ps1_for_test)"

    git config remote.origin.url "https://github.com/lock14/home-settings.git"
    git config --add remote.origin.url "https://backup.internal.example/lock14/home-settings.git"
    true
    _solarized_bash_prompt
    ps1_multi_url_gh="$(_resolve_ps1_for_test)"

    rm -f "$STANDALONE_HOME/.gitconfig" "$STANDALONE_HOME/work-includeif.cfg" "$STANDALONE_HOME/included-remotes.cfg"

    git config --replace-all remote.origin.url "git@github.com:lock14/home-settings.git"
    WT_REPO="$STANDALONE_HOME/wt-repo"
    git worktree add -b wt-branch "$WT_REPO" >/dev/null 2>&1
    cd "$WT_REPO"
    true
    _solarized_bash_prompt
    ps1_wt_gh="$(_resolve_ps1_for_test)"
    cd "$MOCK_REPO"
    git worktree remove --force "$WT_REPO" >/dev/null 2>&1 || rm -rf "$WT_REPO"

    if [[ "$ps1_gh_clean" == *"38;2;133;153;0m\\]  main"* ]] && \
       [[ "$ps1_gh_dirty" == *"38;2;181;137;0m\\]  main*"* ]] && \
       [[ "$ps1_gl_clean" == *"38;2;133;153;0m\\]  main"* ]] && \
       [[ "$ps1_bb_clean" == *"38;2;133;153;0m\\]  main"* ]] && \
       [[ "$ps1_generic_comment" == *"38;2;133;153;0m\\]  main"* ]] && \
       [[ "$ps1_tracked_upstream" == *"38;2;133;153;0m\\]  main"* ]] && \
       [[ "$ps1_insteadof_gh" == *"38;2;133;153;0m\\]  main"* ]] && \
       [[ "$ps1_insteadof_override" == *"38;2;133;153;0m\\]  main"* ]] && \
       [[ "$ps1_includeif_bb6" == *"38;2;133;153;0m\\]  main"* ]] && \
       [[ "$ps1_multi_url_gh" == *"38;2;133;153;0m\\]  main"* ]] && \
       [[ "$ps1_wt_gh" == *"38;2;133;153;0m\\]  wt-branch"* ]] && \
       [[ "$ps1_gh_linux" != *""* ]] && \
       [[ "$ps1_gh_linux" != *""* ]] && \
       [[ "$ps1_gh_linux" == *"\\e[32m\\]main"* ]]; then
        echo 'PASS:Standalone _solarized_bash_prompt resolves .git/config (and worktree commondir) in pure Bash for GitHub (), GitLab (), Bitbucket (), and default Git () icons'
    else
        echo "FAIL:Standalone PS1 remote host icons:Unexpected remote icons (gh=$ps1_gh_clean | gh_dirty=$ps1_gh_dirty | gl=$ps1_gl_clean | bb=$ps1_bb_clean | generic=$ps1_generic_comment | tracked=$ps1_tracked_upstream | insteadof=$ps1_insteadof_gh | override=$ps1_insteadof_override | includeif=$ps1_includeif_bb6 | multi=$ps1_multi_url_gh | wt=$ps1_wt_gh | linux=$ps1_gh_linux)"
    fi

    # Test VCS prompt PR/MR OSC 8 hyperlink resolution across all 5 forge families, Tier 0 config, Tier 1/2/3 discovery, worktree commondir sharing, TERM=linux fallback, and promptvars safety
    b_gh=""
    b_gl=""
    b_bb=""
    b_bbs=""
    b_bbs_u=""
    b_cb=""
    b_gt=""
    b_inv="STALE"
    b_zero="STALE"
    _solarized_vcs_build_pr_url -v b_gh "git@github.com:octocat/Hello-World.git" "42"
    _solarized_vcs_build_pr_url -v b_gl "git@gitlab.com:group/sub/project.git" "17"
    _solarized_vcs_build_pr_url -v b_bb "https://x-token-auth:secret@bitbucket.org/team/repo.git" "8"
    _solarized_vcs_build_pr_url -v b_bbs "https://bitbucket.corp.example.com/scm/proj/my-repo.git" "123"
    _solarized_vcs_build_pr_url -v b_bbs_u "ssh://git@bitbucket.corp.example.com:7999/~jdoe/my-repo.git" "5"
    _solarized_vcs_build_pr_url -v b_cb "git@codeberg.org:owner/repo.git" "55"
    _solarized_vcs_build_pr_url -v b_gt "https://git.ByExample.org/org/service.git" "7" "gitea"
    _solarized_vcs_build_pr_url -v b_inv "not-a-valid-remote" "42" || true
    _solarized_vcs_build_pr_url -v b_zero "https://github.com/octocat/Hello-World.git" "0" || true
    if [ "$b_gh" = "https://github.com/octocat/Hello-World/pull/42" ] && \
       [ "$b_gl" = "https://gitlab.com/group/sub/project/-/merge_requests/17" ] && \
       [ "$b_bb" = "https://bitbucket.org/team/repo/pull-requests/8" ] && \
       [ "$b_bbs" = "https://bitbucket.corp.example.com/projects/PROJ/repos/my-repo/pull-requests/123" ] && \
       [ "$b_bbs_u" = "https://bitbucket.corp.example.com/users/jdoe/repos/my-repo/pull-requests/5" ] && \
       [ "$b_cb" = "https://codeberg.org/owner/repo/pulls/55" ] && \
       [ "$b_gt" = "https://git.ByExample.org/org/service/pulls/7" ] && \
       [ -z "$b_inv" ] && [ -z "$b_zero" ]; then
        echo "PASS:Standalone _solarized_vcs_build_pr_url normalizes GitHub, GitLab (with subgroups), Bitbucket Cloud, Bitbucket Server/DC, and Gitea/Forgejo/Codeberg PR/MR URLs and rejects invalid/zero inputs"
    else
        echo "FAIL:Standalone _solarized_vcs_build_pr_url:Got gh='$b_gh' gl='$b_gl' bb='$b_bb' bbs='$b_bbs' bbs_u='$b_bbs_u' cb='$b_cb' gt='$b_gt' inv='$b_inv' zero='$b_zero'"
    fi

    PR_BARE_REMOTE="$STANDALONE_HOME/pr-bare-remote.git"
    PR_CLONE_REPO="$STANDALONE_HOME/pr-clone-repo"
    PR_CACHE_DIR="$STANDALONE_HOME/pr-cache"
    git init --bare -b main "$PR_BARE_REMOTE" >/dev/null 2>&1
    git clone "$PR_BARE_REMOTE" "$PR_CLONE_REPO" >/dev/null 2>&1
    (
        export GIT_PR_CACHE_DIR="$PR_CACHE_DIR"
        export GIT_PR_CACHE_TTL=3600
        cd "$PR_CLONE_REPO"
        git config user.email "test@example.com"
        git config user.name "Test User"
        git config commit.gpgsign false
        echo "base" > README.md && git add README.md && git commit -m "base" >/dev/null 2>&1
        git push -u origin main >/dev/null 2>&1
        git checkout -q -b feat/pr-link
        echo "feature" >> README.md && git commit -am "feature" >/dev/null 2>&1
        git push -u origin feat/pr-link >/dev/null 2>&1
        feat_sha=$(git rev-parse HEAD)

        git config branch.feat/pr-link.pr 108
        git config branch.feat/pr-link.prurl 'https://github.com/octocat/Hello-World/pull/108?q=$(echo_INJECTED)'
        true
        _solarized_bash_prompt
        ps1_tier0_expanded="$(_expand_ps1_for_test)"
        git config --unset branch.feat/pr-link.pr
        git config --unset branch.feat/pr-link.prurl

        git --git-dir="$PR_BARE_REMOTE" update-ref refs/pull/42/head "$feat_sha"
        mkdir -p "$PR_CLONE_REPO/sub/dir"
        (cd "$PR_CLONE_REPO/sub/dir" && _solarized_vcs_refresh_pr_cache)
        true
        _solarized_bash_prompt
        ps1_pr_clean="$(_expand_ps1_for_test)"

        # Linked worktree shares normalized commondir cache with main worktree
        PR_WT_REPO="$STANDALONE_HOME/pr-wt-repo"
        git worktree add -b feat/wt-pr "$PR_WT_REPO" >/dev/null 2>&1
        (
            cd "$PR_WT_REPO"
            echo "wt" >> README.md && git commit -am "wt" >/dev/null 2>&1
            git push -u origin feat/wt-pr >/dev/null 2>&1
            wt_sha=$(git rev-parse HEAD)
            git --git-dir="$PR_BARE_REMOTE" update-ref refs/pull/88/head "$wt_sha"
            _solarized_vcs_refresh_pr_cache
        )
        wt_state_count=$(find "$PR_CACHE_DIR" -maxdepth 1 -name '*.state' | wc -l | tr -d ' ')
        git worktree remove --force "$PR_WT_REPO" >/dev/null 2>&1 || rm -rf "$PR_WT_REPO"

        echo "dirty" >> README.md
        true
        _solarized_bash_prompt
        ps1_pr_dirty="$(_expand_ps1_for_test)"
        git checkout -- README.md

        TERM=linux _solarized_bash_prompt
        ps1_pr_linux="$(_expand_ps1_for_test)"

        git --git-dir="$PR_BARE_REMOTE" update-ref refs/heads/main "$feat_sha"
        rm -f "$PR_CACHE_DIR"/*.state
        _solarized_vcs_refresh_pr_cache
        true
        _solarized_bash_prompt
        ps1_pr_merged="$(_expand_ps1_for_test)"

        # Tier 1 (glab JSON with author.web_url before MR web_url) and Tier 3 (Bitbucket Cloud curl with ssh port 22)
        MOCK_CLI_DIR="$STANDALONE_HOME/mock-forge-clis"
        mkdir -p "$MOCK_CLI_DIR"
        cat > "$MOCK_CLI_DIR/glab" <<'EOF'
#!/usr/bin/env bash
printf '[{"id":999,"iid":51,"author":{"id":7,"web_url":"https://gitlab.com/jdoe"},"web_url":"https://gitlab.com/group/proj/-/merge_requests/51"}]\n'
EOF
        cat > "$MOCK_CLI_DIR/curl" <<'EOF'
#!/usr/bin/env bash
for arg in "$@"; do
    if [[ "$arg" == "https://api.bitbucket.org/2.0/repositories/team/repo/pullrequests"* ]]; then
        printf '{"values":[{"type":"pullrequest","id":64,"links":{"html":{"href":"https://bitbucket.org/team/repo/pull-requests/64"}},"author":{"id":999}}]}\n'
        exit 0
    fi
done
exit 1
EOF
        chmod +x "$MOCK_CLI_DIR/glab" "$MOCK_CLI_DIR/curl"

        rm -f "$PR_CACHE_DIR"/*.state
        git remote set-url origin "git@gitlab.com:group/proj.git"
        PATH="$MOCK_CLI_DIR:$PATH" _solarized_vcs_refresh_pr_cache
        true
        _solarized_bash_prompt
        ps1_tier1_glab="$(_expand_ps1_for_test)"

        rm -f "$PR_CACHE_DIR"/*.state
        git remote set-url origin "ssh://git@bitbucket.org:22/team/repo.git"
        PATH="$MOCK_CLI_DIR:$PATH" _solarized_vcs_refresh_pr_cache
        true
        _solarized_bash_prompt
        ps1_tier3_bb="$(_expand_ps1_for_test)"
        rm -rf "$MOCK_CLI_DIR"

        # Phase 1 regression: backslash-prefixed \$(echo PWNED) in pr_url and $(echo PWNED) in _HS_PROMPT_OS_ICON must not execute
        git config branch.feat/pr-link.pr 109
        git config branch.feat/pr-link.prurl 'https://example.com/\$(echo PWNED)'
        _HS_PROMPT_OS_ICON='$(echo PWNED)'
        true
        _solarized_bash_prompt
        ps1_bslash_rce="$(_expand_ps1_for_test)"
        unset _HS_PROMPT_OS_ICON
        git config --unset branch.feat/pr-link.pr
        git config --unset branch.feat/pr-link.prurl

        # Phase 1 regression: remote URL starting with '--upload-pack=' must never invoke payload
        git remote set-url -- origin "--upload-pack=touch '$STANDALONE_HOME/ls-remote-rce'"
        rm -f "$PR_CACHE_DIR"/*.state "$STANDALONE_HOME/ls-remote-rce"
        _solarized_vcs_refresh_pr_cache || true
        ls_remote_safe=1
        [ -e "$STANDALONE_HOME/ls-remote-rce" ] && ls_remote_safe=0

        if [[ "$ps1_tier0_expanded" == *'https://github.com/octocat/Hello-World/pull/108?q=$(echo_INJECTED)'* ]] && \
           [[ "$ps1_tier0_expanded" != *"INJECTED"* || "$ps1_tier0_expanded" == *'$(echo_INJECTED)'* ]] && \
           [[ "$ps1_bslash_rce" == *'$(echo PWNED)'* ]] && \
           [ "$ls_remote_safe" = "1" ] && \
           [[ "$ps1_pr_clean" == *"feat/pr-link"* && "$ps1_pr_clean" == *"/pull/42"* && "$ps1_pr_clean" == *"@"$'\e['*"42"* ]] && \
           [ "$wt_state_count" = "1" ] && \
           [[ "$ps1_pr_dirty" == *"@"$'\e['*"42"* && "$ps1_pr_dirty" == *"*"* ]] && \
           [[ "$ps1_pr_linux" == *"feat/pr-link"* && "$ps1_pr_linux" == *"@"$'\e['*"42"* ]] && \
           [[ "$ps1_pr_linux" != *$'\e]8;;'* && "$ps1_pr_linux" != *"\\e]8;;"* ]] && \
           [[ "$ps1_pr_merged" != *"42"* ]] && \
           [[ "$ps1_tier1_glab" == *"https://gitlab.com/group/proj/-/merge_requests/51"* && "$ps1_tier1_glab" == *"@"$'\e['*"51"* ]] && \
           [[ "$ps1_tier3_bb" == *"https://bitbucket.org/team/repo/pull-requests/64"* && "$ps1_tier3_bb" == *"@"$'\e['*"64"* ]]; then
            echo "PASS:Standalone _solarized_bash_prompt renders clickable OSC 8 @<N> PR/MR links (Base01 @ + Green/Yellow N before dirty *), resolves Tier 1/2/3 & worktree commondir, guards against merged PRs and promptvars injection, and omits OSC 8 on TERM=linux"
        else
            echo "FAIL:Standalone _solarized_bash_prompt PR/MR links:Got tier0='$ps1_tier0_expanded' bslash='$ps1_bslash_rce' ls_safe='$ls_remote_safe' clean='$ps1_pr_clean' wt_states='$wt_state_count' dirty='$ps1_pr_dirty' linux='$ps1_pr_linux' merged='$ps1_pr_merged' glab='$ps1_tier1_glab' bb='$ps1_tier3_bb'"
        fi
    )
    cd "$MOCK_REPO"

    # Test interactive Bash PROMPT_COMMAND coexistence with zoxide/mise, exit status propagation, and stale working directory self-healing
    interactive_out=$(HOME="$STANDALONE_HOME" _ZO_DATA_DIR="$STANDALONE_HOME/zoxide" "$BASH" --norc -i -c "
        source '$SCRIPT_DIR/dotfiles/.bashrc-addendum'
        mkdir -p '$MOCK_REPO/stale-bws'
        cd '$MOCK_REPO/stale-bws'
        rm -rf '$MOCK_REPO/stale-bws'
        mkdir -p '$MOCK_REPO/stale-bws'
        touch '$MOCK_REPO/stale-bws/healed.txt'
        false
        eval \"\$PROMPT_COMMAND\"
        p_err=\"\$PS1\"
        [ -d . ] && [ . -ef \"\$PWD\" ] && [ -f healed.txt ] && healed=1 || healed=0
        rm -f '$MOCK_REPO/stale-bws/healed.txt'
        true
        eval \"\$PROMPT_COMMAND\"
        p_ok=\"\$PS1\"
        cd '$MOCK_REPO'
        rm -rf '$MOCK_REPO/stale-bws'
        printf 'PC=%s|HEALED=%d|ERR=%s|OK=%s\n' \"\${PROMPT_COMMAND[*]}\" \"\$healed\" \"\$p_err\" \"\$p_ok\"
    " 2>/dev/null)
    if grep -Fq "PC=_solarized_bash_prompt" <<< "$interactive_out" && \
       grep -Fq "HEALED=1" <<< "$interactive_out" && \
       grep -Fq "220;50;47m" <<< "$interactive_out" && \
       grep -Fq "133;153;0m" <<< "$interactive_out" && \
       { ! (cd "$MOCK_REPO" && HOME="$STANDALONE_HOME" zoxide init bash >/dev/null 2>&1) || grep -Fq "__zoxide_hook" <<< "$interactive_out"; } && \
       { ! command -v mise >/dev/null 2>&1 || grep -Fq "_mise_hook" <<< "$interactive_out"; }; then
        echo "PASS:Interactive .bashrc-addendum places _solarized_bash_prompt ahead of zoxide/mise PROMPT_COMMAND hooks, self-heals stale working directories, and propagates command exit status"
    else
        echo "FAIL:Interactive PROMPT_COMMAND:Missing hooks, stale cwd recovery, or exit status propagation ($interactive_out)"
    fi

    # Test minimal server vi-only fallback (neither nvim nor vim installed)
    VI_ONLY_BIN="$STANDALONE_HOME/vi-only-bin"
    mkdir -p "$VI_ONLY_BIN"
    ln -s "$(command -v uname)" "$VI_ONLY_BIN/uname"
    touch "$VI_ONLY_BIN/vi" && chmod +x "$VI_ONLY_BIN/vi"
    vi_only_out=$(HOME="$STANDALONE_HOME" PATH="$VI_ONLY_BIN" "$BASH" -c "shopt -s expand_aliases; source '$SCRIPT_DIR/dotfiles/.bashrc-addendum'; printf 'EDITOR=%s|ALIAS_VI=%s|FUNC_V=%s\n' \"\${EDITOR:-}\" \"\$(alias vi 2>/dev/null || echo none)\" \"\$(declare -F v 2>/dev/null || echo none)\"")
    if [[ "$vi_only_out" == *"EDITOR=vi|ALIAS_VI=none|FUNC_V=v"* ]]; then
        echo "PASS:Standalone .bashrc-addendum preserves working vi and defines v() fallback when nvim and vim are absent"
    else
        echo "FAIL:Standalone vi-only fallback:Unexpected alias/editor state ($vi_only_out)"
    fi

    # Test theme() wrapper function in Bash reloads environment exports (including TrueColor LS_COLORS) and PS1 prompt colors, skips reload on read-only queries and fzf cancel, and completes --holiday and --plain
    mkdir -p "$STANDALONE_HOME/.local/bin"
    ln -sf "$SCRIPT_DIR/bin/theme" "$STANDALONE_HOME/.local/bin/theme"
    bash_theme_out=$(HOME="$STANDALONE_HOME" XDG_CONFIG_HOME="$STANDALONE_HOME/.config" MISE_DISABLED=1 "$BASH" -c "
        set -euo pipefail
        source '$SCRIPT_DIR/dotfiles/.bashrc-addendum'
        theme --set catppuccin-mocha --no-live >/dev/null
        cm_ls=\"\${LS_COLORS:-}\"
        '$SCRIPT_DIR/bin/theme' --set halloween --no-live >/dev/null
        theme --plain >/dev/null
        after_plain=\"\${HOME_SETTINGS_THEME:-}\"
        theme --preview=nord >/dev/null
        after_prev=\"\${HOME_SETTINGS_THEME:-}\"
        fzf_cancel_bin=\"$STANDALONE_HOME/fzf-cancel\"
        mkdir -p \"\$fzf_cancel_bin\"
        printf '#!/usr/bin/env bash\ncat >/dev/null\nexit 130\n' > \"\$fzf_cancel_bin/fzf\"
        chmod +x \"\$fzf_cancel_bin/fzf\"
        THEME_FORCE_FZF=1 PATH=\"\$fzf_cancel_bin:\$PATH\" theme --no-live >/dev/null 2>&1
        after_cancel=\"\${HOME_SETTINGS_THEME:-}\"
        _solarized_bash_prompt
        COMP_WORDS=(theme --); COMP_CWORD=1; _theme_bash_complete
        printf 'CM_LS=%s|AFTER_Q=%s/%s/%s|THEME=%s|BAT=%s|ICON=%s|HW_LS=%s|COMP=%s|PS1=%s\n' \"\$cm_ls\" \"\$after_plain\" \"\$after_prev\" \"\$after_cancel\" \"\${HOME_SETTINGS_THEME:-}\" \"\${BAT_THEME:-}\" \"\${_HS_PROMPT_OS_ICON:-}\" \"\${LS_COLORS:-}\" \"\${COMPREPLY[*]}\" \"\$PS1\"
    ")
    if [[ "$bash_theme_out" == *"CM_LS="*"di=38;2;137;180;250:"* ]] && \
       [[ "$bash_theme_out" == *"AFTER_Q=catppuccin-mocha/catppuccin-mocha/catppuccin-mocha|"* ]] && \
       [[ "$bash_theme_out" == *"THEME=halloween|BAT=Halloween-TrueColor|ICON=🎃|"* ]] && \
       [[ "$bash_theme_out" == *"HW_LS="*"di=38;2;85;255;71:"* ]] && \
       [[ "$bash_theme_out" == *"--holiday"* ]] && \
       [[ "$bash_theme_out" == *"--plain"* ]] && \
       [[ "$bash_theme_out" == *"48;2;40;16;64m"* ]]; then
        echo "PASS:Bash theme() wrapper updates TrueColor LS_COLORS and PS1, skips reloads on read-only queries (--plain, --preview=*) and fzf Esc cancel, auto-syncs cross-pane, and completes --holiday and --plain"
    else
        echo "FAIL:Bash theme() wrapper:Unexpected state ($bash_theme_out)"
    fi

    # Test portable copied .bashrc-addendum + .config/shell modules: 1:1 built-in theme parity without repo/bin/theme, plus graceful lone-file fallback
    builtin_theme_cnt="$(find "$SCRIPT_DIR/colors/themes" -maxdepth 1 -name '*.theme' | wc -l | tr -d ' ')"
    builtin_plus_custom_cnt=$(( builtin_theme_cnt + 1 ))
    TWOFILE_DIR="$STANDALONE_HOME/twofile-isolated"
    BAREFILE_DIR="$STANDALONE_HOME/barefile-isolated"
    mkdir -p "$TWOFILE_DIR/.config" "$BAREFILE_DIR"
    cp "$SCRIPT_DIR/dotfiles/.bashrc-addendum" "$TWOFILE_DIR/.bashrc-addendum"
    cp -R "$SCRIPT_DIR/dotfiles/.config/shell" "$TWOFILE_DIR/.config/shell"
    cp "$SCRIPT_DIR/dotfiles/.bashrc-addendum" "$BAREFILE_DIR/.bashrc-addendum"
    bare_out="$(HOME="$BAREFILE_DIR/empty" XDG_CONFIG_HOME="/nonexistent" PATH="/usr/bin:/bin" "$BASH" -c "
        set -euo pipefail
        source '$BAREFILE_DIR/.bashrc-addendum'
        printf '%s|%s|%s\n' \"\${EDITOR:-}\" \"\${HISTSIZE:-}\" \"\${PS1:-}\"
    " 2>&1)"
    if [[ "$bare_out" == *"|50000|"* ]] && [ -n "${bare_out%%|*}" ]; then
        echo "PASS:Lone copied .bashrc-addendum without .config/shell degrades gracefully with zero errors and valid fallback environment"
    else
        echo "FAIL:Lone copied .bashrc-addendum fallback:Unexpected output ($bare_out)"
    fi
    bash_17_fail=""
    for tf in "$SCRIPT_DIR"/colors/themes/*.theme; do
        t_id="$(awk -F'"' '/^THEME_ID=/ {print $2}' "$tf")"
        t_mode="$(awk -F'"' '/^THEME_MODE=/ {print $2}' "$tf")"
        t_bat="$(awk -F'"' '/^BAT_THEME_NAME=/ {print $2}' "$tf")"
        t_b03="$(awk -F'"' '/^BASE03=/ {print toupper($2)}' "$tf")"
        t_b02_rgb="$(awk -F'"' '/^BASE02=/ {h=substr($2,2); printf "%d;%d;%d", strtonum("0x" substr(h,1,2)), strtonum("0x" substr(h,3,2)), strtonum("0x" substr(h,5,2))}' "$tf" 2>/dev/null || python3 -c "h='$(awk -F'\"' '/^BASE02=/ {print $2}' "$tf")'[1:]; print(f'{int(h[0:2],16)};{int(h[2:4],16)};{int(h[4:6],16)}')")"
        t_blu_rgb="$(awk -F'"' '/^BLUE=/ {h=substr($2,2); printf "%d;%d;%d", strtonum("0x" substr(h,1,2)), strtonum("0x" substr(h,3,2)), strtonum("0x" substr(h,5,2))}' "$tf" 2>/dev/null || python3 -c "h='$(awk -F'\"' '/^BLUE=/ {print $2}' "$tf")'[1:]; print(f'{int(h[0:2],16)};{int(h[2:4],16)};{int(h[4:6],16)}')")"
        chk_out="$(HOME="$TWOFILE_DIR/empty" XDG_CONFIG_HOME="/nonexistent" HOME_SETTINGS_THEME_FILE="" HOME_SETTINGS_THEME="$t_id" COLORTERM="truecolor" PATH="/usr/bin:/bin" "$BASH" -c "
            set -euo pipefail
            source '$TWOFILE_DIR/.bashrc-addendum'
            printf '%s|%s|%s|%s|%s\n' \"\${HOME_SETTINGS_THEME_MODE:-}\" \"\${BAT_THEME:-}\" \"\${FZF_DEFAULT_OPTS:-}\" \"\${LS_COLORS:-}\" \"\${PS1:-}\"
        ")"
        if [[ "$chk_out" != "$t_mode|$t_bat|"* ]] || \
           [[ "$chk_out" != *"bg:$t_b03"* ]] || \
           [[ "$chk_out" != *"di=38;2;${t_blu_rgb}:"* ]] || \
           [[ "$chk_out" != *"48;2;${t_b02_rgb}m"* ]]; then
            bash_17_fail="$t_id ($chk_out)"
            break
        fi
    done
    if [ -z "$bash_17_fail" ]; then
        echo "PASS:Standalone copied .bashrc-addendum embeds all $builtin_theme_cnt built-in themes with 1:1 BAT_THEME, FZF_DEFAULT_OPTS, TrueColor LS_COLORS, and PS1 parity"
    else
        echo "FAIL:Standalone .bashrc-addendum built-in theme parity:Mismatch on $bash_17_fail"
    fi

    # Test HOME_SETTINGS_THEME_FILE / BAT_THEME_NAME injection safety, unquoted #RRGGBB values, subshell isolation, and bidirectional TrueColor LS_COLORS guard
    PWN_FILE="$TWOFILE_DIR/pwned-by-theme"
    PWN_FILE2="$TWOFILE_DIR/pwned-by-bat-env"
    EVIL_THEME="$TWOFILE_DIR/evil.theme"
    cat > "$EVIL_THEME" <<EOF
THEME_ID="evil-bash"
THEME_LABEL="\$(touch '$PWN_FILE')"
BAT_THEME_NAME="\$(touch '$PWN_FILE2')"
BASE03="\$(touch '$PWN_FILE')"
BASE02=#112233
BLUE=#445566 # inline comment
EOF
    sec_and_guard_out="$(HOME="$TWOFILE_DIR/sec-home" XDG_CONFIG_HOME="/nonexistent" COLORTERM="truecolor" PATH="/usr/bin:/bin" "$BASH" -c "
        set -euo pipefail
        HOME_SETTINGS_THEME_FILE='$EVIL_THEME' source '$TWOFILE_DIR/.bashrc-addendum'
        tc_ls=\"\${LS_COLORS:-}\"
        tc_ps1=\"\${PS1:-}\"
        tc_fzf=\"\${FZF_DEFAULT_OPTS:-}\"
        COLORTERM='' _solarized_bash_prompt
        downgraded_ls=\"\${LS_COLORS:-}\"
        COLORTERM='truecolor' _solarized_bash_prompt
        restored_ls=\"\${LS_COLORS:-}\"
        sub_mode=\"\$(HOME='$TWOFILE_DIR/unconfigured-sub' XDG_CONFIG_HOME='/nonexistent' HOME_SETTINGS_THEME_FILE='' HOME_SETTINGS_THEME='' HOME_SETTINGS_THEME_MODE='light' _HS_LOADED_THEME='solarized-light' '$BASH' -c \"source '$TWOFILE_DIR/.bashrc-addendum' && printf '%s' \\\${HOME_SETTINGS_THEME_MODE:-<unset>}\")\"
        printf 'TC_LS=%s|TC_PS1=%s|FZF=%s|DG_LS=%s|RS_LS=%s|SUB_MODE=%s\n' \"\$tc_ls\" \"\$tc_ps1\" \"\$tc_fzf\" \"\$downgraded_ls\" \"\$restored_ls\" \"\$sub_mode\"
    ")"
    mkdir -p "$TWOFILE_DIR/sec2-home/.config/themes"
    cp "$EVIL_THEME" "$TWOFILE_DIR/sec2-home/.config/themes/evil-bash.theme"
    bat_inj_out="$(HOME="$TWOFILE_DIR/sec2-home" XDG_CONFIG_HOME="$TWOFILE_DIR/sec2-home/.config" COLORTERM="truecolor" PATH="/usr/bin:/bin" "$BASH" -c "
        set -euo pipefail
        source '$TWOFILE_DIR/.bashrc-addendum'
        theme --set evil-bash --no-live >/dev/null
    " && HOME="$TWOFILE_DIR/sec2-home" XDG_CONFIG_HOME="$TWOFILE_DIR/sec2-home/.config" COLORTERM="truecolor" PATH="/usr/bin:/bin" "$BASH" -c "
        set -euo pipefail
        source '$TWOFILE_DIR/.bashrc-addendum'
        printf '%s\n' \"\${BAT_THEME:-}\"
    ")"
    linux_ls_out="$(HOME="$TWOFILE_DIR/sec-home" XDG_CONFIG_HOME="/nonexistent" HOME_SETTINGS_THEME="nord" TERM="linux" COLORTERM="truecolor" PATH="/usr/bin:/bin" "$BASH" -c "
        set -euo pipefail
        source '$TWOFILE_DIR/.bashrc-addendum'
        printf '%s\n' \"\${LS_COLORS:-}\"
    ")"
    pref_th_out="$(HOME="$TWOFILE_DIR/unconfigured-sub" XDG_CONFIG_HOME="/nonexistent" HOME_SETTINGS_THEME_FILE="" HOME_SETTINGS_THEME="" COLORTERM="truecolor" PATH="/usr/bin:/bin" "$BASH" -c "
        set -euo pipefail
        HOME_SETTINGS_THEME='nord' source '$TWOFILE_DIR/.bashrc-addendum'
        _solarized_bash_prompt
        printf '%s:%s\n' \"\${HOME_SETTINGS_THEME:-<unset>}\" \"\${BAT_THEME:-<unset>}\"
    ")"
    dg_ls_only="${sec_and_guard_out#*DG_LS=}"
    dg_ls_only="${dg_ls_only%%|RS_LS=*}"
    if [ ! -e "$PWN_FILE" ] && [ ! -e "$PWN_FILE2" ] && \
       [ "$bat_inj_out" = "Evil-Bash-TrueColor" ] && \
       [ "$pref_th_out" = "nord:Nord-TrueColor" ] && \
       [[ "$sec_and_guard_out" == *"TC_LS="*"di=38;2;68;85;102:"* ]] && \
       [[ "$sec_and_guard_out" == *"48;2;17;34;51m"* ]] && \
       [[ "$sec_and_guard_out" == *"bg+:#112233"* ]] && \
       [[ "$dg_ls_only" == *"di=34:"* ]] && \
       [[ "$dg_ls_only" != *"38;2;"* ]] && \
       [[ "$sec_and_guard_out" == *"RS_LS="*"di=38;2;68;85;102:"* ]] && \
       [[ "$sec_and_guard_out" == *"SUB_MODE=<unset>"* ]] && \
       [[ "$linux_ls_out" == *"di=34:"* ]] && [[ "$linux_ls_out" != *"38;2;"* ]]; then
        echo "PASS:Standalone .bashrc-addendum neutralizes first- and second-order theme-env.sh injection, preserves unquoted #RRGGBB values, isolates subshell state, and downgrades/restores TrueColor LS_COLORS"
    else
        echo "FAIL:HOME_SETTINGS_THEME_FILE/BAT_THEME_NAME security & LS_COLORS guard:pwn1=$([ -e "$PWN_FILE" ] && echo yes || echo no) pwn2=$([ -e "$PWN_FILE2" ] && echo yes || echo no) bat='$bat_inj_out' pref='$pref_th_out' out=$sec_and_guard_out linux=$linux_ls_out"
    fi

    # Test standalone theme() fallback when bin/theme is absent, Vim :Theme cross-pane sync, --create, fzf --preview, same-second custom .conf reload, partial-write guard, and state-deletion reset
    cp "$SCRIPT_DIR/dotfiles/.vimrc" "$TWOFILE_DIR/.vimrc"
    VIM_BIN_PATH="$(type -P vim || true)"
    SA_TH_HOME="$TWOFILE_DIR/sa-home"
    mkdir -p "$SA_TH_HOME/.config/themes" "$TWOFILE_DIR/mock-fzf-bin"
    cat > "$TWOFILE_DIR/mock-fzf-bin/fzf" <<'MOCKFZF'
#!/bin/sh
if [ -n "${MOCK_FZF_EXIT_CODE:-}" ]; then
    cat >/dev/null
    exit "$MOCK_FZF_EXIT_CODE"
fi
if [ "${MOCK_FZF_LEGACY_STRICT:-0}" = "1" ]; then
    for arg in "$@" ${FZF_DEFAULT_OPTS:-}; do
        case "$arg" in
            --border-label*|--no-scrollbar|*label:*|*separator:*)
                printf 'unknown option: %s\n' "$arg" >&2
                exit 2
                ;;
        esac
    done
fi
prev_cmd=""
for arg in "$@"; do
    case "$arg" in
        --preview=*) prev_cmd="${arg#--preview=}" ;;
    esac
done
stdin_data="$(cat)"
if [ -n "$prev_cmd" ]; then
    eval_cmd="$(printf '%s' "$prev_cmd" | sed "s/{1}/'nord'/g")"
    prev_out="$(/bin/sh -c "$eval_cmd" 2>&1 || true)"
    printf '%s\n' "$prev_out" > "${MOCK_FZF_PREVIEW_OUT:?}"
fi
printf '%s\n' "$stdin_data" | grep '^kanagawa-wave ' | head -n 1
MOCKFZF
    chmod +x "$TWOFILE_DIR/mock-fzf-bin/fzf"
    cat > "$SA_TH_HOME/.config/themes/aurora-borealis.conf" <<'EOF'
export THEME_ID='aurora-borealis'
THEME_LABEL='Aurora Borealis'
THEME_MODE='dark'
BASE03='#0B132B'
BASE02='#1C2541'
BLUE='#5BC0BE'
EOF
    sa_theme_out="$(HOME="$SA_TH_HOME" XDG_CONFIG_HOME="$SA_TH_HOME/.config" COLORTERM="truecolor" VIM_BIN_PATH="$VIM_BIN_PATH" MOCK_FZF_PREVIEW_OUT="$TWOFILE_DIR/fzf-prev.txt" PATH="/usr/bin:/bin" "$BASH" -c "
        set -euo pipefail
        source '$TWOFILE_DIR/.bashrc-addendum'
        shopt -s failglob
        list_cnt=\"\$(theme --list --plain | wc -l | tr -d ' ')\"
        theme --set nord --no-live >/dev/null
        _solarized_bash_prompt
        fg_preserved=0
        if shopt -q failglob && ! shopt -q nullglob; then
            fg_preserved=1
        fi
        shopt -u failglob
        cur1=\"\$(theme --current)\"
        nontty_list=\"\$(theme </dev/null)\"
        theme --preview=gruvbox-dark >/dev/null
        theme --env=solarized-light >/dev/null
        theme --dry-run=halloween >/dev/null
        cur_after_ro=\"\${HOME_SETTINGS_THEME:-}\"
        bad_rc=0
        theme --set no-such-theme-xyz >/dev/null 2>&1 || bad_rc=\$?
        extra_rc=0
        theme nord gruvbox-dark >/dev/null 2>&1 || extra_rc=\$?
        cur_after_bad=\"\${HOME_SETTINGS_THEME:-}\"
        export HOME_SETTINGS_THEME_FILE='$SA_TH_HOME/.config/themes/aurora-borealis.conf'
        _solarized_bash_prompt
        tfile_before=\"\${HOME_SETTINGS_THEME:-}\"
        theme --set nord --no-live >/dev/null
        tfile_override=\"\${HOME_SETTINGS_THEME:-}:\${HOME_SETTINGS_THEME_FILE:-<unset>}\"
        _solarized_vcs_build_pr_url 'https://stash.example.com/scm/core_plat/gateway.git' '42' 'bitbucket-server' >/dev/null
        bb_pr_url=\"\$REPLY\"
        # Cross-pane standalone Vim :Theme -> Bash prompt sync
        vim_sync='skipped'
        if [ -n \"\${VIM_BIN_PATH:-}\" ]; then
            \"\$VIM_BIN_PATH\" -u '$TWOFILE_DIR/.vimrc' -N -es -c 'Theme gruvbox-dark' -c 'qall!' </dev/null >/dev/null 2>&1
            _solarized_bash_prompt
            vim_sync=\"\${HOME_SETTINGS_THEME:-}:\${BAT_THEME:-}\"
        else
            printf 'gruvbox-dark\n' > '$SA_TH_HOME/.config/home-settings/theme'
            _solarized_bash_prompt
            vim_sync=\"\${HOME_SETTINGS_THEME:-}:\${BAT_THEME:-}\"
        fi
        # Stale complete theme-env.sh fallback when external writer updates theme file
        theme --set nord --no-live >/dev/null
        printf 'catppuccin-mocha\n' > '$SA_TH_HOME/.config/home-settings/theme'
        rm -f '$SA_TH_HOME/.config/home-settings/active-theme.theme'
        _solarized_bash_prompt
        stale_sync=\"\${HOME_SETTINGS_THEME:-}:\${BAT_THEME:-}\"
        # Standalone theme --create / --from / --force & interactive fzf --preview
        created_file=\"\$(theme --create remote-berry --from nord)\"
        dup_rc=0
        theme --create remote-berry >/dev/null 2>&1 || dup_rc=\$?
        theme --create remote-berry --from gruvbox-dark --force >/dev/null
        theme --set remote-berry --no-live >/dev/null
        created_state=\"\${HOME_SETTINGS_THEME:-}:\${BAT_THEME:-}:\${dup_rc}\"
        rm -f \"\$created_file\"
        THEME_FORCE_FZF=1 PATH='$TWOFILE_DIR/mock-fzf-bin':\"\$PATH\" theme --no-live >/dev/null
        fzf_picked=\"\${HOME_SETTINGS_THEME:-}\"
        theme --set nord --no-live >/dev/null
        FZF_DEFAULT_OPTS='--color=label:#112233,separator:#445566 --no-scrollbar' MOCK_FZF_LEGACY_STRICT=1 THEME_FZF_VERSION=0.29.0 THEME_FORCE_FZF=1 PATH='$TWOFILE_DIR/mock-fzf-bin':\"\$PATH\" theme --no-live >/dev/null
        legacy_fzf_picked=\"\${HOME_SETTINGS_THEME:-}\"
        fzf_err_rc=0
        MOCK_FZF_EXIT_CODE=2 THEME_FORCE_FZF=1 PATH='$TWOFILE_DIR/mock-fzf-bin':\"\$PATH\" theme --no-live >/dev/null 2>&1 || fzf_err_rc=\$?
        THEME_HOLIDAY_DATE=2024-02-29 theme --holiday --no-live >/dev/null
        leap_state=\"\${HOME_SETTINGS_THEME:-}\"
        THEME_HOLIDAY_DATE=2026-11-20 theme --holiday --no-live >/dev/null
        tg_state=\"\${HOME_SETTINGS_THEME:-}:\${_HS_PROMPT_OS_ICON:-}\"
        THEME_HOLIDAY_DATE=2026-12-28 theme --holiday --no-live >/dev/null
        ny_state=\"\${HOME_SETTINGS_THEME:-}:\${_HS_PROMPT_OS_ICON:-}\"
        bad_feb_rc=0
        THEME_HOLIDAY_DATE=2026-02-29 theme --holiday --no-live >/dev/null 2>&1 || bad_feb_rc=\$?
        bad_apr_rc=0
        THEME_HOLIDAY_DATE=2026-04-31 theme --holiday --no-live >/dev/null 2>&1 || bad_apr_rc=\$?
        # Read-only XDG_CONFIG_HOME under interactive non-errexit mode must fail with exit 1 without false Applied output or state clobbering
        # When running as root (e.g., Docker containers), chmod 500 does not block writes, so block with a regular file (ENOTDIR) instead.
        if [ \"\$(id -u)\" -eq 0 ]; then
            printf '' > '$TWOFILE_DIR/ro-xdg'
            chmod 400 '$TWOFILE_DIR/ro-xdg'
        else
            mkdir -p '$TWOFILE_DIR/ro-xdg'
            chmod 500 '$TWOFILE_DIR/ro-xdg'
        fi
        set +e
        ro_set_out=\"\$(XDG_CONFIG_HOME='$TWOFILE_DIR/ro-xdg' theme --set nord --no-live 2>&1)\"
        ro_set_rc=\$?
        ro_create_out=\"\$(HOME_SETTINGS_USER_THEMES_DIR='$TWOFILE_DIR/ro-xdg/themes' theme --create nope-ro 2>&1)\"
        ro_create_rc=\$?
        set -e
        if [ -d '$TWOFILE_DIR/ro-xdg' ]; then
            chmod 700 '$TWOFILE_DIR/ro-xdg'
        fi
        rm -rf '$TWOFILE_DIR/ro-xdg'
        ro_applied_leak=0
        [[ \"\$ro_set_out\" == *'Applied theme:'* || -n \"\${ro_create_out%%*cannot write*}\" && \"\$ro_create_rc\" -eq 0 ]] && ro_applied_leak=1
        ro_preserved=\"\${HOME_SETTINGS_THEME:-}\"
        # Partial-write guard: corrupt theme-env.sh without _HS_LOADED_THEME footer while changing theme file
        printf 'aurora-borealis\n' > '$SA_TH_HOME/.config/home-settings/theme'
        printf 'export BAT_THEME=\"PARTIAL_CORRUPT\"\n' > '$SA_TH_HOME/.config/home-settings/theme-env.sh'
        rm -f '$SA_TH_HOME/.config/themes/aurora-borealis.conf'
        _solarized_bash_prompt
        partial_bat=\"\${BAT_THEME:-}\"
        # Also verify empty user themes dir under set -u
        empty_list_cnt=\"\$(theme --list --plain | wc -l | tr -d ' ')\"
        # Restore custom theme and apply via standalone theme()
        cat > '$SA_TH_HOME/.config/themes/aurora-borealis.conf' <<'INNER'
THEME_ID='aurora-borealis'
THEME_MODE='dark'
BASE03='#0B132B'
BASE02='#1C2541'
BLUE='#5BC0BE'
INNER
        theme --set aurora-borealis --no-live >/dev/null
        ab_ls1=\"\${LS_COLORS:-}\"
        # Edit custom theme file in place WITHOUT sleep (same-second edit) and verify zero-fork prompt auto-reload
        cat > '$SA_TH_HOME/.config/themes/aurora-borealis.conf' <<'INNER2'
THEME_ID='aurora-borealis'
THEME_MODE='dark'
BASE03='#0B132B'
BASE02='#223344'
BLUE='#11AAEE'
INNER2
        _solarized_bash_prompt
        ab_ls2=\"\${LS_COLORS:-}\"
        ab_ps1=\"\${PS1:-}\"
        COMP_WORDS=(theme aurora); COMP_CWORD=1; _theme_bash_complete
        ab_comp=\"\${COMPREPLY[*]}\"
        # Delete state directory and verify live pane resets to unconfigured Solarized Dark
        rm -rf '$SA_TH_HOME/.config/home-settings'
        _solarized_bash_prompt
        reset_ls=\"\${LS_COLORS:-}\"
        reset_th=\"\${HOME_SETTINGS_THEME:-<unset>}\"
        nontty_has_star=0
        [[ \"\$nontty_list\" == *'* nord'* ]] && nontty_has_star=1
        printf 'CNT=%s/%s|FG=%s|CUR=%s/%s/%s|NONTTY=%s|BAD=%s/%s|TFO=%s/%s|BB=%s|VIMSYNC=%s|STALESYNC=%s|CREATE=%s|FZF=%s/%s/%s|LEAP=%s|TG=%s|NY=%s|BADCAL=%s/%s|RO=%s/%s/%s/%s|PARTIAL=%s|LS1=%s|LS2=%s|PS1=%s|COMP=%s|RESET=%s/%s\n' \"\$list_cnt\" \"\$empty_list_cnt\" \"\$fg_preserved\" \"\$cur1\" \"\$cur_after_ro\" \"\$cur_after_bad\" \"\$nontty_has_star\" \"\$bad_rc\" \"\$extra_rc\" \"\$tfile_before\" \"\$tfile_override\" \"\$bb_pr_url\" \"\$vim_sync\" \"\$stale_sync\" \"\$created_state\" \"\$fzf_picked\" \"\$legacy_fzf_picked\" \"\$fzf_err_rc\" \"\$leap_state\" \"\$tg_state\" \"\$ny_state\" \"\$bad_feb_rc\" \"\$bad_apr_rc\" \"\$ro_set_rc\" \"\$ro_create_rc\" \"\$ro_applied_leak\" \"\$ro_preserved\" \"\$partial_bat\" \"\$ab_ls1\" \"\$ab_ls2\" \"\$ab_ps1\" \"\$ab_comp\" \"\$reset_th\" \"\$reset_ls\"
    ")"
    fzf_prev_content=""
    [ -r "$TWOFILE_DIR/fzf-prev.txt" ] && IFS= read -r -d '' fzf_prev_content < "$TWOFILE_DIR/fzf-prev.txt" || true
    bash4_hits=0
    if grep -Eq '(\$\{[A-Za-z_][A-Za-z0-9_]*(\^\^|,,)\}|declare[[:space:]]+-A|local[[:space:]]+-A|\b(mapfile|readarray)\b)' "$TWOFILE_DIR/.bashrc-addendum" "$TWOFILE_DIR"/.config/shell/*.sh; then
        bash4_hits=1
    fi
    if [ "$bash4_hits" -eq 0 ] && \
       [[ "$sa_theme_out" == *"CNT=${builtin_plus_custom_cnt}/${builtin_theme_cnt}|FG=1|CUR=nord/nord/nord|NONTTY=1|BAD=1/1|TFO=aurora-borealis/nord:<unset>|BB=https://stash.example.com/projects/CORE_PLAT/repos/gateway/pull-requests/42|VIMSYNC=gruvbox-dark:Gruvbox-Dark-TrueColor|STALESYNC=catppuccin-mocha:Catppuccin-Mocha-TrueColor|CREATE=remote-berry:Remote-Berry-TrueColor:1|FZF=kanagawa-wave/kanagawa-wave/2|LEAP=st-patricks|TG=thanksgiving:🦃|NY=new-years:🥂|BADCAL=1/1|RO=1/1/0/new-years|"* ]] && \
       [[ "$fzf_prev_content" == *"Nord (nord)"* ]] && \
       [[ "$sa_theme_out" != *"PARTIAL=PARTIAL_CORRUPT"* ]] && \
       [[ "$sa_theme_out" == *"LS1="*"di=38;2;91;192;190:"* ]] && \
       [[ "$sa_theme_out" == *"LS2="*"di=38;2;17;170;238:"* ]] && \
       [[ "$sa_theme_out" == *"48;2;34;51;68m"* ]] && \
       [[ "$sa_theme_out" == *"COMP=aurora-borealis|"* ]] && \
       [[ "$sa_theme_out" == *"RESET=<unset>/"*"di=34:"* ]]; then
        echo "PASS:Standalone theme() manages all $builtin_theme_cnt built-in + custom themes (--create/--from/--force, fzf --preview, non-TTY list), syncs cross-pane with Vim :Theme, reloads same-second edits, guards partial/read-only writes, and resets cleanly"
    else
        echo "FAIL:Standalone theme() fallback & cross-pane sync:bash4=$bash4_hits out='$sa_theme_out' fzf_prev='$fzf_prev_content'"
    fi

    # Test conflicted Git merge state (Orange #CB4B16 / ANSI 91 / linux 33 with ~ suffix) and Readline colored-stats
    CONFLICT_REPO="$TWOFILE_DIR/conflict-repo"
    git init -b main "$CONFLICT_REPO" >/dev/null 2>&1
    (
        export HOME="$SA_TH_HOME"
        export XDG_CONFIG_HOME="$SA_TH_HOME/.config"
        cd "$CONFLICT_REPO"
        git config user.email "test@example.com"
        git config user.name "Test User"
        git config commit.gpgsign false
        git remote add origin "https://github.com/octocat/Hello-World.git"
        printf 'clean\n' > a-modified.txt
        printf 'base\n' > z-conflict.txt
        git add a-modified.txt z-conflict.txt && git commit -m "base" >/dev/null 2>&1
        git checkout -q -b side
        printf 'side\n' > z-conflict.txt
        git commit -am "side" >/dev/null 2>&1
        git checkout -q main
        git checkout -q -b feat/conflict-pr
        printf 'ours\n' > z-conflict.txt
        git commit -am "ours" >/dev/null 2>&1
        git config branch.feat/conflict-pr.pr 77
        git merge side >/dev/null 2>&1 || true
        printf 'modified-first\n' > a-modified.txt

        true
        COLORTERM="truecolor" _solarized_bash_prompt
        ps1_conf_tc="$(_resolve_ps1_for_test)"

        true
        COLORTERM="" TERM="xterm-256color" _solarized_bash_prompt
        ps1_conf_16="$(_resolve_ps1_for_test)"

        true
        TERM="linux" _solarized_bash_prompt
        ps1_conf_linux="$(_resolve_ps1_for_test)"

        printf 'set colored-completion-prefix on\n' > "$TWOFILE_DIR/test-inputrc"
        readline_vars="$(INPUTRC="$TWOFILE_DIR/test-inputrc" HOME="$SA_TH_HOME" "$BASH" --norc -i -c "source '$TWOFILE_DIR/.bashrc-addendum'; bind -v" </dev/null 2>/dev/null || true)"

        if [[ "$ps1_conf_tc" == *"38;2;203;75;22m\\]  feat/conflict-pr"* ]] && \
           [[ "$ps1_conf_tc" == *"@\\[\\e[38;2;203;75;22m\\]77\\[\\e]8;;\\a\\]~"* ]] && \
           [[ "$ps1_conf_16" == *"\\e[91m\\]  feat/conflict-pr"* ]] && \
           [[ "$ps1_conf_16" == *"~"* ]] && \
           [[ "$ps1_conf_linux" == *"\\e[33m\\]feat/conflict-pr\\[\\e[90m\\]@\\[\\e[33m\\]77~"* ]] && \
           { ! grep -Fq "colored-stats" <<< "$readline_vars" || grep -Fq "set colored-stats on" <<< "$readline_vars"; } && \
           ! grep -Fq "set colored-completion-prefix on" <<< "$readline_vars"; then
            echo "PASS:Standalone _solarized_bash_prompt renders conflicted Git merges in Orange (#CB4B16 / ANSI 91 / VT 33) with ~ suffix even alongside modified files, and interactive Bash enables Readline colored-stats while forcing colored-completion-prefix off"
        else
            echo "FAIL:Conflicted Git prompt & Readline colored-stats:tc='$ps1_conf_tc' c16='$ps1_conf_16' linux='$ps1_conf_linux' rl='$readline_vars'"
        fi
    )

    # Test Layer 1 Readline/history hardening + Layer 2 zero-dependency inline Ctrl+r history drawer (unit + real PTY)
    if ! grep -Eq 'bind [^#\n]*2>/dev/null|history -a[^#\n]*2>/dev/null|\bhistory[[:space:]]+-c\b' "$TWOFILE_DIR/.bashrc-addendum" "$TWOFILE_DIR"/.config/shell/*.sh; then
        echo "PASS:.bashrc-addendum and .config/shell/*.sh contain zero blind stderr suppression on bind/history -a and zero destructive history -c"
    else
        echo "FAIL:.bashrc-addendum hygiene:Found forbidden 2>/dev/null on bind/history -a or history -c"
    fi

    if command -v python3 >/dev/null 2>&1; then
        CTRLR_SUITE_OUT="$(python3 - "$BASH" "$TWOFILE_DIR/.bashrc-addendum" 2>&1 <<'PY'
import fcntl
import os
import pty
import re
import select
import shutil
import stat
import struct
import subprocess
import sys
import tempfile
import termios
import time

bash_bin, addendum_path = sys.argv[1], sys.argv[2]
root = tempfile.mkdtemp(prefix="hs-bash-ctrlr-")

try:
    # Build a clean PATH directory without fzf/zoxide/mise so Layer 2 activates deterministically even when host has /usr/bin/fzf
    no_fzf_bin = os.path.join(root, "no_fzf_bin")
    os.makedirs(no_fzf_bin, exist_ok=True)
    for sys_dir in ("/usr/bin", "/bin"):
        if os.path.isdir(sys_dir):
            for entry in os.listdir(sys_dir):
                if entry in ("fzf", "zoxide", "mise"):
                    continue
                dst = os.path.join(no_fzf_bin, entry)
                if not os.path.lexists(dst):
                    os.symlink(os.path.join(sys_dir, entry), dst)

    # 1. Layer 1 smart HISTSIZE / HISTFILESIZE / HISTCONTROL upgrades vs custom preservation + Readline options/bindings + legacy fzf discovery
    h1 = os.path.join(root, "h_unit")
    os.makedirs(h1, exist_ok=True)
    base_env = {
        "HOME": h1,
        "XDG_CONFIG_HOME": os.path.join(h1, ".config"),
        "XDG_CACHE_HOME": os.path.join(h1, ".cache"),
        "PATH": no_fzf_bin,
        "TERM": "xterm-256color",
        "COLORTERM": "truecolor",
        "LANG": os.environ.get("LANG", "C.UTF-8"),
    }

    def bash_eval(script, extra_env=None):
        env = {**base_env, **(extra_env or {})}
        r = subprocess.run(
            [bash_bin, "--norc", "-i", "-c", script],
            env=env,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            check=False,
        )
        return r.stdout, r.stderr, r.returncode

    out_def, _, _ = bash_eval(
        f"HISTSIZE=1000; HISTFILESIZE=2000; HISTCONTROL=ignoreboth; source {addendum_path!r}; "
        "printf '%s|%s|%s|' \"$HISTSIZE\" \"$HISTFILESIZE\" \"$HISTCONTROL\"; "
        "shopt -q histappend checkwinsize cdspell cmdhist histverify && printf 'SHOPT_OK|' || printf 'SHOPT_BAD|'; "
        "shopt -q lithist && printf 'LITHIST_BAD' || printf 'NO_LITHIST'"
    )
    assert out_def == "50000|100000|ignoreboth:erasedups|SHOPT_OK|NO_LITHIST", f"bad default upgrade: {out_def!r}"

    out_500, _, _ = bash_eval(
        f"HISTSIZE=500; HISTFILESIZE=500; HISTCONTROL=ignoredups; source {addendum_path!r}; "
        "printf '%s|%s|%s' \"$HISTSIZE\" \"$HISTFILESIZE\" \"$HISTCONTROL\""
    )
    assert out_500 == "50000|100000|ignoreboth:erasedups", f"bad 500 upgrade: {out_500!r}"

    for custom_sz in ("0", "-1", "77777"):
        out_cust, _, _ = bash_eval(
            f"HISTSIZE={custom_sz}; HISTFILESIZE=88888; HISTCONTROL=ignorespace:erasedups; source {addendum_path!r}; "
            "printf '%s|%s|%s' \"$HISTSIZE\" \"$HISTFILESIZE\" \"$HISTCONTROL\""
        )
        assert out_cust == f"{custom_sz}|88888|ignorespace:erasedups", f"clobbered custom history ({custom_sz}): {out_cust!r}"

    # Readline variables, CSI+SS3 keymaps across emacs/vi-insert/vi-command, and active-region-start-color sync across themes/16-color/NO_COLOR
    rl_check, _, _ = bash_eval(
        f"source {addendum_path!r}; "
        "vars=\"$(bind -v)\"; "
        "printf 'REV=%s|' \"$(grep -c 'set revert-all-at-newline on' <<< \"$vars\" || true)\"; "
        "if grep -Fq 'search-ignore-case' <<< \"$vars\"; then "
        "  printf 'SIC=%s|' \"$(grep -c 'set search-ignore-case on' <<< \"$vars\" || true)\"; "
        "else printf 'SIC=1|'; fi; "
        "if grep -Fq 'enable-active-region' <<< \"$vars\"; then "
        "  sd_en=\"$(bind -v | grep 'set enable-active-region on' || true)\"; "
        "  sd_spec=\"${_HS_LAST_RL_REGION_SPEC:-}\"; "
        "  sd_reg=\"$(bind -v | grep 'active-region-start-color' || true)\"; "
        "  theme --set nord --no-live >/dev/null; "
        "  nd_en=\"$(bind -v | grep 'set enable-active-region on' || true)\"; "
        "  nd_spec=\"${_HS_LAST_RL_REGION_SPEC:-}\"; "
        "  nd_reg=\"$(bind -v | grep 'active-region-start-color' || true)\"; "
        "  COLORTERM='' _hs_bash_refresh_readline_region; "
        "  c16_en=\"$(bind -v | grep 'set enable-active-region on' || true)\"; "
        "  c16_spec=\"${_HS_LAST_RL_REGION_SPEC:-}\"; "
        "  c16_reg=\"$(bind -v | grep 'active-region-start-color' || true)\"; "
        "  NO_COLOR=1 _hs_bash_refresh_readline_region; "
        "  nc_reg=\"$(bind -v | grep 'set enable-active-region off' || true)\"; "
        "  nc_spec=\"${_HS_LAST_RL_REGION_SPEC:-}\"; "
        "  ok_reg=1; "
        "  [[ -n \"$sd_en\" && \"$sd_spec\" == 'tc:147;161;161:7;54;66' && -n \"$nd_en\" && \"$nd_spec\" == 'tc:229;233;240:59;66;82' && -n \"$c16_en\" && \"$c16_spec\" == 'ansi7' && -n \"$nc_reg\" && \"$nc_spec\" == 'off' ]] || ok_reg=0; "
        "  if grep -Fq 'active-region-start-color' <<< \"$vars\"; then "
        "    [[ \"$sd_reg\" == *'48;2;7;54;66'* && \"$nd_reg\" == *'48;2;59;66;82'* && \"$c16_reg\" == *'7m'* ]] || ok_reg=0; "
        "  fi; "
        "  [ \"$ok_reg\" -eq 1 ] && printf 'REG=OK|' || printf 'REG=BAD:%s/%s/%s/%s/%s/%s/%s/%s|' \"$sd_spec\" \"$nd_spec\" \"$c16_spec\" \"$nc_spec\" \"$sd_reg\" \"$nd_reg\" \"$c16_reg\" \"$nc_reg\"; "
        "else printf 'REG=OK|'; fi; "
        "ok_km=1; "
        "for km in emacs-standard vi-insert vi-command; do "
        "  p=\"$(bind -m \"$km\" -p)\"; "
        "  [[ \"$p\" == *'\"\\e[A\": history-search-backward'* && \"$p\" == *'\"\\eOA\": history-search-backward'* && \"$p\" == *'\"\\e[B\": history-search-forward'* && \"$p\" == *'\"\\eOB\": history-search-forward'* ]] || ok_km=0; "
        "done; "
        "printf 'KM=%s' \"$ok_km\""
    )
    assert rl_check == "REV=1|SIC=1|REG=OK|KM=1", f"readline check failed: {rl_check!r}"

    # Default Layer 2 binding when fzf is absent vs native opt-out (HOME_SETTINGS_BASH_CTRL_R=native) & fzf < 0.48.0 fallback discovery
    def_bind_out, _, _ = bash_eval(f"source {addendum_path!r}; bind -X")
    assert "_hs_bash_history_widget" in def_bind_out, f"expected Layer 2 widget when fzf absent: {def_bind_out!r}"

    nat_out, _, _ = bash_eval(
        f"HOME_SETTINGS_BASH_CTRL_R=native source {addendum_path!r}; bind -X",
    )
    assert "_hs_bash_history_widget" not in nat_out, f"native opt-out bound widget: {nat_out!r}"

    mock_fzf_dir = os.path.join(root, "mock_legacy_fzf")
    os.makedirs(mock_fzf_dir, exist_ok=True)
    with open(os.path.join(mock_fzf_dir, "fzf"), "w", encoding="utf-8") as f:
        f.write("#!/usr/bin/env bash\nexit 1\n")
    os.chmod(os.path.join(mock_fzf_dir, "fzf"), 0o755)
    fzf_home = os.path.join(root, "h_fzf")
    os.makedirs(os.path.join(fzf_home, ".fzf", "shell"), exist_ok=True)
    with open(os.path.join(fzf_home, ".fzf", "shell", "key-bindings.bash"), "w", encoding="utf-8") as f:
        f.write("_HS_TEST_FZF_KB=1\n")
    with open(os.path.join(fzf_home, ".fzf", "shell", "completion.bash"), "w", encoding="utf-8") as f:
        f.write("_HS_TEST_FZF_COMP=1\n")
    fzf_out, _, _ = bash_eval(
        f"source {addendum_path!r}; printf '%s:%s:%s' \"${{_HS_TEST_FZF_KB:-0}}\" \"${{_HS_TEST_FZF_COMP:-0}}\" \"$(bind -X)\"",
        extra_env={"HOME": fzf_home, "PATH": f"{mock_fzf_dir}:{no_fzf_bin}"},
    )
    assert fzf_out.startswith("1:1:") and "_hs_bash_history_widget" not in fzf_out, f"legacy fzf discovery failed: {fzf_out!r}"

    # 2. Real Interactive PTY Suite (Layer 1 prompt history -a + Layer 2 inline Ctrl+r drawer)
    def spawn_pty_bash(home_dir, extra_env=None, rows=24, cols=100):
        os.makedirs(home_dir, exist_ok=True)
        rc_file = os.path.join(home_dir, ".bashrc")
        with open(rc_file, "w", encoding="utf-8") as f:
            f.write(f"source {addendum_path!r}\nPS1='PROMPT> '\nPROMPT_COMMAND='_solarized_bash_prompt; PS1=\"PROMPT> \"'\n")
        mfd, sfd = pty.openpty()
        fcntl.ioctl(sfd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
        env = {
            **base_env,
            "HOME": home_dir,
            "XDG_CONFIG_HOME": os.path.join(home_dir, ".config"),
            "XDG_CACHE_HOME": os.path.join(home_dir, ".cache"),
            **(extra_env or {}),
        }
        def _attach_ctty():
            os.setsid()
            fcntl.ioctl(0, termios.TIOCSCTTY, 0)

        proc = subprocess.Popen(
            [bash_bin, "--rcfile", rc_file, "-i"],
            stdin=sfd,
            stdout=sfd,
            stderr=sfd,
            env=env,
            preexec_fn=_attach_ctty,
            close_fds=True,
        )
        os.close(sfd)
        return proc, mfd

    _ansi_re = re.compile(r"\x1b\[[0-9;?]*[A-Za-z]")

    def strip_ansi(s):
        return _ansi_re.sub("", s)

    def read_until(mfd, needle, timeout=4.0):
        buf = b""
        deadline = time.monotonic() + timeout
        needle_s = needle.decode("utf-8", "replace") if isinstance(needle, bytes) else needle
        while time.monotonic() < deadline:
            r, _, _ = select.select([mfd], [], [], 0.03)
            if r:
                try:
                    chunk = os.read(mfd, 8192)
                except OSError:
                    break
                if not chunk:
                    break
                buf += chunk
                decoded = buf.decode("utf-8", "replace")
                if needle_s in decoded or needle_s in strip_ansi(decoded):
                    return decoded
        raise AssertionError(f"Timed out waiting for {needle!r}; got: {buf.decode('utf-8', 'replace')!r}")

    def drain(mfd, quiet_sec=0.06):
        buf = b""
        deadline = time.monotonic() + quiet_sec
        while time.monotonic() < deadline:
            r, _, _ = select.select([mfd], [], [], 0.015)
            if r:
                try:
                    chunk = os.read(mfd, 8192)
                except OSError:
                    break
                if not chunk:
                    break
                buf += chunk
                deadline = time.monotonic() + quiet_sec
        return buf.decode("utf-8", "replace")

    _DRAWER_CLEAR = "\x1b[J\x1b[1A\r\x1b[?25h"

    def wait_drawer_close(mfd, timeout=5.0, settle=0.12, expect=None):
        out = read_until(mfd, _DRAWER_CLEAR, timeout=timeout)
        tail = out.split(_DRAWER_CLEAR, 1)[1]
        if "PROMPT> " not in strip_ansi(tail):
            more = read_until(mfd, "PROMPT> ", timeout=timeout)
            out += more
            tail += more
        if expect and expect not in strip_ansi(tail):
            out += read_until(mfd, expect, timeout=timeout)
        out += drain(mfd, settle)
        return out

    # (2a) Empty history graceful display + bare Esc cancel
    h_empty = os.path.join(root, "h_empty")
    p_emp, m_emp = spawn_pty_bash(h_empty)
    try:
        read_until(m_emp, "PROMPT> ")
        os.write(m_emp, b"\x12")  # Ctrl+r
        emp_draw = read_until(m_emp, "(history is empty)")
        if "\x1b[?25h" not in emp_draw:
            emp_draw += read_until(m_emp, "\x1b[?25h")
        assert "History" in emp_draw, f"missing History header: {emp_draw!r}"
        os.write(m_emp, b"\x1b")  # bare Esc
        wait_drawer_close(m_emp)
        os.write(m_emp, b"echo AFTER_EMPTY_ESC\r")
        after_emp = read_until(m_emp, "PROMPT> ")
        assert "AFTER_EMPTY_ESC" in after_emp, f"AFTER_EMPTY_ESC missing after bare Esc cancel: {after_emp!r}"
    finally:
        os.close(m_emp)
        p_emp.terminate()
        p_emp.wait(timeout=2.0)

    # (2b) Full interactive session: prompt history -a flush, read-only HISTFILE safety, smart-case + anchors + !exclude + lone operators, Tab/Enter non-executing placement, multi-line ↵ & indentation, READLINE_LINE pre-seeding, Ctrl+c preservation, and bracketed paste
    h_main = os.path.join(root, "h_main")
    p_main, m_main = spawn_pty_bash(h_main)
    try:
        read_until(m_main, "PROMPT> ")

        # Prompt-time history -a persistence before exit
        os.write(m_main, b"echo KUBE_PROD_TARGET --ns=prod-cluster\r")
        read_until(m_main, "PROMPT> ")
        hist_file = os.path.join(h_main, ".bash_history")
        assert os.path.isfile(hist_file) and "KUBE_PROD_TARGET" in open(hist_file, encoding="utf-8").read(), "prompt history -a did not flush immediately"

        # Read-only HISTFILE must emit zero stderr on prompt render
        os.chmod(hist_file, stat.S_IRUSR)
        os.write(m_main, b"echo KUBE_STAG_SKIP --ns=stag-cluster\r")
        ro_out = read_until(m_main, "PROMPT> ")
        assert "permission denied" not in ro_out.lower() and "history:" not in ro_out.lower(), f"read-only HISTFILE emitted error: {ro_out!r}"
        os.chmod(hist_file, stat.S_IRUSR | stat.S_IWUSR)

        # Smart-case candidates
        os.write(m_main, b"echo smartcase_lower_only\r")
        read_until(m_main, "PROMPT> ")
        os.write(m_main, b"echo SmartCase_Upper_Match\r")
        read_until(m_main, "PROMPT> ")

        # Multi-line command literal with 4-space indentation (preserved across cmdhist without lithist)
        os.write(m_main, b'echo "first_line\n    MULTI_INDENT_OK"\r')
        ml_run = read_until(m_main, "PROMPT> ")
        assert "MULTI_INDENT_OK" in ml_run

        # Test multi-token out-of-order + ^prefix + suffix$ + !exclude + lone ! ^ $ ignored + Tab places without executing!
        os.write(m_main, b"\x12")  # Ctrl+r
        read_until(m_main, "History")
        drain(m_main, 0.04)
        os.write(m_main, b"cluster$ ^echo !stag prod ! ^ $")
        read_until(m_main, "KUBE_PROD_TARGET")
        os.write(m_main, b"\t")  # Tab places onto prompt WITHOUT executing!
        tab_placed = wait_drawer_close(m_main, expect="KUBE_PROD_TARGET")
        assert "\nKUBE_PROD_TARGET --ns=prod-cluster\r\n" not in tab_placed, f"Tab auto-executed command! {tab_placed!r}"
        os.write(m_main, b" EXTRA_TAIL\r")
        tab_exec = read_until(m_main, "PROMPT> ")
        assert "KUBE_PROD_TARGET --ns=prod-cluster EXTRA_TAIL" in tab_exec, f"Tab placement + edit failed: {tab_exec!r}"

        # Test case-sensitive smart-case trigger ("Smart" skips smartcase_lower_only) + Enter places without auto-executing!
        os.write(m_main, b"\x12")
        read_until(m_main, "History")
        drain(m_main, 0.04)
        os.write(m_main, b"Smart")
        sc_draw = read_until(m_main, "SmartCase_Upper_Match")
        sc_draw += drain(m_main, 0.04)
        assert "smartcase_lower_only" not in sc_draw, f"uppercase token did not trigger case-sensitive match: {sc_draw!r}"
        os.write(m_main, b"\r")  # Enter places onto prompt without executing
        wait_drawer_close(m_main)
        os.write(m_main, b" CONFIRMED\r")
        sc_exec = read_until(m_main, "PROMPT> ")
        assert "SmartCase_Upper_Match CONFIRMED" in sc_exec, f"Enter placement failed: {sc_exec!r}"

        # Test multi-line ↵ glyph in drawer and full \n + 4-space indentation restoration
        os.write(m_main, b"\x12")
        read_until(m_main, "History")
        drain(m_main, 0.04)
        os.write(m_main, b"MULTI_INDENT_OK")
        ml_draw = read_until(m_main, "↵")
        ml_draw += drain(m_main, 0.05)
        assert "first_line" in ml_draw and "MULTI_INDENT_OK" in ml_draw, f"expected dim ↵ newline glyph in drawer: {ml_draw!r}"
        os.write(m_main, b"\r")  # Place multi-line command onto Readline buffer
        wait_drawer_close(m_main, expect="MULTI_INDENT_OK")
        os.write(m_main, b"\r")  # Execute restored multi-line command
        ml_restored = read_until(m_main, "PROMPT> ")
        assert "MULTI_INDENT_OK" in ml_restored, f"MULTI_INDENT_OK missing after restore: {ml_restored!r}"
        os.write(m_main, b"builtin fc -ln -1\r")
        fc_check = read_until(m_main, "PROMPT> ")
        assert "\n    MULTI_INDENT_OK" in fc_check.replace("\r\n", "\n"), f"4-space indentation lost: {fc_check!r}"

        # Test READLINE_LINE pre-seeding + Ctrl+c cancel preserving existing READLINE_LINE!
        os.write(m_main, b"echo PRESEED_SURVIVES")
        drain(m_main, 0.08)
        os.write(m_main, b"\x12")  # Ctrl+r pre-seeds query with "echo PRESEED_SURVIVES"
        pre_draw = read_until(m_main, "PRESEED_SURVIVES")
        assert "History" in pre_draw, f"missing History header on pre-seed: {pre_draw!r}"
        os.write(m_main, b" _unmatched_suffix")
        read_until(m_main, "(no matching history entries)")
        os.write(m_main, b"\x03")  # Ctrl+c cancels drawer WITHOUT wiping parent READLINE_LINE!
        wait_drawer_close(m_main)
        os.write(m_main, b" NOW\r")
        c_exec = read_until(m_main, "PROMPT> ")
        assert "PRESEED_SURVIVES NOW" in c_exec, f"Ctrl+c wiped READLINE_LINE: {c_exec!r}"

        # Test bracketed paste (\e[200~...\e[201~) + Down/Up navigation
        os.write(m_main, b"\x12")
        read_until(m_main, "History")
        drain(m_main, 0.04)
        os.write(m_main, b"\x1b[200~KUBE_\x1b[201~")
        read_until(m_main, "KUBE_PROD_TARGET")
        os.write(m_main, b"\x1b[B\x1b[A\r")
        wait_drawer_close(m_main)
        os.write(m_main, b"\r")
        bp_exec = read_until(m_main, "PROMPT> ")
        assert "KUBE_" in bp_exec, f"KUBE_ missing after bracketed paste exec: {bp_exec!r}"
    finally:
        os.close(m_main)
        p_main.terminate()
        p_main.wait(timeout=2.0)

    # (2c) TERM=linux + NO_COLOR=1 ASCII borders & zero color SGR escapes
    h_linux = os.path.join(root, "h_linux")
    os.makedirs(h_linux, exist_ok=True)
    with open(os.path.join(h_linux, ".bash_history"), "w", encoding="utf-8") as f:
        f.write("echo LINUX_NOCOLOR_CMD\n")
    p_lnx, m_lnx = spawn_pty_bash(h_linux, extra_env={"TERM": "linux", "NO_COLOR": "1", "COLORTERM": ""})
    try:
        read_until(m_lnx, "PROMPT> ")
        os.write(m_lnx, b"\x12")
        lnx_draw = read_until(m_lnx, "+---")
        lnx_draw += drain(m_lnx, 0.05)
        assert (
            "+ History" in lnx_draw
            and "+--- Enter/Tab: place | Esc: cancel" in lnx_draw
            and "place, Esc" not in lnx_draw
            and "\x1b[38;" not in lnx_draw
            and "\x1b[48;" not in lnx_draw
        ), f"TERM=linux NO_COLOR leaked Unicode/SGR or missed bottom command bar: {lnx_draw!r}"
        os.write(m_lnx, b"\x1b")
        wait_drawer_close(m_lnx)
    finally:
        os.close(m_lnx)
        p_lnx.terminate()
        p_lnx.wait(timeout=2.0)

    # (2d) CJK 3-byte wide-glyph truncation & right-border alignment, live TIOCSWINSZ shrink auto-wakeup without scroll-off, and UTF-8 multi-line bracketed paste
    import unicodedata as _ud_cjk
    def _disp_w(txt):
        acc = 0
        for c in txt:
            cp = ord(c)
            if 0xE000 <= cp <= 0xF8FF or 0xF0000 <= cp <= 0x10FFFF:
                acc += 1
            elif cp >= 0x10000 or _ud_cjk.east_asian_width(c) in ("W", "F"):
                acc += 2
            elif not _ud_cjk.combining(c):
                acc += 1
        return acc

    h_cjk = os.path.join(root, "h_cjk")
    os.makedirs(h_cjk, exist_ok=True)
    with open(os.path.join(h_cjk, ".bash_history"), "w", encoding="utf-8") as f:
        f.write("echo 日本語テスト日本語テスト日本語テスト日本語テストEND\n")
        f.write("echo café 🚀 日本語\n")
    p_cjk, m_cjk = spawn_pty_bash(h_cjk, rows=30, cols=50)
    try:
        read_until(m_cjk, "PROMPT> ")
        os.write(m_cjk, b"\x12")
        cjk_frame = read_until(m_cjk, "\x1b[?25h")
        cjk_frame += drain(m_cjk, 0.08)
        rows_50g = 0
        for rln in cjk_frame.split("\n"):
            if "\x1b[50G" in rln:
                rows_50g += 1
                pre = strip_ansi(rln.split("\x1b[50G")[0].replace("\r", ""))
                assert _disp_w(pre) <= 49, f"CJK row overflowed 50-col drawer: w={_disp_w(pre)}, pre={pre!r}"
        assert rows_50g >= 4, f"expected >=4 50G rows: {cjk_frame!r}"

        # Shrink PTY 30x50 -> 7x50 without any keypress; verify automatic wakeup, <=5 newlines (h=6), and intact ╰/╯ corners
        fcntl.ioctl(m_cjk, termios.TIOCSWINSZ, struct.pack("HHHH", 7, 50, 0, 0))
        winch_frame = read_until(m_cjk, "╰", timeout=3.0)
        winch_frame += drain(m_cjk, 0.08)
        assert len(winch_frame) > 50, f"TIOCSWINSZ shrink did not wake drawer automatically: {winch_frame!r}"
        assert winch_frame.count("\n") <= 5, f"TIOCSWINSZ shrink scrolled 7-row viewport ({winch_frame.count(chr(10))} newlines): {winch_frame!r}"
        assert "╰" in winch_frame and "╯" in winch_frame, f"Bottom corners missing after shrink clear: {winch_frame!r}"

        # UTF-8 + multi-line bracketed paste inside drawer
        os.write(m_cjk, "\x1b[200~café 🚀\n日本語\x1b[201~".encode("utf-8"))
        read_until(m_cjk, "1/2", timeout=3.0)
        drain(m_cjk, 0.06)
        os.write(m_cjk, b"\r")
        placed_utf8 = strip_ansi(read_until(m_cjk, "echo café 🚀 日本語", timeout=3.0))
        assert "echo café 🚀 日本語" in placed_utf8, f"UTF-8 bracketed paste selection failed: {placed_utf8!r}"
    finally:
        os.close(m_cjk)
        p_cjk.terminate()
        p_cjk.wait(timeout=2.0)

    # (2e) Legacy Bash 3.2 dd + fetch-history Readline macro path (_HS_BASH_FORCE_LEGACY_CTRL_R=1) across emacs, vi-insert, and vi-command
    for leg_idx, (mode_setup, key_seq, exp_out) in enumerate([
        ("", b"\x12multi_leg\r", "MULTI_LEG_1"),
        ("set -o vi\r", b"\x12multi_leg\r", "MULTI_LEG_1"),
        ("set -o vi\r", b"\x1b\x12LEGACY_SINGLE_OK\r", "LEGACY_SINGLE_OK"),
    ]):
        h_leg = os.path.join(root, f"h_leg_{leg_idx}")
        os.makedirs(h_leg, exist_ok=True)
        with open(os.path.join(h_leg, ".bash_history"), "w", encoding="utf-8") as f:
            f.write("echo LEGACY_SINGLE_OK\n")
        p_leg, m_leg = spawn_pty_bash(h_leg, extra_env={"_HS_BASH_FORCE_LEGACY_CTRL_R": "1"}, rows=24, cols=80)
        try:
            read_until(m_leg, "PROMPT> ")
            os.write(m_leg, b"history -s $'for k in 1; do\\n    echo MULTI_LEG_$k\\ndone'\r")
            read_until(m_leg, "PROMPT> ")
            if mode_setup:
                os.write(m_leg, mode_setup.encode())
                read_until(m_leg, "PROMPT> ")
            os.write(m_leg, key_seq)
            read_until(m_leg, "PROMPT> ", timeout=8.0)
            drain(m_leg, 0.15)
            os.write(m_leg, b"\r")
            leg_exec = read_until(m_leg, "PROMPT> ", timeout=8.0)
            assert exp_out in leg_exec, f"Legacy Bash 3.2 macro failed ({leg_idx}): {leg_exec!r}"
        finally:
            os.close(m_leg)
            p_leg.terminate()
            p_leg.wait(timeout=2.0)

    print("CTRLR_ALL_OK")
finally:
    shutil.rmtree(root, ignore_errors=True)
PY
        )" || true
        if grep -Fq "CTRLR_ALL_OK" <<< "$CTRLR_SUITE_OUT"; then
            echo "PASS:Bash Layer 1 Readline/history hardening (smart HISTSIZE/HISTCONTROL upgrades, prompt history -a with read-only guard, CSI+SS3 bindings, live active-region-start-color, legacy fzf discovery) and Layer 2 inline Ctrl+r drawer (smart-case, ^/\$/! tokens, multi-line ↵ & indent, CJK wide-glyph alignment, live TIOCSWINSZ resize, UTF-8 bracketed paste, Bash 3.2 legacy macro, TERM=linux/NO_COLOR, native opt-out) verified in real PTY"
        else
            echo "FAIL:Bash Layer 1 + Layer 2 Ctrl+r suite:${CTRLR_SUITE_OUT//$'\n'/ | }"
        fi
    fi

    # Test F-12 (v() unrecognized -* flags run locally while +line, -c, and -- route to remote IDE) and F-13 (_solarized_parse_git_config even \\ and escaped \" parsing)
    (
        V_TEST_DIR="$STANDALONE_HOME/v_wrap_test"
        mkdir -p "$V_TEST_DIR/bin" "$V_TEST_DIR/repo"
        V_LOG="$V_TEST_DIR/nvim_calls.log"
        V_SOCK="$V_TEST_DIR/mock-ide.sock"
        python3 -c 'import socket, sys; s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM); s.bind(sys.argv[1])' "$V_SOCK"
        cat > "$V_TEST_DIR/bin/nvim" <<EOF
#!/usr/bin/env bash
printf '%s\n' "\$*" >> "$V_LOG"
if [[ "\$*" == *"--remote-expr 1"* ]]; then
    echo "1"
fi
EOF
        chmod +x "$V_TEST_DIR/bin/nvim"
        (
            export PATH="$V_TEST_DIR/bin:$PATH"
            export NVIM_IDE_SOCKET="$V_SOCK"
            unset TMUX TMUX_PANE NVIM_IDE_PANE
            source "$TWOFILE_DIR/.bashrc-addendum"
            cd "$V_TEST_DIR/repo"
            touch alpha.txt beta.txt -- -dash.txt
            v -R alpha.txt
            v -O alpha.txt beta.txt
            v -p alpha.txt beta.txt
            v -c
            v +12 -c "set number" -- -dash.txt
        )
        v_calls="$(cat "$V_LOG" 2>/dev/null || true)"
        rm -f "$V_SOCK"

        v_ed_listen_ok="1"
        if command -v tmux >/dev/null 2>&1; then
            V_TMUX_DIR="$(make_tmux_sandbox_dir)"
            V_ED_SOCK="$V_TMUX_DIR/nvim-ide-v_ed_bash.sock"
            V_ED_LOG="$V_TMUX_DIR/ed_nvim.log"
            : > "$V_ED_LOG"
            cat > "$V_TEST_DIR/bin/nvim" <<EOF
#!/usr/bin/env bash
printf '%s\n' "\$*" >> "$V_ED_LOG"
EOF
            chmod +x "$V_TEST_DIR/bin/nvim"
            TMUX_TMPDIR="$V_TMUX_DIR" XDG_RUNTIME_DIR="$V_TMUX_DIR" TMUX="" TMUX_PANE="" tmux -f /dev/null new-session -d -s v_ed_bash -c "$V_TEST_DIR/repo" "sleep 120"
            v_ed_p="$(TMUX_TMPDIR="$V_TMUX_DIR" XDG_RUNTIME_DIR="$V_TMUX_DIR" TMUX="" TMUX_PANE="" tmux display-message -p -t '=v_ed_bash:' '#{pane_id}')"
            v_tm_p="$(TMUX_TMPDIR="$V_TMUX_DIR" XDG_RUNTIME_DIR="$V_TMUX_DIR" TMUX="" TMUX_PANE="" tmux split-window -v -P -F '#{pane_id}' -t '=v_ed_bash:' -c "$V_TEST_DIR/repo" "sleep 120")"
            TMUX_TMPDIR="$V_TMUX_DIR" XDG_RUNTIME_DIR="$V_TMUX_DIR" TMUX="" TMUX_PANE="" tmux set-option -p -t "$v_ed_p" @ide_role "editor"
            TMUX_TMPDIR="$V_TMUX_DIR" XDG_RUNTIME_DIR="$V_TMUX_DIR" TMUX="" TMUX_PANE="" tmux set-option -p -t "$v_tm_p" @ide_role "term"
            TMUX_TMPDIR="$V_TMUX_DIR" XDG_RUNTIME_DIR="$V_TMUX_DIR" TMUX="" TMUX_PANE="" tmux set-option -t '=v_ed_bash:' @ide_editor_pane "$v_ed_p"
            TMUX_TMPDIR="$V_TMUX_DIR" XDG_RUNTIME_DIR="$V_TMUX_DIR" TMUX="" TMUX_PANE="" tmux set-option -t '=v_ed_bash:' @ide_socket "$V_ED_SOCK"
            v_tmux_env="$(TMUX_TMPDIR="$V_TMUX_DIR" XDG_RUNTIME_DIR="$V_TMUX_DIR" TMUX="" TMUX_PANE="" tmux display-message -p -t '=v_ed_bash:' '#{socket_path},#{pid},0')"
            (
                export PATH="$V_TEST_DIR/bin:$PATH"
                export TMUX_TMPDIR="$V_TMUX_DIR" XDG_RUNTIME_DIR="$V_TMUX_DIR" TMUX="$v_tmux_env" NVIM_IDE_SOCKET="$V_ED_SOCK"
                unset NVIM_IDE_PANE NVIM
                source "$TWOFILE_DIR/.bashrc-addendum"
                cd "$V_TEST_DIR/repo"
                TMUX_PANE="$v_ed_p" v alpha.txt
                TMUX_PANE="$v_ed_p" v -O alpha.txt beta.txt
                TMUX_PANE="$v_ed_p" v --version
                TMUX_PANE="$v_ed_p" v -l script.lua
                TMUX_PANE="$v_ed_p" NVIM="/tmp/nested.sock" v alpha.txt
                TMUX_PANE="$v_tm_p" v alpha.txt
                TMUX_PANE="$v_tm_p" v -R alpha.txt
            )
            ed_expected="$(printf '%s\n' "--listen $V_ED_SOCK alpha.txt" "--listen $V_ED_SOCK -O alpha.txt beta.txt" "--version" "-l script.lua" "alpha.txt" "alpha.txt" "-R alpha.txt")"
            ed_actual="$(cat "$V_ED_LOG" 2>/dev/null || true)"
            if [ "$ed_actual" != "$ed_expected" ]; then
                v_ed_listen_ok="mock_mismatch:${ed_actual//$'\n'/|}"
            fi

            rm -f "$V_TEST_DIR/bin/nvim"
            if [ "$v_ed_listen_ok" = "1" ] && command -v nvim >/dev/null 2>&1; then
                mkdir -p "$STANDALONE_HOME/.local/bin"
                ln -sf "$SCRIPT_DIR/bin/ide" "$STANDALONE_HOME/.local/bin/ide"
                printf 'one\ntwo\nthree\n' > "$V_TEST_DIR/repo/heal_target.txt"
                TMUX_TMPDIR="$V_TMUX_DIR" XDG_RUNTIME_DIR="$V_TMUX_DIR" TMUX="" TMUX_PANE="" tmux respawn-pane -k -t "$v_ed_p" -c "$V_TEST_DIR/repo" "env XDG_RUNTIME_DIR='$V_TMUX_DIR' TMPDIR='$V_TMUX_DIR' NVIM_LOG_FILE=/dev/null nvim --clean"
                for _ in $(seq 1 80); do
                    v_ephem=""
                    for _cand_s in "$V_TMUX_DIR"/nvim.*.0 "$V_TMUX_DIR"/nvim.*/nvim.*.0 "$V_TMUX_DIR"/nvim.*/*/nvim.*.0; do
                        if [ -S "$_cand_s" ]; then
                            v_ephem="$_cand_s"
                            break
                        fi
                    done
                    if [ -n "$v_ephem" ] && [ "$(NVIM_LOG_FILE=/dev/null run_with_timeout 3 nvim --headless --server "$v_ephem" --remote-expr 'len(nvim_list_uis())' </dev/null 2>/dev/null || true)" = "1" ]; then
                        break
                    fi
                    sleep 0.05
                done
                (
                    export HOME="$STANDALONE_HOME" TMUX_TMPDIR="$V_TMUX_DIR" XDG_RUNTIME_DIR="$V_TMUX_DIR" TMUX="$v_tmux_env" TMUX_PANE="$v_tm_p" NVIM_IDE_SOCKET="$V_ED_SOCK"
                    unset NVIM_IDE_PANE NVIM
                    source "$TWOFILE_DIR/.bashrc-addendum"
                    cd "$V_TEST_DIR/repo"
                    v +2 heal_target.txt >/dev/null 2>&1
                ) || true
                healed_state=""
                if [ -S "$V_ED_SOCK" ]; then
                    healed_state="$(NVIM_LOG_FILE=/dev/null run_with_timeout 5 nvim --headless --server "$V_ED_SOCK" --remote-expr 'expand("%:t") . ":" . line(".")' </dev/null 2>/dev/null || true)"
                fi
                if [ "$healed_state" != "heal_target.txt:2" ]; then
                    v_ed_listen_ok="heal_mismatch:$healed_state"
                fi
                if [ "$v_ed_listen_ok" = "1" ]; then
                    rm -f "$V_ED_SOCK"
                    (
                        export HOME="$STANDALONE_HOME" TMUX_TMPDIR="$V_TMUX_DIR" XDG_RUNTIME_DIR="$V_TMUX_DIR" TMUX="$v_tmux_env" TMUX_PANE="$v_ed_p" NVIM_IDE_SOCKET="$V_ED_SOCK"
                        unset NVIM_IDE_PANE NVIM
                        source "$TWOFILE_DIR/.bashrc-addendum"
                        cd "$V_TEST_DIR/repo"
                        v +3 heal_target.txt >/dev/null 2>&1
                    ) || true
                    sub_state="$(NVIM_LOG_FILE=/dev/null run_with_timeout 5 nvim --headless --server "$V_ED_SOCK" --remote-expr 'expand("%:t") . ":" . line(".")' </dev/null 2>/dev/null || true)"
                    if [ "$sub_state" != "heal_target.txt:3" ]; then
                        v_ed_listen_ok="subshell_heal_mismatch:$sub_state"
                    elif command -v timeout >/dev/null 2>&1; then
                        cat > "$V_TEST_DIR/bin/timeout" <<'EOF'
#!/usr/bin/env bash
exit 124
EOF
                        chmod +x "$V_TEST_DIR/bin/timeout"
                        cat > "$V_TEST_DIR/bin/nvim" <<'EOF'
#!/usr/bin/env bash
exit 0
EOF
                        chmod +x "$V_TEST_DIR/bin/nvim"
                        (
                            export PATH="$V_TEST_DIR/bin:$PATH" HOME="$STANDALONE_HOME" NVIM_IDE_SOCKET="$V_ED_SOCK"
                            unset TMUX TMUX_PANE NVIM_IDE_PANE NVIM
                            source "$TWOFILE_DIR/.bashrc-addendum"
                            cd "$V_TEST_DIR/repo"
                            v -R alpha.txt >/dev/null 2>&1
                            v alpha.txt >/dev/null 2>&1
                        ) || true
                        rm -f "$V_TEST_DIR/bin/timeout" "$V_TEST_DIR/bin/nvim"
                        if [ ! -S "$V_ED_SOCK" ]; then
                            v_ed_listen_ok="timeout_unlinked_live_sock"
                        fi
                    fi
                fi
            fi
            if [ -S "$V_ED_SOCK" ] && command -v nvim >/dev/null 2>&1; then
                NVIM_LOG_FILE=/dev/null run_with_timeout 2 nvim --headless --server "$V_ED_SOCK" --remote-send '<C-\><C-n><Cmd>qall!<CR>' </dev/null >/dev/null 2>&1 || true
            fi
            TMUX="" TMUX_PANE="" tmux -S "$V_TMUX_DIR/tmux-$(id -u)/default" kill-server >/dev/null 2>&1 || true
            rm -rf "$V_TMUX_DIR"
        fi

        cd "$V_TEST_DIR/repo"
        git init -q -b "feat/esc"
        git config user.email "t@example.com"
        git config user.name "Test"
        git config commit.gpgsign false
        echo "x" > alpha.txt
        git add alpha.txt && git commit -q -m "init"
        cat >> .git/config <<'GITCFG'
# Windows comment ending in backslash C:\
[url "https://github.com/wrong/"]
	insteadOf = corp\\\\
[url "https://gitlab.com/acme/"]
	insteadOf = "corp\"bs\\\
  sp:"
# Comment before remote \
[remote "orig\"in\\1"]
	url = "corp\"bs\\  sp:repo.git" # trailing comment \
[branch "feat/esc"]
	pr = \
		88 # inline comment \
	remote = "orig\"in\\1"
GITCFG
        source "$TWOFILE_DIR/.bashrc-addendum"
        true
        COLORTERM="truecolor" _solarized_bash_prompt
        ps1_esc_cfg="$(_resolve_ps1_for_test)"

        v_remote_calls="$(grep -- '--remote' "$V_LOG" || true)"
        if grep -Fxq -- "-R alpha.txt" "$V_LOG" && \
           grep -Fxq -- "-O alpha.txt beta.txt" "$V_LOG" && \
           grep -Fxq -- "-p alpha.txt beta.txt" "$V_LOG" && \
           grep -Fxq -- "-c" "$V_LOG" && \
           ! grep -Fq -- "alpha.txt" <<< "$v_remote_calls" && \
           grep -Fq -- "--server $V_SOCK --remote $V_TEST_DIR/repo/-dash.txt" "$V_LOG" && \
           grep -Fq -- 'execute("12")' "$V_LOG" && \
           grep -Fq -- 'execute("set number")' "$V_LOG" && \
           [ "$v_ed_listen_ok" = "1" ] && \
           [[ "$ps1_esc_cfg" == *""* ]] && \
           [[ "$ps1_esc_cfg" == *'\[\e]8;;https://gitlab.com/acme/repo/-/merge_requests/88\a\]'* ]] && \
           [[ "$ps1_esc_cfg" == *'@'*'88\[\e]8;;\a\]'* ]]; then
            echo "PASS:Bash v() runs unrecognized -* flags (-R, -O, -p) locally while routing +line/-c/-- to remote IDE Editor, and _solarized_parse_git_config handles even trailing backslashes and escaped quotes"
        else
            echo "FAIL:Bash v() flag routing or .git/config escaping:v_calls='${v_calls//$'\n'/ | }' ed_listen='$v_ed_listen_ok' ps1='$ps1_esc_cfg'"
        fi
    )
) > "$STANDALONE_HOME/results.txt"

parse_subshell_results < "$STANDALONE_HOME/results.txt"
rm -rf "$STANDALONE_HOME"

cleanup_env_test
trap _hs_cleanup_test_runtime_dir EXIT

# Test 4: Verify LS_COLORS / dircolors configuration
echo -e "\n[4/4] Testing dircolors validity..."
if command -v dircolors >/dev/null 2>&1; then
    if dircolors_out=$(dircolors -b "$SCRIPT_DIR/dotfiles/.dir-colors/dircolors" 2>&1); then
        pass "dircolors database is valid"
        if [[ "$dircolors_out" == *"ln=36:"* ]] && [[ "$dircolors_out" == *"ex=32:"* ]] && \
           [[ "$dircolors_out" == *"*.png=95:"* ]] && [[ "$dircolors_out" == *"*.tar=91:"* ]] && \
           [[ "$dircolors_out" == *"*.key=35:"* ]] && [[ "$dircolors_out" == *"*.pem=35:"* ]] && \
           [[ "$dircolors_out" == *"*.txt=00:"* ]] && ! [[ "$dircolors_out" == *"*.txt=32:"* ]] && \
           ! [[ "$dircolors_out" == *"ex=01;32:"* ]]; then
            pass "dircolors strictly follows Pillars VIII & IX (Cyan symlinks, unbolded Green executables, Violet media ANSI 95, Orange archives ANSI 91, Magenta crypto ANSI 35, Base0 text/code)"
        else
            fail "dircolors semantic mapping" "dircolors does not adhere to 7 Pillars specification: $dircolors_out"
        fi
    else
        fail "dircolors check" "dircolors failed: $dircolors_out"
    fi
else
    skip "dircolors validity and semantic mapping" "dircolors not installed" "dircolors"
fi

# Test 5: Verify jj default aliases, jsync(), and jj-first Bash prompt rendering
bash_jj_alias_out="$(bash -c '
    source "'"$SCRIPT_DIR"'/dotfiles/.config/shell/aliases-core.sh"
    source "'"$SCRIPT_DIR"'/dotfiles/.config/shell/functions.sh"
    missing=""
    for a in jst jl jla jd jn jdesc jsq jrb jundo jup jtug jpush jws; do
        alias "$a" >/dev/null 2>&1 || missing="$missing$a "
    done
    declare -F jsync >/dev/null 2>&1 || missing="${missing}jsync "
    printf "%s" "${missing:-OK}"
' 2>/dev/null || true)"
if [ "$bash_jj_alias_out" = "OK" ]; then
    pass "Bash loads all 13 default jj aliases (jst..jws) and jsync() function"
else
    fail "Bash jj aliases and jsync" "Missing: $bash_jj_alias_out"
fi

if command -v jj >/dev/null 2>&1; then
    bash_jj_dir="$(mktemp -d)"
    bash_jj_out="$(B_JJ_DIR="$bash_jj_dir" B_SHELL_DIR="$SCRIPT_DIR/dotfiles/.config/shell" bash -c '
        source "$B_SHELL_DIR/bash-palette.sh"
        source "$B_SHELL_DIR/bash-vcs-prompt.sh"
        fail=""
        gh_icon=$'\''\xef\x84\x93 '\''
        git_host_icon=$'\''\xef\x87\x93 '\''
        crow=$'\''\xee\xb7\xaa '\''
        ahead=$'\''\xe2\x87\xa1'\''
        repo="$B_JJ_DIR/repo"
        git init -q -b main "$repo"
        git -C "$repo" config user.email t@e.com
        git -C "$repo" config user.name T
        git -C "$repo" remote add origin git@github.com:lock14/demo.git
        printf "hi\n" > "$repo/a"
        git -C "$repo" add a
        git -C "$repo" commit -qm init
        jj --config user.name=T --config user.email=t@e.com git init --colocate "$repo" >/dev/null 2>&1
        jj --no-pager -R "$repo" config set --repo user.name T >/dev/null 2>&1
        jj --no-pager -R "$repo" config set --repo user.email t@e.com >/dev/null 2>&1
        jj --no-pager -R "$repo" bookmark create feat/jj-bash -r @ >/dev/null 2>&1
        printf "\n[branch \"feat/jj-bash\"]\n\tpr = 55\n" >> "$repo/.git/config"
        printf "dirty\n" >> "$repo/a"
        cd "$repo" || exit 1

        # 1. Undescribed dirty @ on GitHub colocated jj repo
        SOLARIZED_PROMPT_HYPERLINK=true _solarized_bash_prompt
        [ "${_HS_PS1_BRANCH:-}" = "feat/jj-bash" ] || fail="${fail}branch(${_HS_PS1_BRANCH:-}) "
        [ "${_HS_PS1_PR_NUM:-}" = "55" ] || fail="${fail}pr(${_HS_PS1_PR_NUM:-}) "
        [ "${_HS_PS1_PR_URL:-}" = "https://github.com/lock14/demo/pull/55" ] || fail="${fail}url(${_HS_PS1_PR_URL:-}) "
        [ -n "${_HS_PS1_JJ_CHG:-}" ] || fail="${fail}cid_missing "
        [[ "$PS1" == *"${gh_icon}${crow}"*"_HS_PS1_JJ_CHG"* && "$PS1" != *"_HS_PS1_JJ_PFX"* && "$PS1" != *"_HS_PS1_JJ_REST"* ]] || fail="${fail}cid_uniform($PS1) "
        [[ "$PS1" == *"${gh_icon}${crow}"* ]] || fail="${fail}gh_crow "
        [[ "$PS1" == *"!1"* && "$PS1" == *"?"* ]] || fail="${fail}dirty_undesc "

        # 2. Described dirty @ drops ?
        jj --no-pager -R "$repo" describe -m "wip" >/dev/null 2>&1
        _solarized_bash_prompt
        [[ "$PS1" == *"!1"* && "$PS1" != *"?"* ]] || fail="${fail}desc_q "

        # 3a. Clean empty undescribed @ above feat/jj-bash -> NO ⇡
        jj --no-pager -R "$repo" new >/dev/null 2>&1
        _solarized_bash_prompt
        [[ "$PS1" != *"$ahead"* ]] || fail="${fail}empty_ahead($PS1) "

        # 3b. Two described commits below empty @ -> ⇡2
        jj --no-pager -R "$repo" describe -m "c1" >/dev/null 2>&1
        jj --no-pager -R "$repo" new -m "c2" >/dev/null 2>&1
        jj --no-pager -R "$repo" new >/dev/null 2>&1
        _solarized_bash_prompt
        [[ "$PS1" == *"${ahead}"*"2"* ]] || fail="${fail}ahead2 "

        # 4. TERM=linux ASCII fallback: jj +2, no crow, no ⇡
        TERM=linux _solarized_bash_prompt
        [ "${_HS_PS1_BRANCH:-}" = "feat/jj-bash" ] || fail="${fail}linux_branch(${_HS_PS1_BRANCH:-}) "
        [[ "$PS1" == *"jj "* && "$PS1" == *"\\[\\e[90m\\]+\\[\\e[32m\\]2"* ]] || fail="${fail}linux_ascii($PS1) "
        [[ "$PS1" != *"$crow"* && "$PS1" != *"$ahead"* ]] || fail="${fail}linux_pua "

        # 5. Shared-commit workspace isolation
        ws2="$B_JJ_DIR/agent-1"
        jj --no-pager -R "$repo" workspace add --name agent-1 "$ws2" >/dev/null 2>&1
        cid=$(jj --no-pager -R "$repo" log --no-graph -r "@" -T "change_id.short()")
        jj --no-pager -R "$ws2" edit "$cid" >/dev/null 2>&1
        _solarized_bash_prompt
        [ -z "${_HS_PS1_JJ_WS:-}" ] || fail="${fail}default_leaked_ws(${_HS_PS1_JJ_WS:-}) "
        cd "$ws2" || exit 1
        _solarized_bash_prompt
        [ "${_HS_PS1_JJ_WS:-}" = "agent-1" ] || fail="${fail}ws2_missing_ws(${_HS_PS1_JJ_WS:-}) "

        # 6. Local-only jj repo: crow present, no generic git host icon
        local_repo="$B_JJ_DIR/local"
        jj --config user.name=T --config user.email=t@e.com git init --colocate "$local_repo" >/dev/null 2>&1
        cd "$local_repo" || exit 1
        _solarized_bash_prompt
        [[ "$PS1" == *"$crow"* && "$PS1" != *"$git_host_icon"* ]] || fail="${fail}local_crow_only "

        printf "%s" "${fail:-OK}"
    ' </dev/null 2>/dev/null || true)"
    rm -rf "$bash_jj_dir"
    if [ "$bash_jj_out" = "OK" ]; then
        pass "Bash prompt renders jj-native crow prompt (change-first, uniform state color, ⇡N, ?, TERM=linux fallback, ws isolation, local crow-only)"
    else
        fail "Bash jj prompt" "Output: $bash_jj_out"
    fi
else
    skip "Bash jj prompt" "jj not installed" "jj"
fi

test_summary
