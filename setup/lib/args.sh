#!/bin/bash
# Shared CLI argument parsing helpers for setup.sh.

require_opt_arg() {
    local flag="$1"
    local val="${2:-}"
    local hint="$3"
    if [ -z "$val" ] || [[ "$val" == -* ]]; then
        echo "Error: $flag requires $hint" >&2
        exit 1
    fi
}

append_csv_unique() {
    local current="$1"
    local item="$2"
    case ",$current," in
        *,"$item",*) printf '%s' "$current" ;;
        ",,") printf '%s' "$item" ;;
        *) printf '%s' "$current,$item" ;;
    esac
}

parse_db_list() {
    local raw="$1" tok
    local -a items=()
    IFS=',' read -r -a items <<< "$raw"
    [ "${#items[@]}" -gt 0 ] || {
        echo "Error: --db requires at least one engine (postgres, mariadb, all, or none)" >&2
        exit 1
    }
    for tok in "${items[@]}"; do
        tok="${tok#"${tok%%[![:space:]]*}"}"
        tok="${tok%"${tok##*[![:space:]]}"}"
        case "$tok" in
            none)
                export DB_CHOICE="none"
                ;;
            all)
                export SKIP_DB=false
                export DB_CHOICE="all"
                ;;
            postgres)
                export SKIP_DB=false
                case "${DB_CHOICE:-none}" in
                    none|postgres) export DB_CHOICE="postgres" ;;
                    *) export DB_CHOICE="all" ;;
                esac
                ;;
            mariadb)
                export SKIP_DB=false
                case "${DB_CHOICE:-none}" in
                    none|mariadb) export DB_CHOICE="mariadb" ;;
                    *) export DB_CHOICE="all" ;;
                esac
                ;;
            *)
                echo "Error: '$tok' is not a supported --db engine (expected: postgres, mariadb, all, or none)" >&2
                exit 1
                ;;
        esac
    done
}

parse_gui_list() {
    local raw="$1" tok
    local -a items=()
    IFS=',' read -r -a items <<< "$raw"
    [ "${#items[@]}" -gt 0 ] || {
        echo "Error: --gui requires an app list (all, none, ghostty, chrome, code, intellij, intellij-ultimate)" >&2
        exit 1
    }
    for tok in "${items[@]}"; do
        tok="${tok#"${tok%%[![:space:]]*}"}"
        tok="${tok%"${tok##*[![:space:]]}"}"
        case "$tok" in
            none)
                export INSTALL_GHOSTTY=false
                export INSTALL_CHROME=false
                export INSTALL_APPS=false
                export IDE_NAMES=""
                export IDE_NAME="none"
                ;;
            all)
                export INSTALL_GHOSTTY=true
                export INSTALL_CHROME=true
                export INSTALL_APPS=true
                if [ -z "${IDE_NAMES:-}" ]; then
                    export IDE_NAMES="code"
                    export IDE_NAME="code"
                fi
                ;;
            ghostty)
                export INSTALL_GHOSTTY=true
                ;;
            chrome)
                export INSTALL_CHROME=true
                ;;
            code|intellij|intellij-ultimate)
                export INSTALL_APPS=true
                export IDE_NAMES
                IDE_NAMES="$(append_csv_unique "${IDE_NAMES:-}" "$tok")"
                export IDE_NAME="${IDE_NAMES%%,*}"
                ;;
            *)
                echo "Error: '$tok' is not a supported --gui app (expected: all, none, ghostty, chrome, code, intellij, intellij-ultimate)" >&2
                exit 1
                ;;
        esac
    done
}

parse_skip_list() {
    local raw="$1" tok
    local -a items=()
    IFS=',' read -r -a items <<< "$raw"
    [ "${#items[@]}" -gt 0 ] || {
        echo "Error: --skip requires one or more stage names" >&2
        exit 1
    }
    for tok in "${items[@]}"; do
        tok="${tok#"${tok%%[![:space:]]*}"}"
        tok="${tok%"${tok##*[![:space:]]}"}"
        case "$tok" in
            packages)    export SKIP_PACKAGES=true ;;
            db)          export SKIP_DB=true; export DB_CHOICE="none" ;;
            dotfiles)    export SKIP_DOTFILES=true ;;
            bin)         export SKIP_BIN=true ;;
            fonts)       export SKIP_FONTS=true ;;
            tools)       export SKIP_TOOLS=true ;;
            nvim)        export SKIP_NVIM=true ;;
            vim)         export SKIP_VIM=true ;;
            zsh)         export SKIP_ZSH=true ;;
            bash)        export SKIP_BASH=true ;;
            completions) export SKIP_COMPLETIONS=true ;;
            terminal)    export SKIP_TERMINAL=true ;;
            hooks)       export SKIP_HOOKS=true ;;
            *)
                echo "Error: Unknown --skip stage '$tok' (expected: packages, db, dotfiles, bin, fonts, tools, nvim, vim, zsh, bash, completions, terminal, hooks)" >&2
                exit 1
                ;;
        esac
    done
}

parse_uninstall_list() {
    local raw="$1" tok
    local -a items=()
    IFS=',' read -r -a items <<< "$raw"
    [ "${#items[@]}" -gt 0 ] || {
        echo "Error: --uninstall requires a target (all, dotfiles, fonts, or bin)" >&2
        exit 1
    }
    for tok in "${items[@]}"; do
        tok="${tok#"${tok%%[![:space:]]*}"}"
        tok="${tok%"${tok##*[![:space:]]}"}"
        case "$tok" in
            all)
                export UNINSTALL_TARGETS="all"
                return 0
                ;;
            dotfiles|fonts|bin)
                if [ "${UNINSTALL_TARGETS:-}" != "all" ]; then
                    export UNINSTALL_TARGETS
                    UNINSTALL_TARGETS="$(append_csv_unique "${UNINSTALL_TARGETS:-}" "$tok")"
                fi
                ;;
            *)
                echo "Error: Unknown --uninstall target '$tok' (expected: all, dotfiles, fonts, or bin)" >&2
                exit 1
                ;;
        esac
    done
}
