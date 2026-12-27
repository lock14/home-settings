#!/bin/bash
# Stage 40: Mise runtime manager & polyglot toolchains.

set -euo pipefail

MODULE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SETUP_DIR="$(cd "$MODULE_DIR/.." && pwd)"
REPO_DIR="$(cd "$SETUP_DIR/.." && pwd)"

# shellcheck source=/dev/null
. "$SETUP_DIR/lib/log.sh"
# shellcheck source=/dev/null
. "$SETUP_DIR/lib/os.sh"
# shellcheck source=/dev/null
. "$SETUP_DIR/lib/symlink.sh"

DRY_RUN="${DRY_RUN:-false}"

echo "  Configuring Mise runtime manager (Java LTS, Go, Terraform)..."

if [ "$DRY_RUN" = true ]; then
    echo "  [DryRun] Installing mise and provisioning runtimes from .mise.toml"
    exit 0
fi

if ! command -v mise >/dev/null 2>&1 && [ ! -x "$HOME/.local/bin/mise" ]; then
    echo "  Installing pinned standalone mise binary (SHA-256 verified)..."
    MISE_VERSION="v2026.12.19"
    mise_os="$(detect_os)"
    mise_arch="$(detect_arch)"
    case "$mise_os" in
        ubuntu|fedora) mise_plat="linux" ;;
        macos)         mise_plat="macos" ;;
        *)
            echo "Error: Unsupported OS '$mise_os' for pinned mise binary download." >&2
            exit 1
            ;;
    esac
    case "$mise_arch" in
        amd64) mise_cpu="x64" ;;
        arm64) mise_cpu="arm64" ;;
        *)
            echo "Error: Unsupported architecture '$mise_arch' for pinned mise binary download." >&2
            exit 1
            ;;
    esac
    case "${mise_plat}-${mise_cpu}" in
        linux-x64)   expected_sha="7fee46c8757c9f54917b913f79658f9861b0f9fe02034c415277c94a6958fcf9" ;;
        linux-arm64) expected_sha="7f2ecbb43caa10644b2ecc0f8e8b31a51005632582f93a74d1cbcce374e4c954" ;;
        macos-x64)   expected_sha="177958f2fdb405c0172e7d89eea77be0645f3bf88ee7652815fe4d7e98127f39" ;;
        macos-arm64) expected_sha="ada2d1804276f4c4b7cd0cd289b54929f385ae2a2a55ac413ca79037da155bcd" ;;
    esac
    mise_url="https://github.com/jdx/mise/releases/download/${MISE_VERSION}/mise-${MISE_VERSION}-${mise_plat}-${mise_cpu}.tar.gz"
    mise_tmp_dir="$(mktemp -d)"
    trap 'rm -rf "$mise_tmp_dir" 2>/dev/null || true' EXIT INT TERM
    mise_tar="$mise_tmp_dir/mise.tar.gz"
    atomic_download_url "$mise_url" "$mise_tar"
    actual_sha="$(file_sha256 "$mise_tar" 2>/dev/null || true)"
    if [ -z "$actual_sha" ] || [ "$actual_sha" != "$expected_sha" ]; then
        echo "Error: SHA-256 checksum mismatch for $mise_url (expected $expected_sha, got ${actual_sha:-unavailable})" >&2
        exit 1
    fi
    tar -xzf "$mise_tar" -C "$mise_tmp_dir" mise/bin/mise
    mkdir -p "$HOME/.local/bin"
    install -m 0755 "$mise_tmp_dir/mise/bin/mise" "$HOME/.local/bin/mise"
    rm -rf "$mise_tmp_dir"
    trap - EXIT INT TERM
fi

MISE_BIN="$(command -v mise || echo "$HOME/.local/bin/mise")"
if [ ! -x "$MISE_BIN" ]; then
    echo "Error: mise binary not found or not executable at $MISE_BIN" >&2
    exit 1
fi

mise_config_dir="${XDG_CONFIG_HOME:-$HOME/.config}/mise"
mkdir -p "$mise_config_dir"
if [ -f "$REPO_DIR/.mise.toml" ]; then
    link_file "$REPO_DIR/.mise.toml" "$mise_config_dir/config.toml"
    if [ -f "$REPO_DIR/mise.lock" ]; then
        link_file "$REPO_DIR/mise.lock" "$mise_config_dir/mise.lock"
    fi
    if [ -d "$REPO_DIR/.mise/locks" ]; then
        link_dir "$REPO_DIR/.mise/locks" "$mise_config_dir/.mise/locks"
    fi
    "$MISE_BIN" trust "$REPO_DIR/.mise.toml" >/dev/null
    "$MISE_BIN" trust "$mise_config_dir/config.toml" >/dev/null
fi

echo "  Installing Mise toolchains from .mise.toml..."
export ELAN_HOME="${ELAN_HOME:-${XDG_DATA_HOME:-$HOME/.local/share}/elan}"
mkdir -p "$ELAN_HOME/toolchains"
# Do not pass --locked unconditionally: mise.lock lacks checksums for vfox:neovim/core:rust and macos-x64 delta.
retry_cmd 2 0 "$MISE_BIN" install -y
prepend_existing_paths "${XDG_DATA_HOME:-$HOME/.local/share}/mise/shims"

# Ensure Lean 4 stable toolchain is initialized when elan is installed
if "$MISE_BIN" which elan >/dev/null 2>&1; then
    elan_out="$("$MISE_BIN" exec -- elan show 2>/dev/null || true)"
    if ! grep -Fq "(default)" <<< "$elan_out"; then
        retry_cmd 2 0 "$MISE_BIN" exec -- elan default stable
    fi
elif command -v elan >/dev/null 2>&1; then
    elan_out="$(elan show 2>/dev/null || true)"
    if ! grep -Fq "(default)" <<< "$elan_out"; then
        retry_cmd 2 0 elan default stable
    fi
fi

# Rebuild bat cache with modern Mise bat and remove obsolete distro shims
if "$MISE_BIN" which bat >/dev/null 2>&1; then
    rebuild_bat_cache "$MISE_BIN"
    if [ -L "$HOME/.local/bin/bat" ] && [ "$(readlink "$HOME/.local/bin/bat")" = "$(command -v batcat 2>/dev/null)" ]; then
        rm -f "$HOME/.local/bin/bat"
    fi
fi
