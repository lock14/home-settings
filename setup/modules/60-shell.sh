#!/bin/bash
# Stage 60: Shell environment (Oh-My-Zsh, Powerlevel10k, Bash hooks, Completions).

set -euo pipefail

MODULE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SETUP_DIR="$(cd "$MODULE_DIR/.." && pwd)"
REPO_DIR="$(cd "$SETUP_DIR/.." && pwd)"

# shellcheck source=/dev/null
. "$SETUP_DIR/lib/log.sh"
# shellcheck source=/dev/null
. "$SETUP_DIR/lib/os.sh"
# shellcheck source=/dev/null
. "$SETUP_DIR/lib/shell-env.sh"

OS="${OS:-$(detect_os)}"
DRY_RUN="${DRY_RUN:-false}"
SKIP_TOOLS="${SKIP_TOOLS:-false}"
SKIP_ZSH="${SKIP_ZSH:-false}"
SKIP_BASH="${SKIP_BASH:-false}"
SKIP_COMPLETIONS="${SKIP_COMPLETIONS:-false}"

# 1. Zsh, Oh-My-Zsh & Powerlevel10k
if [ "$SKIP_ZSH" = false ]; then
    echo "  Configuring Zsh, Oh-My-Zsh, plugins, and Powerlevel10k..."
    if [ "$DRY_RUN" = true ]; then
        echo "  [DryRun] Installing Oh-My-Zsh, Powerlevel10k, zsh-autosuggestions, syntax-highlighting, and completions"
        echo "  [DryRun] Adding source ~/.zshenv-addendum to ~/.zshenv and source ~/.zshrc-addendum to ~/.zshrc"
    else
        ZSH_DIR="${ZSH:-$HOME/.oh-my-zsh}"
        OMZ_REPO_URL="https://github.com/ohmyzsh/ohmyzsh.git"
        OMZ_PINNED_COMMIT="f8277e5043302a15094bedffcaca48e497fbcbac"
        if [ ! -d "$ZSH_DIR" ]; then
            omz_tmp="${ZSH_DIR}.tmp.$$"
            rm -rf "$omz_tmp"
            mkdir -p "$omz_tmp"
            if git -C "$omz_tmp" init -q && \
               git -C "$omz_tmp" remote add origin "$OMZ_REPO_URL" && \
               retry_cmd 3 2 git -C "$omz_tmp" fetch --depth=1 origin "$OMZ_PINNED_COMMIT" && \
               git -C "$omz_tmp" checkout -q -B master FETCH_HEAD; then
                mv "$omz_tmp" "$ZSH_DIR"
            else
                rm -rf "$omz_tmp"
                echo "Error: Failed to install Oh-My-Zsh at commit $OMZ_PINNED_COMMIT" >&2
                exit 1
            fi
        fi

        ZSH_CUSTOM_DIR="${ZSH_CUSTOM:-$HOME/.oh-my-zsh/custom}"
        mkdir -p "$ZSH_CUSTOM_DIR/themes" "$ZSH_CUSTOM_DIR/plugins"

        zsh_repos=(
            "https://github.com/romkatv/powerlevel10k.git|$ZSH_CUSTOM_DIR/themes/powerlevel10k|00919c410b0b831044202028b0d77caa1a3a2f5a"
            "https://github.com/zsh-users/zsh-autosuggestions.git|$ZSH_CUSTOM_DIR/plugins/zsh-autosuggestions|85919cd1ffa7d2d5412f6d3fe437ebdbeeec4fc5"
            "https://github.com/zsh-users/zsh-syntax-highlighting.git|$ZSH_CUSTOM_DIR/plugins/zsh-syntax-highlighting|018091c7374aaa1ff5dd352e9c180fbe3dcdab28"
            "https://github.com/zsh-users/zsh-completions.git|$ZSH_CUSTOM_DIR/plugins/zsh-completions|bb0a038d1f15020cfe5236e6979cf917bb004791"
        )
        zsh_pids=()
        _cleanup_zsh_clones() {
            local p
            for p in "${zsh_pids[@]:-}"; do
                kill "$p" 2>/dev/null || true
            done
        }
        trap _cleanup_zsh_clones EXIT INT TERM
        for spec in "${zsh_repos[@]}"; do
            IFS='|' read -r z_url z_dest z_sha <<< "$spec"
            sync_git_plugin_repo "$z_url" "$z_dest" "$z_sha" &
            zsh_pids+=("$!")
        done
        clone_rc=0
        for pid in "${zsh_pids[@]}"; do
            if ! wait "$pid"; then
                clone_rc=1
            fi
        done
        trap - EXIT INT TERM
        if [ "$clone_rc" -ne 0 ]; then
            echo "Error: Failed to synchronize one or more Oh-My-Zsh plugins/themes." >&2
            exit 1
        fi

        if [ ! -f "$HOME/.zshrc" ]; then
            if [ -f "$ZSH_DIR/templates/zshrc.zsh-template" ]; then
                cp "$ZSH_DIR/templates/zshrc.zsh-template" "$HOME/.zshrc"
            else
                touch "$HOME/.zshrc"
            fi
        elif [ -f "$ZSH_DIR/templates/zshrc.zsh-template" ] && \
             ! grep -Eq '^[[:space:]]*([^#]*[;&|][[:space:]]*)?(source|\.)[[:space:]][^#]*(oh-my-zsh\.sh|powerlevel10k\.zsh-theme)' "$HOME/.zshrc"; then
            zshrc_bak="$(backup_existing_path "$HOME/.zshrc")"
            cp "$ZSH_DIR/templates/zshrc.zsh-template" "$HOME/.zshrc"
            echo "  Backed up existing non-Oh-My-Zsh ~/.zshrc to $zshrc_bak and initialized Oh-My-Zsh template."
        fi

        if [ -f "$HOME/.zshrc" ] && [ ! -L "$HOME/.zshrc" ]; then
            sed_in_place "$HOME/.zshrc" 's|ZSH_THEME="robbyrussell"|ZSH_THEME="powerlevel10k/powerlevel10k"|g'
            sed_in_place "$HOME/.zshrc" 's|plugins=(git)|plugins=(git zsh-autosuggestions zsh-syntax-highlighting zsh-completions)|g'
            sed_in_place "$HOME/.zshrc" -E 's/[[:space:]]*fzf-zsh-plugin//g'
        fi
        if [ -f "$HOME/.zshrc" ] && [ ! -L "$HOME/.zshrc" ] && \
           ! grep -Eq '^[[:space:]]*(zstyle[[:space:]]+['"'"'"]?:omz:update['"'"'"]?|DISABLE_AUTO_UPDATE=)' "$HOME/.zshrc" && \
           grep -Eq '^[[:space:]]*([^#]*[;&|][[:space:]]*)?(source|\.)[[:space:]][^#]*oh-my-zsh\.sh' "$HOME/.zshrc"; then
            tmp_zshrc="$(mktemp "$HOME/.zshrc.tmp.XXXXXX")"
            trap 'rm -f "$tmp_zshrc" 2>/dev/null || true' EXIT INT TERM
            cp -p "$HOME/.zshrc" "$tmp_zshrc" 2>/dev/null || true
            awk -v q="'" '
                !inserted && /^[[:space:]]*([^#]*[;&|][[:space:]]*)?(source|\.)[[:space:]][^#]*oh-my-zsh\.sh/ {
                    print "zstyle " q ":omz:update" q " mode disabled"
                    inserted = 1
                }
                { print }
            ' "$HOME/.zshrc" > "$tmp_zshrc"
            mv -f "$tmp_zshrc" "$HOME/.zshrc"
            trap - EXIT INT TERM
        fi
        ensure_shell_rc_hook "$HOME/.zshenv" ".zshenv-addendum"
        ensure_shell_rc_hook "$HOME/.zshrc" ".zshrc-addendum"
    fi
fi

# 2. Bash Configuration
if [ "$SKIP_BASH" = false ]; then
    if [ "$DRY_RUN" = true ]; then
        echo "  [DryRun] Adding source ~/.bashrc-addendum to ~/.bashrc"
    else
        ensure_shell_rc_hook "$HOME/.bashrc" ".bashrc-addendum"
    fi
fi

# 3. CLI Completions
if [ "$SKIP_COMPLETIONS" = false ]; then
    COMPLETIONS_DIR="$HOME/.zsh/completions"
    if [ "$DRY_RUN" = true ]; then
        echo "  [DryRun] Generating CLI tab completions in $COMPLETIONS_DIR"
    else
        strict_completions=true
        [ "$SKIP_TOOLS" = true ] && strict_completions=false
        sync_zsh_cli_completions "$COMPLETIONS_DIR" "$strict_completions" "$REPO_DIR/.mise.toml"
    fi
fi

# 4. Default Login Shell
if [ "$SKIP_ZSH" = false ] && [ -t 0 ] && command -v chsh >/dev/null 2>&1; then
    target_user="${USER:-$(whoami)}"
    CURRENT_SHELL=""
    if command -v getent >/dev/null 2>&1; then
        CURRENT_SHELL="$(getent passwd "$target_user" 2>/dev/null | cut -d: -f7 || true)"
    elif [ "$OS" = "macos" ] && command -v dscl >/dev/null 2>&1; then
        CURRENT_SHELL="$(dscl . -read "/Users/$target_user" UserShell 2>/dev/null | awk '{print $2; exit}' || true)"
    fi
    [ -n "$CURRENT_SHELL" ] || CURRENT_SHELL="${SHELL:-}"
    ZSH_BIN="$(command -v zsh 2>/dev/null || true)"
    if [ -n "$ZSH_BIN" ] && [ "$CURRENT_SHELL" != "$ZSH_BIN" ]; then
        echo "  Changing default login shell to Zsh ($ZSH_BIN)..."
        run_cmd chsh -s "$ZSH_BIN" || true
    fi
fi
