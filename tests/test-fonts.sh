#!/usr/bin/env bash
# Test suite for font setup and MesloLGS NF fonts across Linux and macOS

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=/dev/null
. "$SCRIPT_DIR/tests/test-helper.sh"

echo "========================================"
echo "Running Font Setup Tests"
echo "========================================"

OLD_HOME="$HOME"
if [ -n "${HOME_SETTINGS_FONT_CACHE:-}" ]; then
    mkdir -p "$HOME_SETTINGS_FONT_CACHE"
else
    FONT_CACHE_SANDBOX="$(make_sandbox_dir)"
    LOCAL_FONT_CACHE="${XDG_CACHE_HOME:-$OLD_HOME/.cache}/home-settings/fonts"
    if [ -d "$LOCAL_FONT_CACHE" ]; then
        for cached_item in "$LOCAL_FONT_CACHE"/Meslo-*.tar.xz "$LOCAL_FONT_CACHE"/MesloLGSNerdFontMono-*.ttf; do
            [ -f "$cached_item" ] && cp -p "$cached_item" "$FONT_CACHE_SANDBOX/" 2>/dev/null || true
        done
    fi
    export HOME_SETTINGS_FONT_CACHE="$FONT_CACHE_SANDBOX"
fi

TEMP_HOME=""
MAC_TEMP_HOME=""
FAIL_FONT_HOME=""
FAIL_FONT_CACHE=""
MOCK_CURL_DIR=""
TRUNC_FONT_HOME=""
TRUNC_FONT_CACHE=""
TRUNC_FONT_BIN=""

cleanup_test_fonts() {
    local d
    for d in "$TEMP_HOME" "$MAC_TEMP_HOME" "$FAIL_FONT_HOME" "$FAIL_FONT_CACHE" "$MOCK_CURL_DIR" "$TRUNC_FONT_HOME" "$TRUNC_FONT_CACHE" "$TRUNC_FONT_BIN"; do
        if [ -n "$d" ] && [ -d "$d" ]; then
            rm -rf "$d"
        fi
    done
    _hs_cleanup_test_runtime_dir
}
trap cleanup_test_fonts EXIT
trap 'exit 130' INT
trap 'exit 143' TERM HUP

init_font_sandbox_env() {
    local target_home="$1"
    export HOME="$target_home"
    export XDG_DATA_HOME="$target_home/.local/share"
    export XDG_CONFIG_HOME="$target_home/.config"
    export XDG_CACHE_HOME="$target_home/.cache"
    mkdir -p "$XDG_CACHE_HOME/bat"
    touch "$XDG_CACHE_HOME/bat/themes.bin" "$XDG_CACHE_HOME/bat/syntaxes.bin"
}

# Test 1: Font download & installation in temp directory (Linux)
echo -e "\n[1/2] Testing font installation on Linux target..."
TEMP_HOME=$(mktemp -d)
init_font_sandbox_env "$TEMP_HOME"

# Run installer (fonts only)
if output=$("$SCRIPT_DIR/setup.sh" --os ubuntu --user --skip tools,vim,nvim,zsh,bash,bin,completions,terminal 2>&1); then
    pass "setup.sh font installation succeeded on Linux"
else
    fail "setup.sh font installation on Linux" "Failed: $output"
fi

expected_fonts=(
    "MesloLGSNerdFontMono-Regular.ttf"
    "MesloLGSNerdFontMono-Bold.ttf"
    "MesloLGSNerdFontMono-Italic.ttf"
    "MesloLGSNerdFontMono-BoldItalic.ttf"
)

for font in "${expected_fonts[@]}"; do
    font_path="$TEMP_HOME/.local/share/fonts/$font"
    if [ -f "$font_path" ] && [ -s "$font_path" ]; then
        pass "Font installed: $font ($(du -h "$font_path" | cut -f1))"
    else
        fail "Font missing or empty: $font" "Expected file at $font_path"
    fi
done

