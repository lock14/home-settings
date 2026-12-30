#!/usr/bin/env zsh
# Test suite for zsh dotfiles (dotfiles/.aliases, dotfiles/.zsh-functions, dotfiles/.zshenv-addendum, dotfiles/.zshrc-addendum)

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
. "$SCRIPT_DIR/tests/test-helper.sh"

echo "========================================"
echo "Running Zsh Configuration Tests"
echo "========================================"

run_zsh_subtest() {
    local fn_name="$1"
    local pass_prefix="${2:-}"
    local fail_prefix="${3:-}"
    local sub_out sub_rc=0
    sub_out="$(mktemp)"
    ( "$fn_name" ) > "$sub_out" || sub_rc=$?
    parse_subshell_results "$pass_prefix" "$fail_prefix" < "$sub_out"
    rm -f "$sub_out"
    if [ "$sub_rc" -ne 0 ]; then
        fail "$fn_name subshell execution" "Subshell '$fn_name' exited unexpectedly with status $sub_rc"
    fi
}

# Test 1: Syntax check with zsh -n
echo "\n[1/5] Checking Zsh file syntax with 'zsh -n'..."
for f in "$SCRIPT_DIR/dotfiles/.aliases" "$SCRIPT_DIR/dotfiles/.zsh-functions" "$SCRIPT_DIR/dotfiles/.zshenv-addendum" "$SCRIPT_DIR/dotfiles/.zshrc-addendum" "$SCRIPT_DIR/dotfiles/.zsh-completions" "$SCRIPT_DIR/dotfiles/.p10k.zsh" "$SCRIPT_DIR"/dotfiles/.config/shell/*.zsh "$SCRIPT_DIR"/dotfiles/.config/shell/*.sh; do
    if [ -f "$f" ]; then
        if zsh -n "$f"; then
            pass "Syntax valid: $(basename "$f")"
        else
            fail "Syntax check failed: $(basename "$f")" "zsh -n returned non-zero"
        fi
    fi
done

# Test 2: Source .aliases and verify aliases
echo "\n[2/5] Testing dotfiles/.aliases..."
test_aliases() {
    setopt aliases
    source "$SCRIPT_DIR/dotfiles/.aliases"

    local expected_aliases=(gcommit gamend gpush gpushf gpull gup gprune gpurge guser-branch tf ide2 ide3 idek qide quit ds update vi ls ll la l)
    if command -v eza >/dev/null 2>&1; then
        expected_aliases+=(e el elm et elt elx)
    else
        echo "SKIP:eza aliases (e, el, elm, et, elt, elx)|eza not installed|eza"
    fi

    if command -v bat >/dev/null 2>&1 || command -v batcat >/dev/null 2>&1; then
        expected_aliases+=(b)
    else
        echo "SKIP:bat alias (b)|bat/batcat not installed|bat"
    fi

    for expected_alias in "${expected_aliases[@]}"; do
        if alias "$expected_alias" >/dev/null 2>&1; then
            echo "PASS:$expected_alias"
        else
            echo "FAIL:$expected_alias:alias not found"
        fi
    done

    if [ "$(alias gpush)" = "gpush='git push -u origin HEAD'" ] && [ "$(alias gpushf)" = "gpushf='git push -u --force-with-lease origin HEAD'" ]; then
        echo "PASS:gpush and gpushf configured with -u upstream tracking"
    else
        echo "FAIL:gpush:Expected gpush='git push -u origin HEAD' and gpushf='git push -u --force-with-lease origin HEAD', got $(alias gpush 2>/dev/null || echo none) / $(alias gpushf 2>/dev/null || echo none)"
    fi

    if [ "$(alias gup)" = "gup='git pull --rebase --autostash --prune'" ]; then
        echo "PASS:gup configured as 'git pull --rebase --autostash --prune'"
    else
        echo "FAIL:gup:Expected gup='git pull --rebase --autostash --prune', got $(alias gup 2>/dev/null || echo none)"
    fi

    local retired_aliases=(gfetch tealdeer go-lint go-testall go-buildall yaml-lint)
    for retired in "${retired_aliases[@]}"; do
        if alias "$retired" >/dev/null 2>&1; then
            echo "FAIL:$retired:$retired should not be aliased"
        fi
    done

    if alias cat >/dev/null 2>&1; then
        echo "FAIL:cat:cat should not be aliased (should use coreutils cat)"
    else
        echo "PASS:cat is not aliased (coreutils cat)"
    fi
}

run_zsh_subtest test_aliases "Alias defined: " "Alias missing: "

# Test 3: Source zsh-functions and verify functions
echo "\n[3/5] Testing dotfiles/.zsh-functions..."
test_functions() {
    source "$SCRIPT_DIR/dotfiles/.aliases"
    source "$SCRIPT_DIR/dotfiles/.zsh-functions"

    for expected_func in v icd fs gsync; do
        if typeset -f "$expected_func" >/dev/null 2>&1; then
            echo "PASS:Function defined: $expected_func"
        else
            echo "FAIL:Function missing: $expected_func:function not found"
        fi
    done

    # Test v() RPC routing with a live Neovim server socket (including subdirectory relative paths and stale socket cleanup)
    if command -v nvim >/dev/null 2>&1; then
        local test_sock="/tmp/nvim-ide-zsh-test-$$.sock"
        rm -f "$test_sock"
        (cd "$SCRIPT_DIR" && exec nvim --clean --headless --listen "$test_sock" </dev/null >/dev/null 2>&1) &
        local nvim_pid=$!
        if wait_for_nvim_socket "$test_sock" 30; then
            local zsh_ver_out
            zsh_ver_out="$(TMUX="" NVIM_IDE_SOCKET="$test_sock" v --version 2>/dev/null | head -n 1 || true)"
            local zsh_stale_srv="/tmp/nvim-ide-zsh-stale-srv-$$"
            mkdir -p "$zsh_stale_srv"
            run_with_timeout 5 nvim --headless --server "$test_sock" --remote-expr "luaeval('(function() vim.fn.chdir(\"$zsh_stale_srv\"); vim.env.PWD = \"$SCRIPT_DIR\" end)()')" </dev/null >/dev/null 2>&1 || true
            rmdir "$zsh_stale_srv" 2>/dev/null || true
            (cd "$SCRIPT_DIR/setup/modules" && TMUX="" NVIM_IDE_SOCKET="$test_sock" v +2 "00-packages.sh" >/dev/null 2>&1) || true
            local remote_state
            remote_state="$(run_with_timeout 5 nvim --headless --server "$test_sock" --remote-expr 'expand("%:p") . "|" . line(".") . "|" . luaeval("(vim.uv or vim.loop).cwd() or \"nil\"")' </dev/null 2>/dev/null || true)"
            kill "$nvim_pid" 2>/dev/null || true
            wait "$nvim_pid" 2>/dev/null || true
            rm -f "$test_sock"
            if [ "$remote_state" = "$SCRIPT_DIR/setup/modules/00-packages.sh|2|$SCRIPT_DIR" ] && [[ "$zsh_ver_out" == NVIM* ]]; then
                echo "PASS:v() heals stale server CWD and resolves subdirectory relative paths and +line arguments accurately over RPC, and passes --version to local nvim"
            else
                echo "FAIL:v() RPC routing:Expected '$SCRIPT_DIR/setup/modules/00-packages.sh|2|$SCRIPT_DIR' and NVIM version, got state='$remote_state' ver='$zsh_ver_out'"
            fi
        else
            kill "$nvim_pid" 2>/dev/null || true
            wait "$nvim_pid" 2>/dev/null || true
            rm -f "$test_sock"
        fi

        if command -v python3 >/dev/null 2>&1; then
            local stale_sock="/tmp/nvim-ide-stale-$$.sock"
            python3 -c "import socket, os; s=socket.socket(socket.AF_UNIX, socket.SOCK_STREAM); s.bind('$stale_sock'); s.close()" 2>/dev/null || true
            if [ -S "$stale_sock" ]; then
                TMUX="" NVIM_IDE_SOCKET="$stale_sock" v --version >/dev/null 2>&1 || true
                if [ ! -e "$stale_sock" ]; then
                    echo "PASS:v() detects and cleans up stale NVIM_IDE_SOCKET before falling back to local nvim"
                else
                    rm -f "$stale_sock"
                    echo "FAIL:v() stale socket cleanup:Stale socket '$stale_sock' was not removed"
                fi
            fi
        fi

        if command -v tmux >/dev/null 2>&1; then
            local multisess_dir
            multisess_dir="$(mktemp -d /tmp/hs-ms.XXXXXX)"
            multisess_dir="$(cd -P "$multisess_dir" && pwd -P)"
            local bg_nvim_sock="$multisess_dir/bg-nvim.sock"
            (cd "$SCRIPT_DIR" && exec nvim --clean --headless --listen "$bg_nvim_sock" </dev/null >/dev/null 2>&1) &
            local bg_nvim_pid=$!
            wait_for_nvim_socket "$bg_nvim_sock" 30 || true
            TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="" TMUX_PANE="" tmux -f /dev/null new-session -d -s bg_sess -c "$SCRIPT_DIR" "sleep 120"
            local bg_pane
            bg_pane="$(TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="" TMUX_PANE="" tmux list-panes -t '=bg_sess:' -F '#{pane_id}' | head -n 1)"
            TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="" TMUX_PANE="" tmux set-option -t '=bg_sess:' @ide_socket "$bg_nvim_sock"
            TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="" TMUX_PANE="" tmux set-option -t '=bg_sess:' @ide_initial_root "$SCRIPT_DIR/setup/modules"
            TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="" TMUX_PANE="" tmux new-session -d -s fg_sess -c "/tmp" "sleep 120"
            TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="" TMUX_PANE="" tmux set-option -t '=fg_sess:' @ide_socket "$multisess_dir/wrong-fg.sock"
            TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="" TMUX_PANE="" tmux set-option -t '=fg_sess:' @ide_initial_root "/tmp"
            local tmux_env
            tmux_env="$(TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="" TMUX_PANE="" tmux display-message -p -t '=bg_sess:' '#{socket_path},#{pid},0')"
            (cd "$SCRIPT_DIR/setup/modules" && TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="$tmux_env" TMUX_PANE="$bg_pane" NVIM_IDE_SOCKET="" IDE_SESSION="" v +3 "10-dotfiles.sh" >/dev/null 2>&1) || true
            local bg_remote_state
            bg_remote_state="$(run_with_timeout 5 nvim --headless --server "$bg_nvim_sock" --remote-expr 'expand("%:p") . "|" . line(".")' </dev/null 2>/dev/null || true)"
            local ext_check_file="$multisess_dir/ext-check.txt"
            printf 'before_edit\n' > "$ext_check_file"
            python3 -c 'import os, sys, time; t = time.time() - 10; os.utime(sys.argv[1], (t, t))' "$ext_check_file"
            (cd "$multisess_dir" && TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="$tmux_env" TMUX_PANE="$bg_pane" NVIM_IDE_SOCKET="" IDE_SESSION="" v "$ext_check_file" >/dev/null 2>&1) || true
            printf 'after_edit\n' > "$ext_check_file"
            (cd "$multisess_dir" && TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="$tmux_env" TMUX_PANE="$bg_pane" NVIM_IDE_SOCKET="" IDE_SESSION="" v >/dev/null 2>&1) || true
            local bg_checktime_line
            bg_checktime_line="$(run_with_timeout 5 nvim --headless --server "$bg_nvim_sock" --remote-expr 'getline(1)' </dev/null 2>/dev/null || true)"
            local icd_reset_pwd
            icd_reset_pwd="$(cd "$SCRIPT_DIR" && TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="$tmux_env" TMUX_PANE="$bg_pane" IDE_INITIAL_ROOT="" IDE_SESSION="" icd --reset >/dev/null 2>&1 && pwd || true)"
            local sid_reset_pwd
            sid_reset_pwd="$(cd "$SCRIPT_DIR" && TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="${tmux_env%,0},\$0" TMUX_PANE="" IDE_INITIAL_ROOT="" IDE_SESSION="" icd --reset >/dev/null 2>&1 && pwd || true)"
            local bad_pid_target
            bad_pid_target="$(TMUX_TMPDIR="$multisess_dir" XDG_RUNTIME_DIR="$multisess_dir" TMUX="${tmux_env%%,*},999999,0" TMUX_PANE="$bg_pane" _ide_tmux_target || echo "rejected")"
            kill "$bg_nvim_pid" 2>/dev/null || true
            wait "$bg_nvim_pid" 2>/dev/null || true
            TMUX="" TMUX_PANE="" tmux -S "$multisess_dir/tmux-$(id -u)/default" kill-server >/dev/null 2>&1 || true
            rm -rf "$multisess_dir"
            if [ "$bg_remote_state" = "$SCRIPT_DIR/setup/modules/10-dotfiles.sh|3" ] && [ "$bg_checktime_line" = "after_edit" ] && [ "$icd_reset_pwd" = "$SCRIPT_DIR/setup/modules" ] && [ "$sid_reset_pwd" = "$SCRIPT_DIR/setup/modules" ] && [ "$bad_pid_target" = "rejected" ]; then
                echo "PASS:v() and icd() target caller TMUX_PANE or \$0 session ID, trigger checktime on external edits, and verify server PID in multi-session tmux"
            else
                echo "FAIL:v()/icd() multi-session targeting:Expected '$SCRIPT_DIR/setup/modules/10-dotfiles.sh|3', 'after_edit', '$SCRIPT_DIR/setup/modules', and 'rejected', got state='$bg_remote_state' checktime='$bg_checktime_line' pwd='$icd_reset_pwd' sid_pwd='$sid_reset_pwd' bad_pid='$bad_pid_target'"
            fi
        else
            echo "SKIP:v() and icd() multi-session tmux targeting|tmux not installed|tmux"
        fi
    else
        echo "SKIP:v() live Neovim RPC routing|nvim not installed|nvim"
    fi

    # Test fs execution with aliases active
    if command -v tree >/dev/null 2>&1 && (command -v fd >/dev/null 2>&1 || command -v fdfind >/dev/null 2>&1); then
        if (cd "$SCRIPT_DIR/dotfiles" && fs >/dev/null 2>&1); then
            echo "PASS:fs function runs cleanly on dotfiles directory"
        else
            echo "FAIL:fs execution:fs failed to list directory"
        fi
    else
        echo "SKIP:fs function execution|tree or fd/fdfind not installed|tree_fd"
    fi
}

run_zsh_subtest test_functions

# Test 4: Functional test of gsync & git aliases in a mock git repository
echo "\n[4/5] Testing git functions and aliases behavior..."
test_git_integration() {
    TEMP_DIR=$(mktemp -d)
    trap 'rm -rf "$TEMP_DIR"' EXIT

    cd "$TEMP_DIR"

    # Initialize a dummy remote repo
    mkdir remote.git && (cd remote.git && git init --bare -b main >/dev/null 2>&1)
    # Clone it to local
    git clone remote.git local >/dev/null 2>&1
    cd local
    git config user.email "test@example.com"
    git config user.name "Test User"
    git config commit.gpgsign false

    # Initial commit on main
    echo "initial" > file.txt
    git add file.txt && git commit -m "initial commit" >/dev/null 2>&1
    git push origin main >/dev/null 2>&1

    # Source functions and aliases
    setopt aliases
    source "$SCRIPT_DIR/dotfiles/.zsh-functions"
    source "$SCRIPT_DIR/dotfiles/.aliases"

    # Test gsync outside git repo
    (
        cd "$TEMP_DIR"
        out=$(gsync 2>&1 || true)
        if echo "$out" | grep -qi "error"; then
            echo "PASS:gsync fails gracefully when not in git repository"
        else
            echo "FAIL:gsync outside git repo:Expected error message, got: $out"
        fi
    )

    # Create a feature branch
    git checkout -b feature-1 >/dev/null 2>&1
    echo "feature update" >> file.txt
    git commit -am "feature work" >/dev/null 2>&1

    # Run gsync on feature branch
    if gsync >/dev/null 2>&1; then
        echo "PASS:gsync succeeds on feature branch with 'main'"
    else
        echo "FAIL:gsync execution:gsync failed on standard feature branch"
    fi

    # Verify branch is still feature-1
    current=$(git rev-parse --abbrev-ref HEAD)
    if [ "$current" = "feature-1" ]; then
        echo "PASS:gsync preserves current branch (feature-1)"
    else
        echo "FAIL:gsync branch preservation:Expected feature-1, got $current"
    fi

    # Test guser-branch alias
    eval "$(alias guser-branch | sed 's/^guser-branch=//' | sed "s/^'//" | sed "s/'$//")"
    renamed_branch=$(git rev-parse --abbrev-ref HEAD)
    if [ "$renamed_branch" = "$USER/feature-1" ]; then
        echo "PASS:guser-branch successfully renamed branch"
    else
        echo "FAIL:guser-branch:Expected $USER/feature-1, got $renamed_branch"
    fi

    # Test guser-branch idempotency (running again should not duplicate $USER/)
    eval "$(alias guser-branch | sed 's/^guser-branch=//' | sed "s/^'//" | sed "s/'$//")"
    renamed_branch_again=$(git rev-parse --abbrev-ref HEAD)
    if [ "$renamed_branch_again" = "$USER/feature-1" ]; then
        echo "PASS:guser-branch is idempotent"
    else
        echo "FAIL:guser-branch idempotency:Expected $USER/feature-1, got $renamed_branch_again"
    fi

    # Test guser-branch refusal on main
    git checkout main >/dev/null 2>&1
    eval "$(alias guser-branch | sed 's/^guser-branch=//' | sed "s/^'//" | sed "s/'$//")" >/dev/null 2>&1 || true
    if [ "$(git rev-parse --abbrev-ref HEAD)" = "main" ]; then
        echo "PASS:guser-branch safely refuses to rename main"
    else
        echo "FAIL:guser-branch on main:Renamed main to $(git rev-parse --abbrev-ref HEAD)"
    fi

    # Test gprune alias (safe prune: deletes merged branch, preserves unmerged branch)
    git branch test-to-delete >/dev/null 2>&1
    git checkout -b test-unmerged >/dev/null 2>&1
    echo "unmerged work" >> file.txt
    git commit -am "unmerged commit" >/dev/null 2>&1
    git checkout main >/dev/null 2>&1

    eval "$(alias gprune | sed 's/^gprune=//' | sed "s/^'//" | sed "s/'$//")" >/dev/null 2>&1
    if ! git show-ref --verify --quiet refs/heads/test-to-delete; then
        echo "PASS:gprune successfully pruned merged branch"
    else
        echo "FAIL:gprune:Merged branch test-to-delete was not pruned"
    fi
    if git show-ref --verify --quiet refs/heads/test-unmerged; then
        echo "PASS:gprune preserved unmerged branch"
    else
        echo "FAIL:gprune:Unmerged branch test-unmerged was unexpectedly deleted"
    fi

    # Test gpurge alias (nuclear prune: deletes unmerged branch too)
    eval "$(alias gpurge | sed 's/^gpurge=//' | sed "s/^'//" | sed "s/'$//")" >/dev/null 2>&1
    if ! git show-ref --verify --quiet refs/heads/test-unmerged; then
        echo "PASS:gpurge successfully pruned unmerged branch"
    else
        echo "FAIL:gpurge:Branch test-unmerged was not pruned by gpurge"
    fi
}

run_zsh_subtest test_git_integration

# Test 5: Test zshrc-addendum sourcing
echo "\n[5/5] Testing dotfiles/.zshrc-addendum..."
test_addendum() {
    TEMP_HOME=$(mktemp -d)
    TEMP_HOME="$(cd -P "$TEMP_HOME" && pwd -P)"
    trap 'rm -rf "$TEMP_HOME"' EXIT

    export HOME="$TEMP_HOME"
    export _ZO_DATA_DIR="$TEMP_HOME/zoxide"
    cp "$SCRIPT_DIR/dotfiles/.aliases" "$HOME/.aliases"
    cp "$SCRIPT_DIR/dotfiles/.zsh-functions" "$HOME/.zsh-functions"
    cp "$SCRIPT_DIR/dotfiles/.p10k.zsh" "$HOME/.p10k.zsh"

    _source_zshrc_addendum() {
        source "$SCRIPT_DIR/dotfiles/.zshrc-addendum"
    }
    _source_zshrc_addendum

    if [ "${ZSH_AUTOSUGGEST_HIGHLIGHT_STYLE:-}" = "fg=#586E75" ]; then
        echo "PASS:ZSH_AUTOSUGGEST_HIGHLIGHT_STYLE set correctly"
    else
        echo "FAIL:ZSH_AUTOSUGGEST_HIGHLIGHT_STYLE:Expected 'fg=#586E75', got '${ZSH_AUTOSUGGEST_HIGHLIGHT_STYLE:-}'"
    fi

    if [ "${ZSH_HIGHLIGHT_STYLES[command]:-}" = "fg=#859900" ] && [ "${ZSH_HIGHLIGHT_STYLES[builtin]:-}" = "fg=#859900" ] && [ "${ZSH_HIGHLIGHT_STYLES[function]:-}" = "fg=#859900" ]; then
        echo "PASS:ZSH_HIGHLIGHT_STYLES command, builtin, and function configured with unbolded Solarized Green"
    else
        echo "FAIL:ZSH_HIGHLIGHT_STYLES command:Expected 'fg=#859900', got '${ZSH_HIGHLIGHT_STYLES[command]:-}'"
    fi

    if [ "${ZSH_HIGHLIGHT_STYLES[reserved-word]:-}" = "fg=#B58900" ]; then
        echo "PASS:ZSH_HIGHLIGHT_STYLES reserved-word configured with Solarized Yellow for control flow"
    else
        echo "FAIL:ZSH_HIGHLIGHT_STYLES reserved-word:Expected 'fg=#B58900', got '${ZSH_HIGHLIGHT_STYLES[reserved-word]:-}'"
    fi

    if [ "${ZSH_HIGHLIGHT_STYLES[command-substitution]:-}" = "fg=#839496" ] && \
       [ "${ZSH_HIGHLIGHT_STYLES[command-substitution-quoted]:-}" = "fg=#839496" ] && \
       [ "${ZSH_HIGHLIGHT_STYLES[command-substitution-delimiter]:-}" = "fg=#839496" ] && \
       [ "${ZSH_HIGHLIGHT_STYLES[process-substitution]:-}" = "fg=#839496" ] && \
       [ "${ZSH_HIGHLIGHT_STYLES[back-quoted-argument]:-}" = "fg=#839496" ]; then
        echo "PASS:ZSH_HIGHLIGHT_STYLES command/process/backtick substitutions and delimiters configured with calm Solarized Base0"
    else
        echo "FAIL:ZSH_HIGHLIGHT_STYLES command-substitution:Expected 'fg=#839496', got '${ZSH_HIGHLIGHT_STYLES[command-substitution]:-}'"
    fi

    if [ "${ZSH_HIGHLIGHT_STYLES[single-hyphen-option]:-}" = "fg=#839496" ]; then
        echo "PASS:ZSH_HIGHLIGHT_STYLES options configured with Solarized Base0"
    else
        echo "FAIL:ZSH_HIGHLIGHT_STYLES options:Expected 'fg=#839496', got '${ZSH_HIGHLIGHT_STYLES[single-hyphen-option]:-}'"
    fi

    if [ "${ZSH_HIGHLIGHT_STYLES[assign]:-}" = "fg=#839496" ]; then
        echo "PASS:ZSH_HIGHLIGHT_STYLES assignments configured with Solarized Base0"
    else
        echo "FAIL:ZSH_HIGHLIGHT_STYLES assign:Expected 'fg=#839496', got '${ZSH_HIGHLIGHT_STYLES[assign]:-}'"
    fi

    if [ "${ZSH_HIGHLIGHT_STYLES[commandseparator]:-}" = "fg=#839496" ] && [ "${ZSH_HIGHLIGHT_STYLES[redirection]:-}" = "fg=#839496" ]; then
        echo "PASS:ZSH_HIGHLIGHT_STYLES operators and redirections configured with Solarized Base0"
    else
        echo "FAIL:ZSH_HIGHLIGHT_STYLES operators:Expected 'fg=#839496', got separator='${ZSH_HIGHLIGHT_STYLES[commandseparator]:-}', redir='${ZSH_HIGHLIGHT_STYLES[redirection]:-}'"
    fi

    if [ "${ZSH_HIGHLIGHT_STYLES[path]:-}" = "fg=#268BD2" ]; then
        echo "PASS:ZSH_HIGHLIGHT_STYLES path configured cleanly with Solarized Blue matching dircolors/eza without underline"
    else
        echo "FAIL:ZSH_HIGHLIGHT_STYLES path:Expected 'fg=#268BD2', got '${ZSH_HIGHLIGHT_STYLES[path]:-}'"
    fi

    if [ "${ZSH_HIGHLIGHT_STYLES[unknown-token]:-}" = "fg=#DC322F" ]; then
        echo "PASS:ZSH_HIGHLIGHT_STYLES unknown-token configured with unbolded Solarized Red"
    else
        echo "FAIL:ZSH_HIGHLIGHT_STYLES unknown-token:Expected 'fg=#DC322F', got '${ZSH_HIGHLIGHT_STYLES[unknown-token]:-}'"
    fi

    if [ "${POWERLEVEL9K_DIR_ANCHOR_BOLD:-}" = "false" ]; then
        echo "PASS:p10k directory anchor bold styling disabled (zero-jitter typography)"
    else
        echo "FAIL:p10k DIR_ANCHOR_BOLD:Expected 'false', got '${POWERLEVEL9K_DIR_ANCHOR_BOLD:-}'"
    fi

    if [ "${POWERLEVEL9K_OS_ICON_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_OS_ICON_FOREGROUND:-}" = "#839496" ]; then
        echo "PASS:p10k OS icon configured with Base02 background and Base0 standard foreground"
    else
        echo "FAIL:p10k OS_ICON colors:Expected bg='#073642' fg='#839496', got bg='${POWERLEVEL9K_OS_ICON_BACKGROUND:-}' fg='${POWERLEVEL9K_OS_ICON_FOREGROUND:-}'"
    fi

    if [ "${POWERLEVEL9K_VCS_CLEAN_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_VCS_CLEAN_FOREGROUND:-}" = "#859900" ] && \
       [ "${POWERLEVEL9K_VCS_UNTRACKED_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_VCS_UNTRACKED_FOREGROUND:-}" = "#B58900" ] && \
       [ "${POWERLEVEL9K_VCS_MODIFIED_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_VCS_MODIFIED_FOREGROUND:-}" = "#B58900" ]; then
        echo "PASS:p10k VCS configured with Base02 background and semantic foregrounds"
    else
        echo "FAIL:p10k VCS colors:Expected Base02 background with Green clean and Yellow dirty foregrounds"
    fi

    if [[ "${POWERLEVEL9K_MULTILINE_FIRST_PROMPT_PREFIX:-}" == *"#586E75"* ]]; then
        echo "PASS:p10k multiline ornaments configured with authentic Solarized Base01 (#586E75)"
    else
        echo "FAIL:p10k multiline ornaments:Expected Solarized Base01, got '${POWERLEVEL9K_MULTILINE_FIRST_PROMPT_PREFIX:-}'"
    fi

    if ! [[ "${POWERLEVEL9K_LEFT_PROMPT_ELEMENTS[*]:-}" == *"prompt_char"* ]]; then
        echo "PASS:p10k prompt_char disabled in favor of clean multiline prefix"
    else
        echo "FAIL:p10k prompt_char:Expected prompt_char to be disabled in POWERLEVEL9K_LEFT_PROMPT_ELEMENTS"
    fi

    if [ "${POWERLEVEL9K_DIR_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_DIR_FOREGROUND:-}" = "#268BD2" ] && \
       [ "${POWERLEVEL9K_DIR_SHORTENED_FOREGROUND:-}" = "#268BD2" ] && [ "${POWERLEVEL9K_DIR_ANCHOR_FOREGROUND:-}" = "#268BD2" ]; then
        echo "PASS:p10k directory configured with Base02 background and Solarized Blue foregrounds"
    else
        echo "FAIL:p10k DIR colors:Expected bg='#073642' fg='#268BD2'"
    fi

    if [[ "${POWERLEVEL9K_LEFT_SUBSEGMENT_SEPARATOR:-}" == *"#657B83"* ]] && \
       [[ "${POWERLEVEL9K_LEFT_SUBSEGMENT_SEPARATOR:-}" == *"\uE0B1"* ]] && \
       [[ "${POWERLEVEL9K_RIGHT_SUBSEGMENT_SEPARATOR:-}" == *"#657B83"* ]] && \
       [[ "${POWERLEVEL9K_RIGHT_SUBSEGMENT_SEPARATOR:-}" == *"\uE0B3"* ]] && \
       [ "${POWERLEVEL9K_LEFT_PROMPT_LAST_SEGMENT_END_SYMBOL:-}" = '\uE0B0' ] && \
       [ "${POWERLEVEL9K_RIGHT_PROMPT_FIRST_SEGMENT_START_SYMBOL:-}" = '\uE0B2' ] && \
       [ "${POWERLEVEL9K_STATUS_OK_VISUAL_IDENTIFIER_EXPANSION:-}" = "✔" ] && \
       [ "${POWERLEVEL9K_STATUS_ERROR_VISUAL_IDENTIFIER_EXPANSION:-}" = "✘" ]; then
        echo "PASS:p10k Base00 thin chevron separators (\uE0B1/\uE0B3) and solid wedge caps (\uE0B0/\uE0B2) configured on Base02 shelf"
    else
        echo "FAIL:p10k separators:Expected Base00 thin chevrons (\uE0B1 left, \uE0B3 right) and solid wedge caps (\uE0B0/\uE0B2) on Base02 shelf"
    fi

    if [ "${ZLE_RPROMPT_INDENT:-}" = "0" ]; then
        echo "PASS:ZLE_RPROMPT_INDENT=0 (right prompt flush with screen edge, zero gap)"
    else
        echo "FAIL:ZLE_RPROMPT_INDENT:Expected '0', got '${ZLE_RPROMPT_INDENT:-unset}'"
    fi

    if [[ ! -o flowcontrol ]]; then
        echo "PASS:NO_FLOW_CONTROL enabled (Ctrl+s unlocked for interactive shell and child TUIs)"
    else
        echo "FAIL:NO_FLOW_CONTROL:Expected flowcontrol option to be disabled"
    fi

    local zsh_word_binds
    zsh_word_binds="$(HOME="$HOME" _ZO_DATA_DIR="$_ZO_DATA_DIR" zsh -f -i -c "source '$SCRIPT_DIR/dotfiles/.zshrc-addendum' >/dev/null 2>&1; bindkey -M emacs '^[[1;3D'; bindkey -M emacs '^[[1;3C'; bindkey -M viins '^[[1;3D'; bindkey -M viins '^[[1;3C'" </dev/null 2>/dev/null || true)"
    if [[ "$zsh_word_binds" == *"backward-word"* ]] && [[ "$zsh_word_binds" == *"forward-word"* ]]; then
        echo "PASS:Interactive Zsh binds Alt+Left/Right (^[[1;3D / ^[[1;3C) to backward-word and forward-word across emacs and viins keymaps"
    else
        echo "FAIL:Zsh Alt+Arrow word navigation:Expected backward-word and forward-word bindings, got '$zsh_word_binds'"
    fi

    if [ "${POWERLEVEL9K_DIR_HYPERLINK:-}" = "false" ]; then
        echo "PASS:p10k directory OSC 8 hyperlinks disabled for clean text selection"
    else
        echo "FAIL:p10k DIR_HYPERLINK:Expected 'false', got '${POWERLEVEL9K_DIR_HYPERLINK:-}'"
    fi

    if [[ "${POWERLEVEL9K_RIGHT_PROMPT_ELEMENTS[*]:-}" == *"go_version"* ]] && \
       [[ "${POWERLEVEL9K_RIGHT_PROMPT_ELEMENTS[*]:-}" == *"node_version"* ]] && \
       [[ "${POWERLEVEL9K_RIGHT_PROMPT_ELEMENTS[*]:-}" == *"rust_version"* ]] && \
       [[ "${POWERLEVEL9K_RIGHT_PROMPT_ELEMENTS[*]:-}" == *"java_version"* ]] && \
       [[ "${POWERLEVEL9K_RIGHT_PROMPT_ELEMENTS[*]:-}" == *"package"* ]] && \
       [[ "${POWERLEVEL9K_RIGHT_PROMPT_ELEMENTS[*]:-}" == *"terraform_version"* ]]; then
        echo "PASS:p10k right prompt elements includes language toolchains, package, and terraform"
    else
        echo "FAIL:p10k RIGHT_PROMPT_ELEMENTS:Expected toolchain versions enabled in POWERLEVEL9K_RIGHT_PROMPT_ELEMENTS"
    fi

    if [ "${POWERLEVEL9K_GO_VERSION_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_GO_VERSION_FOREGROUND:-}" = "#2AA198" ] && \
       [ "${POWERLEVEL9K_NODE_VERSION_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_NODE_VERSION_FOREGROUND:-}" = "#859900" ] && \
       [ "${POWERLEVEL9K_RUST_VERSION_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_RUST_VERSION_FOREGROUND:-}" = "#CB4B16" ] && \
       [ "${POWERLEVEL9K_JAVA_VERSION_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_JAVA_VERSION_FOREGROUND:-}" = "#CB4B16" ] && \
       [ "${POWERLEVEL9K_PACKAGE_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_PACKAGE_FOREGROUND:-}" = "#93A1A1" ] && \
       [ "${POWERLEVEL9K_TERRAFORM_VERSION_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_TERRAFORM_VERSION_FOREGROUND:-}" = "#6C71C4" ] && \
       [ "${POWERLEVEL9K_SCALAENV_FOREGROUND:-}" = "#DC322F" ] && \
       [ "${POWERLEVEL9K_RBENV_FOREGROUND:-}" = "#DC322F" ] && [ "${POWERLEVEL9K_RVM_FOREGROUND:-}" = "#DC322F" ]; then
        echo "PASS:p10k toolchain versions unified on Base02 background with semantic foregrounds"
    else
        echo "FAIL:p10k toolchain version colors:Expected Base02 background with semantic foregrounds"
    fi

    if [ "${POWERLEVEL9K_MODE:-}" = "nerdfont-v3" ] && \
       [ "${POWERLEVEL9K_GO_ICON:-}" = $'\uE627' ] && \
       [ "${POWERLEVEL9K_TERRAFORM_ICON:-}" = $'\uF1BB' ] && \
       [ "${POWERLEVEL9K_NODE_ICON:-}" = $'\uE718' ] && \
       [ "${POWERLEVEL9K_RUBY_ICON:-}" = $'\uE791' ] && \
       [ "${POWERLEVEL9K_JAVA_ICON:-}" = $'\uF0F4' ]; then
        echo "PASS:p10k configured with POWERLEVEL9K_MODE=nerdfont-v3 and MesloLGS Nerd Font icons (solid Go gopher, Terraform, Node hexagon, Ruby gem, solid Java mug)"
    else
        echo "FAIL:p10k MesloLGS Nerd Font icons:Expected POWERLEVEL9K_MODE=nerdfont-v3 and glyphs for Go, Terraform, Node, Ruby, and Java"
    fi

    if [ "${POWERLEVEL9K_KUBECONTEXT_DEFAULT_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_KUBECONTEXT_DEFAULT_FOREGROUND:-}" = "#268BD2" ] && \
       [ "${POWERLEVEL9K_AWS_DEFAULT_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_AWS_DEFAULT_FOREGROUND:-}" = "#CB4B16" ] && \
       [ "${POWERLEVEL9K_AZURE_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_AZURE_FOREGROUND:-}" = "#268BD2" ] && \
       [ "${POWERLEVEL9K_GCLOUD_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_GCLOUD_FOREGROUND:-}" = "#268BD2" ] && \
       [ "${POWERLEVEL9K_GOOGLE_APP_CRED_DEFAULT_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_GOOGLE_APP_CRED_DEFAULT_FOREGROUND:-}" = "#268BD2" ] && \
       [ "${POWERLEVEL9K_TERRAFORM_OTHER_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_TERRAFORM_OTHER_FOREGROUND:-}" = "#6C71C4" ]; then
        echo "PASS:p10k cloud provider segments unified on Base02 background with semantic foregrounds"
    else
        echo "FAIL:p10k cloud provider segment colors:Expected Base02 background with semantic foregrounds"
    fi

    if [ "${POWERLEVEL9K_STATUS_OK_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_STATUS_OK_FOREGROUND:-}" = "#859900" ] && \
       [ "${POWERLEVEL9K_STATUS_ERROR_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_STATUS_ERROR_FOREGROUND:-}" = "#DC322F" ] && \
       [ "${POWERLEVEL9K_COMMAND_EXECUTION_TIME_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_COMMAND_EXECUTION_TIME_FOREGROUND:-}" = "#B58900" ] && \
       [ "${POWERLEVEL9K_BACKGROUND_JOBS_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_BACKGROUND_JOBS_FOREGROUND:-}" = "#2AA198" ] && \
       [ "${POWERLEVEL9K_CONTEXT_ROOT_BACKGROUND:-}" = "#073642" ] && [ "${POWERLEVEL9K_CONTEXT_ROOT_FOREGROUND:-}" = "#DC322F" ]; then
        echo "PASS:p10k status, execution time, background jobs, and context unified on Base02 background with semantic foregrounds"
    else
        echo "FAIL:p10k right status colors:Expected Base02 background with semantic foregrounds"
    fi

    if [ "${ZSH_HIGHLIGHT_STYLES[numeric-fd]:-}" = "fg=#D33682" ]; then
        echo "PASS:ZSH_HIGHLIGHT_STYLES numeric-fd configured with Solarized Magenta"
    else
        echo "FAIL:ZSH_HIGHLIGHT_STYLES numeric-fd:Expected 'fg=#D33682', got '${ZSH_HIGHLIGHT_STYLES[numeric-fd]:-}'"
    fi

    if [ "${ZSH_HIGHLIGHT_STYLES[arithmetic-expansion]:-}" = "fg=#D33682" ]; then
        echo "PASS:ZSH_HIGHLIGHT_STYLES arithmetic-expansion configured with Solarized Magenta"
    else
        echo "FAIL:ZSH_HIGHLIGHT_STYLES arithmetic-expansion:Expected 'fg=#D33682', got '${ZSH_HIGHLIGHT_STYLES[arithmetic-expansion]:-}'"
    fi

    if [[ "${ZSH_HIGHLIGHT_HIGHLIGHTERS[*]:-}" == *"regexp"* ]]; then
        echo "PASS:ZSH_HIGHLIGHT_HIGHLIGHTERS includes regexp highlighter for numbers"
    else
        echo "PASS:ZSH_HIGHLIGHT_HIGHLIGHTERS fallback without PCRE"
    fi

    if [[ "${zle_highlight[*]:-}" == *"region:bg=#073642"* ]]; then
        echo "PASS:zle_highlight configured with Solarized Base02 selection"
    else
        echo "FAIL:zle_highlight:Expected region:bg=#073642, got '${zle_highlight[*]:-}'"
    fi

    if typeset -f gsync >/dev/null 2>&1; then
        echo "PASS:zshrc-addendum sourced .zsh-functions"
    else
        echo "FAIL:zshrc-addendum sourcing:.zsh-functions was not sourced"
    fi

    # Verify .zshrc-addendum fzf < 0.48.0 fallback discovery across ~/.fzf/shell and standard distro/Homebrew paths
    local mock_legacy_fzf_dir="$TEMP_HOME/mock-legacy-fzf"
    mkdir -p "$mock_legacy_fzf_dir" "$TEMP_HOME/.fzf/shell"
    printf '#!/usr/bin/env bash\nexit 1\n' > "$mock_legacy_fzf_dir/fzf"
    chmod +x "$mock_legacy_fzf_dir/fzf"
    printf 'export _HS_LEGACY_FZF_KEYS_LOADED=1\n' > "$TEMP_HOME/.fzf/shell/key-bindings.zsh"
    printf 'export _HS_LEGACY_FZF_COMP_LOADED=1\n' > "$TEMP_HOME/.fzf/shell/completion.zsh"
    local legacy_fzf_out=""
    local legacy_zsh_bin
    legacy_zsh_bin="$(_hs_find_bin zsh)"
    [ -z "$legacy_zsh_bin" ] && legacy_zsh_bin="zsh"
    legacy_fzf_out="$(
        HOME="$TEMP_HOME" ZDOTDIR="$TEMP_HOME" PATH="$mock_legacy_fzf_dir:/usr/bin:/bin" \
            "$legacy_zsh_bin" -f -i -c 'unset _HS_LEGACY_FZF_KEYS_LOADED _HS_LEGACY_FZF_COMP_LOADED; source "$1"; printf "%s:%s" "${_HS_LEGACY_FZF_KEYS_LOADED:-0}" "${_HS_LEGACY_FZF_COMP_LOADED:-0}"' \
            _ "$SCRIPT_DIR/dotfiles/.zshrc-addendum" </dev/null 2>/dev/null
    )"
    rm -rf "$mock_legacy_fzf_dir" "$TEMP_HOME/.fzf"
    local empty_home_dir="$TEMP_HOME/empty-unprovisioned"
    mkdir -p "$empty_home_dir"
    local empty_zsh_out=""
    empty_zsh_out="$(
        HOME="$empty_home_dir" XDG_CONFIG_HOME="/nonexistent" ZDOTDIR="$empty_home_dir" PATH="/usr/bin:/bin" \
            "$legacy_zsh_bin" -f -c 'source "$1"; printf "%s:%d" "${ZSH_HIGHLIGHT_STYLES[command]:-none}" "${+functions[_hs_recover_stale_cwd]}"' \
            _ "$SCRIPT_DIR/dotfiles/.zshrc-addendum" </dev/null 2>&1
    )"
    rm -rf "$empty_home_dir"
    if [ "$legacy_fzf_out" = "1:1" ] && \
       [ "$empty_zsh_out" = "fg=#859900:1" ] && \
       grep -Fq '/usr/share/fzf/shell' "$SCRIPT_DIR/dotfiles/.config/shell/functions.sh" && \
       grep -Fq '/opt/homebrew/opt/fzf/shell' "$SCRIPT_DIR/dotfiles/.config/shell/functions.sh" && \
       grep -Fq '/usr/local/opt/fzf/shell' "$SCRIPT_DIR/dotfiles/.config/shell/functions.sh"; then
        echo "PASS:.zshrc-addendum resolves .config/shell modules in empty HOME and falls back cleanly when fzf < 0.48.0 lacks --zsh across Debian, Fedora, Arch/Alpine (/usr/share/fzf/shell), Homebrew, and ~/.fzf/shell"
    else
        echo "FAIL:.zshrc-addendum modular or legacy fzf discovery:out='$legacy_fzf_out' empty='$empty_zsh_out'"
    fi

    # Verify .zshenv-addendum bootstraps deduplicated PATH + XDG toolchains for clean non-interactive zsh while splicing before OS dirs (preserving stripped, hermetic, and full caller PATH prefixes), handling empty PATH and KSH_ARRAYS/NO_UNSET, and omitting interactive UI exports
    local zshenv_home="$TEMP_HOME/zshenv-bootstrap"
    mkdir -p \
        "$zshenv_home/.local/bin" \
        "$zshenv_home/.local/share/mise/shims" \
        "$zshenv_home/.local/share/go/bin" \
        "$zshenv_home/.local/share/elan/bin" \
        "$zshenv_home/caller-first" \
        "$zshenv_home/caller two" \
        "$zshenv_home/custom-go/bin"
    local zshenv_clean_out="" zshenv_stripped_out="" zshenv_hermetic_out="" zshenv_empty_out="" zshenv_pref_out=""
    local zshenv_chain="$zshenv_home/.local/share/elan/bin:$zshenv_home/.local/share/go/bin:$zshenv_home/.local/share/mise/shims:$zshenv_home/.local/bin"
    zshenv_clean_out="$(
        env -i HOME="$zshenv_home" PATH="/usr/bin:/bin:/usr/bin" \
            "$legacy_zsh_bin" -f -c 'source "$1"; printf "%s|%s|%s|%s|%s" "$PATH" "${GOPATH:-}" "${GOCACHE:-}" "${ELAN_HOME:-}" "${BAT_THEME:-unset}:${FZF_DEFAULT_OPTS:-unset}"' \
            _ "$SCRIPT_DIR/dotfiles/.zshenv-addendum" </dev/null 2>&1
    )"
    zshenv_stripped_out="$(
        env -i HOME="$zshenv_home" PATH="$zshenv_home/caller-first:$zshenv_home/caller two:/usr/bin:/bin" \
            "$legacy_zsh_bin" -f -c 'source "$1"; printf "%s" "$PATH"' \
            _ "$SCRIPT_DIR/dotfiles/.zshenv-addendum" </dev/null 2>&1
    )"
    zshenv_hermetic_out="$(
        env -i HOME="$zshenv_home" PATH="$zshenv_home/caller-first" \
            "$legacy_zsh_bin" -f -c 'source "$1"; printf "%s" "$PATH"' \
            _ "$SCRIPT_DIR/dotfiles/.zshenv-addendum" </dev/null 2>&1
    )"
    zshenv_empty_out="$(
        env -i HOME="$zshenv_home" \
            "$legacy_zsh_bin" -f -c 'PATH=""; source "$1"; printf "%s" "$PATH"' \
            _ "$SCRIPT_DIR/dotfiles/.zshenv-addendum" </dev/null 2>&1
    )"
    zshenv_pref_out="$(
        env -i HOME="$zshenv_home" GOPATH="$zshenv_home/custom-go" PATH="$zshenv_home/caller-first:$zshenv_home/.local/bin:$zshenv_home/.local/share/mise/shims:$zshenv_home/custom-go/bin:$zshenv_home/.local/share/elan/bin:/usr/bin:/bin" \
            "$legacy_zsh_bin" -f -c 'setopt KSH_ARRAYS NO_UNSET; source "$1"; printf "%s|%s" "${PATH%%:*}" "$GOPATH"' \
            _ "$SCRIPT_DIR/dotfiles/.zshenv-addendum" </dev/null 2>&1
    )"
    rm -rf "$zshenv_home"
    local expected_zshenv_clean="$zshenv_chain:/usr/bin:/bin|$zshenv_home/.local/share/go|$zshenv_home/.cache/go-build|$zshenv_home/.local/share/elan|unset:unset"
    local expected_zshenv_stripped="$zshenv_home/caller-first:$zshenv_home/caller two:$zshenv_chain:/usr/bin:/bin"
    local expected_zshenv_hermetic="$zshenv_home/caller-first:$zshenv_chain"
    if [ "$zshenv_clean_out" = "$expected_zshenv_clean" ] && \
       [ "$zshenv_stripped_out" = "$expected_zshenv_stripped" ] && \
       [ "$zshenv_hermetic_out" = "$expected_zshenv_hermetic" ] && \
       [ "$zshenv_empty_out" = "$zshenv_chain" ] && \
       [ "$zshenv_pref_out" = "$zshenv_home/caller-first|$zshenv_home/custom-go" ]; then
        echo "PASS:.zshenv-addendum bootstraps deduplicated non-interactive PATH and XDG toolchains, splices before OS dirs across stripped/hermetic/empty/prefixed PATHs under KSH_ARRAYS/NO_UNSET, and omits interactive UI exports"
    else
        echo "FAIL:.zshenv-addendum bootstrap:clean='$zshenv_clean_out' expected_clean='$expected_zshenv_clean' stripped='$zshenv_stripped_out' hermetic='$zshenv_hermetic_out' empty='$zshenv_empty_out' pref='$zshenv_pref_out'"
    fi

    if [ "${POWERLEVEL9K_DISABLE_GITSTATUS:-}" = "true" ] && typeset -f prompt_vcs >/dev/null 2>&1; then
        echo "PASS:p10k gitstatusd retired (POWERLEVEL9K_DISABLE_GITSTATUS=true) with native prompt_vcs defined"
    else
        echo "FAIL:p10k gitstatusd retirement:Expected POWERLEVEL9K_DISABLE_GITSTATUS=true and prompt_vcs function"
    fi

    # Test native prompt_vcs across disabled workdir (~), standard files repo, and reftable repo
    typeset -g P10K_SEG_STATE="" P10K_SEG_BG="" P10K_SEG_FG="" P10K_SEG_ICON="" P10K_SEG_TEXT=""
    p10k() {
        if [ "${1:-}" = "segment" ]; then
            shift
            local opt OPTARG
            local -i OPTIND=1
            while getopts ':s:b:f:i:c:t:reh' opt; do
                case "$opt" in
                    s) P10K_SEG_STATE="$OPTARG" ;;
                    b) P10K_SEG_BG="$OPTARG" ;;
                    f) P10K_SEG_FG="$OPTARG" ;;
                    i) P10K_SEG_ICON="$OPTARG" ;;
                    t) P10K_SEG_TEXT="$OPTARG" ;;
                esac
            done
        fi
    }

    # 1. Disabled workdir (~) and non-repo subdirectories of ~ should skip rendering even if $HOME/.git exists
    git init -b main "$HOME" >/dev/null 2>&1
    mkdir -p "$HOME/disabled-subdir"
    P10K_SEG_TEXT=""
    (cd "$HOME" && prompt_vcs)
    local home_seg="$P10K_SEG_TEXT"
    P10K_SEG_TEXT=""
    (cd "$HOME/disabled-subdir" && prompt_vcs)
    local subdir_seg="$P10K_SEG_TEXT"
    rm -rf "$HOME/.git" "$HOME/disabled-subdir"
    if [ -z "$home_seg" ] && [ -z "$subdir_seg" ]; then
        echo "PASS:prompt_vcs respects POWERLEVEL9K_VCS_DISABLED_WORKDIR_PATTERN (~) in both \$HOME and non-repo subdirectories"
    else
        echo "FAIL:prompt_vcs disabled workdir:Expected empty segment in \$HOME ('$home_seg') and subdirectory ('$subdir_seg')"
    fi

    # 1b. Untracked machine-local overrides (~/.config/zsh/p10k.local.zsh) are applied on every (re)source:
    #     a combined '~|<dir>/*' pattern skips VCS status in both $HOME and <dir>, and extra anchors extend the marker
    local private_ws="$TEMP_HOME/private-ws"
    mkdir -p "$private_ws/repo" "$HOME/.config/zsh"
    (
        cd "$private_ws/repo"
        git init -b main >/dev/null 2>&1
        git config user.email "test@example.com"
        git config user.name "Test User"
        git config commit.gpgsign false
        echo "hello" > tracked.txt
        git add tracked.txt && git commit -m "initial" >/dev/null 2>&1
    )
    local local_before="" local_after=""
    local_before=$(cd "$private_ws/repo" && { P10K_SEG_TEXT=""; prompt_vcs; print -r -- "SEG=[$P10K_SEG_TEXT]"; }) || true
    git init -b main "$HOME" >/dev/null 2>&1
    cat > "$HOME/.config/zsh/p10k.local.zsh" <<EOF
typeset -g POWERLEVEL9K_VCS_DISABLED_WORKDIR_PATTERN="\${POWERLEVEL9K_VCS_DISABLED_WORKDIR_PATTERN}|$private_ws/*"
typeset -g POWERLEVEL9K_SHORTEN_FOLDER_MARKER="(.private-anchor|\${POWERLEVEL9K_SHORTEN_FOLDER_MARKER:1:-1})"
EOF
    local_after=$(
        unset XDG_CONFIG_HOME
        source "$HOME/.p10k.zsh"
        local repo_seg="" home_seg=""
        cd "$private_ws/repo" && { P10K_SEG_TEXT=""; prompt_vcs; repo_seg="$P10K_SEG_TEXT"; }
        cd "$HOME" && { P10K_SEG_TEXT=""; prompt_vcs; home_seg="$P10K_SEG_TEXT"; }
        print -r -- "REPO=[$repo_seg] HOME=[$home_seg] MARKER=[$POWERLEVEL9K_SHORTEN_FOLDER_MARKER]"
    ) || true
    rm -rf "$private_ws" "$HOME/.config/zsh" "$HOME/.git"
    if [[ "$local_before" == *"main"* && "$local_after" == "REPO=[] HOME=[] MARKER=[(.private-anchor|.bzr|.jj|.git|"* ]]; then
        echo "PASS:p10k sources untracked ~/.config/zsh/p10k.local.zsh on (re)load: '~|<dir>/*' skips VCS status in both \$HOME and <dir>, and extra anchors extend POWERLEVEL9K_SHORTEN_FOLDER_MARKER"
    else
        echo "FAIL:p10k local overrides:Expected before=*main* and after='REPO=[] HOME=[] MARKER=[(.private-anchor|.bzr|.jj|.git|...', got before='$local_before' after='$local_after'"
    fi

    # 2. Standard files-backend Git repo (clean, dirty, percent-escaped branch, detached, and remote icons)
    local vcs_test_dir="$TEMP_HOME/vcs-files-repo"
    mkdir -p "$vcs_test_dir"
    (
        cd "$vcs_test_dir"
        git init -b main >/dev/null 2>&1
        git config user.email "test@example.com"
        git config user.name "Test User"
        git config commit.gpgsign false
        echo "hello" > tracked.txt
        git add tracked.txt && git commit -m "initial" >/dev/null 2>&1

        P10K_SEG_BG="" P10K_SEG_FG="" P10K_SEG_ICON="" P10K_SEG_TEXT=""
        prompt_vcs
        if [ "$P10K_SEG_BG" = "#073642" ] && [ "$P10K_SEG_FG" = "#859900" ] && \
           [ "${P10K_SEG_ICON%% }" = $'\uF1D3' ] && [[ "$P10K_SEG_TEXT" == *$'\uF126 '* && "$P10K_SEG_TEXT" == *"main"* ]]; then
            echo "PASS:prompt_vcs renders clean standard Git repo with default Git icon () on Base02 (#073642) shelf in Solarized Green (#859900)"
        else
            echo "FAIL:prompt_vcs clean files repo:Got bg='$P10K_SEG_BG' fg='$P10K_SEG_FG' icon='$P10K_SEG_ICON' text='$P10K_SEG_TEXT'"
        fi

        # Verify remote URL icon mapping (GitHub, GitLab, Bitbucket, generic Git, and linked worktree)
        git remote add origin "https://github.com/octocat/Hello-World.git"
        P10K_SEG_ICON=""
        prompt_vcs
        local gh_icon="$P10K_SEG_ICON"

        git remote set-url origin "git@gitlab.com:gitlab-org/gitlab.git"
        P10K_SEG_ICON=""
        prompt_vcs
        local gl_icon="$P10K_SEG_ICON"

        git remote set-url origin "https://bitbucket.org/atlassian/stash.git"
        P10K_SEG_ICON=""
        prompt_vcs
        local bb_icon="$P10K_SEG_ICON"

        git remote set-url origin "https://git.example.com/team/project.git"
        P10K_SEG_ICON=""
        prompt_vcs
        local generic_icon="$P10K_SEG_ICON"

        git remote set-url origin "git@github.com:lock14/home-settings.git"
        local wt_dir="$TEMP_HOME/vcs-linked-worktree"
        git worktree add -b wt-branch "$wt_dir" >/dev/null 2>&1
        local wt_icon
        wt_icon=$(cd "$wt_dir" && P10K_SEG_ICON="" && prompt_vcs && print -r -- "$P10K_SEG_ICON")
        git worktree remove --force "$wt_dir" >/dev/null 2>&1 || rm -rf "$wt_dir"

        if [ "${gh_icon%% }" = $'\uF113' ] && [ "${gl_icon%% }" = $'\uF296' ] && \
           [ "${bb_icon%% }" = $'\uF171' ] && [ "${generic_icon%% }" = $'\uF1D3' ] && [ "${wt_icon%% }" = $'\uF113' ]; then
            echo "PASS:prompt_vcs resolves .git/config (and worktree commondir) in pure Zsh for GitHub (), GitLab (), Bitbucket (), and default Git () icons"
        else
            echo "FAIL:prompt_vcs remote icons:Got github='$gh_icon' gitlab='$gl_icon' bitbucket='$bb_icon' generic='$generic_icon' worktree='$wt_icon'"
        fi

        # Verify edge cases: inline #/; comments, backslash continuations, [include] path, url.<base>.insteadOf, and slash-containing remote names
        cat > "$HOME/.gitconfig" <<'EOF'
[url "https://github.com/"]
	insteadOf = gh:
EOF
        cat > "$vcs_test_dir/included-remotes.cfg" <<'EOF'
[remote "corp/gitlab"]
	url = \
		https://gitlab.com/corp/service.git ; gitlab instance
EOF
        git remote remove origin
        cat >> "$vcs_test_dir/.git/config" <<'EOF'
[include]
	path = ../included-remotes.cfg
[remote "origin"] # primary remote with inline comment
	url = https://git.example.com/team/project.git # mirror of github (inline comment must be ignored)
EOF
        P10K_SEG_ICON=""
        prompt_vcs
        local inline_comment_icon="$P10K_SEG_ICON"

        git config branch.main.remote "corp/gitlab"
        P10K_SEG_ICON=""
        prompt_vcs
        local include_slash_icon="$P10K_SEG_ICON"

        git config --unset branch.main.remote
        git config remote.origin.url "gh:lock14/home-settings.git"
        P10K_SEG_ICON=""
        prompt_vcs
        local insteadof_icon="$P10K_SEG_ICON"
        rm -f "$HOME/.gitconfig" "$vcs_test_dir/included-remotes.cfg"

        if [ "${inline_comment_icon%% }" = $'\uF1D3' ] && [ "${include_slash_icon%% }" = $'\uF296' ] && [ "${insteadof_icon%% }" = $'\uF113' ]; then
            echo "PASS:prompt_vcs handles inline comments, backslash line continuations, [include] directives, slash remote names, and url.<base>.insteadOf rewrites"
        else
            echo "FAIL:prompt_vcs config edge cases:Got inline_comment='$inline_comment_icon' include_slash='$include_slash_icon' insteadof='$insteadof_icon'"
        fi

        git checkout -b "feature%20test" >/dev/null 2>&1
        echo "staged" > staged.txt
        git add staged.txt
        echo "modified" >> tracked.txt
        echo "untracked" > untracked.txt
        P10K_SEG_BG="" P10K_SEG_FG="" P10K_SEG_TEXT=""
        prompt_vcs
        if [ "$P10K_SEG_BG" = "#073642" ] && [ "$P10K_SEG_FG" = "#B58900" ] && \
           [[ "$P10K_SEG_TEXT" == *$'\uF126 '* && "$P10K_SEG_TEXT" == *"feature%%20test"* ]] && [[ "$P10K_SEG_TEXT" == *"+1"* ]] && \
           [[ "$P10K_SEG_TEXT" == *"!1"* ]] && [[ "$P10K_SEG_TEXT" == *"?1"* ]]; then
            echo "PASS:prompt_vcs renders dirty counts (+1 !1 ?1) and %% branch escaping in Solarized Yellow (#B58900) on Base02 shelf"
        else
            echo "FAIL:prompt_vcs dirty files repo:Got bg='$P10K_SEG_BG' fg='$P10K_SEG_FG' text='$P10K_SEG_TEXT'"
        fi

        git checkout --detach HEAD >/dev/null 2>&1
        P10K_SEG_TEXT=""
        prompt_vcs
        if [[ "$P10K_SEG_TEXT" == *$'\uF126 '* && "$P10K_SEG_TEXT" == *"%F{#586E75}@"* ]]; then
            echo "PASS:prompt_vcs renders detached HEAD short SHA with Base01 @ prefix"
        else
            echo "FAIL:prompt_vcs detached HEAD:Got text='$P10K_SEG_TEXT'"
        fi
    )

    # 3. Reftable Git repository (both synthetic reftable repo and home-settings workspace)
    local reftable_dir="$TEMP_HOME/vcs-reftable-repo"
    mkdir -p "$reftable_dir"
    if git init --ref-format=reftable -b main "$reftable_dir" >/dev/null 2>&1; then
        (
            cd "$reftable_dir"
            git config user.email "test@example.com"
            git config user.name "Test User"
            git config commit.gpgsign false
            echo "reftable" > file.txt
            git add file.txt && git commit -m "reftable init" >/dev/null 2>&1
            echo "dirty" >> file.txt
            P10K_SEG_BG="" P10K_SEG_FG="" P10K_SEG_ICON="" P10K_SEG_TEXT=""
            prompt_vcs
            if [ "$P10K_SEG_BG" = "#073642" ] && [ "$P10K_SEG_FG" = "#B58900" ] && \
               [ "${P10K_SEG_ICON%% }" = $'\uF1D3' ] && [[ "$P10K_SEG_TEXT" == *$'\uF126 '* && "$P10K_SEG_TEXT" == *"main"* ]] && [[ "$P10K_SEG_TEXT" == *"!1"* ]]; then
                echo "PASS:prompt_vcs renders reftable (extensions.refstorage = reftable) Git repository on Base02 shelf"
            else
                echo "FAIL:prompt_vcs reftable repo:Got bg='$P10K_SEG_BG' fg='$P10K_SEG_FG' icon='$P10K_SEG_ICON' text='$P10K_SEG_TEXT'"
            fi
        )
    fi

    (
        cd "$SCRIPT_DIR"
        P10K_SEG_BG="" P10K_SEG_ICON="" P10K_SEG_TEXT=""
        prompt_vcs
        local hs_expected_vcs_icon=$'\uF126 '
        if [[ -d "$SCRIPT_DIR/.jj" ]] && command -v jj >/dev/null 2>&1; then
            hs_expected_vcs_icon=$'\uEDEA '
        fi
        if [ "$P10K_SEG_BG" = "#073642" ] && [ "${P10K_SEG_ICON%% }" = $'\uF113' ] && [[ "$P10K_SEG_TEXT" == *"$hs_expected_vcs_icon"* ]]; then
            echo "PASS:prompt_vcs renders home-settings repository segment with GitHub icon () on Base02 (#073642) shelf"
        else
            echo "FAIL:prompt_vcs home-settings repo:Got bg='$P10K_SEG_BG' icon='$P10K_SEG_ICON' text='$P10K_SEG_TEXT'"
        fi
    )

    # 4. Verify p10k-on-init does not corrupt UTF-8 ahead/behind arrows (⇡1 / ⇣1) via zsh/parameter metafication
    local ab_remote="$TEMP_HOME/vcs-ab-remote.git"
    local ab_local="$TEMP_HOME/vcs-ab-local"
    git init --bare -b main "$ab_remote" >/dev/null 2>&1
    git clone "$ab_remote" "$ab_local" >/dev/null 2>&1
    (
        cd "$ab_local"
        git config user.email "test@example.com"
        git config user.name "Test User"
        git config commit.gpgsign false
        echo "c1" > f.txt && git add f.txt && git commit -m "c1" >/dev/null 2>&1
        git push -u origin main >/dev/null 2>&1
        echo "c2" >> f.txt && git commit -am "c2" >/dev/null 2>&1
        git checkout -b other origin/main >/dev/null 2>&1
        echo "c3" > other.txt && git add other.txt && git commit -m "c3" >/dev/null 2>&1
        git push origin other:main >/dev/null 2>&1
        git checkout main >/dev/null 2>&1
        git fetch origin >/dev/null 2>&1

        p10k-on-init
        P10K_SEG_TEXT=""
        prompt_vcs
        local expected_behind=$'\u21E3''1'
        local expected_ahead=$'\u21E1''1'
        if [[ "$P10K_SEG_TEXT" == *"$expected_behind"* && "$P10K_SEG_TEXT" == *"$expected_ahead"* && "$P10K_SEG_TEXT" != *$'\x83'* ]]; then
            echo "PASS:p10k-on-init preserves byte-exact UTF-8 ahead/behind arrows (⇣1⇡1) in prompt_vcs without metafication corruption"
        else
            echo "FAIL:p10k-on-init UTF-8 arrows:Expected byte-exact ⇣1 and ⇡1, got '$P10K_SEG_TEXT'"
        fi
    )

    (
        unfunction _p9k_solarized_install_segments 2>/dev/null
        local early_err
        early_err=$(p10k-on-init 2>&1)
        if [ -z "$early_err" ]; then
            echo "PASS:p10k-on-init safely ignores missing _p9k_solarized_install_segments during early instant prompt initialization"
        else
            echo "FAIL:p10k-on-init early invocation:Got '$early_err'"
        fi
    )

    # 5. Verify _p9k_solarized_project_active right-prompt toolchain scoping (suppresses parent package.json in nested terraform/prod-cluster)
    local proj_root="$TEMP_HOME/workspace"
    mkdir -p "$proj_root/terraform/prod-cluster" \
             "$proj_root/src/utils/fixtures" \
             "$proj_root/src/utils/native" \
             "$proj_root/support-site/assets" \
             "$proj_root/packages/my-pkg/native"
    echo '{"name":"monorepo-workspace","version":"1.0.0"}' > "$proj_root/package.json"
    echo 'resource "null_resource" "cluster" {}' > "$proj_root/terraform/prod-cluster/main.tf"
    echo 'export const x = 1;' > "$proj_root/src/utils/helper.ts"
    echo '[package]\nname = "utils-native"' > "$proj_root/src/utils/native/Cargo.toml"
    echo 'console.log("site");' > "$proj_root/support-site/assets/site.js"
    echo '[package]\nname = "native"' > "$proj_root/packages/my-pkg/native/Cargo.toml"
    (
        cd "$proj_root/terraform/prod-cluster"
        if ! _p9k_solarized_project_active node && ! _p9k_solarized_project_active package && _p9k_solarized_project_active terraform; then
            echo "PASS:_p9k_solarized_project_active suppresses node_version and package in nested terraform/prod-cluster while activating terraform_version"
        else
            echo "FAIL:_p9k_solarized_project_active in terraform/prod-cluster:Expected node=inactive package=inactive terraform=active"
        fi

        cd "$proj_root/terraform"
        echo 'module example.com/workspace' > "$proj_root/go.mod"
        if ! _p9k_solarized_project_active node && ! _p9k_solarized_project_active package && ! _p9k_solarized_project_active go; then
            echo "PASS:_p9k_solarized_project_active suppresses parent package.json and go.mod bleed in intermediate directory (terraform/) with competing child project (prod-cluster/*.tf)"
        else
            echo "FAIL:_p9k_solarized_project_active in terraform/:Expected node, package, and go to be inactive"
        fi
        rm -f "$proj_root/go.mod"

        cd "$proj_root/src/utils"
        if _p9k_solarized_project_active node && _p9k_solarized_project_active package && ! _p9k_solarized_project_active terraform; then
            cd "$proj_root/src/utils/fixtures"
            if _p9k_solarized_project_active node && _p9k_solarized_project_active package && ! _p9k_solarized_project_active terraform; then
                echo "PASS:_p9k_solarized_project_active keeps node_version and package aligned inside nested JS/TS subtree (src/utils and src/utils/fixtures)"
            else
                echo "FAIL:_p9k_solarized_project_active in src/utils/fixtures:Expected node=active package=active terraform=inactive"
            fi
        else
            echo "FAIL:_p9k_solarized_project_active in src/utils (with child native/Cargo.toml):Expected node=active package=active"
        fi

        cd "$proj_root/support-site"
        if _p9k_solarized_project_active node && _p9k_solarized_project_active package; then
            echo "PASS:_p9k_solarized_project_active activates node_version and package in support-site/ with child assets/site.js"
        else
            echo "FAIL:_p9k_solarized_project_active in support-site/:Expected node=active package=active"
        fi

        cd "$proj_root/packages/my-pkg/native"
        if ! _p9k_solarized_project_active node && ! _p9k_solarized_project_active package && _p9k_solarized_project_active rust; then
            echo "PASS:_p9k_solarized_project_active overrides packages/ JS subtree when a closer Cargo.toml exists (packages/my-pkg/native)"
        else
            echo "FAIL:_p9k_solarized_project_active in packages/my-pkg/native:Expected node=inactive package=inactive rust=active"
        fi
    )

    # 6. Verify POWERLEVEL9K_BATTERY_STAGES uses Nerd Font v3 codepoints and TERRAFORM_VERSION_SHOW_ON_COMMAND='terraform|tf' (with unwrapped prompt_terraform_version)
    local tf_unwrap_ok=1
    (
        _p9k_orig_prompt_terraform_version() { return 42; }
        prompt_terraform_version() { _p9k_solarized_project_active terraform || return 0; }
        _p9k_solarized_install_segments
        prompt_terraform_version
        [ $? -eq 42 ] && (( ! $+functions[_p9k_orig_prompt_terraform_version] ))
    ) || tf_unwrap_ok=0
    if [ "${POWERLEVEL9K_BATTERY_STAGES:-}" = '\UF008E\UF007A\UF007B\UF007C\UF007D\UF007E\UF007F\UF0080\UF0081\UF0082\UF0079' ] && \
       [ -z "${POWERLEVEL9K_TERRAFORM_VERSION_PROJECT_ONLY:-}" ] && \
       [ "${POWERLEVEL9K_TERRAFORM_VERSION_SHOW_ON_COMMAND:-}" = "terraform|tf" ] && \
       [ "$tf_unwrap_ok" -eq 1 ]; then
        echo "PASS:POWERLEVEL9K_BATTERY_STAGES uses Nerd Font v3 codepoints and TERRAFORM_VERSION_SHOW_ON_COMMAND='terraform|tf'"
    else
        echo "FAIL:p10k battery stages & terraform show_on_command:Got battery='${POWERLEVEL9K_BATTERY_STAGES:-}' tf_proj='${POWERLEVEL9K_TERRAFORM_VERSION_PROJECT_ONLY:-}' tf_cmd='${POWERLEVEL9K_TERRAFORM_VERSION_SHOW_ON_COMMAND:-}' tf_unwrap='$tf_unwrap_ok'"
    fi

    # 7. Verify VCS prompt PR/MR OSC 8 links (_p9k_vcs_build_pr_url across 5 forge families, Tier 0 .git/config, Tier 1 CLIs, Tier 2 virtual refs, Tier 3 Bitbucket Cloud API, merged/unpushed guards, and preexec invalidation)
    local u_gh_ssh u_gh_https u_gl_sub u_bb_cloud u_bb_auth u_bbs_ssh u_bbs_scm u_bbs_user u_cb u_gitea u_invalid="STALE" u_zero="STALE"
    _p9k_vcs_build_pr_url -v u_gh_ssh "git@github.com:octocat/Hello-World.git" "42"
    _p9k_vcs_build_pr_url -v u_gh_https "https://token@github.com/octocat/Hello-World.git" "99"
    _p9k_vcs_build_pr_url -v u_gl_sub "git@gitlab.com:group/sub/project.git" "17"
    _p9k_vcs_build_pr_url -v u_bb_cloud "git@bitbucket.org:team/repo.git" "8"
    _p9k_vcs_build_pr_url -v u_bb_auth "https://x-token-auth:secret@bitbucket.org/team/repo.git" "8"
    _p9k_vcs_build_pr_url -v u_bbs_ssh "ssh://git@bitbucket.corp.example.com:7999/proj/my-repo.git" "123" "bitbucket-server"
    _p9k_vcs_build_pr_url -v u_bbs_scm "https://bitbucket.corp.example.com/scm/proj/my-repo.git" "123"
    _p9k_vcs_build_pr_url -v u_bbs_user "ssh://git@bitbucket.corp.example.com:7999/~jdoe/my-repo.git" "5"
    _p9k_vcs_build_pr_url -v u_cb "git@codeberg.org:owner/repo.git" "55"
    _p9k_vcs_build_pr_url -v u_gitea "https://git.ByExample.org/org/service.git" "7" "gitea"
    _p9k_vcs_build_pr_url -v u_invalid "not-a-valid-remote" "42" || true
    _p9k_vcs_build_pr_url -v u_zero "https://github.com/octocat/Hello-World.git" "0" || true
    if [ "$u_gh_ssh" = "https://github.com/octocat/Hello-World/pull/42" ] && \
       [ "$u_gh_https" = "https://github.com/octocat/Hello-World/pull/99" ] && \
       [ "$u_gl_sub" = "https://gitlab.com/group/sub/project/-/merge_requests/17" ] && \
       [ "$u_bb_cloud" = "https://bitbucket.org/team/repo/pull-requests/8" ] && \
       [ "$u_bb_auth" = "https://bitbucket.org/team/repo/pull-requests/8" ] && \
       [ "$u_bbs_ssh" = "https://bitbucket.corp.example.com/projects/PROJ/repos/my-repo/pull-requests/123" ] && \
       [ "$u_bbs_scm" = "https://bitbucket.corp.example.com/projects/PROJ/repos/my-repo/pull-requests/123" ] && \
       [ "$u_bbs_user" = "https://bitbucket.corp.example.com/users/jdoe/repos/my-repo/pull-requests/5" ] && \
       [ "$u_cb" = "https://codeberg.org/owner/repo/pulls/55" ] && \
       [ "$u_gitea" = "https://git.ByExample.org/org/service/pulls/7" ] && \
       [ -z "$u_invalid" ] && [ -z "$u_zero" ]; then
        echo "PASS:_p9k_vcs_build_pr_url normalizes GitHub, GitLab (with subgroups), Bitbucket Cloud, Bitbucket Server/DC (/projects/PROJ and /users/~user), and Gitea/Forgejo/Codeberg PR/MR URLs and rejects invalid/zero inputs"
    else
        echo "FAIL:_p9k_vcs_build_pr_url:Got gh_ssh='$u_gh_ssh' gh_https='$u_gh_https' gl='$u_gl_sub' bb='$u_bb_cloud' bb_auth='$u_bb_auth' bbs_ssh='$u_bbs_ssh' bbs_scm='$u_bbs_scm' bbs_user='$u_bbs_user' cb='$u_cb' gitea='$u_gitea' invalid='$u_invalid' zero='$u_zero'"
    fi

    local pr_remote_dir="$TEMP_HOME/vcs-pr-remote.git"
    local pr_local_dir="$TEMP_HOME/vcs-pr-local"
    local pr_cache_dir="$TEMP_HOME/pr-cache"
    git init --bare -b main "$pr_remote_dir" >/dev/null 2>&1
    git clone "$pr_remote_dir" "$pr_local_dir" >/dev/null 2>&1
    (
        export GIT_PR_CACHE_DIR="$pr_cache_dir"
        export GIT_PR_CACHE_TTL=3600
        cd "$pr_local_dir"
        git config user.email "test@example.com"
        git config user.name "Test User"
        git config commit.gpgsign false
        echo "base" > file.txt && git add file.txt && git commit -m "base" >/dev/null 2>&1
        git push -u origin main >/dev/null 2>&1
        git checkout -b feat/pr-link >/dev/null 2>&1
        echo "feature" >> file.txt && git commit -am "feature" >/dev/null 2>&1
        git push -u origin feat/pr-link >/dev/null 2>&1
        local feat_sha
        feat_sha=$(git rev-parse HEAD)

        # Tier 0: explicit branch.<name>.pr + remote URL and branch.<name>.prurl override + branch.<name>.merge virtual ref
        git config branch.feat/pr-link.pr 108
        git config branch.feat/pr-link.prurl "https://github.com/octocat/Hello-World/pull/108?x=%201"
        P10K_SEG_TEXT=""
        prompt_vcs
        local tier0_prurl_seg="$P10K_SEG_TEXT"
        git config --unset branch.feat/pr-link.pr
        git config --unset branch.feat/pr-link.prurl

        git config branch.feat/pr-link.merge "refs/pull/77/head"
        P10K_SEG_TEXT=""
        prompt_vcs
        local tier0_merge_seg="$P10K_SEG_TEXT"
        git config branch.feat/pr-link.merge "refs/heads/feat/pr-link"

        # Tier 2: virtual ref refs/pull/42/head on bare remote (invoked from a nested subdirectory)
        git --git-dir="$pr_remote_dir" update-ref refs/pull/42/head "$feat_sha"
        mkdir -p "$pr_local_dir/nested/sub"
        (cd "$pr_local_dir/nested/sub" && _p9k_vcs_refresh_pr_cache)
        P10K_SEG_TEXT=""
        prompt_vcs
        local tier2_open_seg="$P10K_SEG_TEXT"

        # Dirty state keeps @ in Base01 (#586E75) and shifts PR number to Yellow (#B58900) before dirty counts
        echo "dirty" >> file.txt
        P10K_SEG_TEXT=""
        prompt_vcs
        local tier2_dirty_seg="$P10K_SEG_TEXT"
        git checkout -- file.txt

        # Preexec cache invalidation on git push and git -C <dir> push
        _p9k_solarized_vcs_preexec "git -C $pr_local_dir push origin feat/pr-link"
        local cache_files_after_push=( "$pr_cache_dir"/*.state(N) )

        # Closed-PR / mismatched remote SHA guard: remote branch advances past closed refs/pull/42/head -> NONE
        echo "post-close" >> file.txt && git commit -am "post-close" >/dev/null 2>&1
        git push origin feat/pr-link >/dev/null 2>&1
        _p9k_vcs_refresh_pr_cache
        P10K_SEG_TEXT=""
        prompt_vcs
        local tier2_unpushed_seg="$P10K_SEG_TEXT"
        git reset --hard "$feat_sha" >/dev/null 2>&1
        git push -f origin feat/pr-link >/dev/null 2>&1

        # Merged-PR guard: remote main advances to feat_sha -> NONE
        git --git-dir="$pr_remote_dir" update-ref refs/heads/main "$feat_sha"
        rm -f "$pr_cache_dir"/*.state(N)
        _p9k_vcs_refresh_pr_cache
        P10K_SEG_TEXT=""
        prompt_vcs
        local tier2_merged_seg="$P10K_SEG_TEXT"

        # Tier 1 (glab with nested author.web_url + milestone.iid) and Tier 3 (Bitbucket Cloud curl with ssh port 22 + nested id)
        local mock_cli_dir="$TEMP_HOME/mock-forge-clis"
        mkdir -p "$mock_cli_dir"
        cat > "$mock_cli_dir/glab" <<'EOF'
#!/usr/bin/env bash
printf '[{"id":999,"iid":51,"milestone":{"id":10,"iid":3},"author":{"id":7,"web_url":"https://gitlab.com/jdoe"},"web_url":"https://gitlab.com/group/proj/-/merge_requests/51","assignees":[{"web_url":"https://gitlab.com/a"}]}]\n'
EOF
        cat > "$mock_cli_dir/curl" <<'EOF'
#!/usr/bin/env bash
for arg in "$@"; do
    if [[ "$arg" == "https://api.bitbucket.org/2.0/repositories/team/repo/pullrequests"* ]]; then
        printf '{"values":[{"type":"pullrequest","id":64,"links":{"html":{"href":"https://bitbucket.org/team/repo/pull-requests/64"}},"author":{"id":999}}]}\n'
        exit 0
    fi
done
exit 1
EOF
        chmod +x "$mock_cli_dir/glab" "$mock_cli_dir/curl"

        rm -f "$pr_cache_dir"/*.state(N)
        git remote set-url origin "git@gitlab.com:group/proj.git"
        PATH="$mock_cli_dir:$PATH" _p9k_vcs_refresh_pr_cache
        P10K_SEG_TEXT=""
        prompt_vcs
        local tier1_glab_seg="$P10K_SEG_TEXT"

        rm -f "$pr_cache_dir"/*.state(N)
        git remote set-url origin "ssh://git@bitbucket.org:22/team/repo.git"
        PATH="$mock_cli_dir:$PATH" _p9k_vcs_refresh_pr_cache
        P10K_SEG_TEXT=""
        prompt_vcs
        local tier3_bb_seg="$P10K_SEG_TEXT"
        rm -rf "$mock_cli_dir"

        if [[ "$tier0_prurl_seg" == *$'\e]8;;https://github.com/octocat/Hello-World/pull/108?x=%%201\a%}%F{#586E75}@%F{#859900}108%{\e]8;;\a%}'* ]] && \
           [[ "$tier0_merge_seg" == *$'/pull/77\a%}%F{#586E75}@%F{#859900}77%{\e]8;;\a%}'* ]] && \
           [[ "$tier2_open_seg" == *$'/pull/42\a%}%F{#586E75}@%F{#859900}42%{\e]8;;\a%}'* ]] && \
           [[ "$tier2_dirty_seg" == *$'/pull/42\a%}%F{#586E75}@%F{#B58900}42%{\e]8;;\a%} %F{#B58900}!1'* ]] && \
           (( ${#cache_files_after_push} == 0 )) && \
           [[ "$tier2_unpushed_seg" != *"@42"* ]] && \
           [[ "$tier2_merged_seg" != *"@42"* ]] && \
           [[ "$tier1_glab_seg" == *$'\e]8;;https://gitlab.com/group/proj/-/merge_requests/51\a%}%F{#586E75}@%F{#859900}51%{\e]8;;\a%}'* ]] && \
           [[ "$tier3_bb_seg" == *$'\e]8;;https://bitbucket.org/team/repo/pull-requests/64\a%}%F{#586E75}@%F{#859900}64%{\e]8;;\a%}'* ]]; then
            echo "PASS:prompt_vcs resolves Tier 0 (.git/config pr/prurl/merge), Tier 1 (glab JSON with nested objects), Tier 2 (git ls-remote refs/pull/*/head from subdirs), and Tier 3 (Bitbucket Cloud REST API) OSC 8 @<N> links, guards against closed/merged PRs, and invalidates cache on git [-C dir] push"
        else
            echo "FAIL:prompt_vcs PR/MR links:Got tier0_prurl='${(V)tier0_prurl_seg}' tier0_merge='${(V)tier0_merge_seg}' tier2_open='${(V)tier2_open_seg}' tier2_dirty='${(V)tier2_dirty_seg}' cache_after_push='${#cache_files_after_push}' unpushed='${(V)tier2_unpushed_seg}' merged='${(V)tier2_merged_seg}' tier1_glab='${(V)tier1_glab_seg}' tier3_bb='${(V)tier3_bb_seg}'"
        fi
    )

    # 8. Verify Zsh theme() wrapper reloads ZSH_HIGHLIGHT_STYLES, TrueColor LS_COLORS, environment exports, and Powerlevel10k prompt_vcs colors across sequential switches without duplicating p10k.local.zsh additive overrides or reloading on read-only queries
    mkdir -p "$HOME/.local/bin" "$HOME/.config/zsh"
    ln -sf "$SCRIPT_DIR/bin/theme" "$HOME/.local/bin/theme"
    cat > "$HOME/.config/zsh/p10k.local.zsh" <<'EOF'