if command -v fc-query >/dev/null 2>&1; then
    nf_charset="$(fc-query --format='%{family}\n%{postscriptname}\n' "$TEMP_HOME/.local/share/fonts/MesloLGSNerdFontMono-Regular.ttf" 2>/dev/null || true)"
    if grep -Fq "MesloLGS Nerd Font Mono" <<< "$nf_charset" && grep -Fq "MesloLGSNFM-Regular" <<< "$nf_charset"; then
        pass "fc-query confirms ryanoasis MesloLGS Nerd Font Mono (postscriptname MesloLGSNFM-Regular) is installed"
    else
        fail "fc-query MesloLGS Nerd Font Mono check" "Expected MesloLGS Nerd Font Mono family and MesloLGSNFM-Regular postscriptname, got: $nf_charset"
    fi

    # Verify Plane-15 charset support for modern CLI glyphs (eza icons)
    raw_cs="$(fc-query --format='%{charset}\n' "$TEMP_HOME/.local/share/fonts/MesloLGSNerdFontMono-Regular.ttf" 2>/dev/null || true)"
    if grep -Eiq "(f0001|f1af0)" <<< "$raw_cs"; then
        pass "fc-query confirms Nerd Fonts v3 Plane-15 glyph support (f0001-f1af0) in MesloLGSNerdFontMono-Regular.ttf"
    else
        fail "fc-query Plane-15 glyph check" "Expected Plane-15 charset range (f0001-f1af0) in font"
    fi

    # Verify modern dev icon coverage for eza (YAML U+E8EB, TOML U+E6B2)
    if grep -Eiq "(e700-e958|e8eb)" <<< "$raw_cs" && grep -Eiq "(e5fa-e6bb|e6b2)" <<< "$raw_cs"; then
        pass "fc-query confirms modern dev icon coverage (YAML U+E8EB, TOML U+E6B2) in MesloLGSNerdFontMono-Regular.ttf"
    else
        fail "fc-query YAML/TOML icon check" "Expected ranges covering e8eb and e6b2 in MesloLGSNerdFontMono-Regular.ttf"
    fi

    # Verify Jujutsu prompt crow glyph coverage (nf-fa-crow U+EDEA)
    crow_found=0
    for cs_tok in $raw_cs; do
        if [[ "$cs_tok" == *-* ]]; then
            cs_start=$((16#${cs_tok%%-*}))
            cs_end=$((16#${cs_tok##*-}))
            if [ "$cs_start" -le $((16#edea)) ] && [ "$((16#edea))" -le "$cs_end" ]; then
                crow_found=1
                break
            fi
        elif [ "$((16#$cs_tok))" -eq $((16#edea)) ]; then
            crow_found=1
            break
        fi
    done
    if [ "$crow_found" -eq 1 ]; then
        pass "fc-query confirms Jujutsu crow glyph coverage (U+EDEA) in MesloLGSNerdFontMono-Regular.ttf"
    else
        fail "fc-query Jujutsu crow glyph check" "Expected range covering edea in MesloLGSNerdFontMono-Regular.ttf"
    fi
else
    skip "fc-query MesloLGS Nerd Font Mono charset checks" "fc-query not installed" "fontconfig"
fi

if [ -f "$TEMP_HOME/.config/fontconfig/conf.d/10-meslo-nerd-font.conf" ]; then
    pass "Fontconfig alias 10-meslo-nerd-font.conf installed"
else
    fail "Fontconfig alias missing" "Expected $TEMP_HOME/.config/fontconfig/conf.d/10-meslo-nerd-font.conf"
fi

if command -v fc-match >/dev/null 2>&1; then
    fc_conf="$TEMP_HOME/test-fc.conf"
    cat << EOF > "$fc_conf"
<?xml version="1.0"?>
<!DOCTYPE fontconfig SYSTEM "urn:fontconfig:fonts.dtd">
<fontconfig>
  <include>/etc/fonts/fonts.conf</include>
  <dir>$TEMP_HOME/.local/share/fonts</dir>
  <include>$TEMP_HOME/.config/fontconfig/conf.d/10-meslo-nerd-font.conf</include>
</fontconfig>
EOF
    matched_mono="$(FONTCONFIG_FILE="$fc_conf" fc-match --format='%{family}|%{file}\n' "MesloLGS Nerd Font Mono" 2>/dev/null || true)"
    matched_v3="$(FONTCONFIG_FILE="$fc_conf" fc-match --format='%{family}|%{file}\n' "MesloLGS Nerd Font" 2>/dev/null || true)"
    matched_legacy="$(FONTCONFIG_FILE="$fc_conf" fc-match --format='%{family}|%{file}\n' "MesloLGS NF" 2>/dev/null || true)"
    if grep -Fq "MesloLGS Nerd Font Mono" <<< "$matched_mono" && grep -Fq "MesloLGSNerdFontMono-Regular.ttf" <<< "$matched_mono"; then
        pass "fc-match resolves 'MesloLGS Nerd Font Mono' to MesloLGSNerdFontMono-Regular.ttf"
    else
        fail "fc-match 'MesloLGS Nerd Font Mono'" "Expected MesloLGSNerdFontMono-Regular.ttf, got: $matched_mono"
    fi
    if grep -Fq "MesloLGS Nerd Font Mono" <<< "$matched_v3" && grep -Fq "MesloLGSNerdFontMono-Regular.ttf" <<< "$matched_v3"; then
        pass "fc-match resolves 'MesloLGS Nerd Font' alias to MesloLGSNerdFontMono-Regular.ttf"
    else
        fail "fc-match 'MesloLGS Nerd Font' alias" "Expected MesloLGSNerdFontMono-Regular.ttf, got: $matched_v3"
    fi
    if grep -Fq "MesloLGS Nerd Font Mono" <<< "$matched_legacy" && grep -Fq "MesloLGSNerdFontMono-Regular.ttf" <<< "$matched_legacy"; then
        pass "fc-match resolves legacy 'MesloLGS NF' alias to MesloLGSNerdFontMono-Regular.ttf"
    else
        fail "fc-match 'MesloLGS NF' alias" "Expected MesloLGSNerdFontMono-Regular.ttf, got: $matched_legacy"
    fi
    rm -f "$fc_conf"
else
    skip "fc-match MesloLGS Nerd Font Mono alias resolution" "fc-match not installed" "fontconfig"
fi

# Verify that any conflicting MesloLGS-NF-*.ttf, legacy MesloLGS NF *.ttf, or stray numbered [0-9]MesloLGS*.ttf files and dangling fontconfig symlinks are cleaned up and replaced with MesloLGSNerdFontMono-*.ttf
printf "conflicting-hyphen-font" > "$TEMP_HOME/.local/share/fonts/MesloLGS-NF-Regular.ttf"
printf "stray-numbered-font" > "$TEMP_HOME/.local/share/fonts/1MesloLGS NF Italic.ttf"
printf "legacy-romkatv-font" > "$TEMP_HOME/.local/share/fonts/MesloLGS NF Regular.ttf"
ln -sfn "$TEMP_HOME/nonexistent-fontconfig" "$TEMP_HOME/.config/fontconfig"
printf "stub" > "$TEMP_HOME/.local/share/fonts/MesloLGSNerdFontMono-Regular.ttf"
if output=$("$SCRIPT_DIR/setup.sh" --os ubuntu --user --skip tools,vim,nvim,zsh,bash,bin,completions,terminal 2>&1); then
    nf_size=$(wc -c < "$TEMP_HOME/.local/share/fonts/MesloLGSNerdFontMono-Regular.ttf" | tr -d ' ')
    if [ ! -e "$TEMP_HOME/.local/share/fonts/MesloLGS-NF-Regular.ttf" ] && [ ! -e "$TEMP_HOME/.local/share/fonts/1MesloLGS NF Italic.ttf" ] && [ ! -e "$TEMP_HOME/.local/share/fonts/MesloLGS NF Regular.ttf" ] && [ -e "$TEMP_HOME/.config/fontconfig" ] && [ "$nf_size" -gt 2500000 ]; then
        pass "Font setup removes conflicting MesloLGS-NF-*.ttf, stray numbered fonts, legacy MesloLGS NF, resolves broken fontconfig symlink, and installs valid MesloLGSNerdFontMono-Regular.ttf ($nf_size bytes)"
    else
        fail "Font cleanup and restoration" "Expected conflicting/stray/legacy files removed, broken symlink resolved, and size > 2.5M (got size=$nf_size)"
    fi
else
    fail "Font setup cleanup run" "Second run failed: $output"
fi

# Verify font inode preservation on repeated runs (prevents unlinking fonts out from under running terminal emulators)
inode_before=$(stat -c '%i' "$TEMP_HOME/.local/share/fonts/MesloLGSNerdFontMono-Regular.ttf" 2>/dev/null || stat -f '%i' "$TEMP_HOME/.local/share/fonts/MesloLGSNerdFontMono-Regular.ttf")
if output=$("$SCRIPT_DIR/setup.sh" --os ubuntu --user --skip tools,vim,nvim,zsh,bash,bin,completions,terminal 2>&1); then
    inode_after=$(stat -c '%i' "$TEMP_HOME/.local/share/fonts/MesloLGSNerdFontMono-Regular.ttf" 2>/dev/null || stat -f '%i' "$TEMP_HOME/.local/share/fonts/MesloLGSNerdFontMono-Regular.ttf")
    if [ "$inode_before" = "$inode_after" ]; then
        pass "Font setup preserves existing valid font file inode ($inode_before == $inode_after) without unlinking under running apps"
    else
        fail "Font inode stability" "Expected unchanged inode $inode_before, got $inode_after"
    fi
else
    fail "Font setup idempotency" "Third run failed: $output"
fi

# Verify --uninstall=fonts does not traverse ~/.config/fontconfig symlink and delete tracked repo file
rm -rf "$TEMP_HOME/.config/fontconfig"
ln -sfn "$SCRIPT_DIR/dotfiles/.config/fontconfig" "$TEMP_HOME/.config/fontconfig"
if output=$("$SCRIPT_DIR/setup.sh" --os ubuntu --uninstall=fonts 2>&1); then
    if [ -s "$SCRIPT_DIR/dotfiles/.config/fontconfig/conf.d/10-meslo-nerd-font.conf" ] && \
       [ ! -L "$TEMP_HOME/.config/fontconfig" ] && \
       [ ! -e "$TEMP_HOME/.local/share/fonts/MesloLGSNerdFontMono-Regular.ttf" ]; then
        pass "setup.sh --uninstall=fonts unlinks ~/.config/fontconfig symlink without deleting tracked dotfiles/.config/fontconfig/conf.d/10-meslo-nerd-font.conf"
    else
        fail "setup.sh --uninstall=fonts symlink safety" "Tracked repo fontconfig file was deleted or symlink/fonts remained"
    fi
else
    fail "setup.sh --uninstall=fonts" "Uninstall command failed: $output"
fi

# Test 2: Font installation on macOS target
echo -e "\n[2/2] Testing font installation on macOS target..."
MAC_TEMP_HOME=$(mktemp -d)
init_font_sandbox_env "$MAC_TEMP_HOME"
if output=$("$SCRIPT_DIR/setup.sh" --os macos --user --skip tools,vim,nvim,zsh,bash,bin,completions,terminal 2>&1); then
    pass "setup.sh font installation succeeded on macOS target"
else
    fail "setup.sh font installation on macOS" "Failed: $output"
fi

for font in "${expected_fonts[@]}"; do
    mac_font_path="$MAC_TEMP_HOME/Library/Fonts/$font"
    if [ -f "$mac_font_path" ] && [ -s "$mac_font_path" ]; then
        pass "macOS Font installed: $font ($(du -h "$mac_font_path" | cut -f1))"
    else
        fail "macOS Font missing: $font" "Expected file at $mac_font_path"
    fi
done

if command -v python3 >/dev/null 2>&1; then
    mac_ps_name="$(python3 -c '
import plistlib, sys
with open(sys.argv[1], "rb") as f:
    d = plistlib.load(f)
arch = plistlib.loads(d["Font"])
print(arch["$objects"][2], d.get("useOptionAsMetaKey"), sep="|")
' "$SCRIPT_DIR/colors/Solarized-Dark.terminal" 2>/dev/null || true)"
    if [ "$mac_ps_name" = "MesloLGSNFM-Regular|True" ]; then
        pass "colors/Solarized-Dark.terminal archived NSFont PostScript name is MesloLGSNFM-Regular and useOptionAsMetaKey is True"
    else
        fail "colors/Solarized-Dark.terminal PostScript font name & useOptionAsMetaKey" "Expected 'MesloLGSNFM-Regular|True', got '$mac_ps_name'"
    fi
else
    skip "colors/Solarized-Dark.terminal plist check" "python3 not installed" "python3"
fi

# Verify failed background curl downloads clean up temporary files and exit non-zero
FAIL_FONT_HOME=$(mktemp -d)
FAIL_FONT_CACHE=$(mktemp -d)
MOCK_CURL_DIR=$(mktemp -d)
cat << 'EOF' > "$MOCK_CURL_DIR/curl"
#!/bin/sh
for arg in "$@"; do
    if [ "${prev:-}" = "-o" ]; then
        echo "partial" > "$arg"
    fi
    prev="$arg"
done
exit 1
EOF
chmod +x "$MOCK_CURL_DIR/curl"

if PATH="$MOCK_CURL_DIR:$PATH" HOME="$FAIL_FONT_HOME" XDG_DATA_HOME="$FAIL_FONT_HOME/.local/share" HOME_SETTINGS_FONT_CACHE="$FAIL_FONT_CACHE" "$SCRIPT_DIR/setup/modules/30-fonts.sh" >/dev/null 2>&1; then
    fail "modules/30-fonts.sh failure handling" "Expected non-zero exit when curl fails"
else
    tmp_leftovers=("$FAIL_FONT_CACHE"/*.tmp*)
    if [ ! -e "${tmp_leftovers[0]}" ]; then
        pass "modules/30-fonts.sh cleans up temporary files and exits non-zero when curl fails"
    else
        fail "modules/30-fonts.sh temp file cleanup" "Leftover temporary file found: ${tmp_leftovers[0]}"
    fi
fi
rm -rf "$FAIL_FONT_HOME" "$FAIL_FONT_CACHE" "$MOCK_CURL_DIR"

# Verify truncated/missing font after archive extraction exits non-zero
TRUNC_FONT_HOME=$(mktemp -d)
TRUNC_FONT_CACHE=$(mktemp -d)
TRUNC_FONT_BIN=$(mktemp -d)
printf "tiny" > "$TRUNC_FONT_BIN/MesloLGSNerdFontMono-Regular.ttf"
tar -cf "$TRUNC_FONT_BIN/trunc.tar" -C "$TRUNC_FONT_BIN" "MesloLGSNerdFontMono-Regular.ttf"
cat << EOF > "$TRUNC_FONT_BIN/curl"
#!/bin/sh
for arg in "\$@"; do
    if [ "\${prev:-}" = "-o" ]; then
        cp -f "$TRUNC_FONT_BIN/trunc.tar" "\$arg"
    fi
    prev="\$arg"
done
exit 0
EOF
chmod +x "$TRUNC_FONT_BIN/curl"
if PATH="$TRUNC_FONT_BIN:$PATH" HOME="$TRUNC_FONT_HOME" XDG_DATA_HOME="$TRUNC_FONT_HOME/.local/share" HOME_SETTINGS_FONT_CACHE="$TRUNC_FONT_CACHE" "$SCRIPT_DIR/setup/modules/30-fonts.sh" >/dev/null 2>&1; then
    fail "modules/30-fonts.sh truncated font check" "Expected non-zero exit when extracted font is smaller than MIN_FONT_BYTES"
else
    pass "modules/30-fonts.sh exits non-zero when downloaded archive fails SHA-256 checksum or font size verification"
fi
rm -rf "$TRUNC_FONT_HOME" "$TRUNC_FONT_CACHE" "$TRUNC_FONT_BIN"

export HOME="$OLD_HOME"

test_summary