typeset -g POWERLEVEL9K_VCS_DISABLED_WORKDIR_PATTERN="${POWERLEVEL9K_VCS_DISABLED_WORKDIR_PATTERN:-~}|/mnt/slow-nfs/*"
typeset -ga POWERLEVEL9K_CUSTOM_TEST_ARR=( "${POWERLEVEL9K_CUSTOM_TEST_ARR[@]}" "local-hook" )
EOF
    (
        export XDG_CONFIG_HOME="$HOME/.config"
        typeset -g POWERLEVEL9K_VCS_DISABLED_WORKDIR_PATTERN="~"
        typeset -ga POWERLEVEL9K_CUSTOM_TEST_ARR=( "base" )
        unset _HS_P10K_BASE_SCALARS _HS_P10K_BASE_ARRAYS _HS_P10K_BASE_HEX
        local theme_err_file="$HOME/theme-stderr.log"
        theme --set solarized-light --no-live >/dev/null 2>"$theme_err_file"
        local sl_dir_bg="${POWERLEVEL9K_DIR_BACKGROUND:-}"
        local sl_os_fg="${POWERLEVEL9K_OS_ICON_FOREGROUND:-}"
        local sl_left="${POWERLEVEL9K_LEFT_PROMPT_ELEMENTS[*]:-}"

        theme --set catppuccin-mocha --no-live >/dev/null 2>>"$theme_err_file"
        local cm_ls="${LS_COLORS:-}"
        cd "$vcs_test_dir"
        git checkout main >/dev/null 2>&1
        git reset --hard HEAD >/dev/null 2>&1
        git clean -fd >/dev/null 2>&1
        P10K_SEG_BG="" P10K_SEG_FG=""
        prompt_vcs
        local cm_theme="${HOME_SETTINGS_THEME:-}"
        local cm_bat="${BAT_THEME:-}"
        local cm_cmd="${ZSH_HIGHLIGHT_STYLES[command]:-}"
        local cm_dir_bg="${POWERLEVEL9K_DIR_BACKGROUND:-}"
        local cm_dir_fg="${POWERLEVEL9K_DIR_FOREGROUND:-}"
        local cm_vcs_bg="$P10K_SEG_BG"
        local cm_vcs_fg="$P10K_SEG_FG"

        # Read-only queries (--plain, --preview=nord) and fzf Escape cancel must NOT reload prompt or sync cross-pane changes
        "$SCRIPT_DIR/bin/theme" --set nord --no-live >/dev/null 2>>"$theme_err_file"
        theme --plain >/dev/null 2>>"$theme_err_file"
        local after_plain="${HOME_SETTINGS_THEME:-}"
        theme --preview=nord >/dev/null 2>>"$theme_err_file"
        local after_prev="${HOME_SETTINGS_THEME:-}"
        local fzf_cancel_dir="$HOME/fzf-cancel-zsh"
        mkdir -p "$fzf_cancel_dir"
        printf '#!/usr/bin/env bash\ncat >/dev/null\nexit 130\n' > "$fzf_cancel_dir/fzf"
        chmod +x "$fzf_cancel_dir/fzf"
        THEME_FORCE_FZF=1 PATH="$fzf_cancel_dir:$PATH" theme --no-live >/dev/null 2>>"$theme_err_file"
        local after_cancel="${HOME_SETTINGS_THEME:-}"

        _hs_sync_active_theme
        local nd_dir_bg="${POWERLEVEL9K_DIR_BACKGROUND:-}"
        local nd_dir_fg="${POWERLEVEL9K_DIR_FOREGROUND:-}"

        "$SCRIPT_DIR/bin/theme" --set halloween --no-live >/dev/null 2>>"$theme_err_file"
        _hs_sync_active_theme
        local hw_theme="${HOME_SETTINGS_THEME:-}"
        local hw_cmd="${ZSH_HIGHLIGHT_STYLES[command]:-}"
        local hw_res="${ZSH_HIGHLIGHT_STYLES[reserved-word]:-}"
        local hw_str="${ZSH_HIGHLIGHT_STYLES[single-quoted-argument]:-}"
        local hw_icon="${POWERLEVEL9K_OS_ICON_CONTENT_EXPANSION:-}"
        local hw_precmd="${precmd_functions[(I)_hs_sync_active_theme]:-0}"
        local hw_ls="${LS_COLORS:-}"

        theme --set solarized-dark --no-live >/dev/null 2>>"$theme_err_file"
        local sd_dir_bg="${POWERLEVEL9K_DIR_BACKGROUND:-}"
        local sd_os_fg="${POWERLEVEL9K_OS_ICON_FOREGROUND:-}"
        local final_left="${POWERLEVEL9K_LEFT_PROMPT_ELEMENTS[*]:-}"
        local final_right="${POWERLEVEL9K_RIGHT_PROMPT_ELEMENTS[*]:-}"
        local final_cfg_file="${POWERLEVEL9K_CONFIG_FILE:-}"
        local final_disabled_pat="${POWERLEVEL9K_VCS_DISABLED_WORKDIR_PATTERN:-}"
        local final_arr_str="${POWERLEVEL9K_CUSTOM_TEST_ARR[*]:-}"

        # Also verify post-setup startup path: sourcing ~/.p10k.zsh when p10k-theme.zsh already exists on disk
        rm -f "$HOME/.config/zsh/p10k.local.zsh"
        source "$HOME/.p10k.zsh" 2>>"$theme_err_file"
        local startup_left="${POWERLEVEL9K_LEFT_PROMPT_ELEMENTS[*]:-}"
        local startup_right="${POWERLEVEL9K_RIGHT_PROMPT_ELEMENTS[*]:-}"
        local startup_vcs_backends="${POWERLEVEL9K_VCS_BACKENDS[*]:-}"
        local all_err="$(<"$theme_err_file")"

        if [ -z "$all_err" ] && \
           [ "$sl_dir_bg" = "#EEE8D5" ] && [ "$sl_os_fg" = "#657B83" ] && \
           [ "$sl_left" = "os_icon dir vcs" ] && \
           [ "$cm_theme" = "catppuccin-mocha" ] && \
           [ "$cm_bat" = "Catppuccin-Mocha-TrueColor" ] && \
           [ "$cm_cmd" = "fg=#A6E3A1" ] && \
           [ "$cm_dir_bg" = "#313244" ] && \
           [ "$cm_dir_fg" = "#89B4FA" ] && \
           [ "$cm_vcs_bg" = "#313244" ] && [ "$cm_vcs_fg" = "#A6E3A1" ] && \
           [[ "$cm_ls" == *"di=38;2;137;180;250:"* ]] && \
           [ "$after_plain" = "catppuccin-mocha" ] && \
           [ "$after_prev" = "catppuccin-mocha" ] && \
           [ "$after_cancel" = "catppuccin-mocha" ] && \
           [ "$nd_dir_bg" = "#3B4252" ] && [ "$nd_dir_fg" = "#81A1C1" ] && \
           [ "$hw_theme" = "halloween" ] && [ "$hw_cmd" = "fg=#FF7518" ] && \
           [ "$hw_res" = "fg=#FFE000" ] && [ "$hw_str" = "fg=#2EE6D6" ] && \
           [[ "$hw_ls" == *"di=38;2;85;255;71:"* ]] && \
           [ "$hw_icon" = "🎃" ] && [ "$hw_precmd" -gt 0 ] && \
           [ "$sd_dir_bg" = "#073642" ] && [ "$sd_os_fg" = "#839496" ] && \
           [ "$final_left" = "os_icon dir vcs" ] && \
           [[ "$final_right" == *"status command_execution_time"* && "$final_right" == *"terraform_version"* ]] && \
           [ -n "$final_cfg_file" ] && \
           [ "$final_disabled_pat" = "~|/mnt/slow-nfs/*" ] && \
           [ "$final_arr_str" = "base local-hook" ] && \
           [ "$startup_left" = "os_icon dir vcs" ] && \
           [[ "$startup_right" == *"status command_execution_time"* && "$startup_right" == *"terraform_version"* ]] && \
           [ "$startup_vcs_backends" = "git" ]; then
            echo "PASS:Zsh theme() wrapper, _hs_sync_active_theme, and .p10k.zsh startup preserve POWERLEVEL9K_* prompt segment arrays, hot-reload colors/LS_COLORS/ZSH_HIGHLIGHT_STYLES, and avoid duplicating p10k.local.zsh overrides"
        else
            echo "FAIL:Zsh theme() wrapper:err='$all_err' sl='$sl_dir_bg/$sl_os_fg/$sl_left' cm='$cm_theme/$cm_cmd/$cm_dir_bg/$cm_dir_fg/$cm_vcs_bg/$cm_vcs_fg' q='$after_plain/$after_prev/$after_cancel' nd='$nd_dir_bg/$nd_dir_fg' hw='$hw_theme/$hw_cmd/$hw_res/$hw_str/$hw_icon/$hw_precmd' sd='$sd_dir_bg/$sd_os_fg' left='$final_left/$startup_left' cfg='$final_cfg_file' pat='$final_disabled_pat' arr='$final_arr_str' vcs_backends='$startup_vcs_backends'"
        fi
    )
    rm -f "$HOME/.config/zsh/p10k.local.zsh"

    # 9. Verify _ide completion function and compdef bindings for ide, ide2, ide3, qide, and idek
    cp "$SCRIPT_DIR/dotfiles/.zsh-completions" "$HOME/.zsh-completions"
    (
        autoload -Uz compinit
        compinit -i -u -d "$HOME/.zcompdump"
        source "$SCRIPT_DIR/dotfiles/.zshrc-addendum"
        if (( $+functions[_ide] )) && \
           [ "${_comps[ide]:-}" = "_ide" ] && \
           [ "${_comps[ide2]:-}" = "_ide" ] && \
           [ "${_comps[ide3]:-}" = "_ide" ] && \
           [ "${_comps[qide]:-}" = "_ide" ] && \
           [ "${_comps[idek]:-}" = "_ide" ]; then
            echo "PASS:Zsh startup loads _ide completion and binds ide, ide2, ide3, qide, and idek"
        else
            echo "FAIL:Zsh _ide completion bindings:fn=${+functions[_ide]} ide='${_comps[ide]:-}' ide2='${_comps[ide2]:-}' ide3='${_comps[ide3]:-}' qide='${_comps[qide]:-}' idek='${_comps[idek]:-}'"
        fi
    )

    # 10. Verify _hs_recover_stale_cwd is registered at the front of precmd_functions (before _mise_hook_precmd) and preexec_functions, recovers recreated $PWD without firing chpwd, and ignores permanently removed $PWD
    (
        local stale_dir="$TEMP_HOME/stale-mount-test"
        mkdir -p "$stale_dir"
        source "$SCRIPT_DIR/dotfiles/.zshrc-addendum"
        local precmd_first="${precmd_functions[1]:-}"
        local preexec_first="${preexec_functions[1]:-}"
        local mise_idx="${precmd_functions[(I)_mise_hook_precmd]}"
        local order_ok=1
        if (( mise_idx > 0 && mise_idx <= ${precmd_functions[(I)_hs_recover_stale_cwd]} )); then
            order_ok=0
        fi
        cd "$stale_dir"
        rm -rf "$stale_dir"
        # Permanently missing $PWD must be a safe no-op
        _hs_recover_stale_cwd
        local still_missing=0
        [[ ! . -ef "$PWD" && ! -d "$PWD" ]] && still_missing=1
        # Recreated $PWD must self-heal via builtin cd -q -- "$PWD"
        mkdir -p "$stale_dir"
        echo "ok" > "$stale_dir/marker.txt"
        _hs_recover_stale_cwd
        local healed=0
        [[ -d . && . -ef "$PWD" && -f marker.txt ]] && healed=1
        cd "$TEMP_HOME"
        rm -rf "$stale_dir"
        if [ "$precmd_first" = "_hs_recover_stale_cwd" ] && \
           [ "$preexec_first" = "_hs_recover_stale_cwd" ] && \
           [ "$order_ok" -eq 1 ] && \
           [ "$still_missing" -eq 1 ] && \
           [ "$healed" -eq 1 ]; then
            echo "PASS:_hs_recover_stale_cwd runs first in precmd_functions (before _mise_hook_precmd) and preexec_functions, heals recreated \$PWD, and safely ignores unmounted/deleted paths"
        else
            echo "FAIL:_hs_recover_stale_cwd:precmd_first='$precmd_first' preexec_first='$preexec_first' order_ok='$order_ok' still_missing='$still_missing' healed='$healed'"
        fi
    )

    # 11. Verify Zsh v() runs unrecognized -* flags (-R, -O, -p) locally while routing +line/-c/-- to remote IDE Editor, and _p9k_vcs_parse_cfg handles even trailing backslashes and escaped quotes
    (
        local v_test_dir="$TEMP_HOME/zsh_v_wrap"
        mkdir -p "$v_test_dir/bin" "$v_test_dir/repo"
        local v_log="$v_test_dir/nvim_calls.log"
        local v_sock="$v_test_dir/mock-ide.sock"
        python3 -c 'import socket, sys; s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM); s.bind(sys.argv[1])' "$v_sock"
        cat > "$v_test_dir/bin/nvim" <<EOF
#!/usr/bin/env bash
printf '%s\n' "\$*" >> "$v_log"
if [[ "\$*" == *"--remote-expr 1"* ]]; then
    echo "1"
fi
EOF
        chmod +x "$v_test_dir/bin/nvim"
        (
            export PATH="$v_test_dir/bin:$PATH"
            export NVIM_IDE_SOCKET="$v_sock"
            unset TMUX TMUX_PANE NVIM_IDE_PANE
            source "$SCRIPT_DIR/dotfiles/.zsh-functions"
            cd "$v_test_dir/repo"
            touch alpha.txt beta.txt -- -dash.txt
            v -R alpha.txt
            v -O alpha.txt beta.txt
            v -p alpha.txt beta.txt
            v -c
            v +12 -c "set number" -- -dash.txt
        )
        local v_calls="$(<"$v_log")"
        local v_remote_calls="$(grep -- '--remote ' "$v_log" || true)"
        rm -f "$v_sock"

        local v_ed_listen_ok="1"
        if command -v tmux >/dev/null 2>&1; then
            local v_tmux_dir="$(make_tmux_sandbox_dir)"
            local v_ed_sock="$v_tmux_dir/nvim-ide-v_ed_zsh.sock"
            local v_ed_log="$v_tmux_dir/ed_nvim.log"
            : > "$v_ed_log"
            cat > "$v_test_dir/bin/nvim" <<EOF
#!/usr/bin/env bash
printf '%s\n' "\$*" >> "$v_ed_log"
EOF
            chmod +x "$v_test_dir/bin/nvim"
            TMUX_TMPDIR="$v_tmux_dir" XDG_RUNTIME_DIR="$v_tmux_dir" TMUX="" TMUX_PANE="" tmux -f /dev/null new-session -d -s v_ed_zsh -c "$v_test_dir/repo" "sleep 120"
            local v_ed_p="$(TMUX_TMPDIR="$v_tmux_dir" XDG_RUNTIME_DIR="$v_tmux_dir" TMUX="" TMUX_PANE="" tmux display-message -p -t '=v_ed_zsh:' '#{pane_id}')"
            local v_tm_p="$(TMUX_TMPDIR="$v_tmux_dir" XDG_RUNTIME_DIR="$v_tmux_dir" TMUX="" TMUX_PANE="" tmux split-window -v -P -F '#{pane_id}' -t '=v_ed_zsh:' -c "$v_test_dir/repo" "sleep 120")"
            TMUX_TMPDIR="$v_tmux_dir" XDG_RUNTIME_DIR="$v_tmux_dir" TMUX="" TMUX_PANE="" tmux set-option -p -t "$v_ed_p" @ide_role "editor"
            TMUX_TMPDIR="$v_tmux_dir" XDG_RUNTIME_DIR="$v_tmux_dir" TMUX="" TMUX_PANE="" tmux set-option -p -t "$v_tm_p" @ide_role "term"
            TMUX_TMPDIR="$v_tmux_dir" XDG_RUNTIME_DIR="$v_tmux_dir" TMUX="" TMUX_PANE="" tmux set-option -t '=v_ed_zsh:' @ide_editor_pane "$v_ed_p"
            TMUX_TMPDIR="$v_tmux_dir" XDG_RUNTIME_DIR="$v_tmux_dir" TMUX="" TMUX_PANE="" tmux set-option -t '=v_ed_zsh:' @ide_socket "$v_ed_sock"
            local v_tmux_env="$(TMUX_TMPDIR="$v_tmux_dir" XDG_RUNTIME_DIR="$v_tmux_dir" TMUX="" TMUX_PANE="" tmux display-message -p -t '=v_ed_zsh:' '#{socket_path},#{pid},0')"
            (
                export PATH="$v_test_dir/bin:$PATH"
                export TMUX_TMPDIR="$v_tmux_dir" XDG_RUNTIME_DIR="$v_tmux_dir" TMUX="$v_tmux_env" NVIM_IDE_SOCKET="$v_ed_sock"
                unset NVIM_IDE_PANE NVIM
                source "$SCRIPT_DIR/dotfiles/.zsh-functions"
                cd "$v_test_dir/repo"
                TMUX_PANE="$v_ed_p" v alpha.txt
                TMUX_PANE="$v_ed_p" v -O alpha.txt beta.txt
                TMUX_PANE="$v_ed_p" v --version
                TMUX_PANE="$v_ed_p" v -l script.lua
                TMUX_PANE="$v_ed_p" NVIM="/tmp/nested.sock" v alpha.txt
                TMUX_PANE="$v_tm_p" v alpha.txt
                TMUX_PANE="$v_tm_p" v -R alpha.txt
            )
            local ed_expected="$(printf '%s\n' "--listen $v_ed_sock alpha.txt" "--listen $v_ed_sock -O alpha.txt beta.txt" "--version" "-l script.lua" "alpha.txt" "alpha.txt" "-R alpha.txt")"
            local ed_actual="$(<"$v_ed_log")"
            if [ "$ed_actual" != "$ed_expected" ]; then
                v_ed_listen_ok="mock_mismatch:${ed_actual//$'\n'/|}"
            fi

            rm -f "$v_test_dir/bin/nvim"
            if [ "$v_ed_listen_ok" = "1" ] && command -v nvim >/dev/null 2>&1; then
                mkdir -p "$TEMP_HOME/.local/bin"
                ln -sf "$SCRIPT_DIR/bin/ide" "$TEMP_HOME/.local/bin/ide"
                printf 'one\ntwo\nthree\n' > "$v_test_dir/repo/heal_target.txt"
                TMUX_TMPDIR="$v_tmux_dir" XDG_RUNTIME_DIR="$v_tmux_dir" TMUX="" TMUX_PANE="" tmux respawn-pane -k -t "$v_ed_p" -c "$v_test_dir/repo" "env XDG_RUNTIME_DIR='$v_tmux_dir' TMPDIR='$v_tmux_dir' NVIM_LOG_FILE=/dev/null nvim --clean"
                local _t
                for _t in {1..80}; do
                    setopt local_options null_glob
                    local -a _ephems=("$v_tmux_dir"/nvim.*.0 "$v_tmux_dir"/nvim.*/nvim.*.0 "$v_tmux_dir"/nvim.*/*/nvim.*.0)
                    if (( ${#_ephems[@]} > 0 )) && [ "$(NVIM_LOG_FILE=/dev/null run_with_timeout 3 nvim --headless --server "${_ephems[1]}" --remote-expr 'len(nvim_list_uis())' </dev/null 2>/dev/null || true)" = "1" ]; then
                        break
                    fi
                    sleep 0.05
                done
                (
                    export HOME="$TEMP_HOME" TMUX_TMPDIR="$v_tmux_dir" XDG_RUNTIME_DIR="$v_tmux_dir" TMUX="$v_tmux_env" TMUX_PANE="$v_tm_p" NVIM_IDE_SOCKET="$v_ed_sock"
                    unset NVIM_IDE_PANE NVIM
                    source "$SCRIPT_DIR/dotfiles/.zsh-functions"
                    cd "$v_test_dir/repo"
                    v +2 heal_target.txt >/dev/null 2>&1
                ) || true
                local healed_state=""
                if [ -S "$v_ed_sock" ]; then
                    healed_state="$(NVIM_LOG_FILE=/dev/null run_with_timeout 5 nvim --headless --server "$v_ed_sock" --remote-expr 'expand("%:t") . ":" . line(".")' </dev/null 2>/dev/null || true)"
                fi
                if [ "$healed_state" != "heal_target.txt:2" ]; then
                    v_ed_listen_ok="heal_mismatch:$healed_state"
                fi
                if [ "$v_ed_listen_ok" = "1" ]; then
                    rm -f "$v_ed_sock"
                    (
                        export HOME="$TEMP_HOME" TMUX_TMPDIR="$v_tmux_dir" XDG_RUNTIME_DIR="$v_tmux_dir" TMUX="$v_tmux_env" TMUX_PANE="$v_ed_p" NVIM_IDE_SOCKET="$v_ed_sock"
                        unset NVIM_IDE_PANE NVIM
                        source "$SCRIPT_DIR/dotfiles/.zsh-functions"
                        cd "$v_test_dir/repo"
                        v +3 heal_target.txt >/dev/null 2>&1
                    ) || true
                    local sub_state="$(NVIM_LOG_FILE=/dev/null run_with_timeout 5 nvim --headless --server "$v_ed_sock" --remote-expr 'expand("%:t") . ":" . line(".")' </dev/null 2>/dev/null || true)"
                    if [ "$sub_state" != "heal_target.txt:3" ]; then
                        v_ed_listen_ok="subshell_heal_mismatch:$sub_state"
                    elif command -v timeout >/dev/null 2>&1; then
                        cat > "$v_test_dir/bin/timeout" <<'EOF'
#!/usr/bin/env bash
exit 124
EOF
                        chmod +x "$v_test_dir/bin/timeout"
                        cat > "$v_test_dir/bin/nvim" <<'EOF'
#!/usr/bin/env bash
exit 0
EOF
                        chmod +x "$v_test_dir/bin/nvim"
                        (
                            export PATH="$v_test_dir/bin:$PATH" HOME="$TEMP_HOME" NVIM_IDE_SOCKET="$v_ed_sock"
                            unset TMUX TMUX_PANE NVIM_IDE_PANE NVIM
                            source "$SCRIPT_DIR/dotfiles/.zsh-functions"
                            cd "$v_test_dir/repo"
                            v -R alpha.txt >/dev/null 2>&1
                            v alpha.txt >/dev/null 2>&1
                        ) || true
                        rm -f "$v_test_dir/bin/timeout" "$v_test_dir/bin/nvim"
                        if [ ! -S "$v_ed_sock" ]; then
                            v_ed_listen_ok="timeout_unlinked_live_sock"
                        fi
                    fi
                fi
            fi
            if [ -S "$v_ed_sock" ] && command -v nvim >/dev/null 2>&1; then
                NVIM_LOG_FILE=/dev/null run_with_timeout 2 nvim --headless --server "$v_ed_sock" --remote-send '<C-\><C-n><Cmd>qall!<CR>' </dev/null >/dev/null 2>&1 || true
            fi
            TMUX="" TMUX_PANE="" tmux -S "$v_tmux_dir/tmux-$(id -u)/default" kill-server >/dev/null 2>&1 || true
            rm -rf "$v_tmux_dir"
        fi

        cd "$v_test_dir/repo"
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
        P10K_SEG_ICON="" P10K_SEG_TEXT=""
        prompt_vcs
        local zsh_esc_icon="$P10K_SEG_ICON"
        local zsh_esc_seg="$P10K_SEG_TEXT"
        cd "$TEMP_HOME"
        rm -rf "$v_test_dir"

        if [[ $'\n'"$v_calls"$'\n' == *$'\n'"-R alpha.txt"$'\n'* ]] && \
           [[ $'\n'"$v_calls"$'\n' == *$'\n'"-O alpha.txt beta.txt"$'\n'* ]] && \
           [[ $'\n'"$v_calls"$'\n' == *$'\n'"-p alpha.txt beta.txt"$'\n'* ]] && \
           [[ $'\n'"$v_calls"$'\n' == *$'\n'"-c"$'\n'* ]] && \
           [[ "$v_remote_calls" != *"alpha.txt"* ]] && \
           [[ "$v_remote_calls" == *"--server $v_sock --remote $v_test_dir/repo/-dash.txt"* ]] && \
           [[ "$v_calls" == *'execute("12")'* ]] && \
           [[ "$v_calls" == *'execute("set number")'* ]] && \
           [ "$v_ed_listen_ok" = "1" ] && \
           [[ "$zsh_esc_icon" == *""* ]] && \
           [[ "$zsh_esc_seg" == *"https://gitlab.com/acme/repo/-/merge_requests/88"* ]] && \
           [[ "$zsh_esc_seg" == *"@%F{"*"88"* ]]; then
            echo "PASS:Zsh v() runs unrecognized -* flags (-R, -O, -p) locally while routing +line/-c/-- to remote IDE Editor, and _p9k_vcs_parse_cfg handles even trailing backslashes and escaped quotes"
        else
            echo "FAIL:Zsh v() flag routing or .git/config escaping:v_calls='${v_calls//$'\n'/ | }' ed_listen='$v_ed_listen_ok' icon='$zsh_esc_icon' seg='${(V)zsh_esc_seg}'"
        fi
    )
}

run_zsh_subtest test_addendum

# M8 regression: interactive zsh -i preserves caller-prepended PATH entries ahead of ~/.local/bin and mise/shims
zsh_i_home="$(mktemp -d)"
mkdir -p "$zsh_i_home/.local/bin" "$zsh_i_home/.local/share/mise/shims" "$zsh_i_home/caller_override"
printf 'source "%s/dotfiles/.zshenv-addendum"\n' "$SCRIPT_DIR" > "$zsh_i_home/.zshenv"
printf 'source "%s/dotfiles/.zshrc-addendum"\n' "$SCRIPT_DIR" > "$zsh_i_home/.zshrc"
zsh_i_path_out="$(HOME="$zsh_i_home" XDG_DATA_HOME="$zsh_i_home/.local/share" PATH="$zsh_i_home/caller_override:/usr/bin:/bin" zsh -i -c 'print -r -- "$PATH"' </dev/null 2>/dev/null || true)"
rm -rf "$zsh_i_home"
if [[ "$zsh_i_path_out" == "$zsh_i_home/caller_override:"* ]] && \
   [[ "$zsh_i_path_out" == *"$zsh_i_home/.local/bin:"*"/usr/bin"* ]] && \
   [[ "$zsh_i_path_out" == *"$zsh_i_home/.local/share/mise/shims:"*"/usr/bin"* ]]; then
    pass "Interactive zsh -i preserves caller PATH prefix ahead of ~/.local/bin and mise/shims while keeping toolchains ahead of /usr/bin"
else
    fail "Interactive zsh -i caller PATH preservation" "Expected caller_override first and ~/.local/bin + mise/shims before /usr/bin, got: $zsh_i_path_out"
fi

# Phase 1 security regressions: Zsh OSC 8 control-byte guard and git ls-remote leading '-' guard
zsh_sec_dir="$(mktemp -d)"
zsh_sec_out="$(Z_SEC_DIR="$zsh_sec_dir" Z_P10K_VCS="$SCRIPT_DIR/dotfiles/.config/shell/p10k-vcs.zsh" zsh -f -c '
    emulate -L zsh
    source "$Z_P10K_VCS"
    git init -q -b feat/sec "$Z_SEC_DIR/repo"
    git -C "$Z_SEC_DIR/repo" config user.email t@e.com
    git -C "$Z_SEC_DIR/repo" config user.name T
    print -r -- hi > "$Z_SEC_DIR/repo/a"
    git -C "$Z_SEC_DIR/repo" add a
    git -C "$Z_SEC_DIR/repo" commit -qm init
    git -C "$Z_SEC_DIR/repo" remote add origin "--upload-pack=touch $Z_SEC_DIR/pwned"
    GIT_PR_CACHE_DIR="$Z_SEC_DIR/cache" _p9k_vcs_refresh_pr_cache "$Z_SEC_DIR/repo" "$Z_SEC_DIR/repo/.git" "feat/sec" "origin" "--upload-pack=touch $Z_SEC_DIR/pwned" "" "$Z_SEC_DIR/cache/r.state" ""
    bad_url=$'\''https://example.com/1\x07\x1b]52;c;AAAA\x07'\''
    git -C "$Z_SEC_DIR/repo" config branch.feat/sec.pr 9
    git -C "$Z_SEC_DIR/repo" config branch.feat/sec.prurl "$bad_url"
    cd "$Z_SEC_DIR/repo"
    POWERLEVEL9K_VCS_HYPERLINK=true _p9k_solarized_prompt_vcs
    [[ ! -e "$Z_SEC_DIR/pwned" ]] && print -r -- "LS_OK"
    [[ "$my_git_format" != *$'\''\x1b]52'\''* ]] && print -r -- "OSC_OK"
' </dev/null 2>/dev/null || true)"
rm -rf "$zsh_sec_dir"
if [[ "$zsh_sec_out" == *"LS_OK"* && "$zsh_sec_out" == *"OSC_OK"* ]]; then
    pass "Zsh p10k-vcs guards git ls-remote against leading '-' URLs and blocks control bytes in OSC 8 hyperlinks"
else
    fail "Zsh p10k-vcs security regressions" "Output: $zsh_sec_out"
fi

# Verify jj default aliases, jsync function, and jj-first p10k-vcs prompt rendering
zsh_jj_alias_out="$(zsh -f -c '
    source "'"$SCRIPT_DIR"'/dotfiles/.config/shell/aliases-core.sh"
    source "'"$SCRIPT_DIR"'/dotfiles/.config/shell/functions.sh"
    local missing="" a
    for a in jst jl jla jd jn jdesc jsq jrb jundo jup jtug jpush jws; do
        whence -w "$a" 2>/dev/null | grep -Fq "alias" || missing+="$a "
    done
    whence -w jsync 2>/dev/null | grep -Fq "function" || missing+="jsync "
    print -r -- "${missing:-OK}"
' 2>/dev/null || true)"
if [[ "$zsh_jj_alias_out" == "OK" ]]; then
    pass "Zsh loads all 13 default jj aliases (jst..jws) and jsync() function"
else
    fail "Zsh jj aliases and jsync" "Missing: $zsh_jj_alias_out"
fi

if command -v jj >/dev/null 2>&1; then
    zsh_jj_dir="$(mktemp -d)"
    zsh_jj_out="$(Z_JJ_DIR="$zsh_jj_dir" Z_P10K_VCS="$SCRIPT_DIR/dotfiles/.config/shell/p10k-vcs.zsh" zsh -f -c '
        emulate -L zsh
        source "$Z_P10K_VCS"
        local P10K_SEG_BG="" P10K_SEG_FG="" P10K_SEG_ICON="" P10K_SEG_TEXT=""
        p10k() {
            [[ $1 == segment ]] || return 0
            shift
            local OPTIND=1 OPTARG="" opt=""
            while getopts ":s:b:f:i:t:" opt; do
                case $opt in
                    b) P10K_SEG_BG="$OPTARG" ;;
                    f) P10K_SEG_FG="$OPTARG" ;;
                    i) P10K_SEG_ICON="$OPTARG" ;;
                    t) P10K_SEG_TEXT="$OPTARG" ;;
                esac
            done
        }
        local fail=""
        local crow=$'\''\uEDEA '\''
        local ahead=$'\''\u21E1'\''
        local xsym=$'\''\u00D7'\''
        local repo="$Z_JJ_DIR/repo"
        git init -q -b main "$repo"
        git -C "$repo" config user.email t@e.com
        git -C "$repo" config user.name T
        git -C "$repo" remote add origin git@github.com:lock14/demo.git
        print -r -- hi > "$repo/a"
        git -C "$repo" add a
        git -C "$repo" commit -qm init
        jj --config user.name=T --config user.email=t@e.com git init --colocate "$repo" >/dev/null 2>&1
        jj --no-pager -R "$repo" config set --repo user.name T >/dev/null 2>&1
        jj --no-pager -R "$repo" config set --repo user.email t@e.com >/dev/null 2>&1
        jj --no-pager -R "$repo" bookmark create feat/jj-zsh -r @ >/dev/null 2>&1
        print -r -- $'\''\n[branch "feat/jj-zsh"]\n\tpr = 77\n'\'' >> "$repo/.git/config"
        print -r -- dirty >> "$repo/a"
        cd "$repo"

        # 1. Undescribed dirty @ on GitHub colocated jj repo (change-first, crow, PR badge, !1, ?)
        P10K_SEG_ICON="" P10K_SEG_TEXT="" P10K_SEG_FG=""
        POWERLEVEL9K_VCS_HYPERLINK=true _p9k_solarized_prompt_vcs
        local s_undesc="$P10K_SEG_TEXT"
        [[ $P10K_SEG_ICON == $'\''\uF113'\'' ]] || fail+="gh_icon($P10K_SEG_ICON) "
        [[ $P10K_SEG_FG == "#B58900" ]] || fail+="undesc_fg($P10K_SEG_FG) "
        [[ $s_undesc == *"$crow"* ]] || fail+="no_crow "
        [[ $s_undesc == *"$crow"[a-z][a-z][a-z][a-z]*" %F{#B58900}feat/jj-zsh"* ]] || fail+="order_or_color($s_undesc) "
        [[ $s_undesc == *"@%F{"*"77"* && $s_undesc == *"https://github.com/lock14/demo/pull/77"* ]] || fail+="pr_link "
        [[ $s_undesc == *"!1"* && $s_undesc == *"?"* ]] || fail+="dirty_undesc($s_undesc) "

        # 2. Described dirty @ drops ?
        jj --no-pager -R "$repo" describe -m "wip" >/dev/null 2>&1
        P10K_SEG_TEXT=""
        _p9k_solarized_prompt_vcs
        [[ $P10K_SEG_TEXT == *"!1"* && $P10K_SEG_TEXT != *"?"* ]] || fail+="desc_q($P10K_SEG_TEXT) "

        # 3a. Clean empty undescribed @ above feat/jj-zsh -> green, NO ⇡
        jj --no-pager -R "$repo" new >/dev/null 2>&1
        P10K_SEG_TEXT="" P10K_SEG_FG=""
        _p9k_solarized_prompt_vcs
        [[ $P10K_SEG_FG == "#859900" ]] || fail+="empty_ahead_fg($P10K_SEG_FG) "
        [[ $P10K_SEG_TEXT == *"feat/jj-zsh"* && $P10K_SEG_TEXT != *"$ahead"* ]] || fail+="empty_ahead($P10K_SEG_TEXT) "

        # 3b. One described commit below empty @ -> clean green, ⇡1
        jj --no-pager -R "$repo" describe -m "c1" >/dev/null 2>&1
        jj --no-pager -R "$repo" new >/dev/null 2>&1
        P10K_SEG_TEXT="" P10K_SEG_FG=""
        _p9k_solarized_prompt_vcs
        [[ $P10K_SEG_FG == "#859900" ]] || fail+="ahead1_fg($P10K_SEG_FG) "
        [[ $P10K_SEG_TEXT == *"feat/jj-zsh"* && $P10K_SEG_TEXT == *"${ahead}%F{#859900}1"* ]] || fail+="ahead1($P10K_SEG_TEXT) "

        # 3c. Two described commits below empty @ -> clean green, ⇡2, no !, no ?
        jj --no-pager -R "$repo" describe -m "c2" >/dev/null 2>&1
        jj --no-pager -R "$repo" new >/dev/null 2>&1
        P10K_SEG_TEXT="" P10K_SEG_FG=""
        _p9k_solarized_prompt_vcs
        [[ $P10K_SEG_FG == "#859900" ]] || fail+="ahead_fg($P10K_SEG_FG) "
        [[ $P10K_SEG_TEXT == *"feat/jj-zsh"* && $P10K_SEG_TEXT == *"${ahead}%F{#859900}2"* ]] || fail+="ahead2($P10K_SEG_TEXT) "
        [[ $P10K_SEG_TEXT != *"!"* && $P10K_SEG_TEXT != *"?"* ]] || fail+="ahead_dirty($P10K_SEG_TEXT) "

        # 4. Shared-commit multi-workspace isolation
        local ws2="$Z_JJ_DIR/agent-1"
        jj --no-pager -R "$repo" workspace add --name agent-1 "$ws2" >/dev/null 2>&1
        local cid
        cid=$(jj --no-pager -R "$repo" log --no-graph -r "@" -T "change_id.short()")
        jj --no-pager -R "$ws2" edit "$cid" >/dev/null 2>&1
        P10K_SEG_TEXT=""
        _p9k_solarized_prompt_vcs
        [[ $P10K_SEG_TEXT != *"agent-1@"* ]] || fail+="default_leaked_ws($P10K_SEG_TEXT) "
        cd "$ws2"
        P10K_SEG_TEXT=""
        _p9k_solarized_prompt_vcs
        [[ $P10K_SEG_TEXT == *"agent-1@"* ]] || fail+="ws2_missing_ws($P10K_SEG_TEXT) "

        # 5. Local-only jj repo: no git host icon, crow-only prefix
        local local_repo="$Z_JJ_DIR/local"
        jj --config user.name=T --config user.email=t@e.com git init --colocate "$local_repo" >/dev/null 2>&1
        jj --no-pager -R "$local_repo" config set --repo user.name T >/dev/null 2>&1
        jj --no-pager -R "$local_repo" config set --repo user.email t@e.com >/dev/null 2>&1
        cd "$local_repo"
        P10K_SEG_ICON="SENTINEL" P10K_SEG_TEXT=""
        _p9k_solarized_prompt_vcs
        [[ -z $P10K_SEG_ICON ]] || fail+="local_host_icon($P10K_SEG_ICON) "
        [[ $P10K_SEG_TEXT == *"$crow"* && $P10K_SEG_TEXT != *"$ahead"* ]] || fail+="zero_bm($P10K_SEG_TEXT) "

        # 6. Untracked remote bookmark (origin/main) only
        local remote_bare="$Z_JJ_DIR/remote.git"
        local rem_repo="$Z_JJ_DIR/rem"
        git init -q --bare "$remote_bare"
        jj --config user.name=T --config user.email=t@e.com git init --colocate "$rem_repo" >/dev/null 2>&1
        jj --no-pager -R "$rem_repo" config set --repo user.name T >/dev/null 2>&1
        jj --no-pager -R "$rem_repo" config set --repo user.email t@e.com >/dev/null 2>&1
        git -C "$rem_repo" remote add origin "$remote_bare"
        print -r -- one > "$rem_repo/f"
        jj --no-pager -R "$rem_repo" describe -m "init" >/dev/null 2>&1
        jj --no-pager -R "$rem_repo" bookmark create main -r @ >/dev/null 2>&1
        jj --no-pager -R "$rem_repo" git push --bookmark main >/dev/null 2>&1
        jj --no-pager -R "$rem_repo" new main >/dev/null 2>&1
        jj --no-pager -R "$rem_repo" bookmark untrack main --remote origin >/dev/null 2>&1
        jj --no-pager -R "$rem_repo" bookmark delete main >/dev/null 2>&1
        cd "$rem_repo"
        P10K_SEG_TEXT=""
        _p9k_solarized_prompt_vcs
        [[ $P10K_SEG_TEXT == *" %F{#859900}main"* && $P10K_SEG_TEXT != *"$ahead"* ]] || fail+="untracked_rbm_empty($P10K_SEG_TEXT) "
        jj --no-pager -R "$rem_repo" describe -m "work" >/dev/null 2>&1
        P10K_SEG_TEXT=""
        _p9k_solarized_prompt_vcs
        [[ $P10K_SEG_TEXT == *" %F{#859900}main"* && $P10K_SEG_TEXT == *"${ahead}%F{#859900}1"* ]] || fail+="untracked_rbm($P10K_SEG_TEXT) "

        # 7. Conflict commit renders orange #CB4B16 and ×
        local cnf_repo="$Z_JJ_DIR/cnf"
        jj --config user.name=T --config user.email=t@e.com git init --colocate "$cnf_repo" >/dev/null 2>&1
        jj --no-pager -R "$cnf_repo" config set --repo user.name T >/dev/null 2>&1
        jj --no-pager -R "$cnf_repo" config set --repo user.email t@e.com >/dev/null 2>&1
        print -r -- base > "$cnf_repo/c.txt"
        jj --no-pager -R "$cnf_repo" describe -m "base" >/dev/null 2>&1
        local base_cid
        base_cid=$(jj --no-pager -R "$cnf_repo" log --no-graph -r "@" -T "change_id.short()")
        jj --no-pager -R "$cnf_repo" new "$base_cid" -m "left" >/dev/null 2>&1
        print -r -- left > "$cnf_repo/c.txt"
        local left_cid
        left_cid=$(jj --no-pager -R "$cnf_repo" log --no-graph -r "@" -T "change_id.short()")
        jj --no-pager -R "$cnf_repo" new "$base_cid" -m "right" >/dev/null 2>&1
        print -r -- right > "$cnf_repo/c.txt"
        local right_cid
        right_cid=$(jj --no-pager -R "$cnf_repo" log --no-graph -r "@" -T "change_id.short()")
        jj --no-pager -R "$cnf_repo" new "$left_cid" "$right_cid" -m "merge" >/dev/null 2>&1
        cd "$cnf_repo"
        P10K_SEG_FG="" P10K_SEG_TEXT=""
        _p9k_solarized_prompt_vcs
        [[ $P10K_SEG_FG == "#CB4B16" && $P10K_SEG_TEXT == *"$xsym"* ]] || fail+="conflict($P10K_SEG_FG|$P10K_SEG_TEXT) "

        print -r -- "${fail:-OK}"
    ' </dev/null 2>/dev/null || true)"
    rm -rf "$zsh_jj_dir"
    if [[ "$zsh_jj_out" == "OK" ]]; then
        pass "Zsh p10k-vcs renders jj-native crow prompt (change-first, uniform state color, ⇡N, ?, ×, ws isolation, local crow-only, untracked remote)"
    else
        fail "Zsh p10k-vcs jj prompt" "Output: $zsh_jj_out"
    fi
else
    skip "Zsh p10k-vcs jj prompt" "jj not installed" "jj"
fi

test_summary
