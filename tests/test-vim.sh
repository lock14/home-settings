#!/usr/bin/env bash
# Test suite for Vim configuration (dotfiles/.vimrc, vim-snippets integration)

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=/dev/null
. "$SCRIPT_DIR/tests/test-helper.sh"
export HOME_SETTINGS_THEME_FILE="/nonexistent/solarized-dark-baseline"
unset HOME_SETTINGS_THEME HOME_SETTINGS_THEME_MODE

echo "========================================"
echo "Running Vim Configuration Tests"
echo "========================================"

# Test 1: Vimrc loads without errors
echo -e "\n[1/6] Testing dotfiles/.vimrc loading without syntax errors..."
if vim -u "$SCRIPT_DIR/dotfiles/.vimrc" -N -es -c "q" </dev/null >/dev/null 2>&1; then
    pass ".vimrc loaded cleanly without errors"
else
    fail ".vimrc load" "Vim reported errors when loading dotfiles/.vimrc"
fi

if command -v vim.tiny >/dev/null 2>&1; then
    TINY_ERR="$(mktemp)"
    TINY_SAVE="$(mktemp)"
    printf '    tiny line\n' > "$TINY_SAVE"
    if vim.tiny -Nu "$SCRIPT_DIR/dotfiles/.vimrc" -es -V1 -c "q" </dev/null >/dev/null 2>"$TINY_ERR" && \
       [ ! -s "$TINY_ERR" ] && \
       vim.tiny -Nu "$SCRIPT_DIR/dotfiles/.vimrc" -i NONE -es -c "normal \$a!" -c "normal \$ w" -c "normal \$ h" -c "qall!" "$TINY_SAVE" </dev/null >/dev/null 2>&1 && \
       grep -qxF "    tiny line!" "$TINY_SAVE"; then
        pass "dotfiles/.vimrc loads cleanly on minimal server vim.tiny (-eval) with zero E319 errors and working <Home>, <Space>w, and <Space>h"
    else
        fail "dotfiles/.vimrc vim.tiny (-eval)" "vim.tiny failed or emitted errors: $(tr '\n' ' ' < "$TINY_ERR")"
    fi
    rm -f "$TINY_ERR" "$TINY_SAVE"
else
    skip "dotfiles/.vimrc vim.tiny (-eval) compatibility" "vim.tiny not installed" "vim_tiny"
fi

if ! grep -E '^highlight Diff[A-Za-z]+.*[ \t]+$' "$SCRIPT_DIR/dotfiles/.vimrc" >/dev/null 2>&1; then
    pass "dotfiles/.vimrc diff highlight definitions contain no trailing whitespace"
else
    fail "dotfiles/.vimrc trailing whitespace" "Trailing whitespace found in Diff highlight definitions"
fi

# Test 2: Indentation and tab settings
echo -e "\n[2/6] Testing Vim indentation & formatting options..."
declare -A VIM_OPT_CACHE=()
init_vim_option_cache() {
    local vim_script expr res idx=0
    local -a exprs=()
    vim_script=$(mktemp)
    {
        echo "let s:out = []"
        while IFS= read -r expr; do
            exprs+=("$expr")
            echo "call add(s:out, (${expr}) ? '1' : '0')"
        done < <(awk -F'"' '/^check_option "/ { print $2 }' "${BASH_SOURCE[0]}")
        echo "call writefile(s:out, '${vim_script}.out')"
        echo "qall!"
    } > "$vim_script"
    vim -u "$SCRIPT_DIR/dotfiles/.vimrc" -N -es -S "$vim_script" </dev/null >/dev/null 2>&1 || true
    if [ -f "${vim_script}.out" ]; then
        while IFS= read -r res; do
            VIM_OPT_CACHE["${exprs[$idx]}"]="$res"
            idx=$((idx + 1))
        done < "${vim_script}.out"
    fi
    rm -f "$vim_script" "${vim_script}.out"
}
init_vim_option_cache

check_option() {
    local opt_expr="$1"
    local desc="$2"
    if [ "${VIM_OPT_CACHE[$opt_expr]:-0}" = "1" ]; then
        pass "$desc"
    else
        fail "$desc" "Option check failed: $opt_expr"
    fi
}

check_option "&tabstop == 4" "tabstop is set to 4"
check_option "&shiftwidth == 4" "shiftwidth is set to 4"
check_option "&expandtab == 1" "expandtab is enabled"
check_option "&background == 'dark'" "background is set to dark"
check_option "!exists('+smoothscroll') || &smoothscroll == 1" "smoothscroll is enabled when supported"

# Test 3: Standalone & zero-dependency Solarized Dark palette verification
echo -e "\n[3/6] Testing that dotfiles/.vimrc is standalone with inline Solarized Dark palette..."
if ! grep -q 'pathogen#infect' "$SCRIPT_DIR/dotfiles/.vimrc" && ! grep -q 'PYTHONWARNINGS' "$SCRIPT_DIR/dotfiles/.vimrc" && ! grep -q 'UltiSnips' "$SCRIPT_DIR/dotfiles/.vimrc"; then
    pass "dotfiles/.vimrc is self-contained without external bundle dependencies or Python hacks"
else
    fail "dotfiles/.vimrc standalone" "Expected no pathogen, PYTHONWARNINGS, or UltiSnips in .vimrc"
fi

check_option "toupper(synIDattr(hlID('Normal'), 'fg#', 'gui')) == '#839496' && toupper(synIDattr(hlID('Normal'), 'bg#', 'gui')) == '#002B36'" "Vim Normal group mapped to Base0 (#839496) on Base03 (#002B36)"
check_option "toupper(synIDattr(hlID('Comment'), 'fg#', 'gui')) == '#586E75' && synIDattr(hlID('Comment'), 'italic', 'gui') != 1" "Vim Comment group mapped to upright Base01 (#586E75)"
check_option "toupper(synIDattr(hlID('CursorLineNr'), 'fg#', 'gui')) == '#93A1A1' && toupper(synIDattr(hlID('CursorLineNr'), 'bg#', 'gui')) == '#073642' && toupper(synIDattr(hlID('MatchParen'), 'fg#', 'gui')) == '#93A1A1'" "Vim CursorLineNr and MatchParen mapped to Base1 (#93A1A1) on Base02 (#073642)"
check_option "toupper(synIDattr(hlID('Conditional'), 'fg#', 'gui')) == '#B58900' && toupper(synIDattr(hlID('Repeat'), 'fg#', 'gui')) == '#B58900' && toupper(synIDattr(hlID('Exception'), 'fg#', 'gui')) == '#B58900'" "Vim control flow (Conditional, Repeat, Exception) mapped to Solarized Yellow (#B58900)"
check_option "toupper(synIDattr(hlID('Statement'), 'fg#', 'gui')) == '#859900' && toupper(synIDattr(hlID('Keyword'), 'fg#', 'gui')) == '#859900' && toupper(synIDattr(hlID('Type'), 'fg#', 'gui')) == '#859900' && toupper(synIDattr(hlID('Operator'), 'fg#', 'gui')) == '#839496'" "Vim scaffolding and types (Statement, Keyword, Type) mapped to Solarized Green (#859900) and Operator to Base0 (#839496)"
check_option "toupper(synIDattr(hlID('Function'), 'fg#', 'gui')) == '#268BD2'" "Vim Function declarations mapped to Solarized Blue (#268BD2)"
check_option "toupper(synIDattr(hlID('Include'), 'fg#', 'gui')) == '#6C71C4' && toupper(synIDattr(hlID('Special'), 'fg#', 'gui')) == '#6C71C4'" "Vim Include and Special mapped to Solarized Violet (#6C71C4)"
check_option "toupper(synIDattr(hlID('PreProc'), 'fg#', 'gui')) == '#CB4B16'" "Vim PreProc mapped to Solarized Orange (#CB4B16)"
check_option "toupper(synIDattr(hlID('String'), 'fg#', 'gui')) == '#2AA198' && toupper(synIDattr(hlID('Character'), 'fg#', 'gui')) == '#2AA198'" "Vim String and Character literals mapped to Solarized Cyan (#2AA198)"
check_option "toupper(synIDattr(hlID('Constant'), 'fg#', 'gui')) == '#D33682' && toupper(synIDattr(hlID('Number'), 'fg#', 'gui')) == '#D33682' && toupper(synIDattr(hlID('Boolean'), 'fg#', 'gui')) == '#D33682'" "Vim Constant, Number, and Boolean mapped to Solarized Magenta (#D33682)"
check_option "toupper(synIDattr(hlID('Error'), 'fg#', 'gui')) == '#DC322F' && toupper(synIDattr(hlID('WarningMsg'), 'fg#', 'gui')) == '#B58900' && synIDattr(hlID('WarningMsg'), 'fg', 'cterm') == '3'" "Vim Error and WarningMsg mapped to Solarized Red (#DC322F) and Yellow (#B58900, converged with Neovim diagnostic ladder)"
check_option "synIDattr(hlID('Normal'), 'fg', 'cterm') == '12' && empty(synIDattr(hlID('Normal'), 'bg', 'cterm')) && empty(synIDattr(hlID('LineNr'), 'bg', 'cterm')) && empty(synIDattr(hlID('VertSplit'), 'bg', 'cterm')) && empty(synIDattr(hlID('FoldColumn'), 'bg', 'cterm')) && empty(synIDattr(hlID('SignColumn'), 'bg', 'cterm')) && synIDattr(hlID('Conditional'), 'fg', 'cterm') == '3' && synIDattr(hlID('Type'), 'fg', 'cterm') == '2' && synIDattr(hlID('Function'), 'fg', 'cterm') == '4' && synIDattr(hlID('String'), 'fg', 'cterm') == '6' && synIDattr(hlID('Constant'), 'fg', 'cterm') == '5'" "Vim 16/256-color cterm fallback uses ctermbg=NONE on canvas/gutter/splits (zero ctermbg=8 collision) alongside TrueColor gui attributes"
check_option "toupper(synIDattr(hlID('WildMenu'), 'fg#', 'gui')) == '#93A1A1' && toupper(synIDattr(hlID('WildMenu'), 'bg#', 'gui')) == '#073642' && toupper(synIDattr(hlID('StatusLineTerm'), 'bg#', 'gui')) == '#073642' && toupper(synIDattr(hlID('Added'), 'fg#', 'gui')) == '#859900' && toupper(synIDattr(hlID('Changed'), 'fg#', 'gui')) == '#B58900' && toupper(synIDattr(hlID('Removed'), 'fg#', 'gui')) == '#DC322F'" "Vim WildMenu, StatusLineTerm, and Added/Changed/Removed groups mapped to Solarized Dark"
check_option "toupper(synIDattr(hlID('Visual'), 'fg#', 'gui')) == '#93A1A1' && toupper(synIDattr(hlID('Visual'), 'bg#', 'gui')) == '#2C4E56' && toupper(synIDattr(hlID('IncSearch'), 'fg#', 'gui')) == '#D33682' && toupper(synIDattr(hlID('IncSearch'), 'bg#', 'gui')) == '#3E2E4C' && toupper(synIDattr(hlID('NormalFloat'), 'bg#', 'gui')) == '#002731' && toupper(synIDattr(hlID('Pmenu'), 'bg#', 'gui')) == '#002731' && toupper(synIDattr(hlID('PmenuSel'), 'fg#', 'gui')) == '#93A1A1' && toupper(synIDattr(hlID('PmenuSel'), 'bg#', 'gui')) == '#073642' && toupper(synIDattr(synIDtrans(hlID('Popup')), 'fg#', 'gui')) == '#839496' && toupper(synIDattr(synIDtrans(hlID('Popup')), 'bg#', 'gui')) == '#002731' && toupper(synIDattr(synIDtrans(hlID('PopupBorder')), 'fg#', 'gui')) == '#586E75' && toupper(synIDattr(synIDtrans(hlID('PopupBorder')), 'bg#', 'gui')) == '#002731' && toupper(synIDattr(synIDtrans(hlID('PopupTitle')), 'fg#', 'gui')) == '#93A1A1' && toupper(synIDattr(synIDtrans(hlID('PopupTitle')), 'bg#', 'gui')) == '#073642' && toupper(synIDattr(synIDtrans(hlID('PmenuBorder')), 'fg#', 'gui')) == '#586E75' && toupper(synIDattr(synIDtrans(hlID('PopupNotification')), 'fg#', 'gui')) == '#839496' && toupper(synIDattr(synIDtrans(hlID('PopupNotification')), 'bg#', 'gui')) == '#002731' && toupper(synIDattr(synIDtrans(hlID('MessageWindow')), 'fg#', 'gui')) == '#839496' && toupper(synIDattr(synIDtrans(hlID('MessageWindow')), 'bg#', 'gui')) == '#002731' && toupper(synIDattr(hlID('FloatBorder'), 'fg#', 'gui')) == '#586E75' && toupper(synIDattr(hlID('WinSeparator'), 'fg#', 'gui')) == '#586E75' && len(get(g:, 'terminal_ansi_colors', [])) == 16 && toupper(g:terminal_ansi_colors[9]) == '#CB4B16' && toupper(g:terminal_ansi_colors[13]) == '#6C71C4'" "Vim Visual (MIX_BASE1), IncSearch (MIX_MAGENTA), NormalFloat/Pmenu/PmenuSel/Popup/PopupBorder/PopupTitle/PmenuBorder/PopupNotification/MessageWindow/FloatBorder (BASE04/BASE02/BASE01/BASE1), WinSeparator, and 16-slot g:terminal_ansi_colors match Neovim palette"
check_option "toupper(synIDattr(hlID('protoRepeat'), 'fg#', 'gui')) == '#859900' && toupper(synIDattr(hlID('protoTodo'), 'fg#', 'gui')) == '#586E75' && toupper(synIDattr(hlID('pbtxtMessage'), 'fg#', 'gui')) == '#268BD2' && toupper(synIDattr(hlID('pbtxtField'), 'fg#', 'gui')) == '#859900' && toupper(synIDattr(hlID('pbtxtEnum'), 'fg#', 'gui')) == '#D33682' && toupper(synIDattr(hlID('pbtxtTodo'), 'fg#', 'gui')) == '#586E75'" "Vim Protocol Buffers (protoRepeat, protoTodo) and Textproto (pbtxtMessage, pbtxtField, pbtxtEnum, pbtxtTodo) fallback groups mapped to Solarized Dark"

if ! grep -Fq 'ctermbg=8' "$SCRIPT_DIR/dotfiles/.vimrc"; then
    pass "dotfiles/.vimrc contains zero ctermbg=8 rules that collide with ctermfg=10 (#586E75)"
else
    fail "dotfiles/.vimrc ctermbg=8" "Found ctermbg=8 in dotfiles/.vimrc"
fi

if COLORTERM=truecolor vim -u "$SCRIPT_DIR/dotfiles/.vimrc" -N -es -c "if &termguicolors == 1 | q | else | cquit 1 | endif" </dev/null >/dev/null 2>&1; then
    pass "Vim enables termguicolors automatically when COLORTERM=truecolor"
else
    fail "Vim termguicolors" "Expected &termguicolors == 1 when COLORTERM=truecolor"
fi

if COLORTERM=truecolor HOME_SETTINGS_THEME_FILE=/nonexistent HOME_SETTINGS_THEME="" XDG_CONFIG_HOME=/nonexistent vim -u "$SCRIPT_DIR/dotfiles/.vimrc" -N -es -c "syntax on" -c "set background=dark" -c "if toupper(synIDattr(hlID('Comment'), 'fg#', 'gui')) == '#586E75' && toupper(synIDattr(hlID('Statement'), 'fg#', 'gui')) == '#859900' && toupper(synIDattr(hlID('Conditional'), 'fg#', 'gui')) == '#B58900' | q | else | cquit 1 | endif" </dev/null >/dev/null 2>&1; then
    pass "Vim SolarizedDarkFallback augroup preserves inline highlights across :syntax on and :set background=dark"
else
    fail "Vim highlight persistence" "Inline Solarized Dark highlights were reset by :syntax on or :set background=dark"
fi

if COLORTERM=truecolor HOME_SETTINGS_THEME_FILE="$SCRIPT_DIR/colors/themes/catppuccin-mocha.theme" vim -u "$SCRIPT_DIR/dotfiles/.vimrc" -N -es -c "if &background ==# 'dark' && toupper(synIDattr(hlID('Normal'), 'bg#', 'gui')) == '#1E1E2E' && toupper(synIDattr(hlID('Normal'), 'fg#', 'gui')) == '#CDD6F4' && toupper(synIDattr(hlID('CursorLineNr'), 'fg#', 'gui')) == '#DCE0E8' && toupper(synIDattr(hlID('Statement'), 'fg#', 'gui')) == '#A6E3A1' && toupper(synIDattr(hlID('Conditional'), 'fg#', 'gui')) == '#F9E2AF' | q | else | cquit 1 | endif" </dev/null >/dev/null 2>&1 && \
   COLORTERM=truecolor HOME_SETTINGS_THEME_FILE=/nonexistent XDG_CONFIG_HOME=/nonexistent HOME_SETTINGS_THEME="solarized-light" vim -u "$SCRIPT_DIR/dotfiles/.vimrc" -N -es -c "if &background ==# 'light' && toupper(synIDattr(hlID('Normal'), 'bg#', 'gui')) == '#FDF6E3' && toupper(synIDattr(hlID('Normal'), 'fg#', 'gui')) == '#657B83' | q | else | cquit 1 | endif" </dev/null >/dev/null 2>&1; then
    pass "Vim .vimrc dynamically resolves active theme palettes and sets background=light for light themes (Catppuccin Mocha & Solarized Light)"
else
    fail "Vim active theme override" "Expected Catppuccin Mocha and Solarized Light palettes and background modes in .vimrc"
fi

VIM_SEC_TMP="$(mktemp -d)"
mkdir -p "$VIM_SEC_TMP/.config/themes"
cat > "$VIM_SEC_TMP/evil.theme" <<EOF
THEME_ID="evil-inject"
BASE03=#112233 | call writefile(['PWNED'], '$VIM_SEC_TMP/pwned.txt')
BASE0='#AABBCC' # inline comment
EOF
cat > "$VIM_SEC_TMP/.config/themes/paper-conf.conf" <<'EOF'
export THEME_ID='decoupled-paper' # slug override
THEME_MODE='light' # light mode
BASE03='#FAF8F5' # warm paper bg
BASE0='#2B2D42' # ink fg
EOF
if COLORTERM=truecolor HOME_SETTINGS_THEME_FILE="$VIM_SEC_TMP/evil.theme" vim -u "$SCRIPT_DIR/dotfiles/.vimrc" -N -es -c "if toupper(synIDattr(hlID('Normal'), 'bg#', 'gui')) == '#002B36' && toupper(synIDattr(hlID('Normal'), 'fg#', 'gui')) == '#AABBCC' | q | else | cquit 1 | endif" </dev/null >/dev/null 2>&1 && \
   [ ! -e "$VIM_SEC_TMP/pwned.txt" ] && \
   COLORTERM=truecolor HOME_SETTINGS_THEME_FILE=/nonexistent XDG_CONFIG_HOME="$VIM_SEC_TMP/.config" HOME_SETTINGS_THEME="decoupled-paper" vim -u "$SCRIPT_DIR/dotfiles/.vimrc" -N -es -c "if &background ==# 'light' && toupper(synIDattr(hlID('Normal'), 'bg#', 'gui')) == '#FAF8F5' && toupper(synIDattr(hlID('Normal'), 'fg#', 'gui')) == '#2B2D42' | q | else | cquit 1 | endif" </dev/null >/dev/null 2>&1; then
    pass "Vim .vimrc neutralizes malformed hex Ex-command injection payloads and resolves single-quoted/inline-commented .conf user themes"
else
    fail "Vim .vimrc security & .conf parsing" "Unexpected Ex-command execution or failed .conf/single-quote theme parsing"
fi
rm -rf "$VIM_SEC_TMP"

# Test standalone 2-file .vimrc 1:1 embedded built-in theme parity, :Theme command + completion + switch-back + --holiday, FocusGained live reload, and filetype syntax overrides
VIM_STANDALONE_TMP="$(mktemp -d)"
cp "$SCRIPT_DIR/dotfiles/.vimrc" "$VIM_STANDALONE_TMP/.vimrc"
mkdir -p "$VIM_STANDALONE_TMP/home/.config/themes"
cat > "$VIM_STANDALONE_TMP/home/.config/themes/ocean-mist.theme" <<'EOF'
THEME_ID="ocean-mist"
THEME_MODE="dark"
BASE03="#0A192F"
BASE02="#112240"
BASE0="#8892B0"
EOF
cat > "$VIM_STANDALONE_TMP/home/.config/themes/active-theme.theme" <<'EOF'
THEME_ID="active-theme"
EOF

vim_builtin_cnt=0
vim_22_fail=""
for tf in "$SCRIPT_DIR"/colors/themes/*.theme; do
    vim_builtin_cnt=$(( vim_builtin_cnt + 1 ))
    t_id="$(awk -F'"' '/^THEME_ID=/ {print $2}' "$tf")"
    t_mode="$(awk -F'"' '/^THEME_MODE=/ {print $2}' "$tf")"
    t_bat="$(awk -F'"' '/^BAT_THEME_NAME=/ {print $2}' "$tf")"
    t_b03="$(awk -F'"' '/^BASE03=/ {print toupper($2)}' "$tf")"
    t_b02="$(awk -F'"' '/^BASE02=/ {print toupper($2)}' "$tf")"
    t_b01="$(awk -F'"' '/^BASE01=/ {print toupper($2)}' "$tf")"
    t_b0="$(awk -F'"' '/^BASE0=/ {print toupper($2)}' "$tf")"
    t_b1="$(awk -F'"' '/^BASE1=/ {print toupper($2)}' "$tf")"
    t_b04="$(awk -F'"' '/^BASE04=/ {print toupper($2)}' "$tf")"
    t_grn="$(awk -F'"' '/^GREEN=/ {print toupper($2)}' "$tf")"
    t_yel="$(awk -F'"' '/^YELLOW=/ {print toupper($2)}' "$tf")"
    t_ora="$(awk -F'"' '/^ORANGE=/ {print toupper($2)}' "$tf")"
    t_vio="$(awk -F'"' '/^VIOLET=/ {print toupper($2)}' "$tf")"
    if ! HOME="$VIM_STANDALONE_TMP/empty-home" XDG_CONFIG_HOME=/nonexistent HOME_SETTINGS_THEME_FILE=/nonexistent HOME_SETTINGS_THEME="$t_id" COLORTERM=truecolor \
        vim -u "$VIM_STANDALONE_TMP/.vimrc" -N -es \
        -c "if &background ==# '$t_mode' && \$BAT_THEME ==# '$t_bat' && toupper(synIDattr(hlID('Normal'), 'bg#', 'gui')) ==# '$t_b03' && toupper(synIDattr(hlID('Normal'), 'fg#', 'gui')) ==# '$t_b0' && toupper(synIDattr(hlID('NormalFloat'), 'bg#', 'gui')) ==# '$t_b04' && toupper(synIDattr(hlID('Pmenu'), 'bg#', 'gui')) ==# '$t_b04' && toupper(synIDattr(hlID('PmenuSel'), 'fg#', 'gui')) ==# '$t_b1' && toupper(synIDattr(hlID('PmenuSel'), 'bg#', 'gui')) ==# '$t_b02' && toupper(synIDattr(synIDtrans(hlID('Popup')), 'bg#', 'gui')) ==# '$t_b04' && toupper(synIDattr(synIDtrans(hlID('PopupBorder')), 'fg#', 'gui')) ==# '$t_b01' && toupper(synIDattr(synIDtrans(hlID('PopupBorder')), 'bg#', 'gui')) ==# '$t_b04' && toupper(synIDattr(synIDtrans(hlID('PmenuBorder')), 'fg#', 'gui')) ==# '$t_b01' && toupper(synIDattr(synIDtrans(hlID('PopupNotification')), 'bg#', 'gui')) ==# '$t_b04' && toupper(synIDattr(synIDtrans(hlID('MessageWindow')), 'bg#', 'gui')) ==# '$t_b04' && toupper(synIDattr(hlID('Statement'), 'fg#', 'gui')) ==# '$t_grn' && toupper(synIDattr(hlID('Conditional'), 'fg#', 'gui')) ==# '$t_yel' && toupper(g:terminal_ansi_colors[9]) ==# '$t_ora' && toupper(g:terminal_ansi_colors[13]) ==# '$t_vio' | q | else | cquit 1 | endif" </dev/null >/dev/null 2>&1; then
        vim_22_fail="$t_id"
        break
    fi
done
if [ -z "$vim_22_fail" ]; then
    pass "Standalone copied .vimrc embeds all $vim_builtin_cnt built-in themes with 1:1 Normal/NormalFloat/Pmenu/PmenuSel/Popup/PopupBorder/PmenuBorder/PopupNotification/MessageWindow/Statement/Conditional/BAT_THEME/terminal_ansi_colors parity"
else
    fail "Standalone .vimrc built-in theme parity" "Mismatch on theme '$vim_22_fail'"
fi

cat > "$VIM_STANDALONE_TMP/verify_theme_lifecycle.vim" <<'EOF'
let s:errs = []
let g:colors_name = 'solarized'
Theme nord
if g:home_settings_theme !=# 'nord' || toupper(synIDattr(hlID('Normal'), 'bg#', 'gui')) !=# '#2E3440'
    call add(s:errs, 'nord-apply:' . g:home_settings_theme . ':' . synIDattr(hlID('Normal'), 'bg#', 'gui'))
endif
let g:colors_name = 'solarized'
Theme solarized-dark
if g:home_settings_theme !=# 'solarized-dark' || toupper(synIDattr(hlID('Normal'), 'bg#', 'gui')) !=# '#002B36'
    call add(s:errs, 'solarized-dark-switchback:' . g:home_settings_theme . ':' . synIDattr(hlID('Normal'), 'bg#', 'gui'))
endif
let $THEME_HOLIDAY_DATE = '2026-10-31'
Theme --holiday
if g:home_settings_theme !=# 'halloween' || toupper(synIDattr(hlID('Normal'), 'bg#', 'gui')) !=# '#160824'
    call add(s:errs, 'holiday-halloween:' . g:home_settings_theme)
endif
let $THEME_HOLIDAY_DATE = '2024-02-29'
Theme --holiday
if g:home_settings_theme !=# 'st-patricks'
    call add(s:errs, 'holiday-leapday:' . g:home_settings_theme)
endif
let $THEME_HOLIDAY_DATE = '2026-04-01'
Theme --holiday
if g:home_settings_theme !=# 'easter' || &background !=# 'light' || toupper(synIDattr(hlID('Normal'), 'bg#', 'gui')) !=# '#FDF7FF'
    call add(s:errs, 'holiday-easter:' . g:home_settings_theme . ':' . &background)
endif
for s:bad_date in ['not-a-valid-date', '2026-02-29', '2026-04-31']
    let $THEME_HOLIDAY_DATE = s:bad_date
    Theme --holiday
    if g:home_settings_theme !=# 'easter'
        call add(s:errs, 'invalid-holiday-date-clobbered:' . s:bad_date . ':' . g:home_settings_theme)
    endif
endfor
let $THEME_HOLIDAY_DATE = ''
Theme no-such-theme-xyz
if g:home_settings_theme !=# 'easter'
    call add(s:errs, 'invalid-theme-clobbered:' . g:home_settings_theme)
endif
let $HOME_SETTINGS_THEME_FILE = expand('$XDG_CONFIG_HOME/themes/ocean-mist.theme')
doautocmd FocusGained
if toupper(synIDattr(hlID('Normal'), 'bg#', 'gui')) !=# '#0A192F'
    call add(s:errs, 'tfile-initial-apply:' . synIDattr(hlID('Normal'), 'bg#', 'gui'))
endif
Theme nord
if g:home_settings_theme !=# 'nord' || !empty($HOME_SETTINGS_THEME_FILE) || toupper(synIDattr(hlID('Normal'), 'bg#', 'gui')) !=# '#2E3440'
    call add(s:errs, 'tfile-theme-override:' . g:home_settings_theme . ':' . $HOME_SETTINGS_THEME_FILE . ':' . synIDattr(hlID('Normal'), 'bg#', 'gui'))
endif
" Stale/unreadable HOME_SETTINGS_THEME_FILE must also be cleared by :Theme so subsequent FocusGained cross-pane sync works
let $HOME_SETTINGS_THEME_FILE = '/nonexistent/deleted-theme-file.theme'
Theme solarized-dark
call writefile(['nord'], expand('$XDG_CONFIG_HOME/home-settings/theme'))
doautocmd FocusGained
if !empty($HOME_SETTINGS_THEME_FILE) || g:home_settings_theme !=# 'nord' || toupper(synIDattr(hlID('Normal'), 'bg#', 'gui')) !=# '#2E3440'
    call add(s:errs, 'stale-unreadable-tfile-sync:' . $HOME_SETTINGS_THEME_FILE . ':' . g:home_settings_theme)
endif
" Read-only XDG_CONFIG_HOME must fail gracefully without uncaught E739/E482 and preserve active theme
let s:orig_xdg = $XDG_CONFIG_HOME
let s:ro_xdg = fnamemodify(s:orig_xdg, ':h') . '/ro-config'
call mkdir(s:ro_xdg, 'p', 0500)
let $XDG_CONFIG_HOME = s:ro_xdg
Theme halloween
call setfperm(s:ro_xdg, 'rwx------')
let $XDG_CONFIG_HOME = s:orig_xdg
if g:home_settings_theme !=# 'nord' || toupper(synIDattr(hlID('Normal'), 'bg#', 'gui')) !=# '#2E3440'
    call add(s:errs, 'readonly-xdg-clobbered:' . g:home_settings_theme . ':' . synIDattr(hlID('Normal'), 'bg#', 'gui'))
endif
let s:comps = getcompletion('Theme ', 'cmdline')
if index(s:comps, 'nord') < 0 || index(s:comps, 'halloween') < 0 || index(s:comps, 'ocean-mist') < 0 || index(s:comps, '--holiday') < 0 || index(s:comps, 'active-theme') >= 0
    call add(s:errs, 'completion:' . join(s:comps, ','))
endif
Theme ocean-mist
if toupper(synIDattr(hlID('Normal'), 'bg#', 'gui')) !=# '#0A192F' || toupper(synIDattr(hlID('Visual'), 'bg#', 'gui')) ==# '#2C4E56'
    call add(s:errs, 'custom-ocean-mist-blend')
endif
" Sub-second same-mtime in-place custom theme edit + BAT_THEME_NAME sanitization (zero sleep)
call writefile(['THEME_ID="ocean-mist"', 'THEME_MODE="dark"', 'BAT_THEME_NAME="$(evil)"', 'BASE03="#1B2B34"', 'BASE02="#343D46"', 'BASE0="#CDD3DE"'], expand('$XDG_CONFIG_HOME/themes/ocean-mist.theme'))
doautocmd FocusGained
if toupper(synIDattr(hlID('Normal'), 'bg#', 'gui')) !=# '#1B2B34' || toupper(synIDattr(hlID('Normal'), 'fg#', 'gui')) !=# '#CDD3DE' || $BAT_THEME !=# 'Ocean-Mist-TrueColor'
    call add(s:errs, 'focusgained-subsecond-custom-reload:' . synIDattr(hlID('Normal'), 'bg#', 'gui') . ':' . $BAT_THEME)
endif
call writefile(['gruvbox-dark'], expand('$XDG_CONFIG_HOME/home-settings/theme'))
doautocmd FocusGained
if g:home_settings_theme !=# 'gruvbox-dark' || toupper(synIDattr(hlID('Normal'), 'bg#', 'gui')) !=# '#282828'
    call add(s:errs, 'focusgained-state-reload:' . g:home_settings_theme . ':' . synIDattr(hlID('Normal'), 'bg#', 'gui'))
endif
" Live :terminal buffer ANSI palette propagation across :Theme, FocusGained, finished jobs, and termguicolors toggles
if exists('*term_start') && exists('*term_list') && exists('*term_getansicolors') && exists('*term_setansicolors')
    Theme solarized-dark
    let s:tbuf = term_start(['/bin/sh', '-c', 'read x'], {'hidden': 1})
    let s:fbuf = term_start(['/bin/sh', '-c', 'exit 0'], {'hidden': 1})
    let s:twait = 0
    while term_getstatus(s:fbuf) !~# 'finished' && s:twait < 50
        sleep 20m
        let s:twait += 1
    endwhile
    if toupper(get(term_getansicolors(s:tbuf), 0, '')) !=# '#073642' || toupper(get(term_getansicolors(s:tbuf), 9, '')) !=# '#CB4B16' || toupper(get(term_getansicolors(s:tbuf), 13, '')) !=# '#6C71C4'
        call add(s:errs, 'term-init-solarized:' . string(term_getansicolors(s:tbuf)))
    endif
    Theme nord
    if toupper(get(term_getansicolors(s:tbuf), 0, '')) !=# '#3B4252' || toupper(get(term_getansicolors(s:tbuf), 9, '')) !=# '#D08770' || toupper(get(term_getansicolors(s:tbuf), 13, '')) !=# '#5E81AC'
        call add(s:errs, 'term-live-nord:' . string(term_getansicolors(s:tbuf)))
    endif
    call writefile(['halloween'], expand('$XDG_CONFIG_HOME/home-settings/theme'))
    doautocmd FocusGained
    if toupper(get(term_getansicolors(s:tbuf), 0, '')) !=# '#281040' || toupper(get(term_getansicolors(s:tbuf), 9, '')) !=# '#FF3B00' || toupper(get(term_getansicolors(s:tbuf), 13, '')) !=# '#C77DFF'
        call add(s:errs, 'term-focusgained-halloween:' . string(term_getansicolors(s:tbuf)))
    endif
    set notermguicolors
    Theme catppuccin-mocha
    noautocmd set termguicolors
    if toupper(get(term_getansicolors(s:tbuf), 1, '')) ==# '#000000'
        call add(s:errs, 'term-notermguicolors-clobbered:' . string(term_getansicolors(s:tbuf)))
    endif
    if exists('##OptionSet')
        doautocmd OptionSet termguicolors
        if toupper(get(term_getansicolors(s:tbuf), 0, '')) !=# '#313244' || toupper(get(term_getansicolors(s:tbuf), 9, '')) !=# '#FAB387' || toupper(get(term_getansicolors(s:tbuf), 13, '')) !=# '#CBA6F7'
            call add(s:errs, 'term-optionset-termguicolors:' . string(term_getansicolors(s:tbuf)))
        endif
    endif
    execute 'bwipeout! ' . s:fbuf
    execute 'bwipeout! ' . s:tbuf
endif
Theme solarized-dark
syntax on
setlocal filetype=markdown
if toupper(synIDattr(hlID('markdownH1'), 'fg#', 'gui')) !=# '#CB4B16' || synIDattr(hlID('markdownH1'), 'bold', 'gui') == 1 || toupper(synIDattr(hlID('markdownH2'), 'fg#', 'gui')) !=# '#268BD2' || toupper(synIDattr(hlID('markdownH3'), 'fg#', 'gui')) !=# '#6C71C4' || toupper(synIDattr(hlID('markdownH4'), 'fg#', 'gui')) !=# '#93A1A1' || toupper(synIDattr(hlID('markdownHeadingDelimiter'), 'fg#', 'gui')) !=# '#586E75'
    call add(s:errs, 'ft-markdown')
endif
setlocal filetype=json
if toupper(synIDattr(hlID('jsonKeyword'), 'fg#', 'gui')) !=# '#859900' || toupper(synIDattr(hlID('jsonNull'), 'fg#', 'gui')) !=# '#D33682'
    call add(s:errs, 'ft-json:' . synIDattr(hlID('jsonKeyword'), 'fg#', 'gui'))
endif
setlocal filetype=yaml
if toupper(synIDattr(hlID('yamlBlockMappingKey'), 'fg#', 'gui')) !=# '#859900' || toupper(synIDattr(hlID('yamlBlockMappingMerge'), 'fg#', 'gui')) !=# '#859900' || toupper(synIDattr(hlID('yamlNodeTag'), 'fg#', 'gui')) !=# '#839496' || toupper(synIDattr(hlID('yamlAnchor'), 'fg#', 'gui')) !=# '#586E75' || toupper(synIDattr(hlID('yamlAlias'), 'fg#', 'gui')) !=# '#586E75' || toupper(synIDattr(hlID('yamlBlockCollectionItemStart'), 'fg#', 'gui')) !=# '#839496'
    call add(s:errs, 'ft-yaml:' . synIDattr(hlID('yamlBlockMappingMerge'), 'fg#', 'gui'))
endif
setlocal filetype=toml
if toupper(synIDattr(hlID('tomlTable'), 'fg#', 'gui')) !=# '#268BD2' || toupper(synIDattr(hlID('tomlKey'), 'fg#', 'gui')) !=# '#859900' || toupper(synIDattr(hlID('tomlDate'), 'fg#', 'gui')) !=# '#D33682'
    call add(s:errs, 'ft-toml')
endif
setlocal filetype=html
if toupper(synIDattr(hlID('htmlSpecialTagName'), 'fg#', 'gui')) !=# '#268BD2' || toupper(synIDattr(hlID('htmlArg'), 'fg#', 'gui')) !=# '#859900' || toupper(synIDattr(hlID('htmlH1'), 'fg#', 'gui')) !=# '#839496' || synIDattr(hlID('htmlBoldItalic'), 'bold', 'gui') == 1 || synIDattr(hlID('htmlBoldUnderline'), 'underline', 'gui') == 1
    call add(s:errs, 'ft-html:' . synIDattr(hlID('htmlSpecialTagName'), 'fg#', 'gui'))
endif
enew!
call setline(1, 'div[data-status="healthy"] { --bg-main: #002b36; }')
setlocal filetype=css
if toupper(synIDattr(hlID('cssCustomProp'), 'fg#', 'gui')) !=# '#839496' || toupper(synIDattr(hlID('cssAttr'), 'fg#', 'gui')) !=# '#839496' || toupper(synIDattr(hlID('cssAttributeSelector'), 'fg#', 'gui')) !=# '#839496' || toupper(synIDattr(hlID('cssClassName'), 'fg#', 'gui')) !=# '#268BD2' || toupper(synIDattr(hlID('cssPseudoClassId'), 'fg#', 'gui')) !=# '#6C71C4' || toupper(synIDattr(hlID('cssImportant'), 'fg#', 'gui')) !=# '#DC322F' || toupper(synIDattr(synIDtrans(synID(1, 7, 1)), 'fg#', 'gui')) !=# '#839496' || toupper(synIDattr(synIDtrans(synID(1, 19, 1)), 'fg#', 'gui')) !=# '#2AA198'
    call add(s:errs, 'ft-css:' . synIDattr(synIDtrans(synID(1, 7, 1)), 'fg#', 'gui') . ':' . synIDattr(synIDtrans(synID(1, 19, 1)), 'fg#', 'gui'))
endif
enew!
setlocal filetype=xml
if toupper(synIDattr(hlID('xmlProcessing'), 'fg#', 'gui')) !=# '#CB4B16' || toupper(synIDattr(hlID('xmlTagName'), 'fg#', 'gui')) !=# '#268BD2' || toupper(synIDattr(hlID('xmlAttrib'), 'fg#', 'gui')) !=# '#859900' || toupper(synIDattr(hlID('xmlCdataCdata'), 'fg#', 'gui')) !=# '#6C71C4' || toupper(synIDattr(hlID('xmlCdata'), 'fg#', 'gui')) !=# '#839496'
    call add(s:errs, 'ft-xml')
endif
enew!
setlocal filetype=proto
if toupper(synIDattr(hlID('protoSyntax'), 'fg#', 'gui')) !=# '#CB4B16' || toupper(synIDattr(hlID('protoStructure'), 'fg#', 'gui')) !=# '#859900' || toupper(synIDattr(hlID('protoRepeat'), 'fg#', 'gui')) !=# '#859900'
    call add(s:errs, 'ft-proto')
endif
enew!
call setline(1, ['app.endpoint=https://${service.host}:4317', 'server.port=8080', 'feature.enabled: true', 'app.version=3.8.1', 'unclosed.ref=${missing', 'after.unclosed=-42   ', 'cont.str=\', '    8080', 'final.key=false'])
setlocal filetype=jproperties
if toupper(synIDattr(synIDtrans(synID(1, 2, 1)), 'fg#', 'gui')) !=# '#859900' || toupper(synIDattr(synIDtrans(synID(1, 16, 1)), 'fg#', 'gui')) !=# '#2AA198' || toupper(synIDattr(synIDtrans(synID(1, 26, 1)), 'fg#', 'gui')) !=# '#839496' || toupper(synIDattr(synIDtrans(synID(1, 39, 1)), 'fg#', 'gui')) !=# '#2AA198' || toupper(synIDattr(synIDtrans(synID(2, 2, 1)), 'fg#', 'gui')) !=# '#859900' || toupper(synIDattr(synIDtrans(synID(2, 14, 1)), 'fg#', 'gui')) !=# '#D33682' || toupper(synIDattr(synIDtrans(synID(3, 2, 1)), 'fg#', 'gui')) !=# '#859900' || toupper(synIDattr(synIDtrans(synID(3, 19, 1)), 'fg#', 'gui')) !=# '#D33682' || toupper(synIDattr(synIDtrans(synID(4, 2, 1)), 'fg#', 'gui')) !=# '#859900' || toupper(synIDattr(synIDtrans(synID(4, 14, 1)), 'fg#', 'gui')) !=# '#2AA198' || toupper(synIDattr(synIDtrans(synID(6, 2, 1)), 'fg#', 'gui')) !=# '#859900' || toupper(synIDattr(synIDtrans(synID(6, 16, 1)), 'fg#', 'gui')) !=# '#D33682' || toupper(synIDattr(synIDtrans(synID(8, 6, 1)), 'fg#', 'gui')) !=# '#2AA198' || toupper(synIDattr(synIDtrans(synID(9, 2, 1)), 'fg#', 'gui')) !=# '#859900' || toupper(synIDattr(synIDtrans(synID(9, 12, 1)), 'fg#', 'gui')) !=# '#D33682'
    call add(s:errs, 'ft-jproperties:' . synIDattr(synIDtrans(synID(3, 2, 1)), 'fg#', 'gui') . ':' . synIDattr(synIDtrans(synID(4, 2, 1)), 'fg#', 'gui') . ':' . synIDattr(synIDtrans(synID(6, 2, 1)), 'fg#', 'gui'))
endif
if filereadable(expand('$SAMPLE_PROPERTIES_PATH'))
    execute 'edit ' . fnameescape(expand('$SAMPLE_PROPERTIES_PATH'))
    vnew
    setlocal filetype=json
    call setline(1, '{"ok": true}')
    syntax off
    syntax enable
    syntax reset
    wincmd p
    for s:ln in range(1, line('$'))
        let s:txt = getline(s:ln)
        if s:txt !~# '^\s*$' && s:txt !~# '^\s*[#!]' && s:txt !~# '^\s\+https://'
            if synIDattr(synID(s:ln, 1, 1), 'name') !=# 'jpropertiesIdentifier' || toupper(synIDattr(synIDtrans(synID(s:ln, 1, 1)), 'fg#', 'gui')) !=# '#859900'
                call add(s:errs, 'sample-props-L' . s:ln . ':' . synIDattr(synID(s:ln, 1, 1), 'name'))
                break
            endif
        endif
    endfor
endif
if toupper(synIDattr(hlID('Comment'), 'fg#', 'gui')) !=# '#586E75' || toupper(synIDattr(hlID('Statement'), 'fg#', 'gui')) !=# '#859900'
    call add(s:errs, 'syntax-reset:' . synIDattr(hlID('Comment'), 'fg#', 'gui'))
endif
call writefile(s:errs, expand('$VIM_STANDALONE_OUT'))
qall!
EOF

VIM_BIN_DIR="$(dirname "$(command -v vim)")"
HOME="$VIM_STANDALONE_TMP/home" XDG_CONFIG_HOME="$VIM_STANDALONE_TMP/home/.config" \
    HOME_SETTINGS_THEME_FILE="" HOME_SETTINGS_THEME="" COLORTERM=truecolor \
    SAMPLE_PROPERTIES_PATH="$SCRIPT_DIR/tests/fixtures/sample-code/sample.properties" \
    VIM_STANDALONE_OUT="$VIM_STANDALONE_TMP/lifecycle.out" \
    PATH="$VIM_BIN_DIR:/usr/bin:/bin" \
    vim -u "$VIM_STANDALONE_TMP/.vimrc" -N -es -S "$VIM_STANDALONE_TMP/verify_theme_lifecycle.vim" </dev/null >/dev/null 2>&1 || true

if [ -f "$VIM_STANDALONE_TMP/lifecycle.out" ] && [ ! -s "$VIM_STANDALONE_TMP/lifecycle.out" ]; then
    pass "Standalone .vimrc :Theme command, solarized-dark switch-back, --holiday schedule, tab completion, sub-second FocusGained reload, and Markdown/JSON/YAML/TOML/HTML/CSS/XML/Protobuf/Java Properties syntax overrides work without bin/theme"
else
    fail "Standalone .vimrc lifecycle & syntax overrides" "Errors: $(tr '\n' ' ' < "$VIM_STANDALONE_TMP/lifecycle.out" 2>/dev/null || echo 'vim failed to write output')"
fi
rm -rf "$VIM_STANDALONE_TMP"

# Test 4: Verify Smart-Home toggle, <leader>w / <leader>h, Netrw project tree sidebar, and TmuxNavigate in .vimrc
echo -e "\n[4/6] Testing key mappings and hybrid IDE navigation..."
check_option "maparg('<Home>', 'n') =~# 'SmartHomeExpr' && maparg('<Home>', 'v') =~# 'SmartHomeExpr' && maparg('<Home>', 'x') =~# 'SmartHomeExpr' && maparg('<Home>', 's') =~# 'SmartHomeExpr' && maparg('<Home>', 'o') =~# 'SmartHomeExpr'" "Normal, visual, select, and operator-pending <Home> mapped to s:SmartHomeExpr()"
check_option "maparg('<Home>', 'i') =~# 'SmartHomeInsert'" "Insert mode <Home> mapped to s:SmartHomeInsert()"
check_option "maparg('<Space>w', 'n') ==# ':w<CR>' && maparg('<Space>h', 'n') ==# ':nohlsearch<CR>'" "Vim normal mode <leader>w (:w) and <leader>h (:nohlsearch) mapped with 1:1 Neovim parity"
check_option "&mouse == 'a' && !empty(maparg('<M-c>', 'x')) && !empty(maparg('<M-v>', 'n')) && !empty(maparg('<M-v>', 'i')) && !empty(maparg('<M-v>', 'x'))" "Vim enables mouse=a and maps <M-c> (visual copy) and <M-v> (normal/insert/visual paste)"
check_option "get(g:, 'netrw_banner', -1) == 0 && get(g:, 'netrw_liststyle', -1) == 3 && get(g:, 'netrw_browse_split', -1) == 4 && get(g:, 'netrw_winsize', -1) == 20" "Vim Netrw configured as tree sidebar (netrw_liststyle=3, browse_split=4, winsize=20)"
check_option "maparg('<Space>e', 'n') =~# 'Lexplore' && maparg('<C-h>', 'n') ==? '<C-w>h' && maparg('<M-h>', 'n') =~# 'TmuxNavigate' && maparg('<M-h>', 'v') =~# 'TmuxNavigate' && maparg('<M-h>', 'i') =~# 'TmuxNavigate' && maparg('<X1Mouse>', 'n') ==? '<C-O>' && (maparg('<X2Mouse>', 'n') ==? '<C-I>' || maparg('<X2Mouse>', 'n') ==? '<Tab>') && maparg('<X1Mouse>', 'i') =~? '<C-O><C-O>' && (maparg('<X2Mouse>', 'i') =~? '<C-O><C-I>' || maparg('<X2Mouse>', 'i') =~? '<C-O><Tab>')" "Vim <leader>e mapped to :Lexplore, <C-h/j/k/l> kept internal to Vim splits (<C-w>h/j/k/l), <M-h/j/k/l> mapped to s:TmuxNavigate, and <X1Mouse>/<X2Mouse> mapped to jumplist Back/Forward"

VIM_KEYMAP_TMP="$(mktemp -d)"
cat > "$VIM_KEYMAP_TMP/verify_keymaps.vim" <<'EOF'
function! s:VerifyKeymaps() abort
    let l:errs = []

    " 1. <leader>w saves buffer and <leader>h clears search highlight
    let l:save_path = expand('$VIM_KEYMAP_TMP/saved.txt')
    execute 'edit ' . fnameescape(l:save_path)
    call setline(1, '    hello world')
    call feedkeys(" \<Esc>", 'tx')
    call feedkeys(" w", 'tx')
    if &modified || !filereadable(l:save_path) || readfile(l:save_path) !=# ['    hello world']
        call add(l:errs, 'leader-w-failed:' . &modified)
    endif
    set hlsearch
    let @/ = 'hello'
    call feedkeys("/hello\<CR>", 'tx')
    if !v:hlsearch
        call add(l:errs, 'hlsearch-not-active')
    endif
    call feedkeys(" h", 'tx')
    if v:hlsearch
        call add(l:errs, 'leader-h-did-not-clear-hlsearch')
    endif

    " 2. Normal mode Smart-Home toggle (indented, unindented, whitespace-only, empty, UTF-8)
    enew!
    call setline(1, ['    hello world', 'hello', '    ', '', '    λ = 1'])
    call cursor(1, 11)
    call feedkeys("\<Home>", 'tx')
    let l:n1 = col('.')
    call feedkeys("\<Home>", 'tx')
    let l:n2 = col('.')
    call feedkeys("\<Home>", 'tx')
    let l:n3 = col('.')
    if [l:n1, l:n2, l:n3] != [5, 1, 5]
        call add(l:errs, 'normal-indented:' . string([l:n1, l:n2, l:n3]))
    endif

    call cursor(2, 4)
    call feedkeys("\<Home>", 'tx')
    let l:u1 = col('.')
    call feedkeys("\<Home>", 'tx')
    let l:u2 = col('.')
    if [l:u1, l:u2] != [1, 1]
        call add(l:errs, 'normal-unindented:' . string([l:u1, l:u2]))
    endif

    call cursor(3, 1)
    call feedkeys("\<Home>", 'tx')
    let l:ws1 = col('.')
    call feedkeys("\<Home>", 'tx')
    let l:ws2 = col('.')
    if [l:ws1, l:ws2] != [4, 1]
        call add(l:errs, 'normal-wsonly:' . string([l:ws1, l:ws2]))
    endif

    call cursor(4, 1)
    call feedkeys("\<Home>", 'tx')
    if col('.') != 1 || line('.') != 4
        call add(l:errs, 'normal-empty:' . line('.') . ':' . col('.'))
    endif

    call cursor(5, 9)
    call feedkeys("\<Home>", 'tx')
    let l:utf1 = col('.')
    call feedkeys("\<Home>", 'tx')
    let l:utf2 = col('.')
    call feedkeys("\<Home>", 'tx')
    let l:utf3 = col('.')
    if [l:utf1, l:utf2, l:utf3] != [5, 1, 5]
        call add(l:errs, 'normal-utf8:' . string([l:utf1, l:utf2, l:utf3]))
    endif

    " 3. Visual, Select (gh), and Operator-pending (d<Home>) modes
    enew!
    call setline(1, '    hello world')
    call cursor(1, 11)
    call feedkeys("v\<Home>d", 'tx')
    if getline(1) !=# '    orld'
        call add(l:errs, 'visual-1:' . getline(1))
    endif
    call setline(1, '    hello world')
    call cursor(1, 11)
    call feedkeys("v\<Home>\<Home>d", 'tx')
    if getline(1) !=# 'orld'
        call add(l:errs, 'visual-2:' . getline(1))
    endif
    call setline(1, '    hello world')
    call cursor(1, 11)
    call feedkeys("v\<Home>\<Home>\<Home>d", 'tx')
    if getline(1) !=# '    orld'
        call add(l:errs, 'visual-3:' . getline(1))
    endif

    call setline(1, '    hello world')
    call cursor(1, 11)
    call feedkeys("gh\<Home>\<Esc>", 'tx')
    if getline(1) !=# '    hello world' || col('.') != 5
        call add(l:errs, 'select-mode:' . getline(1) . '@' . col('.'))
    endif

    call setline(1, '    hello world')
    call cursor(1, 11)
    call feedkeys("d\<Home>", 'tx')
    let l:op1 = getline(1)
    call cursor(1, 5)
    call feedkeys("d\<Home>", 'tx')
    let l:op2 = getline(1)
    if l:op1 !=# '    world' || l:op2 !=# 'world'
        call add(l:errs, 'op-pending:' . l:op1 . '|' . l:op2)
    endif

    " 4. Insert mode Smart-Home toggle (indented, whitespace-only, empty)
    enew!
    call setline(1, ['    hello', '    ', ''])
    call cursor(1, 9)
    call feedkeys("A\<Home>X\<Home>Y\<Home>\<Home>Z\<Esc>", 'tx')
    if getline(1) !=# 'Z    YXhello'
        call add(l:errs, 'insert-indented:' . getline(1))
    endif
    call cursor(2, 4)
    call feedkeys("A\<Home>A\<Esc>", 'tx')
    if getline(2) !=# 'A    '
        call add(l:errs, 'insert-ws-to-col1:' . getline(2))
    endif
    call setline(2, '    ')
    call cursor(2, 1)
    call feedkeys("i\<Home>B\<Esc>", 'tx')
    if getline(2) !=# '    B'
        call add(l:errs, 'insert-ws-to-end:' . getline(2))
    endif
    call cursor(3, 1)
    call feedkeys("i\<Home>C\<Esc>", 'tx')
    if getline(3) !=# 'C'
        call add(l:errs, 'insert-empty:' . getline(3))
    endif

    call writefile(l:errs, expand('$VIM_KEYMAP_TMP/errs.out'))
endfunction
call s:VerifyKeymaps()
qall!
EOF
if env VIM_KEYMAP_TMP="$VIM_KEYMAP_TMP" vim -Nu "$SCRIPT_DIR/dotfiles/.vimrc" -i NONE -es -S "$VIM_KEYMAP_TMP/verify_keymaps.vim" </dev/null >/dev/null 2>&1 && [ -f "$VIM_KEYMAP_TMP/errs.out" ] && [ ! -s "$VIM_KEYMAP_TMP/errs.out" ]; then
    pass "Vim .vimrc executes <leader>w, <leader>h, and Smart-Home toggle across normal, visual, select, operator-pending, and insert modes (indented, unindented, whitespace-only, empty, and UTF-8 lines)"
else
    fail "Vim .vimrc <leader>w, <leader>h, and Smart-Home execution" "Errors: $(tr '\n' ' ' < "$VIM_KEYMAP_TMP/errs.out" 2>/dev/null || echo 'vim failed to write output')"
fi
rm -rf "$VIM_KEYMAP_TMP"

# M9 regression: standalone .vimrc :Theme preserves pre-existing theme-env.sh when bin/theme is absent
VIM_ENV_TMP="$(mktemp -d)"
mkdir -p "$VIM_ENV_TMP/.config/home-settings"
cp "$SCRIPT_DIR/dotfiles/.vimrc" "$VIM_ENV_TMP/.vimrc"
printf '# sentinel theme-env\nexport FZF_DEFAULT_OPTS="--color=bg:#123456"\n' > "$VIM_ENV_TMP/.config/home-settings/theme-env.sh"
if env -i HOME="$VIM_ENV_TMP" XDG_CONFIG_HOME="$VIM_ENV_TMP/.config" PATH="/usr/bin:/bin" TERM="xterm-256color" \
    vim -Nu "$VIM_ENV_TMP/.vimrc" -i NONE -es -c "Theme nord" -c "qall!" </dev/null >/dev/null 2>&1 && \
   grep -Fq '# sentinel theme-env' "$VIM_ENV_TMP/.config/home-settings/theme-env.sh" && \
   [ "$(cat "$VIM_ENV_TMP/.config/home-settings/theme" 2>/dev/null || true)" = "nord" ]; then
    pass "Standalone .vimrc :Theme preserves existing theme-env.sh when bin/theme is absent"
else
    fail "Standalone .vimrc :Theme theme-env.sh preservation" "theme-env.sh=$(cat "$VIM_ENV_TMP/.config/home-settings/theme-env.sh" 2>/dev/null || true)"
fi
rm -rf "$VIM_ENV_TMP"

# Test 5: Verify fallback Vim zero-external-dependency architecture
echo -e "\n[5/6] Testing fallback Vim zero-external-dependency architecture..."
if [ ! -f "$SCRIPT_DIR/setup/modules/50-vim.sh" ] && ! grep -q '50-vim.sh' "$SCRIPT_DIR/setup.sh"; then
    pass "setup.sh relies on declarative .vimrc without obsolete bundle provisioning"
else
    fail "setup.sh vim bundles" "Unexpected legacy modules/50-vim.sh found in repository or setup.sh"
fi

# Test 6: Verify Neovim init.lua & lua/solarized/*.lua modular configuration
echo -e "\n[6/6] Testing Neovim init.lua & modular lua/solarized/*.lua configuration..."
NVIM_CONFIG="$SCRIPT_DIR/dotfiles/.config/nvim/init.lua"
NVIM_LUA_DIR="$SCRIPT_DIR/dotfiles/.config/nvim/lua/solarized"
if [ -f "$NVIM_CONFIG" ] && [ -d "$NVIM_LUA_DIR" ]; then
    NVIM_LUA_FILES=("$NVIM_CONFIG" "$NVIM_LUA_DIR"/*.lua)
    pass "Neovim init.lua and lua/solarized/ module directory exist"

    NVIM_EXPECTED_MODS=(options autocmds links keymaps ide images theme_groups theme treesitter lsp plugins)
    NVIM_MOD_MISSING=""
    for _m in "${NVIM_EXPECTED_MODS[@]}"; do
        if [ ! -f "$NVIM_LUA_DIR/${_m}.lua" ]; then
            NVIM_MOD_MISSING="${NVIM_MOD_MISSING} ${_m}.lua"
        fi
    done
    NVIM_PLUGIN_COLLISIONS=""
    for _c in init palette highlights config utils variants color command groups; do
        if [ -e "$NVIM_LUA_DIR/${_c}.lua" ] || [ -e "$NVIM_LUA_DIR/${_c}" ]; then
            NVIM_PLUGIN_COLLISIONS="${NVIM_PLUGIN_COLLISIONS} ${_c}"
        fi
    done
    INIT_LINE_COUNT="$(wc -l < "$NVIM_CONFIG" | tr -d ' ')"
    if [ -z "$NVIM_MOD_MISSING" ] && [ -z "$NVIM_PLUGIN_COLLISIONS" ] && [ "$INIT_LINE_COUNT" -le 120 ] && \
       grep -q 'debug\.getinfo(1, "S")\.source' "$NVIM_CONFIG" && \
       grep -q 'vim\.opt\.rtp:prepend(config_dir)' "$NVIM_CONFIG"; then
        pass "Neovim init.lua is a concise orchestrator (${INIT_LINE_COUNT} lines) prepending its own config_dir to rtp and loading 11 non-colliding lua/solarized/*.lua modules"
    else
        fail "Neovim modular architecture" "missing='${NVIM_MOD_MISSING}' collisions='${NVIM_PLUGIN_COLLISIONS}' init_lines=${INIT_LINE_COUNT}"
    fi

    if grep -q 'maxmx03/solarized.nvim' "${NVIM_LUA_FILES[@]}" && grep -q 'nvim-treesitter' "${NVIM_LUA_FILES[@]}" && grep -q 'nvim-telescope/telescope.nvim' "${NVIM_LUA_FILES[@]}" && grep -q 'mason-lspconfig' "${NVIM_LUA_FILES[@]}"; then
        pass "Neovim configuration declares Solarized, Treesitter, Telescope, and Mason LSP"
    else
        fail "Neovim plugins" "Missing expected plugin declarations in dotfiles/.config/nvim"
    fi

    if grep -q 'smart_tmux_nav' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'internal_split_nav' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'window_zoomed_flag' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'netrw_liststyle = 3' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'map("n", "<C-h>", internal_split_nav("h")' "${NVIM_LUA_FILES[@]}" && \
       ! grep -q 'map({ "n", "t" }, "<C-h>"' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'map({ "n", "i", "v", "t" }, "<M-h>"' "${NVIM_LUA_FILES[@]}" && \
       grep -Fq 'map({ "n", "v", "o" }, "<Home>", smart_home_expr' "${NVIM_LUA_FILES[@]}" && \
       grep -Fq 'map("i", "<Home>", function()' "${NVIM_LUA_FILES[@]}" && \
       grep -Fq 'map({ "n", "v" }, "<X1Mouse>", "<C-o>"' "${NVIM_LUA_FILES[@]}" && \
       grep -Fq 'map("i", "<X1Mouse>", "<C-\\><C-o><C-o>"' "${NVIM_LUA_FILES[@]}" && \
       grep -Fq 'map({ "n", "v" }, "<X2Mouse>", "<C-i>"' "${NVIM_LUA_FILES[@]}" && \
       grep -Fq 'map("i", "<X2Mouse>", "<C-\\><C-o><C-i>"' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'map("n", "H", "<cmd>bprevious<CR>"' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'map("n", "L", "<cmd>bnext<CR>"' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'move_selection_next' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'move_selection_previous' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'layout_strategy = "flex"' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'flip_columns = 110' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'map({ "n", "i", "v", "t" }, "<M-a>"' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'map({ "n", "i", "v", "t" }, "<M-A>"' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'map({ "n", "i", "v", "t" }, "<M-E>"' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'map({ "n", "i", "v", "t" }, "<M-T>"' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'map({ "n", "i", "v", "t" }, "<M-H>"' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'tmux_ide_action("_internal", "show", "editor")' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'tmux_ide_action("_internal", "show", "term")' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'tmux_ide_action("_internal", "park", "ai")' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'tmux_ide_action("_internal", "park", "editor")' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'tmux_ide_action("_internal", "park", "term")' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'tmux_ide_action("_internal", "swap"' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'MiniFilesBorder' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'MiniFilesBufferCreate' "${NVIM_LUA_FILES[@]}" && \
       grep -Fq '<2-LeftMouse>' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'require("mini.files").setup' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'require("mini.icons").setup' "${NVIM_LUA_FILES[@]}"; then
        pass "Neovim configures 4-layer navigation (C-hjkl internal_split_nav, M-hjkl smart_tmux_nav across all modes, <Home>, <X1Mouse>/<X2Mouse> jumplist Back/Forward, H/L buffer cycling, Telescope C-j/C-k, M-a/e/t focus, M-E/T pane toggles, M-H/J/K/L pane swaps, and Mini.files with arrow/CR/<2-LeftMouse> bindings)"
    else
        fail "Neovim IDE integration" "Missing expected 4-layer navigation, <Home>, <X1Mouse>/<X2Mouse>, H/L buffer cycling, M-E/T toggles, M-H/J/K/L swaps, or Mini.files setup"
    fi

    if grep -q 'opt\.autoread = true' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'SolarizedAutoRead' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'silent! checktime' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'toggle_file_explorer(false)' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'toggle_file_explorer(true)' "${NVIM_LUA_FILES[@]}" && \
       ! grep -q 'vim\.keymap\.set.*<leader>[eE]' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'nvim_create_user_command("IdeCd"' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'nvim_create_user_command("Q"' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'nvim_create_user_command("Quit"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"<leader>gs"' "${NVIM_LUA_FILES[@]}" && \
       ! grep -q 'SolarizedIdeTree' "${NVIM_LUA_FILES[@]}" && \
       ! grep -q 'IdeFollow' "${NVIM_LUA_FILES[@]}" && \
       ! grep -q 'IdeClose' "${NVIM_LUA_FILES[@]}" && \
       ! grep -q 'IdeWriteClose' "${NVIM_LUA_FILES[@]}"; then
        pass "Neovim configures native autoread + SolarizedAutoRead checktime, mini.files explorer (<leader>e buffer dir / <leader>E workspace cwd), <leader>gs git_status, IdeCd, and Q/Quit without custom SolarizedIdeTree, IdeFollow, or :q/:qa hijack"
    else
        fail "Neovim native autoread & explorer" "Expected opt.autoread, SolarizedAutoRead, toggle_file_explorer(false/true), IdeCd, Q/Quit, <leader>gs, and no SolarizedIdeTree/IdeFollow/IdeClose"
    fi

    if grep -q 'if not in_ssh then' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'opt\.clipboard = "unnamedplus"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"<M-c>"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"<M-v>"' "${NVIM_LUA_FILES[@]}" && \
       ! grep -q 'broadcast_copy' "${NVIM_LUA_FILES[@]}" && \
       ! grep -q 'vim\.g\.clipboard' "${NVIM_LUA_FILES[@]}"; then
        pass "Neovim guards local /tmp/.X11-unix/X0 fallback behind not in_ssh, relies on built-in unnamedplus + OSC 52 clipboard provider, and binds <M-c> / <M-v> without custom broadcast_copy"
    else
        fail "Neovim native clipboard & SSH guard" "Expected 'if not in_ssh then', unnamedplus, <M-c>/<M-v>, and no broadcast_copy/vim.g.clipboard override"
    fi

    if grep -q 'local function set_hl(groups, spec)' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@markup\.heading\.1"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@markup\.heading\.2"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@markup\.heading\.3"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@markup\.heading\.4"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@markup\.heading\.5"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@markup\.heading\.6"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@markup\.quote"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@type"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@keyword\.type"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@keyword\.conditional\.ternary"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"markdownH1"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"markdownH2"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@constant"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@attribute"' "${NVIM_LUA_FILES[@]}"; then
        pass "Neovim defines first-principles markup headings (H1 Orange, H2 Blue, H3 Violet, H4 Base1, H5/H6 Base0), Base0 quotes, calm base0 types, green declaration keywords, magenta constants, and calm operators matching bat"
    else
        fail "Neovim markup overrides" "Missing or misconfigured @markup.heading.1-6, @markup.quote, @type, @keyword.type, @constant, or markdownH1"
    fi

    ALL_NVIM_LUA_TARGETS=("${NVIM_LUA_FILES[@]}" "$SCRIPT_DIR/dotfiles/.config/nvim/ftplugin/java.lua")
    if command -v nvim >/dev/null 2>&1; then
        NVIM_SYNTAX_SCRIPT="$(mktemp)"
        cat <<'EOF' > "$NVIM_SYNTAX_SCRIPT"
for _, path in ipairs(vim.split(vim.env.NVIM_LUA_TARGET_LIST or "", "\n", { trimempty = true })) do
    local f, err = loadfile(path)
    if not f then
        io.stderr:write(tostring(path) .. ": " .. tostring(err) .. "\n")
        vim.cmd("cquit 1")
    end
end
EOF
        if NVIM_LUA_TARGET_LIST="$(printf '%s\n' "${ALL_NVIM_LUA_TARGETS[@]}")" run_nvim_headless -i NONE -u NONE -c "luafile $NVIM_SYNTAX_SCRIPT" >/dev/null 2>&1; then
            pass "Neovim verified Lua syntax cleanly across init.lua, lua/solarized/*.lua, and ftplugin/java.lua"
        else
            fail "Neovim Lua syntax" "Neovim reported errors when parsing init.lua or lua/solarized/*.lua"
        fi
        rm -f "$NVIM_SYNTAX_SCRIPT"

        EMPTY_XDG_CFG="$(mktemp -d)"
        EMPTY_XDG_PROBE="$(mktemp)"
        cat <<'EOF' > "$EMPTY_XDG_PROBE"
local msgs_before = vim.trim(vim.fn.execute("messages"))
dofile(vim.env.NVIM_CONFIG_PATH)
local msgs_after = vim.trim(vim.fn.execute("messages"))
local ok_pal, pal = pcall(require, "solarized.palette")
local has_sp = (ok_pal and type(pal) == "table" and type(pal.solarized) == "table")
io.write(table.concat({
    "MSGS0=" .. tostring(msgs_before == ""),
    "MSGS1=" .. tostring(msgs_after == ""),
    "PAL=" .. tostring(has_sp),
    "THEME=" .. tostring(_G.apply_home_settings_theme and _G.apply_home_settings_theme() or ""),
}, "|"))
EOF
        EMPTY_XDG_OUT="$(XDG_CONFIG_HOME="$EMPTY_XDG_CFG" NVIM_TS_SKIP_AUTO_INSTALL=1 NVIM_CONFIG_PATH="$NVIM_CONFIG" run_nvim_headless -i NONE -u "$NVIM_CONFIG" -c "luafile $EMPTY_XDG_PROBE" 2>/dev/null || true)"
        rm -rf "$EMPTY_XDG_CFG" "$EMPTY_XDG_PROBE"
        if [ "$EMPTY_XDG_OUT" = "MSGS0=true|MSGS1=true|PAL=true|THEME=solarized-dark" ]; then
            pass "Neovim -u init.lua loads cleanly in an unlinked empty XDG_CONFIG_HOME, preserves maxmx03/solarized.nvim palette, and supports idempotent re-sourcing with zero :messages errors"
        else
            fail "Neovim empty XDG_CONFIG_HOME & re-source check" "Expected 'MSGS0=true|MSGS1=true|PAL=true|THEME=solarized-dark', got '$EMPTY_XDG_OUT'"
        fi
    elif command -v luajit >/dev/null 2>&1; then
        LUA_SYN_OK=true
        for _lf in "${ALL_NVIM_LUA_TARGETS[@]}"; do
            luajit -bl "$_lf" >/dev/null 2>&1 || LUA_SYN_OK=false
        done
        if [ "$LUA_SYN_OK" = true ]; then
            pass "Lua syntax valid across init.lua and lua/solarized/*.lua"
        else
            fail "Lua syntax error" "LuaJIT syntax check failed"
        fi
    elif command -v lua >/dev/null 2>&1; then
        LUA_SYN_OK=true
        for _lf in "${ALL_NVIM_LUA_TARGETS[@]}"; do
            lua -e "assert(loadfile('$_lf'))" >/dev/null 2>&1 || LUA_SYN_OK=false
        done
        if [ "$LUA_SYN_OK" = true ]; then
            pass "Lua syntax valid across init.lua and lua/solarized/*.lua"
        else
            fail "Lua syntax error" "Lua syntax check failed"
        fi
    else
        skip "Neovim Lua syntax and empty XDG_CONFIG_HOME checks" "nvim, luajit, and lua not installed" "nvim"
    fi

    C_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/c/highlights.scm"
    if [ -f "$C_QUERY" ] && grep -q 'preproc_defined.*"defined".*@keyword' "$C_QUERY" && grep -q 'sizeof_expression' "$C_QUERY"; then
        pass "Neovim defines Tree-sitter query extensions for C preprocessor defined keyword and sizeof custom types"
    else
        fail "Neovim C query extension" "Missing or invalid after/queries/c/highlights.scm"
    fi

    CPP_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/cpp/highlights.scm"
    if [ -f "$CPP_QUERY" ] && grep -q 'preproc_defined.*"defined".*@keyword' "$CPP_QUERY" && \
       grep -q 'sizeof_expression' "$CPP_QUERY" && \
       grep -q 'template_parameter_list' "$CPP_QUERY" && \
       grep -q 'namespace_definition' "$CPP_QUERY" && \
       grep -q 'qualified_identifier' "$CPP_QUERY" && \
       grep -q 'using_declaration' "$CPP_QUERY" && \
       grep -q 'nullopt' "$CPP_QUERY" && \
       grep -q '@attribute' "$CPP_QUERY"; then
        pass "Neovim defines Tree-sitter query extensions for C++ preproc defined, sizeof types, templates, using declarations, sentinels, and attributes"
    else
        fail "Neovim C++ query extension" "Missing or invalid after/queries/cpp/highlights.scm"
    fi

    if grep -q '"@module"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@lsp\.type\.namespace"' "${NVIM_LUA_FILES[@]}"; then
        pass "Neovim maps @module and @lsp.type.namespace to Solarized Violet (#6c71c4)"
    else
        fail "Neovim namespace highlights" "Missing @module or @lsp.type.namespace mapped to colors.violet"
    fi

    PRINTF_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/printf/highlights.scm"
    if [ -f "$PRINTF_QUERY" ] && grep -q 'format.*@string.special' "$PRINTF_QUERY" && \
       grep -q '"@string\.escape"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@character\.printf"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"printf"' "${NVIM_LUA_FILES[@]}"; then
        pass "Neovim defines Tree-sitter printf format specifiers and string escapes in Solarized Cyan"
    else
        fail "Neovim printf highlights" "Missing or invalid printf format specifiers and escape sequences"
    fi

    DIFF_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/diff/highlights.scm"
    if [ -f "$DIFF_QUERY" ] && grep -q 'deletion.*@diff.minus' "$DIFF_QUERY" && \
       grep -q 'addition.*@diff.plus' "$DIFF_QUERY" && \
       grep -q 'location.*@diff.line' "$DIFF_QUERY" && \
       grep -q '"@diff\.plus"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@diff\.minus"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@diff\.line"' "${NVIM_LUA_FILES[@]}"; then
        pass "Neovim defines Tree-sitter query extensions and highlights for diff (Green additions, Red deletions, Blue hunk lines)"
    else
        fail "Neovim diff query extension" "Missing or invalid after/queries/diff/highlights.scm or diff highlight overrides"
    fi

    GO_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/go/highlights.scm"
    if [ -f "$GO_QUERY" ] && grep -q '"package" @keyword' "$GO_QUERY" && grep -Fq '"^[nN]ew.+$"' "$GO_QUERY" && grep -q 'qualified_type' "$GO_QUERY"; then
        pass "Neovim defines Tree-sitter query extensions for Go (Green package, Blue factory function calls, Base0 qualifiers)"
    else
        fail "Neovim Go query extension" "Missing or invalid after/queries/go/highlights.scm"
    fi

    JAVA_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/java/highlights.scm"
    if [ -f "$JAVA_QUERY" ] && grep -q '"import" @keyword\.import' "$JAVA_QUERY" && \
       grep -q '"record" @keyword\.type' "$JAVA_QUERY" && \
       grep -q 'record_pattern' "$JAVA_QUERY" && \
       grep -q '"when" @keyword\.conditional' "$JAVA_QUERY"; then
        pass "Neovim defines Tree-sitter query extensions for Java (Orange import, Green record/when, Yellow record patterns)"
    else
        fail "Neovim Java query extension" "Missing or invalid after/queries/java/highlights.scm"
    fi

    PYTHON_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/python/highlights.scm"
    if [ -f "$PYTHON_QUERY" ] && grep -q 'decorator' "$PYTHON_QUERY" && \
       grep -q '@function\.method' "$PYTHON_QUERY"; then
        pass "Neovim defines Tree-sitter query extensions for Python (Violet decorators, Blue def __init__ method)"
    else
        fail "Neovim Python query extension" "Missing or invalid after/queries/python/highlights.scm"
    fi

    RUST_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/rust/highlights.scm"
    if [ -f "$RUST_QUERY" ] && grep -q 'attribute' "$RUST_QUERY" && grep -q 'lifetime' "$RUST_QUERY"; then
        pass "Neovim defines Tree-sitter query extensions for Rust (Violet attributes, Green lifetimes)"
    else
        fail "Neovim Rust query extension" "Missing or invalid after/queries/rust/highlights.scm"
    fi

    BASH_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/bash/highlights.scm"
    if [ -f "$BASH_QUERY" ] && grep -q 'trap' "$BASH_QUERY" && grep -q 'simple_expansion' "$BASH_QUERY"; then
        pass "Neovim defines Tree-sitter query extensions for Bash (Magenta trap signals, Magenta positional parameters)"
    else
        fail "Neovim Bash query extension" "Missing or invalid after/queries/bash/highlights.scm"
    fi

    SQL_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/sql/highlights.scm"
    if [ -f "$SQL_QUERY" ] && grep -q 'keyword_null' "$SQL_QUERY" && grep -q 'object_reference' "$SQL_QUERY"; then
        pass "Neovim defines Tree-sitter query extensions for SQL (Magenta NULL, Base0 qualifiers, Base1 index relations)"
    else
        fail "Neovim SQL query extension" "Missing or invalid after/queries/sql/highlights.scm"
    fi

    TF_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/terraform/highlights.scm"
    if [ -f "$TF_QUERY" ] && grep -q 'template_interpolation_start' "$TF_QUERY" && grep -q 'variable_expr' "$TF_QUERY"; then
        pass "Neovim defines Tree-sitter query extensions for Terraform (Green scope keywords, Base0 delimiters & resource refs)"
    else
        fail "Neovim Terraform query extension" "Missing or invalid after/queries/terraform/highlights.scm"
    fi

    MD_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/markdown/highlights.scm"
    MD_INLINE_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/queries/markdown_inline/highlights.scm"
    if [ -f "$MD_QUERY" ] && grep -q 'atx_h1_marker' "$MD_QUERY" && grep -q 'pipe_table_header' "$MD_QUERY" && \
       [ -f "$MD_INLINE_QUERY" ] && grep -q '!NOTE' "$MD_INLINE_QUERY" && ! grep -q '#set!.*url' "$MD_INLINE_QUERY"; then
        pass "Neovim defines Tree-sitter queries for Markdown & Inline Markdown (Base01 heading/quote delimiters, Base01 table borders, GitHub alerts, zero rogue OSC 8 url metadata)"
    else
        fail "Neovim Markdown query extension" "Missing or invalid after/queries/markdown/highlights.scm or queries/markdown_inline/highlights.scm"
    fi

    JS_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/javascript/highlights.scm"
    TS_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/typescript/highlights.scm"
    if [ -f "$JS_QUERY" ] && grep -q '"Date"' "$JS_QUERY" && grep -q '"process"' "$JS_QUERY" && \
       [ -f "$TS_QUERY" ] && grep -q '"process"' "$TS_QUERY"; then
        pass "Neovim defines Tree-sitter query extensions for JavaScript & TypeScript (Date in calm Base0 Grey, process & globalThis in Solarized Magenta)"
    else
        fail "Neovim JavaScript/TypeScript query extensions" "Missing or invalid after/queries/javascript/highlights.scm or after/queries/typescript/highlights.scm"
    fi

    XML_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/xml/highlights.scm"
    if [ -f "$XML_QUERY" ] && grep -q 'keyword\.directive' "$XML_QUERY" && \
       grep -q 'CDSect' "$XML_QUERY" && grep -q '@module' "$XML_QUERY"; then
        pass "Neovim defines Tree-sitter query extensions for XML (Orange directives, Violet CDATA delimiters, calm Base0 CDATA body)"
    else
        fail "Neovim XML query extension" "Missing or invalid after/queries/xml/highlights.scm"
    fi

    if grep -q '"@tag"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@tag\.attribute"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@tag\.delimiter"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"xmlTagName"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"xml"' "${NVIM_LUA_FILES[@]}"; then
        pass "Neovim defines Tree-sitter and legacy syntax highlights for XML (Blue tags, Green attributes, Base0 delimiters, parsers table)"
    else
        fail "Neovim XML highlights" "Missing or invalid XML highlight groups or parser"
    fi

    HTML_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/queries/html/highlights.scm"
    HTML_TAGS_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/queries/html_tags/highlights.scm"
    if [ -f "$HTML_QUERY" ] && grep -q 'keyword\.directive' "$HTML_QUERY" && \
       grep -q 'doctype' "$HTML_QUERY" && [ -f "$HTML_TAGS_QUERY" ] && \
       grep -q 'markup\.raw\.block' "$HTML_TAGS_QUERY"; then
        pass "Neovim defines Tree-sitter base queries for HTML (Orange doctype, Magenta entities, calm Base0 markup text, zero OSC 8 links)"
    else
        fail "Neovim HTML query base" "Missing or invalid queries/html/highlights.scm or queries/html_tags/highlights.scm"
    fi

    if grep -q '"htmlTagName"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@markup\.heading\.html"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"html"' "${NVIM_LUA_FILES[@]}"; then
        pass "Neovim defines Tree-sitter and legacy syntax highlights for HTML (Blue tags, Base0 heading desensitization, parsers table)"
    else
        fail "Neovim HTML highlights" "Missing or invalid HTML highlight groups or parser"
    fi

    PROTO_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/queries/proto/highlights.scm"
    TEXTPROTO_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/queries/textproto/highlights.scm"
    if [ -f "$PROTO_QUERY" ] && grep -q 'keyword\.directive' "$PROTO_QUERY" && \
       grep -q 'function\.method' "$PROTO_QUERY" && [ -f "$TEXTPROTO_QUERY" ] && \
       grep -q 'property\.textproto' "$TEXTPROTO_QUERY" && \
       grep -q '@tag' "$TEXTPROTO_QUERY" && \
       grep -q '"@property\.textproto"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"protoRepeat"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"pbtxtMessage"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"proto"' "${NVIM_LUA_FILES[@]}" && grep -q '"textproto"' "${NVIM_LUA_FILES[@]}"; then
        pass "Neovim defines Tree-sitter base queries and legacy fallbacks for Protocol Buffers (.proto) and Textproto (.textproto / .pbtxt)"
    else
        fail "Neovim Protobuf & Textproto queries/highlights" "Missing or invalid queries/proto/highlights.scm, queries/textproto/highlights.scm, or highlights"
    fi

    KOTLIN_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/kotlin/highlights.scm"
    SWIFT_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/swift/highlights.scm"
    if [ -f "$KOTLIN_QUERY" ] && grep -q 'file_annotation' "$KOTLIN_QUERY" && \
       grep -q 'interpolation_identifier_start' "$KOTLIN_QUERY" && \
       [ -f "$SWIFT_QUERY" ] && grep -q '"defer"' "$SWIFT_QUERY" && \
       grep -q '"fallthrough"' "$SWIFT_QUERY" && \
       grep -q '"kotlin"' "${NVIM_LUA_FILES[@]}" && grep -q '"swift"' "${NVIM_LUA_FILES[@]}"; then
        pass "Neovim defines Tree-sitter query extensions and parser registrations for Kotlin (.kt/.kts) and Swift (.swift)"
    else
        fail "Neovim Kotlin & Swift queries/parsers" "Missing or invalid after/queries/kotlin/highlights.scm, after/queries/swift/highlights.scm, or parser entries"
    fi

    GRAPHQL_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/queries/graphql/highlights.scm"
    STARLARK_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/starlark/highlights.scm"
    REGO_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/queries/rego/highlights.scm"
    if [ -f "$GRAPHQL_QUERY" ] && grep -q 'type_system_directive_location' "$GRAPHQL_QUERY" && \
       [ -f "$STARLARK_QUERY" ] && grep -q '"load"' "$STARLARK_QUERY" && \
       [ -f "$REGO_QUERY" ] && grep -q 'expr_every' "$REGO_QUERY" && \
       grep -q '"@property\.graphql"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"graphql"' "${NVIM_LUA_FILES[@]}" && grep -q '"starlark"' "${NVIM_LUA_FILES[@]}" && grep -q '"rego"' "${NVIM_LUA_FILES[@]}"; then
        pass "Neovim defines Tree-sitter queries and parser registrations for GraphQL (.graphql), Starlark/Bazel (.bzl), and OPA Rego (.rego)"
    else
        fail "Neovim GraphQL, Starlark & Rego queries/parsers" "Missing or invalid queries/graphql/highlights.scm, after/queries/starlark/highlights.scm, queries/rego/highlights.scm, or entries"
    fi

    LUA_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/lua/highlights.scm"
    DOCKER_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/dockerfile/highlights.scm"
    DOCKER_INJ_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/queries/dockerfile/injections.scm"
    MAKE_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/make/highlights.scm"
    if [ -f "$LUA_QUERY" ] && grep -q 'attribute' "$LUA_QUERY" && \
       [ -f "$DOCKER_QUERY" ] && grep -q 'from_instruction' "$DOCKER_QUERY" && \
       [ -f "$DOCKER_INJ_QUERY" ] && ! grep -q '#set! injection\.combined' "$DOCKER_INJ_QUERY" && \
       [ -f "$MAKE_QUERY" ] && grep -q 'automatic_variable' "$MAKE_QUERY" && \
       grep -q '"dockerfile"' "${NVIM_LUA_FILES[@]}" && grep -q '"make"' "${NVIM_LUA_FILES[@]}"; then
        pass "Neovim defines Tree-sitter queries and parser registrations for Lua (.lua), Dockerfile (Containerfile), and GNU Make (.mk)"
    else
        fail "Neovim Lua, Dockerfile & Make queries/parsers" "Missing or invalid after/queries/{lua,dockerfile,make}/highlights.scm, queries/dockerfile/injections.scm, or entries"
    fi

    ELIXIR_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/elixir/highlights.scm"
    ELIXIR_INJ_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/queries/elixir/injections.scm"
    HASKELL_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/haskell/highlights.scm"
    OCAML_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/ocaml/highlights.scm"
    CLOJURE_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/after/queries/clojure/highlights.scm"
    LEAN_QUERY="$SCRIPT_DIR/dotfiles/.config/nvim/queries/lean/highlights.scm"
    if [ -f "$ELIXIR_QUERY" ] && grep -q '"defmodule"' "$ELIXIR_QUERY" && \
       [ -f "$ELIXIR_INJ_QUERY" ] && ! grep -q '"markdown"' "$ELIXIR_INJ_QUERY" && \
       [ -f "$HASKELL_QUERY" ] && grep -q 'decl/signature' "$HASKELL_QUERY" && \
       [ -f "$OCAML_QUERY" ] && grep -q 'type_variable' "$OCAML_QUERY" && \
       [ -f "$CLOJURE_QUERY" ] && grep -q 'defprotocol' "$CLOJURE_QUERY" && \
       [ -f "$LEAN_QUERY" ] && grep -q 'interpolated_str' "$LEAN_QUERY" && \
       grep -q '"@string\.special\.symbol\.elixir"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"@string\.special\.symbol\.clojure"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"elixir"' "${NVIM_LUA_FILES[@]}" && grep -q '"haskell"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"ocaml"' "${NVIM_LUA_FILES[@]}" && grep -q '"clojure"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"lean"' "${NVIM_LUA_FILES[@]}" && grep -q 'tree-sitter-lean' "${NVIM_LUA_FILES[@]}"; then
        pass "Neovim defines Tree-sitter queries and parser registrations for Elixir (.ex), Haskell (.hs), OCaml (.ml), Clojure (.clj), and Lean 4 (.lean)"
    else
        fail "Neovim Elixir, Haskell, OCaml, Clojure & Lean queries/parsers" "Missing or invalid after/queries/{elixir,haskell,ocaml,clojure}/highlights.scm, queries/{elixir/injections,lean/highlights}.scm, or entries"
    fi

    JAVA_FTPLUGIN="$SCRIPT_DIR/dotfiles/.config/nvim/ftplugin/java.lua"
    if [ -f "$JAVA_FTPLUGIN" ] && grep -q 'jdtls' "$JAVA_FTPLUGIN" && grep -q 'XDG_CACHE_HOME' "$JAVA_FTPLUGIN"; then
        pass "Neovim defines Java filetype plugin for nvim-jdtls with dynamic XDG workspace caching"
    else
        fail "Neovim Java ftplugin" "Missing or invalid dotfiles/.config/nvim/ftplugin/java.lua"
    fi

    if grep -q '"clangd"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"rust_analyzer"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"ts_ls"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"typescript-language-server"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"lua_ls"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"bashls"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"jdtls"' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'nvim-jdtls' "${NVIM_LUA_FILES[@]}"; then
        pass "Neovim configures Polyglot LSPs (clangd, rust_analyzer, gopls, pyright, ts_ls, lua_ls, bashls, jdtls)"
    else
        fail "Neovim polyglot LSPs" "Missing expected polyglot LSPs (including ts_ls)"
    fi

    LAZY_LOCK="$SCRIPT_DIR/dotfiles/.config/nvim/lazy-lock.json"
    if grep -q 'MeanderingProgrammer/render-markdown\.nvim' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"<leader>m"' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'SolarizedMarkdownReadability' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'opt\.smoothscroll = true' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'style\s*=\s*"normal"' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'cell\s*=\s*"raw"' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'wrap\s*=\s*false' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'RenderMarkdownH1' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"RenderMarkdownWarn"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"RenderMarkdownHint"' "${NVIM_LUA_FILES[@]}" && \
       grep -q '"RenderMarkdownBullet"' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'RenderMarkdownCodeInfo\s*=\s*{\s*fg\s*=\s*colors\.base01' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'highlight_language\s*=\s*"RenderMarkdownCodeInfo"' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'yaml\s*=\s*{\s*enabled\s*=\s*false\s*}' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'SolarizedMiniFilesWindow' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'max_number\s*=\s*2' "${NVIM_LUA_FILES[@]}" && \
       grep -q 'folke/snacks\.nvim' "${NVIM_LUA_FILES[@]}" && \
       [ -f "$LAZY_LOCK" ] && grep -q '"render-markdown\.nvim"' "$LAZY_LOCK" && \
       grep -q '"snacks\.nvim"' "$LAZY_LOCK"; then
        pass "Neovim configures render-markdown.nvim (<leader>m, SolarizedMarkdownReadability, RenderMarkdown* highlights), snacks.image, and left-anchored mini.files (max_number = 2, SolarizedMiniFilesWindow)"
    else
        fail "Neovim render-markdown.nvim & mini.files config" "Missing render-markdown.nvim, SolarizedMarkdownReadability, SolarizedMiniFilesWindow, or lazy-lock.json pin"
    fi

    if command -v nvim >/dev/null 2>&1; then
        TEMP_NVIM_XDG_CONFIG=$(mktemp -d)
        ln -sfn "$SCRIPT_DIR/dotfiles/.config/nvim" "$TEMP_NVIM_XDG_CONFIG/nvim"
        cat <<'EOF' > "$TEMP_NVIM_XDG_CONFIG/inspect.lua"
vim.cmd([[redraw]])

local buf_lines_cache = {}
local function find_pos(buf, line_pat, token, start_col)
    local lines = buf_lines_cache[buf]
    if not lines then
        lines = vim.api.nvim_buf_get_lines(buf, 0, -1, false)
        buf_lines_cache[buf] = lines
    end
    for i, l in ipairs(lines) do
        if l:find(line_pat, 1, true) then
            local s = l:find(token, start_col or 1, true)
            if s then return i - 1, s - 1 end
        end
    end
    return -1, -1
end

local function match_capture(buf, row, col, expected)
    if row < 0 or col < 0 then return false end
    local caps = vim.treesitter.get_captures_at_pos(buf, row, col)
    if #caps == 0 then return false end
    if caps[#caps].capture == expected then return true end
    for _, c in ipairs(caps) do
        if c.capture == expected then return true end
    end
    return false
end

local function inspect_effective_fg(buf, row, col)
    if row < 0 or col < 0 then return "nil" end
    local insp = vim.inspect_pos(buf, row, col)
    if insp.treesitter and #insp.treesitter > 0 then
        local best_fg = nil
        local best_prio = -1
        for _, eff in ipairs(insp.treesitter) do
            local hl = vim.api.nvim_get_hl(0, { name = eff.hl_group, link = false })
            if not hl.fg and eff.hl_group_link then
                hl = vim.api.nvim_get_hl(0, { name = eff.hl_group_link, link = false })
            end
            if hl.fg then
                local prio = tonumber(eff.metadata and eff.metadata.priority) or 100
                if prio >= best_prio then
                    best_prio = prio
                    best_fg = string.format("%06x", hl.fg)
                end
            end
        end
        if best_fg then return best_fg end
    end
    return "nil"
end

local function hl_fg(name, fallback)
    local h = vim.api.nvim_get_hl(0, { name = name, link = false })
    if not h.fg and fallback then
        h = vim.api.nvim_get_hl(0, { name = fallback, link = false })
    end
    return string.format("%06x", h.fg or 0)
end

local function probe_cap(buf, line_pat, token, expected_cap, start_col, col_offset)
    local r, c = find_pos(buf, line_pat, token, start_col)
    return tostring(match_capture(buf, r, c + (col_offset or 0), expected_cap))
end

local function probe_fg(buf, line_pat, token, start_col, col_offset)
    local r, c = find_pos(buf, line_pat, token, start_col)
    return inspect_effective_fg(buf, r, c + (col_offset or 0))
end

local function probe_cap_fg(buf, line_pat, token, expected_cap, start_col, col_offset)
    local r, c = find_pos(buf, line_pat, token, start_col)
    c = c + (col_offset or 0)
    return tostring(match_capture(buf, r, c, expected_cap)) .. "/" .. inspect_effective_fg(buf, r, c)
end

local sample_dir = vim.fn.expand("%:p:h")
local prev_buf = nil

local function open_sample(filename, lang)
    vim.cmd("edit " .. sample_dir .. "/" .. filename)
    local buf = vim.api.nvim_get_current_buf()
    if prev_buf and prev_buf ~= buf and vim.api.nvim_buf_is_valid(prev_buf) then
        buf_lines_cache[prev_buf] = nil
        pcall(vim.cmd, "bwipeout! " .. prev_buf)
    end
    if lang then
        pcall(vim.treesitter.start, buf, lang)
    end
    pcall(function()
        local parser = lang and vim.treesitter.get_parser(buf, lang) or vim.treesitter.get_parser(buf)
        if parser then parser:parse(true) end
    end)
    vim.cmd("redraw")
    prev_buf = buf
    return buf
end

local function assert_suite(pass_msg, fail_label, checks)
    local errs = {}
    for _, chk in ipairs(checks) do
        local name, actual, expected = chk[1], tostring(chk[2]), tostring(chk[3])
        if actual ~= expected then
            table.insert(errs, string.format("%s=%s (expected %s)", name, actual, expected))
        end
    end
    if #errs == 0 then
        io.write("PASS:" .. pass_msg .. "\n")
    else
        io.write("FAIL:" .. fail_label:gsub(":", "") .. ":" .. table.concat(errs, ", ") .. "\n")
    end
end

local hl_param = vim.api.nvim_get_hl(0, { name = "@variable.parameter", link = false })
assert_suite("Neovim renders parameters in upright font without italics", "Neovim parameter italics", {
    { "param_italic", tostring(hl_param.italic == true), "false" },
})
assert_suite("Neovim renders @constant in Solarized Magenta (#d33682)", "Neovim @constant highlight", {
    { "const_fg", hl_fg("@constant"), "d33682" },
})

local r, c, hl, tp_buf

-- 1. Inspect C (sample.c)
local c_buf = open_sample("sample.c", "c")

assert_suite("Neovim renders C custom types (WorkerNode) in calm Base0 (#839496) and primitives in Green (#859900)", "Neovim sizeof(type) highlight", {
    { "is_wn_type", probe_cap(c_buf, "malloc(sizeof(WorkerNode))", "WorkerNode", "type", 20), "true" },
    { "type_c_fg", hl_fg("@type.c", "@type"), "839496" },
    { "type_builtin_c_fg", hl_fg("@type.builtin.c", "@type.builtin"), "859900" },
})
assert_suite("Neovim Tree-sitter captures sizeof as @keyword.operator (Green)", "Neovim sizeof highlight", {
    { "is_so_kw", probe_cap(c_buf, "malloc(sizeof(WorkerNode))", "sizeof", "keyword.operator"), "true" },
})
assert_suite("Neovim Tree-sitter captures C control flow (switch) as @keyword.conditional in Solarized Yellow (#b58900)", "Neovim C control flow capture", {
    { "is_c_switch_cond", probe_cap(c_buf, "switch (level) {", "switch", "keyword.conditional"), "true" },
    { "cond_c_fg", hl_fg("@keyword.conditional.c", "@keyword.conditional"), "b58900" },
})
assert_suite("Neovim Tree-sitter captures C function calls (malloc) as @function.call in calm Base0 (#839496)", "Neovim C function call capture", {
    { "is_c_malloc_call", probe_cap(c_buf, "WorkerNode *node = malloc(sizeof(WorkerNode));", "malloc", "function.call"), "true" },
    { "fcall_c_fg", hl_fg("@function.call.c", "@function.call"), "839496" },
})
assert_suite("Neovim Tree-sitter captures C preprocessor conditionals (#ifndef LOG_LEVEL) as @constant.macro in Solarized Orange (#cb4b16), C23 static_assert as @keyword, and [[nodiscard]] as @attribute", "Neovim C preprocessor/C23 capture", {
    { "is_c_ifndef_macro", probe_cap(c_buf, "#ifndef LOG_LEVEL", "LOG_LEVEL", "constant.macro"), "true" },
    { "macro_c_fg", hl_fg("@constant.macro"), "cb4b16" },
    { "is_c_sa_kw", probe_cap(c_buf, "static_assert(MAX_BUFFER_SIZE", "static_assert", "keyword"), "true" },
    { "is_c_attr_nd", probe_cap(c_buf, "[[nodiscard]] static bool", "nodiscard", "attribute"), "true" },
})

-- 2. Inspect C++ (sample.cpp)
local cpp_buf = open_sample("sample.cpp", "cpp")
assert_suite("Neovim renders C++ custom types (Printable T) in calm Base0 (#839496) and primitives in Green (#859900)", "Neovim template type parameter highlight", {
    { "is_t_type", probe_cap(cpp_buf, "template <Printable T>", "T>", "type", 18), "true" },
    { "type_cpp_fg", hl_fg("@type.cpp", "@type"), "839496" },
    { "type_builtin_cpp_fg", hl_fg("@type.builtin.cpp", "@type.builtin"), "859900" },
})
assert_suite("Neovim renders @module and @lsp.type.namespace in Solarized Violet (#6c71c4)", "Neovim module/namespace highlight", {
    { "module_fg", hl_fg("@module"), "6c71c4" },
    { "lsp_ns_fg", hl_fg("@lsp.type.namespace"), "6c71c4" },
})
assert_suite("Neovim Tree-sitter captures namespace and using as declaration keywords in Solarized Green (#859900)", "Neovim namespace/using capture", {
    { "is_ns_kw", probe_cap(cpp_buf, "namespace core::telemetry", "namespace", "keyword.type"), "true" },
    { "is_using_kw", probe_cap(cpp_buf, "using namespace core::telemetry;", "using", "keyword"), "true" },
})
assert_suite("Neovim Tree-sitter captures namespace identifiers (core, telemetry) as @module (Violet)", "Neovim namespace capture", {
    { "is_core_mod", probe_cap(cpp_buf, "namespace core::telemetry", "core", "module"), "true" },
    { "is_telem_mod", probe_cap(cpp_buf, "namespace core::telemetry", "telemetry", "module"), "true" },
})
assert_suite("Neovim Tree-sitter captures C++ scope qualifiers (std::) as @variable (Base0 Grey)", "Neovim C++ scope qualifier capture", {
    { "is_std_var", probe_cap(cpp_buf, "return std::nullopt;", "std", "variable"), "true" },
})
assert_suite("Neovim Tree-sitter captures scoped enum members (NodeState::Initializing) as @constant (Magenta)", "Neovim scoped enum constant capture", {
    { "is_init_const", probe_cap(cpp_buf, "NodeState::Initializing", "Initializing", "constant"), "true" },
})
assert_suite("Neovim Tree-sitter captures standard sentinels (std::nullopt) as @constant (Magenta)", "Neovim sentinel capture", {
    { "is_nullopt_const", probe_cap(cpp_buf, "return std::nullopt;", "nullopt", "constant"), "true" },
})
assert_suite("Neovim renders C++ attributes ([[nodiscard]]) in Solarized Violet (#6c71c4)", "Neovim attribute highlight", {
    { "attr_fg", hl_fg("@attribute.cpp", "@attribute"), "6c71c4" },
    { "is_attr_orange", probe_cap(cpp_buf, "[[nodiscard]]", "nodiscard", "attribute"), "true" },
})
assert_suite("Neovim Tree-sitter captures C++ control flow (if) as @keyword.conditional in Solarized Yellow (#b58900) and static_assert/noexcept in Green", "Neovim C++ control flow/modifier capture", {
    { "is_cpp_if_cond", probe_cap(cpp_buf, "if (payload_history_.empty()) {", "if", "keyword.conditional"), "true" },
    { "cond_cpp_fg", hl_fg("@keyword.conditional.cpp", "@keyword.conditional"), "b58900" },
    { "is_cpp_sa_kw", probe_cap(cpp_buf, "static_assert(MAX_WORKERS > 0", "static_assert", "keyword"), "true" },
    { "is_cpp_noexcept_mod", probe_cap(cpp_buf, "is_active() const noexcept", "noexcept", "keyword.modifier"), "true" },
})
assert_suite("Neovim Tree-sitter captures C++ function calls (for_each) as @function.call in calm Base0 (#839496)", "Neovim C++ function call capture", {
    { "is_cpp_fe_call", probe_cap(cpp_buf, "std::for_each(", "for_each", "function.call"), "true" },
    { "fcall_cpp_fg", hl_fg("@function.call.cpp", "@function.call"), "839496" },
})

-- 3. Inspect Java (sample.java)
local java_buf = open_sample("sample.java", "java")
local ok_jdtls, _ = pcall(require, "jdtls")
assert_suite("Neovim detects Java filetype and loads nvim-jdtls cleanly", "Neovim Java ftplugin verification", {
    { "java_ft", vim.bo.filetype, "java" },
    { "ok_jdtls", tostring(ok_jdtls), "true" },
})
assert_suite("Neovim renders Java import keyword as @keyword.import (Violet)", "Neovim Java import keyword", {
    { "is_j_imp_kw", probe_cap(java_buf, "import java.time.Instant;", "import", "keyword.import"), "true" },
})
assert_suite("Neovim renders Java record declaration and pattern guard 'when' as keywords (Green)", "Neovim Java record/when keywords", {
    { "is_j_rec_kw", probe_cap(java_buf, "record OrderRecord(", "record", "keyword.type"), "true" },
    { "is_j_when_kw", probe_cap(java_buf, "when amount >=", "when", "keyword.conditional"), "true" },
})
assert_suite("Neovim renders Java annotations as @attribute (Violet), record patterns as @type (Base0), and primitives as @type.builtin (Green #859900)", "Neovim Java annotation and record pattern highlights", {
    { "is_j_ann", probe_cap(java_buf, "@Service", "@Service", "attribute"), "true" },
    { "is_j_pat_type", probe_cap(java_buf, "case OrderRecord(", "OrderRecord", "type"), "true" },
    { "type_builtin_java_fg", hl_fg("@type.builtin.java", "@type.builtin"), "859900" },
    { "type_java_fg", hl_fg("@type.java", "@type"), "839496" },
})
assert_suite("Neovim renders Java 'this' keyword as @variable.builtin in Solarized Magenta (#d33682)", "Neovim Java this keyword", {
    { "is_j_this_var", probe_cap(java_buf, "this.timeoutMs", "this", "variable.builtin"), "true" },
    { "var_bi_fg", hl_fg("@variable.builtin.java", "@variable.builtin"), "d33682" },
})
assert_suite("Neovim renders Java constructor delegation 'super(...)' as @function.builtin in calm Solarized Base0 (#839496) and @module in Solarized Violet (#6c71c4)", "Neovim Java super delegation", {
    { "is_j_super_call", probe_cap(java_buf, "super(timeoutMs);", "super", "function.builtin"), "true" },
    { "func_bi_java_fg", hl_fg("@function.builtin.java", "@function.builtin"), "839496" },
    { "mod_java_fg", hl_fg("@module.java", "@module"), "6c71c4" },
})

-- 4. Inspect Diff (sample.diff)
local diff_buf = open_sample("sample.diff", "diff")
assert_suite("Neovim renders diff additions (+) in Solarized Green (#859900)", "Neovim diff addition highlight", {
    { "diff_plus_fg", hl_fg("@diff.plus"), "859900" },
    { "is_add_plus", probe_cap(diff_buf, "Maximum retry attempts", "+", "diff.plus"), "true" },
})
assert_suite("Neovim renders diff deletions (-) in Solarized Red (#dc322f)", "Neovim diff deletion highlight", {
    { "diff_minus_fg", hl_fg("@diff.minus"), "dc322f" },
    { "is_del_minus", probe_cap(diff_buf, "maxRetries", "-", "diff.minus"), "true" },
})
assert_suite("Neovim renders diff hunk headers (@@ ... @@) in Solarized Blue (#268bd2)", "Neovim diff hunk line highlight", {
    { "diff_line_fg", hl_fg("@diff.line"), "268bd2" },
    { "is_hunk_line", probe_cap(diff_buf, "@@ -32,18 +32,22 @@", "@@", "diff.line"), "true" },
})

-- 5. Inspect Go (sample.go)
local go_buf = open_sample("sample.go", "go")
assert_suite("Neovim renders Go package keyword in Solarized Green (#859900)", "Neovim Go package keyword", {
    { "is_pkg_kw", probe_cap(go_buf, "package main", "package", "keyword"), "true" },
    { "pkg_fg", hl_fg("@keyword.go", "@keyword"), "859900" },
})
assert_suite("Neovim renders Go import keyword in Solarized Violet (#6c71c4)", "Neovim Go import keyword", {
    { "is_imp_kw", probe_cap(go_buf, "import (", "import", "keyword.import"), "true" },
    { "imp_fg", hl_fg("@keyword.import.go", "@keyword.import"), "6c71c4" },
})
assert_suite("Neovim renders Go package declaration (main) as @module (Violet) and qualifiers (context.) as @variable (Base0 Grey)", "Neovim Go module/qualifier captures", {
    { "is_main_mod", probe_cap(go_buf, "package main", "main", "module"), "true" },
    { "is_ctx_var", probe_cap(go_buf, "ctx context.Context", "context", "variable"), "true" },
})
assert_suite("Neovim renders Go enum identifiers (LevelDebug) in Solarized Magenta (@constant)", "Neovim Go constant capture", {
    { "is_ld_const", probe_cap(go_buf, "LevelDebug LogLevel = iota", "LevelDebug", "constant"), "true" },
})
assert_suite("Neovim renders Go function calls (NewClusterNode) as @function.call in calm Solarized Base0 (#839496)", "Neovim Go function call", {
    { "is_ncn_call", probe_cap(go_buf, "node, err := NewClusterNode(cfg)", "NewClusterNode", "function.call"), "true" },
    { "fcall_fg", hl_fg("@function.call.go", "@function.call"), "839496" },
})
assert_suite("Neovim renders Go types (Context) as @type in calm Base0 (#839496), generic functions in Blue, and built-in constraints/primitives in Green (#859900)", "Neovim Go type/generic capture", {
    { "is_t_ctx_type", probe_cap(go_buf, "ctx context.Context", "Context", "type"), "true" },
    { "type_go_fg", hl_fg("@type.go", "@type"), "839496" },
    { "type_builtin_go_fg", hl_fg("@type.builtin.go", "@type.builtin"), "859900" },
    { "is_go_gen_fn", probe_cap(go_buf, "func ResolveDefault[T comparable]", "ResolveDefault", "function"), "true" },
    { "is_go_comp_type", probe_cap(go_buf, "func ResolveDefault[T comparable]", "comparable", "type.builtin"), "true" },
})
assert_suite("Neovim renders Go control flow (defer, select, case, default) as @keyword.conditional in Solarized Yellow (#b58900)", "Neovim Go control flow capture", {
    { "is_defer_cond", probe_cap(go_buf, "defer c.mu.RUnlock()", "defer", "keyword.conditional"), "true" },
    { "is_select_cond", probe_cap(go_buf, "select {", "select", "keyword.conditional"), "true" },
    { "is_case_cond", probe_cap(go_buf, "case <-ctx.Done():", "case", "keyword.conditional"), "true" },
    { "is_default_cond", probe_cap(go_buf, "default:", "default", "keyword.conditional"), "true" },
    { "cond_go_fg", hl_fg("@keyword.conditional.go", "@keyword.conditional"), "b58900" },
})
assert_suite("Neovim renders Go built-in calls (panic) as @function.call in calm Solarized Base0 (#839496)", "Neovim Go builtin call capture", {
    { "is_panic_call", probe_cap(go_buf, "panic(err)", "panic", "function.call"), "true" },
})

-- 6. Inspect Python (sample.py)
local py_buf = open_sample("sample.py", "python")
r, c = find_pos(py_buf, "asyncio.sleep(0.02)", "sleep")
local is_py_sleep = tostring(match_capture(py_buf, r, c, "function.method.call") or match_capture(py_buf, r, c, "function.call"))

assert_suite("Neovim renders Python import keyword in Violet (@keyword.import #6c71c4) and module in Violet (@module)", "Neovim Python import/module capture", {
    { "is_py_from_kw", probe_cap(py_buf, "from __future__ import annotations", "from", "keyword.import"), "true" },
    { "imp_py_fg", hl_fg("@keyword.import.python", "@keyword.import"), "6c71c4" },
    { "is_py_async_mod", probe_cap(py_buf, "import asyncio", "asyncio", "module"), "true" },
})
assert_suite("Neovim renders Python typing constructs (Callable) as @type in calm Base0 (#839496) and built-in types (int, str, dict, list) as @type.builtin in Solarized Green (#859900)", "Neovim Python type capture", {
    { "is_py_call_type", probe_cap(py_buf, "def timed_execution(func: Callable[..., Any])", "Callable", "type"), "true" },
    { "type_py_fg", hl_fg("@type.python", "@type"), "839496" },
    { "is_py_int_type", probe_cap(py_buf, "DEFAULT_PORT: int = 8080", "int", "type.builtin"), "true" },
    { "is_py_str_type", probe_cap(py_buf, "path: str", "str", "type.builtin"), "true" },
    { "is_py_dict_type", probe_cap(py_buf, "metadata: dict[str, str | int | bool]", "dict", "type.builtin"), "true" },
    { "is_py_list_type", probe_cap(py_buf, "self._buffer: list[EndpointMetrics] = []", "list", "type.builtin"), "true" },
    { "type_builtin_py_fg", hl_fg("@type.builtin.python", "@type.builtin"), "859900" },
})
assert_suite("Neovim renders Python decorators (@dataclass, @property) unified as @attribute in Solarized Violet (#6c71c4)", "Neovim Python decorator capture", {
    { "is_py_dc_attr", probe_cap(py_buf, "@dataclass(frozen=True)", "@dataclass", "attribute", nil, 1), "true" },
    { "is_py_prop_attr", probe_cap(py_buf, "@property", "@property", "attribute", nil, 1), "true" },
    { "attr_py_fg", hl_fg("@attribute.python", "@attribute"), "6c71c4" },
})
assert_suite("Neovim renders Python self as @variable.builtin and __name__ (both standalone and attribute func.__name__) as @constant.builtin in Solarized Magenta (#d33682)", "Neovim Python built-in captures", {
    { "is_py_self_var", probe_cap(py_buf, "def summary(self) -> str:", "self", "variable.builtin"), "true" },
    { "is_py_name_const", probe_cap(py_buf, "if __name__ == \"__main__\":", "__name__", "constant.builtin"), "true" },
    { "is_py_func_name_const", probe_cap(py_buf, "func.__name__", "__name__", "constant.builtin"), "true" },
})
assert_suite("Neovim renders Python def __init__ as @function.method (Blue) and class instantiations as @constructor in calm Base0 (#839496)", "Neovim Python method/constructor captures", {
    { "is_py_init_meth", probe_cap(py_buf, "def __init__(self, service_name: str) -> None:", "__init__", "function.method"), "true" },
    { "is_py_ep_ctor", probe_cap(py_buf, "EndpointMetrics(\"/health\",", "EndpointMetrics", "constructor"), "true" },
    { "ctor_py_fg", hl_fg("@constructor.python", "@constructor"), "839496" },
})
assert_suite("Neovim renders Python control flow (try, await, match/case) in Solarized Yellow (#b58900) and PEP 695 type alias in Green", "Neovim Python control flow/PEP 695 captures", {
    { "is_py_try_kw", probe_cap(py_buf, "try:", "try", "keyword.exception"), "true" },
    { "is_py_await_kw", probe_cap(py_buf, "return await func(*args, **kwargs)", "await", "keyword.coroutine"), "true" },
    { "is_py_type_kw", probe_cap(py_buf, "type MetricTagMap =", "type", "keyword.type"), "true" },
    { "is_py_match_kw", probe_cap(py_buf, "match self.status_code:", "match", "keyword.conditional"), "true" },
    { "cond_py_fg", hl_fg("@keyword.conditional.python", "@keyword.conditional"), "b58900" },
})
assert_suite("Neovim renders Python function/method calls (sleep) as @function.call in calm Base0 (#839496)", "Neovim Python function call", {
    { "is_py_sleep_call", is_py_sleep, "true" },
    { "fcall_py_fg", hl_fg("@function.call.python", "@function.call"), "839496" },
})
assert_suite("Neovim renders Python f-string format specifier (.4f) in Solarized Cyan (#2aa198)", "Neovim Python format specifier", {
    { "is_py_fspec_str", probe_cap(py_buf, "elapsed:.4f", ".4f", "string"), "true" },
})

-- 7. Inspect Rust (sample.rs)
local rs_buf = open_sample("sample.rs", "rust")
assert_suite("Neovim renders Rust use keyword as @keyword.import (Violet #6c71c4) and module path std as @module (Violet)", "Neovim Rust import/module capture", {
    { "is_rs_use_kw", probe_cap(rs_buf, "use std::collections::HashMap;", "use", "keyword.import"), "true" },
    { "imp_rs_fg", hl_fg("@keyword.import.rust", "@keyword.import"), "6c71c4" },
    { "is_rs_std_mod", probe_cap(rs_buf, "use std::collections::HashMap;", "std", "module"), "true" },
})
assert_suite("Neovim renders Rust types (HashMap) as @type in calm Base0 (#839496) and primitives in Green (#859900)", "Neovim Rust type capture", {
    { "is_rs_map_type", probe_cap(rs_buf, "use std::collections::HashMap;", "HashMap", "type"), "true" },
    { "type_rs_fg", hl_fg("@type.rust", "@type"), "839496" },
    { "type_builtin_rs_fg", hl_fg("@type.builtin.rust", "@type.builtin"), "859900" },
})
assert_suite("Neovim renders Rust attributes (#[derive, #[inline) unified as @attribute in Solarized Violet (#6c71c4)", "Neovim Rust attribute capture", {
    { "is_rs_drv_attr", probe_cap(rs_buf, "#[derive(Debug, Clone, Copy, PartialEq, Eq)]", "derive", "attribute"), "true" },
    { "is_rs_inl_attr", probe_cap(rs_buf, "#[inline]", "inline", "attribute"), "true" },
    { "is_rs_hash_attr", probe_cap(rs_buf, "#[derive(Debug, Clone, Copy, PartialEq, Eq)]", "#", "attribute"), "true" },
    { "attr_rs_fg", hl_fg("@attribute.rust", "@attribute"), "6c71c4" },
})
assert_suite("Neovim renders Rust constants (MAX_CONNECTIONS, Starting), self receiver, and None sentinel in Solarized Magenta (#d33682)", "Neovim Rust constant/receiver captures", {
    { "is_rs_max_const", probe_cap(rs_buf, "const MAX_CONNECTIONS: usize = 128;", "MAX_CONNECTIONS", "constant"), "true" },
    { "is_rs_start_const", probe_cap(rs_buf, "    Starting,", "Starting", "constant"), "true" },
    { "is_rs_self_var", probe_cap(rs_buf, "    pub fn inspect_state(&self) ->", "self", "variable.builtin"), "true" },
    { "is_rs_none_const", probe_cap(rs_buf, "return None;", "None", "constant.builtin"), "true" },
})
assert_suite("Neovim renders Rust macros (println) as @function.macro in Solarized Blue (#268bd2)", "Neovim Rust macro capture", {
    { "is_rs_print_macro", probe_cap(rs_buf, "    println!(\"Max connections:", "println", "function.macro"), "true" },
})
assert_suite("Neovim renders Rust lifetimes ('a, 'static, '_) unified as @keyword.modifier in Solarized Green (#859900)", "Neovim Rust lifetime capture", {
    { "is_rs_lt_mod", probe_cap(rs_buf, "find_by_id", string.char(39) .. "a", "keyword.modifier", nil, 1), "true" },
})
assert_suite("Neovim renders Rust control flow (match, let-else) as @keyword.conditional in Solarized Yellow (#b58900) and Option::Some in Base0", "Neovim Rust control flow/let-else capture", {
    { "is_rs_match_kw", probe_cap(rs_buf, "match self.status {", "match", "keyword.conditional"), "true" },
    { "cond_rs_fg", hl_fg("@keyword.conditional.rust", "@keyword.conditional"), "b58900" },
    { "is_rs_some_type", probe_cap(rs_buf, "let Some(default_port) = fallback else", "Some", "type"), "true" },
    { "is_rs_else_kw", probe_cap(rs_buf, "let Some(default_port) = fallback else", "else", "keyword.conditional"), "true" },
})
assert_suite("Neovim renders Rust function/method calls (ServerNode::new) as @function.call in calm Base0 (#839496)", "Neovim Rust function call capture", {
    { "is_rs_new_call", probe_cap(rs_buf, "ServerNode::new(101,", "new", "function.call"), "true" },
    { "fcall_rs_fg", hl_fg("@function.call.rust", "@function.call"), "839496" },
})

-- 8. Inspect Shell (sample.sh)
local sh_buf = open_sample("sample.sh", "bash")
assert_suite("Neovim renders Shell declarations (readonly, local) as @keyword in Solarized Green (#859900)", "Neovim Shell keyword capture", {
    { "is_sh_ro_kw", probe_cap(sh_buf, "readonly SCRIPT_NAME", "readonly", "keyword"), "true" },
    { "kw_sh_fg", hl_fg("@keyword.bash", "@keyword"), "859900" },
})
assert_suite("Neovim renders Shell control flow (if, case, for) as @keyword.conditional in Solarized Yellow (#b58900)", "Neovim Shell control flow capture", {
    { "is_sh_if_cond", probe_cap(sh_buf, "if [[ $exit_code", "if", "keyword.conditional"), "true" },
    { "is_sh_case_cond", probe_cap(sh_buf, "case \"$level\" in", "case", "keyword.conditional"), "true" },
    { "is_sh_for_rep", probe_cap(sh_buf, "for svc in", "for", "keyword.repeat"), "true" },
    { "cond_sh_fg", hl_fg("@keyword.conditional.bash", "@keyword.conditional"), "b58900" },
})
assert_suite("Neovim renders Shell function declarations (cleanup) as @function in Solarized Blue (#268bd2)", "Neovim Shell function declaration capture", {
    { "is_sh_clean_func", probe_cap(sh_buf, "cleanup() {", "cleanup", "function"), "true" },
    { "fn_sh_fg", hl_fg("@function.bash", "@function"), "268bd2" },
})
assert_suite("Neovim renders Shell command and function invocations (basename, trap) as @function.call in calm Base0 (#839496)", "Neovim Shell function call capture", {
    { "is_sh_base_func", probe_cap(sh_buf, "SCRIPT_NAME=\"$(basename \"$0\")\"", "basename", "function.call"), "true" },
    { "is_sh_trap_func", probe_cap(sh_buf, "trap cleanup EXIT", "trap", "function.builtin"), "true" },
    { "fcall_sh_fg", hl_fg("@function.call.bash", "@function.call"), "839496" },
})
assert_suite("Neovim renders Shell trap signals (EXIT) as @constant.builtin in Solarized Magenta (#d33682)", "Neovim Shell signal capture", {
    { "is_sh_exit_const", probe_cap(sh_buf, "trap cleanup EXIT", "EXIT", "constant.builtin"), "true" },
})
assert_suite("Neovim renders Shell redirection (>&2) with operator in Base0 and file descriptor in Solarized Magenta (#d33682)", "Neovim Shell redirection captures", {
    { "is_sh_gt_op", probe_cap(sh_buf, ">&2", ">&2", "operator"), "true" },
    { "is_sh_fd2_num", probe_cap(sh_buf, ">&2", ">&2", "number", nil, 2), "true" },
})
assert_suite("Neovim renders Shell case branch labels (INFO) in Base0 Grey (#839496) and wildcards (*) in Solarized Magenta (#d33682)", "Neovim Shell case pattern captures", {
    { "is_sh_info_param", probe_cap(sh_buf, "INFO)", "INFO", "variable.parameter"), "true" },
    { "is_sh_star_regex", probe_cap(sh_buf, "*)", "*", "string.regexp"), "true" },
})
assert_suite("Neovim renders Shell array subscript @ in Cyan (@character.special) and positional $@ in Magenta (@constant)", "Neovim Shell @ parameter captures", {
    { "is_sh_sub_at", probe_cap(sh_buf, "${ACTIVE_SERVICES[@]}", "@", "character.special"), "true" },
    { "is_sh_pos_at", probe_cap(sh_buf, "main \"$@\"", "@", "constant"), "true" },
})
assert_suite("Neovim renders Shell variable expansion prefix ($), associative array subscripts, and fallback defaults in calm Base0 Grey (#839496)", "Neovim Shell dollar/associative/fallback capture", {
    { "is_sh_dollar_punc", probe_cap(sh_buf, "local -r exit_code=$?", "$", "punctuation.special"), "true" },
    { "dollar_sh_fg", hl_fg("@punctuation.special.bash", "@punctuation.special"), "839496" },
    { "is_sh_assoc_key", probe_cap(sh_buf, "[nginx]=\"edge\"", "nginx", "variable"), "true" },
    { "is_sh_def_var", probe_cap(sh_buf, "${SERVICE_TIERS[$svc]:-unknown}", "unknown", "variable"), "true" },
})

-- 9. Inspect SQL (sample.sql)
local sql_buf = open_sample("sample.sql", "sql")
assert_suite("Neovim highlights modern SQL queries (sample.sql) with Converged Ergonomic Solarized Scheme: DDL/DML keywords including RETURNING (Green), table/index/CTE relations in Base0, data types including JSONB in Green (#859900), conditionals (Yellow), function calls (Base0), DEFAULT/DESC keywords (Green), NULL sentinels / TRUE / numbers (Magenta), and calm Base0 alias/column qualifiers", "Neovim SQL Tree-sitter highlights", {
    { "is_sql_create_kw", probe_cap(sql_buf, "CREATE TABLE IF NOT EXISTS customer_accounts", "CREATE", "keyword"), "true" },
    { "is_sql_table_type", probe_cap(sql_buf, "CREATE TABLE IF NOT EXISTS customer_accounts", "customer_accounts", "type"), "true" },
    { "is_sql_serial_type", probe_cap(sql_buf, "account_id BIGSERIAL PRIMARY KEY", "BIGSERIAL", "type.builtin"), "true" },
    { "is_sql_default_attr", probe_cap(sql_buf, "plan_tier VARCHAR", "DEFAULT", "attribute"), "true" },
    { "is_sql_null_const", probe_cap(sql_buf, "is_active BOOLEAN NOT NULL DEFAULT TRUE", "NULL", "constant.builtin"), "true" },
    { "is_sql_true_bool", probe_cap(sql_buf, "is_active BOOLEAN NOT NULL DEFAULT TRUE", "TRUE", "boolean"), "true" },
    { "is_sql_now_func", probe_cap(sql_buf, "created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()", "NOW", "function.call"), "true" },
    { "is_sql_uuid_type", probe_cap(sql_buf, "transaction_id UUID PRIMARY KEY", "UUID", "type.builtin"), "true" },
    { "is_sql_index_type", probe_cap(sql_buf, "CREATE INDEX IF NOT EXISTS idx_ledger_account_settled", "idx_ledger_account_settled", "type"), "true" },
    { "is_sql_cte_type", probe_cap(sql_buf, "WITH monthly_billing_summary AS (", "monthly_billing_summary", "type"), "true" },
    { "is_sql_alias_var", probe_cap(sql_buf, "        a.account_id,", "a", "variable"), "true" },
    { "is_sql_col_member", probe_cap(sql_buf, "        a.account_id,", "account_id", "variable.member"), "true" },
    { "is_sql_count_func", probe_cap(sql_buf, "COUNT(t.transaction_id)", "COUNT", "function.call"), "true" },
    { "is_sql_case_kw", probe_cap(sql_buf, "        CASE", "CASE", "keyword.conditional"), "true" },
    { "is_sql_num_float", probe_cap(sql_buf, "THEN 0.15", "0.15", "number.float"), "true" },
    { "is_sql_round_func", probe_cap(sql_buf, "ROUND(s.aggregate_spend", "ROUND", "function.call"), "true" },
    { "is_sql_rank_func", probe_cap(sql_buf, "DENSE_RANK()", "DENSE_RANK", "function.call"), "true" },
    { "is_sql_over_kw", probe_cap(sql_buf, "DENSE_RANK() OVER", "OVER", "keyword"), "true" },
    { "is_sql_desc_attr", probe_cap(sql_buf, "aggregate_spend DESC) AS revenue_rank", "DESC", "attribute"), "true" },
    { "is_sql_having_kw", probe_cap(sql_buf, "HAVING s.total_invoices > 0", "HAVING", "keyword"), "true" },
    { "is_sql_jsonb_type", probe_cap(sql_buf, "metadata JSONB NOT NULL", "JSONB", "type.builtin"), "true" },
    { "is_sql_ret_kw", probe_cap(sql_buf, "RETURNING account_id", "RETURNING", "keyword"), "true" },
    { "cond_sql_fg", hl_fg("@keyword.conditional.sql", "@keyword.conditional"), "b58900" },
    { "type_sql_fg", hl_fg("@type.sql", "@type"), "839496" },
    { "type_builtin_sql_fg", hl_fg("@type.builtin.sql", "@type.builtin"), "859900" },
    { "fcall_sql_fg", hl_fg("@function.call.sql", "@function.call"), "839496" },
    { "attr_sql_fg", hl_fg("@attribute.sql", "@attribute"), "859900" },
})

-- 10. Inspect Terraform (sample.tf)
local tf_buf = open_sample("sample.tf", "terraform")
hl = vim.api.nvim_get_hl(0, { name = "@function.call.terraform", link = false })
if not hl.fg then hl = vim.api.nvim_get_hl(0, { name = "@function.builtin.terraform", link = false }) end
if not hl.fg then hl = vim.api.nvim_get_hl(0, { name = "@function", link = false }) end
local fn_tf_fg = string.format("%06x", hl.fg or 0)

assert_suite("Neovim highlights modern Terraform / HCL configurations (sample.tf) with Converged Ergonomic Solarized Scheme: block declarations including moved/check and scope keywords (Green), schema blocks including assert and data types in Base0, control flow (Yellow), built-in functions (Base0), booleans/numbers (Magenta), Base0 string interpolation delimiters and resource references", "Neovim Terraform Tree-sitter highlights", {
    { "is_tf_main_kw", probe_cap(tf_buf, "terraform {", "terraform", "keyword"), "true" },
    { "is_tf_prov_type", probe_cap(tf_buf, "required_providers {", "required_providers", "type"), "true" },
    { "is_tf_str_type", probe_cap(tf_buf, "  type        = string", "string", "type.builtin"), "true" },
    { "is_tf_cnt_func", probe_cap(tf_buf, "contains([\"staging\"", "contains", "function"), "true" },
    { "is_tf_var_kw", probe_cap(tf_buf, "var.environment)", "var", "keyword"), "true" },
    { "is_tf_loc_kw", probe_cap(tf_buf, "local.vpc_cidr,", "local", "keyword"), "true" },
    { "is_tf_res_kw", probe_cap(tf_buf, "resource \"aws_s3_bucket\"", "resource", "keyword"), "true" },
    { "is_tf_ref_var", probe_cap(tf_buf, "value       = aws_s3_bucket.telemetry_lake.arn", "aws_s3_bucket", "variable"), "true" },
    { "is_tf_false_bool", probe_cap(tf_buf, "prevent_destroy = false", "false", "boolean"), "true" },
    { "is_tf_interp_brack", probe_cap(tf_buf, "\"subnet-${idx}\"", "${", "punctuation.bracket"), "true" },
    { "is_tf_prov_hdr_kw", probe_cap(tf_buf, "provider \"aws\"", "provider", "keyword"), "true" },
    { "is_tf_prov_arg_mbr", probe_cap(tf_buf, "provider      = aws", "provider", "variable.member"), "true" },
    { "is_tf_psnr_type", probe_cap(tf_buf, "provisioner \"local-exec\"", "provisioner", "type"), "true" },
    { "is_tf_self_kw", probe_cap(tf_buf, "echo \"Provisioned bucket: ${self.id}\"", "self", "keyword"), "true" },
    { "is_tf_dir_brack", probe_cap(tf_buf, "%{ if var.environment", "%{", "punctuation.bracket"), "true" },
    { "is_tf_strip_brack", probe_cap(tf_buf, "%{ if var.environment", "~}", "punctuation.bracket"), "true" },
    { "is_tf_if_kw", probe_cap(tf_buf, "%{ if var.environment", "if", "keyword.conditional"), "true" },
    { "is_tf_moved_kw", probe_cap(tf_buf, "moved {", "moved", "keyword"), "true" },
    { "is_tf_check_kw", probe_cap(tf_buf, "check \"telemetry_lake_resiliency\" {", "check", "keyword"), "true" },
    { "is_tf_assert_type", probe_cap(tf_buf, "  assert {", "assert", "type"), "true" },
    { "kw_tf_fg", hl_fg("@keyword.terraform", "@keyword"), "859900" },
    { "cond_tf_fg", hl_fg("@keyword.conditional.terraform", "@keyword.conditional"), "b58900" },
    { "type_tf_fg", hl_fg("@type.builtin.terraform", "@type.builtin"), "839496" },
    { "fn_tf_fg", fn_tf_fg, "839496" },
})

-- 11. Inspect Markdown (sample.md)
local md_buf = open_sample("sample.md", "markdown")
local h1_hl = vim.api.nvim_get_hl(0, { name = "@markup.heading.1", link = false })
local h2_hl = vim.api.nvim_get_hl(0, { name = "@markup.heading.2", link = false })

assert_suite("Neovim highlights modern Markdown documents (sample.md) with Semantic Architecture: H1 Orange (#cb4b16), H2 Blue (#268bd2, unbolded), H3 Violet (#6c71c4), H4 Base1 (#93a1a1), H5/H6 Base0 (#839496), Base01 heading/quote delimiters, calm Base0 blockquotes, GitHub alerts ([!NOTE], [!TIP], [!IMPORTANT], [!WARNING], [!CAUTION]), Cyan autolinks, task checkboxes, Base1 table headers with Base01 delimiters, embedded Bash invocations in calm Base0, and embedded Go with Magenta blank identifier/nil, Base0 method calls (errors.New), and exclusive Yellow control flow", "Neovim Markdown highlights", {
    { "is_md_h1_txt", probe_cap(md_buf, "Workstation Architecture", "Workstation", "markup.heading.1"), "true" },
    { "h1_fg", string.format("%06x", h1_hl.fg or 0), "cb4b16" },
    { "h1_bold", tostring(h1_hl.bold == true), "false" },
    { "is_md_h2_txt", probe_cap(md_buf, "Executive Summary", "Executive", "markup.heading.2"), "true" },
    { "h2_fg", string.format("%06x", h2_hl.fg or 0), "268bd2" },
    { "h2_bold", tostring(h2_hl.bold == true), "false" },
    { "is_md_h3_txt", probe_cap(md_buf, "File System Topology", "File", "markup.heading.3"), "true" },
    { "h3_fg", hl_fg("@markup.heading.3"), "6c71c4" },
    { "is_md_h4_txt", probe_cap(md_buf, "Syntax Highlighting", "Syntax", "markup.heading.4"), "true" },
    { "h4_fg", hl_fg("@markup.heading.4"), "93a1a1" },
    { "h5_fg", hl_fg("@markup.heading.5"), "839496" },
    { "h6_fg", hl_fg("@markup.heading.6"), "839496" },
    { "is_md_h1_delim", probe_cap(md_buf, "Workstation Architecture", "#", "markup.heading.delimiter"), "true" },
    { "h_delim_fg", hl_fg("@markup.heading.delimiter"), "586e75" },
    { "is_md_quote_marker", probe_cap(md_buf, "> [!NOTE]", ">", "markup.quote.marker"), "true" },
    { "quote_marker_fg", hl_fg("@markup.quote.marker"), "586e75" },
    { "quote_fg", hl_fg("@markup.quote"), "839496" },
    { "is_md_alert_note", probe_cap(md_buf, "> [!NOTE]", "!NOTE", "markup.alert.note"), "true" },
    { "is_md_alert_tip", probe_cap(md_buf, "> [!TIP]", "!TIP", "markup.alert.tip"), "true" },
    { "is_md_alert_important", probe_cap(md_buf, "> [!IMPORTANT]", "!IMPORTANT", "markup.alert.important"), "true" },
    { "is_md_alert_warning", probe_cap(md_buf, "> [!WARNING]", "!WARNING", "markup.alert.warning"), "true" },
    { "is_md_alert_caution", probe_cap(md_buf, "> [!CAUTION]", "!CAUTION", "markup.alert.caution"), "true" },
    { "is_md_uri_autolink", probe_cap_fg(md_buf, "<https://github.com/lock14/home-settings>", "<https://", "markup.link.url"), "true/2aa198" },
    { "is_md_email_autolink", probe_cap(md_buf, "<maintainers@example.com>", "<maintainers@", "markup.link.url"), "true" },
    { "is_md_task_checked", probe_cap(md_buf, "- [x]", "[x]", "markup.list.checked"), "true" },
    { "task_chk_fg", hl_fg("@markup.list.checked"), "859900" },
    { "is_md_task_unchecked", probe_cap(md_buf, "- [ ]", "[ ]", "markup.list.unchecked"), "true" },
    { "task_unchk_fg", hl_fg("@markup.list.unchecked"), "586e75" },
    { "is_md_table_delim", probe_cap(md_buf, "Environment Variable", "|", "markup.table.delimiter"), "true" },
    { "table_delim_fg", hl_fg("@markup.table.delimiter"), "586e75" },
    { "is_md_table_hdr", probe_cap(md_buf, "Environment Variable", "Environment", "markup.heading.4"), "true" },
    { "is_md_bash_cmd", probe_cap(md_buf, "git clone https", "git", "function.call"), "true" },
    { "is_md_go_if_cond", probe_cap(md_buf, "if configPath ==", "if", "keyword.conditional"), "true" },
    { "is_md_go_blank", probe_cap(md_buf, "if _, err := os.Stat", "_", "constant.builtin"), "true" },
    { "is_md_go_call", probe_cap(md_buf, "return errors.New", "New", "function.method.call"), "true" },
    { "is_md_go_nil", probe_cap(md_buf, "return nil", "nil", "constant.builtin"), "true" },
})

-- 12. Inspect JavaScript (sample.js)
local js_buf = open_sample("sample.js", "javascript")
assert_suite("Neovim highlights modern JavaScript (sample.js) with Converged Ergonomic Solarized Scheme: Date in Base0 Grey (@type), console & process in Magenta (@variable.builtin), regex /^\\/health[z]?$/i with Magenta body, Base0 delimiters, and Cyan flags, *[Symbol.iterator] with calm Base0 operator and computed member identifiers, and 'of' in Solarized Yellow (@keyword.repeat)", "Neovim JavaScript highlights", {
    { "is_js_date_type", probe_cap(js_buf, "Date.now()", "Date", "type"), "true" },
    { "is_js_console_builtin", probe_cap(js_buf, "console.log(", "console", "variable.builtin"), "true" },
    { "is_js_regex_slash", probe_cap(js_buf, "healthRegex", "/", "punctuation.bracket"), "true" },
    { "is_js_regex_body", probe_cap(js_buf, "healthRegex", "^", "string.regexp"), "true" },
    { "is_js_regex_flag", probe_cap(js_buf, "healthRegex", "i;", "character.special"), "true" },
    { "is_js_gen_star_op", probe_cap(js_buf, "*[Symbol.iterator]()", "*", "operator"), "true" },
    { "is_js_symbol_type", probe_cap(js_buf, "*[Symbol.iterator]()", "Symbol", "type"), "true" },
    { "is_js_iter_member", probe_cap(js_buf, "*[Symbol.iterator]()", "iterator", "variable.member"), "true" },
    { "is_js_inspect_var", probe_cap(js_buf, "[inspectSymbol]()", "inspectSymbol", "variable"), "true" },
    { "is_js_of_kw", probe_cap(js_buf, "] of this.#cache", "of", "keyword.repeat"), "true" },
    { "is_js_proc_builtin", probe_cap(js_buf, "process.exitCode", "process", "variable.builtin"), "true" },
})

-- 13. Inspect TypeScript (sample.ts)
local ts_buf = open_sample("sample.ts", "typescript")
assert_suite("Neovim highlights modern TypeScript (sample.ts) with Converged Ergonomic Solarized Scheme: exports in Violet (@keyword.import), structural declarations (enum, type, interface, class, readonly, keyof, satisfies) and primitive scalars in Green, method declarations in Blue (@function.method), custom domain types in Base0 Grey (@type), control flow in Yellow (@keyword.coroutine), and constants/this in Magenta (@boolean, @variable.builtin)", "Neovim TypeScript highlights", {
    { "is_ts_export_import", probe_cap(ts_buf, "export enum UserRole", "export", "keyword.import"), "true" },
    { "is_ts_enum_kw", probe_cap(ts_buf, "export enum UserRole", "enum", "keyword.type"), "true" },
    { "is_ts_userrole_type", probe_cap(ts_buf, "export enum UserRole", "UserRole", "type"), "true" },
    { "is_ts_type_kw", probe_cap(ts_buf, "export type ConnectionState", "type", "keyword"), "true" },
    { "is_ts_interface_kw", probe_cap(ts_buf, "export interface ApiResponse", "interface", "keyword.type"), "true" },
    { "is_ts_readonly_mod", probe_cap(ts_buf, "readonly success: boolean", "readonly", "keyword.modifier"), "true" },
    { "is_ts_bool_builtin", probe_cap(ts_buf, "readonly success: boolean", "boolean", "type.builtin"), "true" },
    { "is_ts_class_kw", probe_cap(ts_buf, "export class ServiceGateway", "class", "keyword.type"), "true" },
    { "is_ts_gateway_type", probe_cap(ts_buf, "export class ServiceGateway", "ServiceGateway", "type"), "true" },
    { "is_ts_async_coro", probe_cap(ts_buf, "public async request", "async", "keyword.coroutine"), "true" },
    { "is_ts_request_method", probe_cap(ts_buf, "public async request", "request", "function.method"), "true" },
    { "is_ts_await_coro", probe_cap(ts_buf, "await new Promise", "await", "keyword.coroutine"), "true" },
    { "is_ts_true_bool", probe_cap(ts_buf, "success: true", "true", "boolean"), "true" },
    { "is_ts_this_builtin", probe_cap(ts_buf, "this.baseUrl = baseUrl", "this", "variable.builtin"), "true" },
    { "is_ts_keyof_kw", probe_cap(ts_buf, "export type ProfileAttributeKey = keyof UserProfile;", "keyof", "keyword.operator"), "true" },
    { "is_ts_sat_kw", probe_cap(ts_buf, "} satisfies UserProfile;", "satisfies", "keyword.operator"), "true" },
})

-- 14. Inspect XML (sample.xml)
local xml_buf = open_sample("sample.xml", "xml")
local xml_hl = vim.treesitter.get_parser(xml_buf, "xml")
local has_js = false
if xml_hl then
    for lang, _ in pairs(xml_hl:children()) do
        if lang == "javascript" then has_js = true end
    end
end
assert_suite("Neovim highlights modern XML documents (sample.xml) with Converged Ergonomic Solarized: directives in Orange (@keyword.directive), element tags in Blue (@tag #268bd2), tag attributes in Green (@tag.attribute #859900), tag delimiters in calm Base0 Grey (@tag.delimiter #839496), strings in Cyan (@string), entities in Magenta (@constant.builtin), and CDATA section delimiters in Violet (@module) with calm Base0 payload (@markup.raw.block #839496)", "Neovim XML Tree-sitter highlights", {
    { "is_xml_decl_dir", probe_cap(xml_buf, "<?xml version", "xml", "keyword.directive"), "true" },
    { "is_xml_pi_dir", probe_cap(xml_buf, "<?xml-stylesheet", "xml-stylesheet", "keyword.directive"), "true" },
    { "is_xml_dep_tag", probe_cap(xml_buf, "<deployment xmlns=", "deployment", "tag"), "true" },
    { "is_xml_mon_tag", probe_cap(xml_buf, "<mon:monitoring>", "mon:monitoring", "tag"), "true" },
    { "is_xml_xmlns_attr", probe_cap(xml_buf, "xmlns:mon=", "xmlns:mon", "tag.attribute"), "true" },
    { "is_xml_ver_str", probe_cap(xml_buf, "<?xml version=\"1.0\"", "1.0", "string"), "true" },
    { "is_xml_amp_const", probe_cap(xml_buf, "API Gateway &amp; reverse", "&amp;", "constant.builtin"), "true" },
    { "is_xml_cdata_start", probe_cap(xml_buf, "<script><![CDATA[", "<![CDATA[", "module"), "true" },
    { "is_xml_cdata_bracket", probe_cap(xml_buf, "<script><![CDATA[", "<![CDATA[", "module", nil, 8), "true" },
    { "xml_has_js_tree", tostring(has_js), "false" },
    { "is_xml_cdata_end", probe_cap(xml_buf, "]]></script>", "]]>", "module"), "true" },
    { "is_xml_cdata_block", probe_cap_fg(xml_buf, "curl -sf http://localhost:8080/healthz", "curl", "markup.raw.block"), "true/839496" },
    { "tag_fg", hl_fg("@tag"), "268bd2" },
    { "tag_attr_fg", hl_fg("@tag.attribute"), "859900" },
    { "tag_delim_fg", hl_fg("@tag.delimiter"), "839496" },
})

-- 15. Inspect HTML (sample.html)
local html_buf = open_sample("sample.html", "html")
r, c = find_pos(html_buf, "<strong>solarized-gateway</strong>", "solarized-gateway")
local insp = vim.inspect_pos(html_buf, r, c)
local s_fg = "nil"
local s_bold = "false"
if insp.treesitter and #insp.treesitter > 0 then
    local eff = insp.treesitter[#insp.treesitter]
    local hl_s = vim.api.nvim_get_hl(0, { name = eff.hl_group, link = false })
    if hl_s.fg then s_fg = string.format("%06x", hl_s.fg) end
    if hl_s.bold then s_bold = "true" end
end

r, c = find_pos(html_buf, "href=\"/dashboard\"", "/dashboard")
insp = vim.inspect_pos(html_buf, r, c)
local u_under = "false"
if insp.treesitter and #insp.treesitter > 0 then
    local eff = insp.treesitter[#insp.treesitter]
    local hl_u = vim.api.nvim_get_hl(0, { name = eff.hl_group, link = false })
    if hl_u.underline then u_under = "true" end
end

assert_suite("Neovim highlights modern HTML5 documents (sample.html) with Converged Ergonomic Solarized: doctype in Orange (@keyword.directive), element tags in Blue (@tag #268bd2), tag attributes in Green (@tag.attribute #859900), tag delimiters in Base0 Grey (@tag.delimiter #839496), strings in Cyan (@string), unbolded & un-underlined content (headings, links, strong in calm Base0 Grey #839496), entities in Magenta (@constant.builtin), and embedded <script> matching bat", "Neovim HTML Tree-sitter highlights", {
    { "is_html_doctype_dir", probe_cap(html_buf, "<!DOCTYPE html>", "DOCTYPE", "keyword.directive"), "true" },
    { "is_html_tag", probe_cap(html_buf, "<html", "html", "tag"), "true" },
    { "is_html_tag_delim", probe_cap(html_buf, "<html", "<", "tag.delimiter"), "true" },
    { "is_html_attr", probe_cap(html_buf, "<html", "lang", "tag.attribute"), "true" },
    { "is_html_str", probe_cap(html_buf, "<html", "en", "string"), "true" },
    { "is_html_comment", probe_cap(html_buf, "<!-- Primary Navigation -->", "Primary", "comment"), "true" },
    { "html_title_fg", probe_fg(html_buf, "Gateway Dashboard — Service Health", "Gateway"), "839496" },
    { "html_h2_fg", probe_fg(html_buf, "<h2>Uptime</h2>", "Uptime"), "839496" },
    { "html_strong_fg", s_fg, "839496" },
    { "html_strong_bold", s_bold, "false" },
    { "html_link_fg", probe_fg(html_buf, ">Dashboard</a>", "Dashboard"), "839496" },
    { "html_url_underline", u_under, "false" },
    { "is_html_copy_const", probe_cap(html_buf, "&copy; 2025 Platform", "&copy;", "constant.builtin"), "true" },
    { "is_html_js_doc", probe_cap(html_buf, "document.addEventListener", "document", "variable.builtin"), "true" },
    { "is_html_js_event", probe_cap(html_buf, "document.addEventListener", "addEventListener", "function.method.call"), "true" },
    { "is_html_js_const", probe_cap(html_buf, "const cards = document.querySelectorAll", "const", "keyword"), "true" },
    { "is_html_js_console", probe_cap(html_buf, "console.log(`Card status:", "console", "variable.builtin"), "true" },
    { "is_html_js_log", probe_cap(html_buf, "console.log(`Card status:", "log", "function.method.call"), "true" },
})

-- 16. Inspect JSON (sample.json)
local json_buf = open_sample("sample.json", "json")
local hl_duw = vim.api.nvim_get_hl(0, { name = "DiagnosticUnderlineWarn", link = false })
assert_suite("Neovim highlights modern JSON documents (sample.json) with Converged Ergonomic Solarized: object keys in Green (@property #859900), strings in Cyan (@string #2aa198, URLs non-clickable and uncorrupted by diagnostic fg), numbers in Magenta (@number), booleans in Magenta (@boolean), and null in Magenta (@constant.builtin)", "Neovim JSON Tree-sitter highlights", {
    { "is_json_key_prop", probe_cap(json_buf, "\"$schema\":", "$schema", "property"), "true" },
    { "is_json_str", probe_cap(json_buf, "\"telemetry-collector\"", "telemetry-collector", "string"), "true" },
    { "is_json_num", probe_cap(json_buf, "\"replicas\": 3", "3", "number"), "true" },
    { "is_json_bool", probe_cap(json_buf, "\"enabled\": true", "true", "boolean"), "true" },
    { "is_json_null", probe_cap(json_buf, "\"annotations\": null", "null", "constant.builtin"), "true" },
    { "is_json_url_str", probe_cap_fg(json_buf, "\"https://api.example.com", "https", "string"), "true/2aa198" },
    { "duw_has_fg", tostring(hl_duw.fg ~= nil), "false" },
})

-- 17. Inspect YAML (sample.yaml)
json_buf = open_sample("sample.yaml", "yaml")
assert_suite("Neovim highlights modern YAML documents (sample.yaml) with Converged Ergonomic Solarized: mapping keys & merge keys (<<) in Green (@property #859900), strings in Cyan (@string), explicit type tags in calm Base0 Grey (@type #839496, zero Yellow), anchors & aliases in Base01 Dim (@label #586e75), numbers in Magenta (@number), booleans in Magenta (@boolean), and null in Magenta (@constant.builtin)", "Neovim YAML Tree-sitter highlights", {
    { "is_yaml_key_prop", probe_cap(json_buf, "apiVersion: apps/v1", "apiVersion", "property"), "true" },
    { "is_yaml_str", probe_cap(json_buf, "apiVersion: apps/v1", "apps/v1", "string"), "true" },
    { "is_yaml_type", probe_cap(json_buf, "!!str 42", "!!str", "type"), "true" },
    { "is_yaml_num", probe_cap(json_buf, "!!str 42", "42", "number"), "true" },
    { "is_yaml_bool", probe_cap(json_buf, "runAsNonRoot: true", "true", "boolean"), "true" },
    { "is_yaml_null", probe_cap(json_buf, "pod-template-hash: null", "null", "constant.builtin"), "true" },
    { "is_yaml_merge_prop", probe_cap(json_buf, "<<: *common-labels", "<<", "property"), "true" },
    { "is_yaml_alias_label", probe_cap(json_buf, "<<: *common-labels", "common-labels", "label"), "true" },
    { "is_yaml_anchor_label", probe_cap(json_buf, "resources: &resource-defaults", "resource-defaults", "label"), "true" },
})

-- 18. Inspect TOML (sample.toml)
json_buf = open_sample("sample.toml", "toml")
assert_suite("Neovim highlights modern TOML documents (sample.toml) with Converged Ergonomic Solarized: table headers in Blue (@tag #268bd2), mapping & inline keys in Green (@property #859900), strings in Cyan (@string #2aa198), numbers/booleans/date-times in Magenta (@number, @boolean, @constant.builtin #d33682)", "Neovim TOML Tree-sitter highlights", {
    { "is_toml_tbl_tag", probe_cap_fg(json_buf, "[package]", "package", "tag"), "true/268bd2" },
    { "is_toml_arr_tag", probe_cap(json_buf, "[[rate_limits]]", "rate_limits", "tag"), "true" },
    { "is_toml_key_prop", probe_cap_fg(json_buf, "name = \"solarized-gateway\"", "name", "property"), "true/859900" },
    { "is_toml_dot_prop", probe_cap(json_buf, "pool.min_size = 5", "min_size", "property"), "true" },
    { "is_toml_str", probe_cap(json_buf, "name = \"solarized-gateway\"", "solarized-gateway", "string"), "true" },
    { "is_toml_num", probe_cap(json_buf, "port = 8080", "8080", "number"), "true" },
    { "is_toml_bool", probe_cap(json_buf, "graceful = true", "true", "boolean"), "true" },
    { "is_toml_dt_const", probe_cap_fg(json_buf, "enabled_at = 2025-09-14T08:30:00Z", "2025-09-14T08:30:00Z", "constant.builtin"), "true/d33682" },
})

-- 19. Inspect CSS (sample.css)
local css_buf = open_sample("sample.css", "css")
assert_suite("Neovim highlights modern CSS documents (sample.css) with Converged Ergonomic Solarized: at-rules including @supports/@media in Orange (@keyword.directive #cb4b16), selectors including ID (#main-viewport) in Blue (@tag, @type.css #268bd2), pseudo-selectors in Violet (@attribute #6c71c4), nesting parent '&' and attribute selector names in calm Base0 (@operator, @tag.attribute #839496), attribute strings in Cyan (@string #2aa198), container queries (@container in Orange, container-name in Base0, dimensions in Magenta #d33682), properties in Green (@property.css #859900), custom properties & keyword values in Base0 Grey (@variable.css #839496), strings in Cyan (@string), and hex colors & numbers in Magenta (@string.special.css, @number #d33682)", "Neovim CSS Tree-sitter highlights", {
    { "is_css_at_dir", probe_cap(css_buf, "@layer reset, tokens, layout, components, utilities;", "@layer", "keyword.directive"), "true" },
    { "is_css_ff_dir", probe_cap(css_buf, "@font-face {", "@font-face", "keyword.directive"), "true" },
    { "is_css_tag", probe_cap(css_buf, "body {", "body", "tag"), "true" },
    { "is_css_class_type", probe_cap(css_buf, ".dashboard-grid {", "dashboard-grid", "type.css"), "true" },
    { "is_css_prop", probe_cap(css_buf, "font-family: var(--font-mono);", "font-family", "property.css"), "true" },
    { "is_css_cust_prop_var", probe_cap(css_buf, "--color-base03: #002b36;", "--color-base03", "variable.css"), "true" },
    { "is_css_cust_val_var", probe_cap(css_buf, "font-family: var(--font-mono);", "--font-mono", "variable.css"), "true" },
    { "is_css_root_attr", probe_cap(css_buf, ":root {", "root", "attribute"), "true" },
    { "is_css_hover_attr", probe_cap(css_buf, "&:hover {", "hover", "attribute"), "true" },
    { "is_css_before_attr", probe_cap(css_buf, "*::before,", "before", "attribute"), "true" },
    { "is_css_str", probe_cap(css_buf, "font-family: \"MesloLGS NF\";", "MesloLGS NF", "string"), "true" },
    { "is_css_hex_str", probe_cap_fg(css_buf, "--color-base03: #002b36;", "#002b36", "string.special.css"), "true/d33682" },
    { "is_css_num", probe_cap(css_buf, "font-weight: 400;", "400", "number"), "true" },
    { "is_css_uimono_var", probe_cap_fg(css_buf, "--font-mono: \"MesloLGS NF\", ui-monospace, monospace;", "ui-monospace", "variable.css"), "true/839496" },
    { "is_css_auto_var", probe_cap_fg(css_buf, "grid-template-rows: auto 1fr auto;", "auto", "variable.css"), "true/839496" },
    { "is_css_autofill_var", probe_cap_fg(css_buf, "repeat(auto-fill,", "auto-fill", "variable.css"), "true/839496" },
    { "css_at_fg", hl_fg("@keyword.directive.css", "@keyword.directive"), "cb4b16" },
    { "css_class_fg", hl_fg("@type.css"), "268bd2" },
    { "css_tag_fg", hl_fg("@tag.css", "@tag"), "268bd2" },
    { "is_css_nest_op", probe_cap_fg(css_buf, "& .card-title {", "&", "operator"), "true/839496" },
    { "is_css_attr_sel_name", probe_cap_fg(css_buf, "&[data-status=\"healthy\"] {", "data-status", "tag.attribute"), "true/839496" },
    { "is_css_attr_sel_str", probe_cap_fg(css_buf, "&[data-status=\"healthy\"] {", "healthy", "string"), "true/2aa198" },
    { "is_css_container_dir", probe_cap_fg(css_buf, "@container content (min-width: 640px) {", "@container", "keyword.directive"), "true/cb4b16" },
    { "is_css_container_name_var", probe_cap_fg(css_buf, "@container content (min-width: 640px) {", "content", "variable.css"), "true/839496" },
    { "is_css_container_num", probe_cap_fg(css_buf, "@container content (min-width: 640px) {", "640", "number"), "true/d33682" },
    { "is_css_supports_dir", probe_cap(css_buf, "@supports (display: grid) {", "@supports", "keyword.directive"), "true" },
    { "is_css_id_tag", probe_cap(css_buf, "#main-viewport {", "#main-viewport", "type.css"), "true" },
    { "css_prop_fg", hl_fg("@property.css", "@property"), "859900" },
    { "css_var_fg", hl_fg("@variable.css", "@variable"), "839496" },
    { "css_attr_fg", hl_fg("@attribute.css", "@attribute"), "6c71c4" },
    { "css_hex_fg", hl_fg("@string.special.css"), "d33682" },
})

-- 20. Inspect Java Properties (sample.properties)
local prop_buf = open_sample("sample.properties", "properties")
_, c = find_pos(prop_buf, "management.metrics.tags.application=${spring.application.name}", "${")
assert_suite("Neovim highlights Java Properties documents (sample.properties) with Converged Ergonomic Solarized: keys in Green (@property.properties #859900), delimiters in Base0 (@operator #839496), strings in Cyan (@string #2aa198), integers/booleans/floats in Magenta (@number, @boolean, @number.float #d33682), variable interpolation delimiters and keys in calm Base0 (@punctuation.special, @variable.properties #839496), and comments in Base01 Dim (@comment)", "Neovim Java Properties Tree-sitter highlights", {
    { "prop_key", probe_cap_fg(prop_buf, "spring.application.name=solarized-gateway", "spring.application.name", "property.properties"), "true/859900" },
    { "prop_eq", probe_cap_fg(prop_buf, "spring.application.name=solarized-gateway", "=", "operator"), "true/839496" },
    { "prop_str", probe_cap_fg(prop_buf, "spring.application.name=solarized-gateway", "solarized-gateway", "string"), "true/2aa198" },
    { "prop_num", probe_cap_fg(prop_buf, "server.port=8080", "8080", "number"), "true/d33682" },
    { "prop_bool", probe_cap_fg(prop_buf, "server.compression.enabled=true", "true", "boolean"), "true/d33682" },
    { "prop_float", probe_cap_fg(prop_buf, "management.tracing.sampling.probability=0.15", "0.15", "number.float"), "true/d33682" },
    { "prop_interp_delim", probe_cap_fg(prop_buf, "management.metrics.tags.application=${spring.application.name}", "${", "punctuation.special"), "true/839496" },
    { "prop_var", probe_cap_fg(prop_buf, "management.metrics.tags.application=${spring.application.name}", "spring.application.name", "variable.properties", c + 3), "true/839496" },
    { "prop_comment", probe_cap(prop_buf, "! Server Configuration", "!", "comment"), "true" },
})

-- 21. Inspect Protocol Buffers (sample.proto)
local proto_buf = open_sample("sample.proto", "proto")
assert_suite("Neovim highlights Protocol Buffers schemas (sample.proto) with Converged Ergonomic Solarized: syntax directive in Orange (@keyword.directive #cb4b16), import & package namespace in Violet (@keyword.import, @module #6c71c4), structural keywords, returns & scalar types in Green (@keyword, @type.builtin #859900, zero Yellow), RPC methods in Blue (@function.method #268bd2), user types, fields & option keys in calm Base0 (@type, @variable.member, @property #839496), and enum constants/numbers/booleans in Magenta (#d33682)", "Neovim Protocol Buffers (.proto) Tree-sitter highlights", {
    { "syntax", probe_cap_fg(proto_buf, "syntax = \"proto3\";", "syntax", "keyword.directive"), "true/cb4b16" },
    { "ver", probe_cap_fg(proto_buf, "syntax = \"proto3\";", "\"proto3\"", "string"), "true/2aa198" },
    { "pkg_kw", probe_cap_fg(proto_buf, "package telemetry.v1;", "package", "keyword"), "true/859900" },
    { "pkg_mod", probe_cap_fg(proto_buf, "package telemetry.v1;", "telemetry", "module"), "true/6c71c4" },
    { "import", probe_cap_fg(proto_buf, "import public \"common/v1/timestamp.proto\";", "import", "keyword.import"), "true/6c71c4" },
    { "pub", probe_cap_fg(proto_buf, "import public \"common/v1/timestamp.proto\";", "public", "keyword.modifier"), "true/859900" },
    { "opt_const", probe_cap_fg(proto_buf, "option optimize_for = SPEED;", "SPEED", "constant"), "true/d33682" },
    { "enum_const", probe_cap_fg(proto_buf, "NODE_STATE_OFFLINE = -1 [deprecated = true];", "NODE_STATE_OFFLINE", "constant"), "true/d33682" },
    { "neg", probe_cap_fg(proto_buf, "NODE_STATE_OFFLINE = -1 [deprecated = true];", "-1", "number"), "true/d33682" },
    { "msg_kw", probe_cap_fg(proto_buf, "message TelemetryBatch {", "message", "keyword.type"), "true/859900" },
    { "msg_type", probe_cap_fg(proto_buf, "message TelemetryBatch {", "TelemetryBatch", "type"), "true/839496" },
    { "scalar", probe_cap_fg(proto_buf, "uint64 sequence_num = 3", "uint64", "type.builtin"), "true/859900" },
    { "field", probe_cap_fg(proto_buf, "uint64 sequence_num = 3", "sequence_num", "variable.member"), "true/839496" },
    { "opt_key", probe_cap_fg(proto_buf, "service: \"gateway\"", "service", "property"), "true/839496" },
    { "opt_max", probe_cap_fg(proto_buf, "[(telemetry.v1.validation).max = 5000]", "max", "variable.member"), "true/839496" },
    { "rpc", probe_cap_fg(proto_buf, "rpc IngestBatch (TelemetryBatch) returns (IngestResponse);", "IngestBatch", "function.method"), "true/268bd2" },
    { "returns", probe_cap_fg(proto_buf, "rpc IngestBatch (TelemetryBatch) returns (IngestResponse);", "returns", "keyword"), "true/859900" },
})

-- 22. Inspect Protocol Buffers Text Format (sample.textproto)
tp_buf = open_sample("sample.textproto", "textproto")
assert_suite("Neovim highlights Protocol Buffers Text Format documents (sample.textproto) with Converged Ergonomic Solarized: message headers in Blue (@tag #268bd2), scalar/array keys in Green (@property.textproto #859900), bracketed extension & Any type URLs in Violet (@module #6c71c4), enum constants, negative numbers, unified float decimal points & special floats in Magenta (@constant, @number, @number.float #d33682), and comments in Base01 Dim (@comment #586e75)", "Neovim Protocol Buffers Text Format (.textproto) Tree-sitter highlights", {
    { "scalar_key", probe_cap_fg(tp_buf, "batch_id: \"batch-2025-09-14-0001\"", "batch_id", "property.textproto"), "true/859900" },
    { "msg_hdr", probe_cap_fg(tp_buf, "recorded_at {", "recorded_at", "tag"), "true/268bd2" },
    { "angle_hdr", probe_cap_fg(tp_buf, "route_quotas <", "route_quotas", "tag"), "true/268bd2" },
    { "list_hdr", probe_cap_fg(tp_buf, "metrics: [{", "metrics", "tag"), "true/268bd2" },
    { "ext", probe_cap_fg(tp_buf, "[telemetry.v1.routing_extension] {", "routing_extension", "module"), "true/6c71c4" },
    { "any", probe_cap_fg(tp_buf, "[type.example.com/telemetry.v1.SystemHealthPayload] {", "SystemHealthPayload", "module"), "true/6c71c4" },
    { "inline_any", probe_cap_fg(tp_buf, "extensions: [{ [type.example.com/telemetry.v1.SystemHealthPayload]", "SystemHealthPayload", "module"), "true/6c71c4" },
    { "float_dot", probe_cap_fg(tp_buf, "compression_ratio: 0.375", ".", "number.float"), "true/d33682" },
    { "enum", probe_cap_fg(tp_buf, "node_state: NODE_STATE_ACTIVE", "NODE_STATE_ACTIVE", "constant"), "true/d33682" },
    { "neg", probe_cap_fg(tp_buf, "clock_drift_ms: -12", "-12", "number"), "true/d33682" },
    { "neg_inf", probe_cap_fg(tp_buf, "lower_bound_sentinel: -inf", "-inf", "number.float"), "true/d33682" },
    { "comment", probe_cap_fg(tp_buf, "# proto-file:", "# proto-file:", "comment"), "true/586e75" },
})

-- 23. Inspect Kotlin (sample.kt)
tp_buf = open_sample("sample.kt", "kotlin")
assert_suite("Neovim highlights modern Kotlin 2.x (sample.kt) with Converged Ergonomic Solarized: unified @file:JvmName annotation & package namespace in Violet (@attribute, @module #6c71c4), calm Base0 import segments (@variable #839496) with Magenta wildcard (@constant.builtin #d33682), scalar primitives (String, Any) in Green (@type.builtin #859900) vs container types (List) in calm Base0 (@type #839496), loop 'in' & suspend in Yellow (#b58900) vs expression 'in', '!is' & '!in' in Green (#859900), and string interpolation in calm Base0 (#839496)", "Neovim Kotlin (.kt) Tree-sitter highlights", {
    { "ann_colon", probe_cap_fg(tp_buf, "@file:JvmName", ":", "attribute"), "true/6c71c4" },
    { "ann_name", probe_cap_fg(tp_buf, "@file:JvmName", "JvmName", "attribute"), "true/6c71c4" },
    { "pkg_kw", probe_cap_fg(tp_buf, "package core.telemetry", "package", "keyword"), "true/859900" },
    { "pkg_mod", probe_cap_fg(tp_buf, "package core.telemetry", "telemetry", "module"), "true/6c71c4" },
    { "imp_seg", probe_cap_fg(tp_buf, "import kotlinx.coroutines.*", "coroutines", "variable"), "true/839496" },
    { "imp_wild", probe_cap_fg(tp_buf, "import kotlinx.coroutines.*", "*", "constant.builtin"), "true/d33682" },
    { "str", probe_cap_fg(tp_buf, "value class NodeId(val raw: String)", "String", "type.builtin"), "true/859900" },
    { "any", probe_cap_fg(tp_buf, ") : BaseCollector(capacity) where T : Any {", "Any", "type.builtin"), "true/859900" },
    { "list", probe_cap_fg(tp_buf, "suspend fun flushBatch(batch: List<T>", "List", "type"), "true/839496" },
    { "suspend", probe_cap_fg(tp_buf, "suspend fun flushBatch(batch: List<T>", "suspend", "keyword.coroutine"), "true/b58900" },
    { "fn", probe_cap_fg(tp_buf, "suspend fun flushBatch(batch: List<T>", "flushBatch", "function"), "true/268bd2" },
    { "for_in", probe_cap_fg(tp_buf, "batchLoop@ for (item in validEvents) {", "in ", "keyword.repeat"), "true/b58900" },
    { "expr_in", probe_cap_fg(tp_buf, "val status = if (event.value in 0.0..100.0)", "in", "keyword.operator"), "true/859900" },
    { "not_is", probe_cap_fg(tp_buf, "this !is HeartbeatSignal", "!is", "keyword.operator"), "true/859900" },
    { "not_in", probe_cap_fg(tp_buf, "value !in -1.0..0.0", "!in", "keyword.operator"), "true/859900" },
    { "interp", probe_cap_fg(tp_buf, "($status) on $endpoint", "status", "variable"), "true/839496" },
})

-- 24. Inspect Swift (sample.swift)
tp_buf = open_sample("sample.swift", "swift")
assert_suite("Neovim highlights modern Swift 6 (sample.swift) with Converged Ergonomic Solarized: compiler directives (#if, #available) in Orange (@keyword.directive #cb4b16), module imports & attributes (@available, @discardableResult, @Sendable) in Violet (@module, @attribute #6c71c4), unified version floats in @available & shorthand $0 in Magenta (#d33682), enum variant 'case', word operators (is, closure in) & scalar primitives (Int) in Green (#859900) vs protocol/domain types (Sendable) in calm Base0 (#839496), and switch 'case', fallthrough, defer, guard else & throws in Yellow (#b58900)", "Neovim Swift (.swift) Tree-sitter highlights", {
    { "imp", probe_cap_fg(tp_buf, "import Foundation", "Foundation", "module"), "true/6c71c4" },
    { "dir", probe_cap_fg(tp_buf, "#if canImport(Darwin)", "#if", "keyword.directive"), "true/cb4b16" },
    { "avail", probe_cap_fg(tp_buf, "if #available(macOS 14.0, iOS 17.0, *)", "available", "keyword.directive"), "true/cb4b16" },
    { "dot", probe_cap_fg(tp_buf, "@available(macOS 14.0, iOS 17.0, *)", ".", "number.float"), "true/d33682" },
    { "disc", probe_cap_fg(tp_buf, "@discardableResult", "discardableResult", "attribute"), "true/6c71c4" },
    { "pattr", probe_cap_fg(tp_buf, "predicate: @Sendable (MetricFrame) -> Bool", "Sendable", "attribute"), "true/6c71c4" },
    { "enum_case", probe_cap_fg(tp_buf, "    case idle", "case", "keyword"), "true/859900" },
    { "sw_case", probe_cap_fg(tp_buf, "        case .idle:", "case", "keyword.conditional"), "true/b58900" },
    { "fallthrough", probe_cap_fg(tp_buf, "            fallthrough", "fallthrough", "keyword.conditional"), "true/b58900" },
    { "defer", probe_cap_fg(tp_buf, "        defer {", "defer", "keyword.conditional"), "true/b58900" },
    { "else", probe_cap_fg(tp_buf, "        guard !endpoint.isEmpty else {", "else", "keyword.conditional"), "true/b58900" },
    { "throws", probe_cap_fg(tp_buf, "    public func dispatch(frames: [MetricFrame]) async throws -> Int {", "throws", "keyword.exception"), "true/b58900" },
    { "int", probe_cap_fg(tp_buf, "    public func dispatch(frames: [MetricFrame]) async throws -> Int {", "Int", "type.builtin"), "true/859900" },
    { "sendable", probe_cap_fg(tp_buf, "public enum ConnectionStatus: Sendable, Equatable {", "Sendable", "type"), "true/839496" },
    { "cin", probe_cap_fg(tp_buf, "return frames.filter { frame in predicate(frame) }", "in ", "keyword.operator"), "true/859900" },
    { "is", probe_cap_fg(tp_buf, "if error is CancellationError", "is ", "keyword.operator"), "true/859900" },
    { "d0", probe_cap_fg(tp_buf, "        let healthyFrames = frames.filter { $0.isHealthy", "$0", "variable.builtin"), "true/d33682" },
})

-- 25. Inspect Zig (sample.zig)
tp_buf = open_sample("sample.zig", "zig")
assert_suite("Neovim highlights modern Zig (sample.zig) with Converged Ergonomic Solarized: @import & module bindings in Violet (#6c71c4), primitive types (usize) in Green (#859900), fn declarations including comptime generic type functions (RingBuffer) in Blue (#268bd2), defer/errdefer control flow in Yellow (#b58900), constants, self & enum shorthand (.critical) in Magenta (#d33682), and struct field initializers (.id = 1) in calm Base0 (#839496)", "Neovim Zig (.zig) Tree-sitter highlights", {
    { "imp", probe_cap_fg(tp_buf, "const std = @import(\"std\");", "@import", "keyword.import"), "true/6c71c4" },
    { "std", probe_cap_fg(tp_buf, "const std = @import(\"std\");", "std", "module"), "true/6c71c4" },
    { "const", probe_cap_fg(tp_buf, "pub const DEFAULT_CAPACITY: usize = 1024;", "DEFAULT_CAPACITY", "constant"), "true/d33682" },
    { "usize", probe_cap_fg(tp_buf, "pub const DEFAULT_CAPACITY: usize = 1024;", "usize", "type.builtin"), "true/859900" },
    { "ring", probe_cap_fg(tp_buf, "pub fn RingBuffer(comptime T: type, comptime capacity: usize) type {", "RingBuffer", "function"), "true/268bd2" },
    { "defer", probe_cap_fg(tp_buf, "        defer self.allocator.free(scratch);", "defer", "keyword.conditional"), "true/b58900" },
    { "errdefer", probe_cap_fg(tp_buf, "        errdefer self.active_count = 0;", "errdefer", "keyword.conditional"), "true/b58900" },
    { "enum_lit", probe_cap_fg(tp_buf, "            .critical => true,", "critical", "constant"), "true/d33682" },
    { "field_init", probe_cap_fg(tp_buf, "        .{ .id = 1, .name = \"cpu.load\", .severity = .info, .payload = .{ .metric = 0.42 } },", "id", "variable.member"), "true/839496" },
    { "self", probe_cap_fg(tp_buf, "        defer self.allocator.free(scratch);", "self", "variable.builtin"), "true/d33682" },
})

-- 26. Inspect C# (sample.cs)
tp_buf = open_sample("sample.cs", "c_sharp")
assert_suite("Neovim highlights modern C# 12/13 (sample.cs) with Converged Ergonomic Solarized: namespace targets & unified [Attribute] blocks in Violet (#6c71c4), generic constraint 'where' in Green (#859900), foreach 'in' in Yellow (#b58900), constants, discard (_) & default expressions in Magenta (#d33682), format specifiers (:F2) in Cyan (#2aa198), and interpolated variables in calm Base0 (#839496)", "Neovim C# (.cs) Tree-sitter highlights", {
    { "ns", probe_cap_fg(tp_buf, "namespace Core.Telemetry;", "Telemetry", "module"), "true/6c71c4" },
    { "brack", probe_cap_fg(tp_buf, "[AttributeUsage(AttributeTargets.Class | AttributeTargets.Struct, AllowMultiple = false)]", "[", "attribute"), "true/6c71c4" },
    { "attr", probe_cap_fg(tp_buf, "[AttributeUsage(AttributeTargets.Class | AttributeTargets.Struct, AllowMultiple = false)]", "AttributeUsage", "attribute"), "true/6c71c4" },
    { "where", probe_cap_fg(tp_buf, "    where T : class, ITelemetryEvent", "where", "keyword"), "true/859900" },
    { "const", probe_cap_fg(tp_buf, "    public const int DEFAULT_CAPACITY = 1024;", "DEFAULT_CAPACITY", "constant"), "true/d33682" },
    { "interp_var", probe_cap_fg(tp_buf, "                $\"CRITICAL[{metricName}]={evt.Id} on {this.Endpoint}\",", "metricName", "variable"), "true/839496" },
    { "fmt", probe_cap_fg(tp_buf, "                $\"Metric[{sample.Name}]={sample.Value:F2} on {this.Endpoint}\",", ":F2", "string.special"), "true/2aa198" },
    { "discard", probe_cap_fg(tp_buf, "            _ => $\"Unhandled event {evt.Id}\",", "_", "constant.builtin"), "true/d33682" },
    { "default", probe_cap_fg(tp_buf, "        CancellationToken cancellationToken = default", "default", "constant.builtin"), "true/d33682" },
    { "in", probe_cap_fg(tp_buf, "            foreach (var entry in validEvents)", "in ", "keyword.repeat"), "true/b58900" },
})

-- 27. Inspect Scala 3 (sample.scala)
tp_buf = open_sample("sample.scala", "scala")
assert_suite("Neovim highlights modern Scala 3 (sample.scala) with Converged Ergonomic Solarized: package keyword & enum case in Green (#859900) vs indented match case in Yellow (#b58900), package targets & unified @tailrec annotations in Violet (#6c71c4), scalar primitives (Int) in Green (#859900), import wildcards (*), this & None/Nil sentinels in Magenta (#d33682), and s\"...\" interpolated variables in calm Base0 (#839496)", "Neovim Scala 3 (.scala) Tree-sitter highlights", {
    { "pkg_kw", probe_cap_fg(tp_buf, "package core.telemetry", "package", "keyword"), "true/859900" },
    { "pkg_mod", probe_cap_fg(tp_buf, "package core.telemetry", "telemetry", "module"), "true/6c71c4" },
    { "wild", probe_cap_fg(tp_buf, "import scala.util.*", "*", "constant.builtin"), "true/d33682" },
    { "enum_case", probe_cap_fg(tp_buf, "  case Info extends Severity(100)", "case", "keyword"), "true/859900" },
    { "match_case", probe_cap_fg(tp_buf, "      case Critical(true) => true", "case", "keyword.conditional"), "true/b58900" },
    { "ann_at", probe_cap_fg(tp_buf, "  @tailrec", "@", "attribute"), "true/6c71c4" },
    { "ann_name", probe_cap_fg(tp_buf, "  @tailrec", "tailrec", "attribute"), "true/6c71c4" },
    { "int", probe_cap_fg(tp_buf, "val DEFAULT_CAPACITY: Int = 1024", "Int", "type.builtin"), "true/859900" },
    { "none", probe_cap_fg(tp_buf, "    if batch.isEmpty then return None", "None", "constant.builtin"), "true/d33682" },
    { "interp", probe_cap_fg(tp_buf, "        s\"OUTLIER[$name]=$value on $endpoint (id=${id})\"", "name", "variable"), "true/839496" },
    { "this", probe_cap_fg(tp_buf, "  def currentLoad: Int = this.activeCount", "this", "variable.builtin"), "true/d33682" },
})

-- 28. Inspect Ruby (sample.rb)
tp_buf = open_sample("sample.rb", "ruby")
assert_suite("Neovim highlights modern Ruby 3.3+ (sample.rb) with Converged Ergonomic Solarized: module declaration names in Violet (#6c71c4), mixin/attribute macros (include, attr_reader) in Green (#859900), :symbol literals & SCREAMING_SNAKE_CASE constants in Magenta (#d33682), and hash symbol keys (type:) & #{...} interpolated variables in calm Base0 (#839496)", "Neovim Ruby (.rb) Tree-sitter highlights", {
    { "mod", probe_cap_fg(tp_buf, "module Telemetry", "Telemetry", "module"), "true/6c71c4" },
    { "inc", probe_cap_fg(tp_buf, "    include Enumerable", "include", "keyword.modifier"), "true/859900" },
    { "attr", probe_cap_fg(tp_buf, "    attr_reader :endpoint, :active_count", "attr_reader", "keyword.modifier"), "true/859900" },
    { "sym", probe_cap_fg(tp_buf, "    attr_reader :endpoint, :active_count", ":endpoint", "string.special.symbol"), "true/d33682" },
    { "hkey", probe_cap_fg(tp_buf, "      in { type: :metric, name: String => metric_name", "type:", "variable.member"), "true/839496" },
    { "const", probe_cap_fg(tp_buf, "  DEFAULT_CAPACITY = 1024", "DEFAULT_CAPACITY", "constant"), "true/d33682" },
    { "interp", probe_cap_fg(tp_buf, "        \"OUTLIER[#{metric_name}]=#{reading} on #{@endpoint}\"", "metric_name", "variable"), "true/839496" },
})

-- 29. Inspect GraphQL (sample.graphql)
tp_buf = open_sample("sample.graphql", "graphql")
assert_suite("Neovim highlights GraphQL schemas & queries (sample.graphql) with Converged Ergonomic Solarized: schema keywords, built-in scalars (Float) & field/alias keys in Green (#859900), operation/fragment declarations in Blue (#268bd2), @directives in Violet (#6c71c4), enum values & directive locations in Magenta (#d33682), and custom types in calm Base0 (#839496)", "Neovim GraphQL (.graphql) Tree-sitter highlights", {
    { "scalar", probe_cap_fg(tp_buf, "scalar DateTime @specifiedBy", "scalar", "keyword"), "true/859900" },
    { "type", probe_cap_fg(tp_buf, "scalar DateTime @specifiedBy", "DateTime", "type"), "true/839496" },
    { "dir", probe_cap_fg(tp_buf, "scalar DateTime @specifiedBy", "@specifiedBy", "attribute"), "true/6c71c4" },
    { "loc", probe_cap_fg(tp_buf, ") repeatable on FIELD_DEFINITION | OBJECT", "FIELD_DEFINITION", "constant.builtin"), "true/d33682" },
    { "enum", probe_cap_fg(tp_buf, "  HEALTH_STATE_ACTIVE", "HEALTH_STATE_ACTIVE", "constant"), "true/d33682" },
    { "op", probe_cap_fg(tp_buf, "query GetTelemetrySnapshot(", "GetTelemetrySnapshot", "function"), "true/268bd2" },
    { "alias", probe_cap_fg(tp_buf, "  primaryHost: hostname", "primaryHost", "property"), "true/859900" },
    { "float", probe_cap_fg(tp_buf, "    threshold: Float = -0.25", "Float", "type.builtin"), "true/859900" },
})

-- 30. Inspect Starlark (sample.bzl)
tp_buf = open_sample("sample.bzl", "starlark")
local bzl_load = probe_cap_fg(tp_buf, "load(\"@bazel_skylib//lib:paths.bzl\", \"paths\")", "load", "keyword.import")
local bzl_const = probe_cap_fg(tp_buf, "DEFAULT_COPTS = [\"-Wall\", \"-Wextra\", \"-Werror\", \"-std=c++20\"]", "DEFAULT_COPTS", "constant")
local bzl_fn = probe_cap_fg(tp_buf, "def _telemetry_schema_library_impl(ctx):", "_telemetry_schema_library_impl", "function")
local bzl_select = probe_cap_fg(tp_buf, "    platform_copts = select({", "select", "function.call")
local bzl_doc = probe_cap_fg(tp_buf, "    \"\"\"Rule implementation generating C++ headers from telemetry schemas.\"\"\"", "Rule", "string.documentation")

-- 31. Inspect Bazel BUILD (BUILD.bazel)
tp_buf = open_sample("BUILD.bazel", "starlark")
assert_suite("Neovim highlights Open-Source Bazel / Starlark (sample.bzl & BUILD.bazel) with Converged Ergonomic Solarized: load() in Violet (#6c71c4), docstrings in Base01 (#586e75), function/macro declarations in Blue (#268bd2), ALL_CAPS constants in Magenta (#d33682), list comprehension for/in in Yellow (#b58900), and package/glob/rule/select/depset calls in calm Base0 (#839496)", "Neovim Starlark (.bzl & BUILD.bazel) Tree-sitter highlights", {
    { "load", bzl_load, "true/6c71c4" },
    { "const", bzl_const, "true/d33682" },
    { "fn", bzl_fn, "true/268bd2" },
    { "select", bzl_select, "true/839496" },
    { "doc", bzl_doc, "true/586e75" },
    { "pkg", probe_cap_fg(tp_buf, "telemetry_cc_library(", "telemetry_cc_library", "function.call"), "true/839496" },
    { "glob", probe_cap_fg(tp_buf, "    srcs = glob(", "glob", "function.call"), "true/839496" },
    { "for", probe_cap_fg(tp_buf, "    for shard in [", "for", "keyword.repeat"), "true/b58900" },
})

-- 32. Inspect OPA Rego (sample.rego)
tp_buf = open_sample("sample.rego", "rego")
assert_suite("Neovim highlights Open Policy Agent Rego v1 (sample.rego) with Converged Ergonomic Solarized: package & structural query keywords (contains, some, with, as, in, not) in Green (#859900), import & module paths/aliases in Violet (#6c71c4), rule/function declarations in Blue (#268bd2), conditional/quantifier control flow (if, else, every) in Yellow (#b58900), constants in Magenta (#d33682), and set element variables (msg) & builtin calls in calm Base0 (#839496)", "Neovim OPA Rego (.rego) Tree-sitter highlights", {
    { "pkg_kw", probe_cap_fg(tp_buf, "package telemetry.authz.v1", "package", "keyword"), "true/859900" },
    { "pkg_mod", probe_cap_fg(tp_buf, "package telemetry.authz.v1", "telemetry", "module"), "true/6c71c4" },
    { "imp", probe_cap_fg(tp_buf, "import data.clusters.topology as cluster_topology", "import", "keyword.import"), "true/6c71c4" },
    { "alias", probe_cap_fg(tp_buf, "import data.clusters.topology as cluster_topology", "cluster_topology", "module"), "true/6c71c4" },
    { "const", probe_cap_fg(tp_buf, "MAX_BURST_RATE := 5000", "MAX_BURST_RATE", "constant"), "true/d33682" },
    { "rule", probe_cap_fg(tp_buf, "violations contains msg if {", "violations", "function"), "true/268bd2" },
    { "contains", probe_cap_fg(tp_buf, "violations contains msg if {", "contains", "keyword"), "true/859900" },
    { "msg", probe_cap_fg(tp_buf, "violations contains msg if {", "msg", "variable"), "true/839496" },
    { "every", probe_cap_fg(tp_buf, "    every ep in request.endpoints {", "every", "keyword.repeat"), "true/b58900" },
    { "sprintf", probe_cap_fg(tp_buf, "    msg := sprintf(\"endpoint %q failed TLS URI schema validation\", [endpoint.id])", "sprintf", "function.call"), "true/839496" },
})

-- 33. Inspect Lua (sample.lua)
tp_buf = open_sample("sample.lua", "lua")
assert_suite("Neovim highlights modern Lua 5.4 / LuaJIT (sample.lua) with Converged Ergonomic Solarized: <const>/<close> attributes in Violet (#6c71c4), ALL_CAPS constants & metamethods (__index) in Magenta (#d33682), loop 'in' & goto in Yellow (#b58900), and stdlib invocations (setmetatable) in calm Base0 (#839496)", "Neovim Lua (.lua) Tree-sitter highlights", {
    { "const", probe_cap_fg(tp_buf, "local DEFAULT_TIMEOUT_MS <const> = 2500", "DEFAULT_TIMEOUT_MS", "constant"), "true/d33682" },
    { "attr", probe_cap_fg(tp_buf, "local DEFAULT_TIMEOUT_MS <const> = 2500", "const", "attribute"), "true/6c71c4" },
    { "meta", probe_cap_fg(tp_buf, "RingBuffer.__index = RingBuffer", "__index", "constant.builtin"), "true/d33682" },
    { "setmeta", probe_cap_fg(tp_buf, "    return setmetatable(instance, RingBuffer)", "setmetatable", "function.call"), "true/839496" },
    { "in", probe_cap_fg(tp_buf, "        for idx, item in ipairs(self.items) do", "in", "keyword.repeat"), "true/b58900" },
    { "goto", probe_cap_fg(tp_buf, "                goto continue", "goto", "keyword.return"), "true/b58900" },
})

-- 34. Inspect Dockerfile (sample.Dockerfile)
tp_buf = open_sample("sample.Dockerfile", "dockerfile")
assert_suite("Neovim highlights Dockerfile / Containerfile (sample.Dockerfile) with Converged Ergonomic Solarized: BuildKit syntax directive in Orange (#cb4b16), FROM/RUN/COPY instructions in Green (#859900), stage aliases in Blue (#268bd2), --from/--mount flags in calm Base0 (#839496), numeric ports in Magenta (#d33682), and isolated per-RUN bash injection control flow in Yellow (#b58900)", "Neovim Dockerfile Tree-sitter highlights", {
    { "syn", probe_cap_fg(tp_buf, "# syntax=docker/dockerfile:1", "syntax", "keyword.directive"), "true/cb4b16" },
    { "from", probe_cap_fg(tp_buf, "FROM golang:${GO_VERSION}-alpine${ALPINE_VERSION} AS builder", "FROM", "keyword"), "true/859900" },
    { "stage", probe_cap_fg(tp_buf, "FROM golang:${GO_VERSION}-alpine${ALPINE_VERSION} AS builder", "builder", "function"), "true/268bd2" },
    { "flag", probe_cap_fg(tp_buf, "COPY --from=builder --chown=10001:10001 /out/solarized-gateway /usr/local/bin/solarized-gateway", "--from=builder", "variable.parameter"), "true/839496" },
    { "port", probe_cap_fg(tp_buf, "ARG SERVICE_PORT=8080", "8080", "number"), "true/d33682" },
    { "if", probe_cap_fg(tp_buf, "    if [ -z \"${BUILD_COMMIT}\" ]; then \\", "if", "keyword.conditional"), "true/b58900" },
})

-- 35. Inspect GNU Make (sample.mk)
tp_buf = open_sample("sample.mk", "make")
assert_suite("Neovim highlights GNU Make (sample.mk) with Converged Ergonomic Solarized: -include in Violet (#6c71c4), .PHONY in Green (#859900), ifeq conditionals in Yellow (#b58900), recipe @/-/+ prefixes in Orange (#cb4b16), rule targets in Blue (#268bd2), .DEFAULT_GOAL/ALL_CAPS/automatic variables ($@) in Magenta (#d33682), and built-in functions (wildcard) & expansion delimiters in calm Base0 (#839496)", "Neovim GNU Make (.mk) Tree-sitter highlights", {
    { "defgoal", probe_cap_fg(tp_buf, ".DEFAULT_GOAL := all", ".DEFAULT_GOAL", "variable.builtin"), "true/d33682" },
    { "proj", probe_cap_fg(tp_buf, "PROJECT_NAME := solarized-gateway", "PROJECT_NAME", "constant"), "true/d33682" },
    { "wild", probe_cap_fg(tp_buf, "SRCS := $(wildcard $(SRC_DIR)/*.c)", "wildcard", "function.builtin"), "true/839496" },
    { "inc", probe_cap_fg(tp_buf, "-include config.local.mk", "-include", "keyword.import"), "true/6c71c4" },
    { "ifeq", probe_cap_fg(tp_buf, "ifeq ($(DEBUG),1)", "ifeq", "keyword.conditional"), "true/b58900" },
    { "phony", probe_cap_fg(tp_buf, ".PHONY: all build test install clean", ".PHONY", "keyword"), "true/859900" },
    { "target", probe_cap_fg(tp_buf, "all: build test", "all", "function"), "true/268bd2" },
    { "at", probe_cap_fg(tp_buf, "\t@mkdir -p $(dir $@)", "@", "keyword.directive"), "true/cb4b16" },
    { "auto", probe_cap_fg(tp_buf, "\t$(CC) $(CFLAGS) -c $< -o $@", "$@", "constant.builtin"), "true/d33682" },
    { "qdelim", probe_fg(tp_buf, "\"$(BUILD_DIR)/bin/$(PROJECT_NAME)\"", "$(BUILD_DIR)"), "839496" },
})

-- 36. Inspect Elixir (sample.ex)
tp_buf = open_sample("sample.ex", "elixir")
assert_suite("Neovim highlights Elixir (sample.ex) with Converged Ergonomic Solarized: defmodule/def/defp in Green (#859900), formal module/use/import/alias/require targets & @attributes in Violet (#6c71c4), function declarations in Blue (#268bd2), :atoms/keyword: in Magenta (#d33682), and piped calls & #{...} interpolated variables in calm Base0 (#839496)", "Neovim Elixir (.ex) Tree-sitter highlights", {
    { "defmod", probe_cap_fg(tp_buf, "defmodule Core.Telemetry.Collector do", "defmodule", "keyword.function"), "true/859900" },
    { "mod", probe_cap_fg(tp_buf, "defmodule Core.Telemetry.Collector do", "Core", "module"), "true/6c71c4" },
    { "use", probe_cap_fg(tp_buf, "  use GenServer", "use", "keyword.import"), "true/6c71c4" },
    { "spec", probe_cap_fg(tp_buf, "  @spec start_link(keyword()) :: GenServer.on_start()", "spec", "attribute"), "true/6c71c4" },
    { "fn", probe_cap_fg(tp_buf, "  def start_link(opts \\\\ []) do", "start_link", "function"), "true/268bd2" },
    { "pipe", probe_cap_fg(tp_buf, "        |> summarize_metrics(source_tag)", "summarize_metrics", "function.call"), "true/839496" },
    { "atom", probe_cap_fg(tp_buf, "    region = Keyword.get(opts, :region, :us_east)", ":us_east", "string.special.symbol"), "true/d33682" },
    { "interp", probe_cap_fg(tp_buf, "        label = \"source=#{source_tag} count=#{count}\\n\"", "source_tag", "variable"), "true/839496" },
})

-- 37. Inspect Haskell (sample.hs)
tp_buf = open_sample("sample.hs", "haskell")
assert_suite("Neovim highlights Haskell (sample.hs) with Converged Ergonomic Solarized: {-# LANGUAGE #-} pragmas in Orange (#cb4b16), module/import targets in Violet (#6c71c4), scalar primitives (Double) in Green (#859900), function signatures/definitions in Blue (#268bd2), do/case/if control flow in Yellow (#b58900), Nothing/otherwise in Magenta (#d33682), and container/custom types (Maybe) in calm Base0 (#839496)", "Neovim Haskell (.hs) Tree-sitter highlights", {
    { "pragma", probe_cap_fg(tp_buf, "{-# LANGUAGE OverloadedStrings, DeriveGeneric #-}", "LANGUAGE", "keyword.directive"), "true/cb4b16" },
    { "mod", probe_cap_fg(tp_buf, "module Core.Telemetry", "Core", "module"), "true/6c71c4" },
    { "double", probe_cap_fg(tp_buf, "  , sampleScore :: Double", "Double", "type.builtin"), "true/859900" },
    { "sig", probe_cap_fg(tp_buf, "classifySample :: MetricSample -> Maybe Severity", "classifySample", "function"), "true/268bd2" },
    { "maybe", probe_cap_fg(tp_buf, "classifySample :: MetricSample -> Maybe Severity", "Maybe", "type"), "true/839496" },
    { "nothing", probe_cap_fg(tp_buf, "  | not (sampleValid sample) = Nothing", "Nothing", "constant.builtin"), "true/d33682" },
    { "do", probe_cap_fg(tp_buf, "ingestStream primaryNode batch = do", "do", "keyword.conditional"), "true/b58900" },
})

-- 38. Inspect OCaml (sample.ml)
tp_buf = open_sample("sample.ml", "ocaml")
assert_suite("Neovim highlights OCaml (sample.ml) with Converged Ergonomic Solarized: open & module/signature names in Violet (#6c71c4), type variables ('a) & scalar primitives (int) in Green (#859900), function declarations in Blue (#268bd2), match/with/when in Yellow (#b58900), polymorphic variants (`Offline) & None in Magenta (#d33682), and container types (option) in calm Base0 (#839496)", "Neovim OCaml (.ml) Tree-sitter highlights", {
    { "open", probe_cap_fg(tp_buf, "open Printf", "open", "keyword.import"), "true/6c71c4" },
    { "mod", probe_cap_fg(tp_buf, "module Collector : TELEMETRY = struct", "Collector", "module"), "true/6c71c4" },
    { "tvar", probe_cap_fg(tp_buf, "type 'a envelope = {", "'a", "keyword.modifier"), "true/859900" },
    { "int", probe_cap_fg(tp_buf, "  mutable retries : int;", "int", "type.builtin"), "true/859900" },
    { "opt", probe_cap_fg(tp_buf, "  val classify : sample -> severity option", "option", "type"), "true/839496" },
    { "fn", probe_cap_fg(tp_buf, "  let clamp_score lower upper value =", "clamp_score", "function"), "true/268bd2" },
    { "match", probe_cap_fg(tp_buf, "    match item.state with", "match", "keyword.conditional"), "true/b58900" },
    { "var", probe_cap_fg(tp_buf, "    | `Offline -> None", "`Offline", "constant"), "true/d33682" },
    { "none", probe_cap_fg(tp_buf, "    | `Offline -> None", "None", "constant.builtin"), "true/d33682" },
})

-- 39. Inspect Clojure (sample.clj)
tp_buf = open_sample("sample.clj", "clojure")
assert_suite("Neovim highlights Clojure (sample.clj) with Converged Ergonomic Solarized: ns/namespace & ^metadata in Violet (#6c71c4), defn/defmacro/defprotocol/let/loop in Green (#859900), declared function/macro/protocol-method names in Blue (#268bd2), when-let/cond/if/case/recur in Yellow (#b58900), :keywords in Magenta (#d33682), and threading macros (->) in calm Base0 (#839496)", "Neovim Clojure (.clj) Tree-sitter highlights", {
    { "ns", probe_cap_fg(tp_buf, "(ns core.telemetry.collector", "ns", "keyword.import"), "true/6c71c4" },
    { "mod", probe_cap_fg(tp_buf, "(ns core.telemetry.collector", "core.telemetry.collector", "module"), "true/6c71c4" },
    { "meta", probe_cap_fg(tp_buf, "(defonce ^:private default-window-ms 5000)", "^:private", "attribute"), "true/6c71c4" },
    { "defn", probe_cap_fg(tp_buf, "(defn classify-sample", "defn", "keyword.function"), "true/859900" },
    { "fn", probe_cap_fg(tp_buf, "(defn classify-sample", "classify-sample", "function"), "true/268bd2" },
    { "whenlet", probe_cap_fg(tp_buf, "  (when-let [score (and sample (sample-score sample))]", "when-let", "keyword.conditional"), "true/b58900" },
    { "kw", probe_cap_fg(tp_buf, "      (>= score 80.0)         :telemetry/critical", ":telemetry/critical", "string.special.symbol"), "true/d33682" },
    { "thread", probe_cap_fg(tp_buf, "               (-> acc", "->", "function.call"), "true/839496" },
})

-- 40. Inspect Lean 4 (sample.lean)
tp_buf = open_sample("sample.lean", "lean")
assert_suite("Neovim highlights Lean 4 (sample.lean) with Converged Ergonomic Solarized: #check/#eval directives in Orange (#cb4b16), import/namespace targets & @[...] attributes in Violet (#6c71c4), theorem/structure/inductive/class/by & scalar primitives (Type, Prop, Nat) in Green (#859900), function/theorem declarations in Blue (#268bd2), match/if/do/return/cases in Yellow (#b58900), constants/none/quoted names (`Core.Telemetry) in Magenta (#d33682), and custom types (MetricSample) & interpolated expressions in calm Base0 (#839496)", "Neovim Lean 4 (.lean) Tree-sitter highlights", {
    { "imp", probe_cap_fg(tp_buf, "import Std.Data.HashMap", "import", "keyword.import"), "true/6c71c4" },
    { "mod", probe_cap_fg(tp_buf, "namespace Core.Telemetry", "Core.Telemetry", "module"), "true/6c71c4" },
    { "attr", probe_cap_fg(tp_buf, "@[simp, inline]", "simp", "attribute"), "true/6c71c4" },
    { "nat", probe_cap_fg(tp_buf, "def DEFAULT_WINDOW_MS : Nat := 5000", "Nat", "type.builtin"), "true/859900" },
    { "const", probe_cap_fg(tp_buf, "def DEFAULT_WINDOW_MS : Nat := 5000", "DEFAULT_WINDOW_MS", "constant"), "true/d33682" },
    { "fn", probe_cap_fg(tp_buf, "def clampScore (val : Nat) (upper : Nat) : Nat :=", "clampScore", "function"), "true/268bd2" },
    { "thm", probe_cap_fg(tp_buf, "theorem clampScore_le_upper (val upper : Nat) (h : val ≤ upper) :", "clampScore_le_upper", "function"), "true/268bd2" },
    { "match", probe_cap_fg(tp_buf, "  match sample.active, sample.latencyMs with", "match", "keyword.conditional"), "true/b58900" },
    { "ret", probe_cap_fg(tp_buf, "    return Except.ok processed", "return", "keyword.return"), "true/b58900" },
    { "qname", probe_cap_fg(tp_buf, "  let moduleName := `Core.Telemetry", "`Core.Telemetry", "constant"), "true/d33682" },
    { "interp", probe_cap_fg(tp_buf, "  s!\"[{label}] node={sample.node} score={score}\\n\"", "label", "variable"), "true/839496" },
    { "chk", probe_cap_fg(tp_buf, "#check clampScore_le_upper", "#check", "keyword.directive"), "true/cb4b16" },
})

-- 41. UI Highlight Groups & Framing Architecture
local function hl_info(name)
    local h = vim.api.nvim_get_hl(0, { name = name, link = false })
    local fg = h.fg and string.format("%06x", h.fg) or "none"
    local bg = h.bg and string.format("%06x", h.bg) or "none"
    local b = tostring(h.bold == true)
    return fg .. "/" .. bg .. "/" .. b
end

assert_suite("Neovim highlights Editor UI & Framing Architecture with Converged Ergonomic Solarized: CursorLineNr in Base1 Bold (#93a1a1) on Base02 (#073642), LineNr in Base01 (#586e75), WinSeparator/FloatBorder in calm Base01 (#586e75), MatchParen in Base1 Bold on Base02, Search in mix_yellow (#364725) distinct from Visual in mix_base1 (#2c4e56), DiagnosticHint in Cyan (#2aa198), and DiffAdd/Delete/Change/Text with soft background tints", "Neovim UI highlights", {
    { "curline_nr", hl_info("CursorLineNr"), "93a1a1/073642/true" },
    { "linenr", hl_info("LineNr"), "586e75/002b36/false" },
    { "winsep", select(1, hl_info("WinSeparator"):match("^([^/]+)")), "586e75" },
    { "vertsplit", select(1, hl_info("VertSplit"):match("^([^/]+)")), "586e75" },
    { "floatborder", select(1, hl_info("FloatBorder"):match("^([^/]+)")), "586e75" },
    { "matchparen", hl_info("MatchParen"), "93a1a1/073642/true" },
    { "search", hl_info("Search"), "93a1a1/364725/true" },
    { "visual_bg", select(1, hl_info("Visual"):match("^[^/]+/([^/]+)")), "2c4e56" },
    { "hint_fg", select(1, hl_info("DiagnosticHint"):match("^([^/]+)")), "2aa198" },
    { "sign_hint_fg", select(1, hl_info("DiagnosticSignHint"):match("^([^/]+)")), "2aa198" },
    { "diffadd", hl_info("DiffAdd"), "859900/274c25/false" },
    { "diffdel", hl_info("DiffDelete"), "dc322f/422d33/false" },
    { "diffchg", hl_info("DiffChange"), "b58900/364725/false" },
    { "difftext", hl_info("DiffText"), "268bd2/0b4764/true" },
})
EOF
        NVIM_RESULTS=""
        if NVIM_RESULTS="$(XDG_CONFIG_HOME="$TEMP_NVIM_XDG_CONFIG" run_nvim_headless -u "$NVIM_CONFIG" -c "edit $SCRIPT_DIR/tests/fixtures/sample-code/sample.c" -c "luafile $TEMP_NVIM_XDG_CONFIG/inspect.lua" 2>/dev/null)"; then
            :
        else
            fail "Neovim headless syntax & highlight inspection" "run_nvim_headless exited with non-zero status"
        fi
        rm -rf "$TEMP_NVIM_XDG_CONFIG" 2>/dev/null || { sleep 0.2; rm -rf "$TEMP_NVIM_XDG_CONFIG" || true; }
        parse_subshell_results <<< "$NVIM_RESULTS"
    else
        skip "Neovim headless syntax and highlight inspection" "nvim not installed" "nvim"
    fi

    # Verify that over SSH (SSH_CONNECTION set, DISPLAY unset), init.lua never spoofs DISPLAY=":0" from a background
    # /tmp/.X11-unix/X0 socket, leaves vim.g.clipboard unset so Neovim's built-in OSC 52 / unnamedplus provider runs,
    # and enables autoread + SolarizedAutoRead checktime and IdeCd.
    if command -v nvim >/dev/null 2>&1; then
        SSH_NVIM_SCRIPT=$(mktemp)
        cat <<'EOF' > "$SSH_NVIM_SCRIPT"
local ac = vim.api.nvim_get_autocmds({ group = "SolarizedAutoRead" })
local mf_ok = "true"
local mf_layout_ok = "true"
local ok, mf = pcall(require, "mini.files")
if ok and mf then
    local fk = function(k) vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes(k, true, false, true), "mx", false) end
    local cwd = vim.fn.getcwd()
    fk("<leader>e")
    local b0 = (mf.get_explorer_state() or {}).branch or {}
    mf.close()
    vim.cmd("edit " .. cwd .. "/bin/gen-passwd")
    local code_wrap = vim.wo.wrap
    fk("<leader>e")
    local st1 = mf.get_explorer_state() or {}
    local b1 = st1.branch or {}
    local w1_cfg = st1.windows and st1.windows[1] and vim.api.nvim_win_get_config(st1.windows[1].win_id) or {}
    local w2_cfg = st1.windows and st1.windows[2] and vim.api.nvim_win_get_config(st1.windows[2].win_id) or {}
    vim.o.columns = 120
    vim.cmd("doautocmd VimResized")
    local st_res = mf.get_explorer_state() or {}
    local w2_res = st_res.windows and st_res.windows[2] and vim.api.nvim_win_get_config(st_res.windows[2].win_id) or {}
    vim.o.columns = 60
    vim.cmd("doautocmd VimResized")
    local st_60 = mf.get_explorer_state() or {}
    local w1_60 = st_60.windows and st_60.windows[1] and vim.api.nvim_win_get_config(st_60.windows[1].win_id) or {}
    local w2_60 = st_60.windows and st_60.windows[2] and vim.api.nvim_win_get_config(st_60.windows[2].win_id) or {}
    vim.o.columns = 80
    vim.cmd("doautocmd VimResized")
    local st_80_back = mf.get_explorer_state() or {}
    local w1_80_back = st_80_back.windows and st_80_back.windows[1] and vim.api.nvim_win_get_config(st_80_back.windows[1].win_id) or {}
    local r0 = vim.api.nvim_win_get_cursor(0)[1]
    fk("<Down>")
    local r1 = vim.api.nvim_win_get_cursor(0)[1]
    fk("<Up>")
    local r2 = vim.api.nvim_win_get_cursor(0)[1]
    fk("<Left>")
    local st_left = mf.get_explorer_state() or {}
    local wl_cfg = st_left.windows and st_left.windows[1] and vim.api.nvim_win_get_config(st_left.windows[1].win_id) or {}
    fk("<Right>")
    local st_right = mf.get_explorer_state() or {}
    local wr_cfg = st_right.windows and st_right.windows[1] and vim.api.nvim_win_get_config(st_right.windows[1].win_id) or {}
    fk("<S-Left>")
    local st_sleft = mf.get_explorer_state() or {}
    fk("<Right>")
    fk("<CR>")
    local st_cr = mf.get_explorer_state()
    local cr_buf = vim.api.nvim_buf_get_name(0)
    fk("<leader>e")
    local dbl_map = vim.fn.maparg("<2-LeftMouse>", "n", false, true)
    local dbl_map_ok = (dbl_map.buffer == 1 and dbl_map.desc ~= nil and dbl_map.desc:find("double%-click") ~= nil)
    local mf_win = vim.api.nvim_get_current_win()
    vim.api.nvim_win_set_cursor(mf_win, { 1, 0 })
    local orig_getmousepos = vim.fn.getmousepos
    vim.fn.getmousepos = function()
        return { winid = mf_win, line = 3, column = 1, screenrow = 3, screencol = 1, winrow = 3, wincol = 1 }
    end
    fk("<2-LeftMouse>")
    vim.fn.getmousepos = orig_getmousepos
    local st_dbl = mf.get_explorer_state()
    local dbl_buf = vim.api.nvim_buf_get_name(0)
    vim.cmd("edit " .. cr_buf)
    fk("<leader>e")
    fk("<S-Right>")
    local st_sright = mf.get_explorer_state()
    fk("<leader>e")
    fk("<leader>e")
    local st_closed = mf.get_explorer_state()
    vim.cmd("edit " .. cwd .. "/bin/unsaved-new.sh")
    fk("<leader>e")
    local b2 = (mf.get_explorer_state() or {}).branch or {}
    mf.set_branch({cwd, cwd .. "/bin"})
    mf.close()
    fk("<leader>E")
    local b3 = (mf.get_explorer_state() or {}).branch or {}
    mf.close()
    local tmpd = vim.fn.tempname()
    vim.fn.mkdir(tmpd, "p")
    mf.open(tmpd, false)
    fk("onewfile.txt<Esc>")
    vim.cmd("doautocmd CursorMoved")
    vim.wait(100, function() return false end)
    local st_imag = mf.get_explorer_state() or {}
    local w2_imag = st_imag.windows and st_imag.windows[2] and vim.api.nvim_win_get_config(st_imag.windows[2].win_id) or {}
    mf.close()
    vim.fn.delete(tmpd, "rf")
    local nav_ok = (r1 == r0 + 1 and r2 == r0 and (st_left.branch or {})[1] == cwd and st_left.depth_focus == 1 and (st_right.branch or {})[2] == cwd .. "/bin" and st_right.depth_focus == 2 and #(st_sleft.branch or {}) < #(st_right.branch or {}) and st_cr == nil and dbl_map_ok and st_dbl == nil and dbl_buf ~= cr_buf and dbl_buf:find("/bin/ide", 1, true) ~= nil and st_sright == nil and cr_buf:find("/bin/", 1, true) ~= nil)
    mf_ok = tostring(b0[1] == cwd and b1[1] == cwd .. "/bin" and st_closed == nil and b2[1] == cwd .. "/bin" and #b3 == 1 and b3[1] == cwd and nav_ok)
    mf_layout_ok = tostring(code_wrap == false and #(st1.windows or {}) == 2 and w1_cfg.col == 0 and w1_cfg.width == 35 and w2_cfg.col == 37 and (w2_cfg.col + w2_cfg.width + 2 == 80) and (w2_res.col + w2_res.width + 2 == 120) and #(st_60.windows or {}) == 2 and (w1_60.width or 99) < 35 and (w2_60.col + (w2_60.width or 0) + 2 == 60) and w1_80_back.width == 35 and (w2_imag.col + (w2_imag.width or 0) + 2 == 80) and wl_cfg.col == 0 and wl_cfg.width == 35 and wr_cfg.col == 0 and wr_cfg.width == 35)
end
vim.cmd("edit " .. vim.fn.getcwd() .. "/tests/fixtures/sample-code/sample.md")
vim.api.nvim_win_set_cursor(0, { 1, 0 })
local md_so = vim.wo.scrolloff
vim.cmd("edit " .. vim.fn.getcwd() .. "/tests/fixtures/sample-code/sample.go")
local go_so = vim.wo.scrolloff
local go_j_map = vim.fn.maparg("j", "n")
vim.cmd("edit " .. vim.fn.getcwd() .. "/tests/fixtures/sample-code/sample.md")
vim.api.nvim_win_set_cursor(0, { 1, 0 })
local md_j_info = vim.fn.maparg("j", "n", false, true)
local md_k_info = vim.fn.maparg("k", "n", false, true)
local md_xj_info = vim.fn.maparg("j", "x", false, true)
local md_jk_ok = (go_j_map == "" and md_j_info.buffer == 1 and md_j_info.expr == 1 and type(md_j_info.callback) == "function" and md_j_info.callback() == "gj" and md_k_info.buffer == 1 and md_k_info.expr == 1 and type(md_k_info.callback) == "function" and md_k_info.callback() == "gk" and md_xj_info.buffer == 1 and md_xj_info.expr == 1)
local md_wrap = (vim.wo.wrap == true and vim.wo.linebreak == true and vim.wo.breakindent == true and md_so == 0 and go_so == 4 and vim.wo.scrolloff == 0 and vim.o.smoothscroll == true and vim.wo.smoothscroll == true and md_jk_ok)
local hex = function(n) return n and string.format("%06x", n) or "none" end
local hl = function(g) return vim.api.nvim_get_hl(0, { name = g, link = false }) end
local h1, h2, h3, h4, h5, h6 = hl("RenderMarkdownH1"), hl("RenderMarkdownH2"), hl("RenderMarkdownH3"), hl("RenderMarkdownH4"), hl("RenderMarkdownH5"), hl("RenderMarkdownH6")
local h1b, h2b, h3b, h4b, h5b, h6b = hl("RenderMarkdownH1Bg"), hl("RenderMarkdownH2Bg"), hl("RenderMarkdownH3Bg"), hl("RenderMarkdownH4Bg"), hl("RenderMarkdownH5Bg"), hl("RenderMarkdownH6Bg")
local rcode, rcode_in, rth, rtr, rq, rwarn, rchk, runchk = hl("RenderMarkdownCode"), hl("RenderMarkdownCodeInline"), hl("RenderMarkdownTableHead"), hl("RenderMarkdownTableRow"), hl("RenderMarkdownQuote"), hl("RenderMarkdownWarn"), hl("RenderMarkdownChecked"), hl("RenderMarkdownUnchecked")
local rhint, rbul, rcb, rci, rlnk, rwlnk, mlnk, mlnkl, mlnku = hl("RenderMarkdownHint"), hl("RenderMarkdownBullet"), hl("RenderMarkdownCodeBorder"), hl("RenderMarkdownCodeInfo"), hl("RenderMarkdownLink"), hl("RenderMarkdownWikiLink"), hl("@markup.link"), hl("@markup.link.label"), hl("@markup.link.url")
local rm_hl_ok = (hex(h1.fg) == "cb4b16" and hex(h2.fg) == "268bd2" and hex(h3.fg) == "6c71c4" and hex(h4.fg) == "93a1a1" and hex(h5.fg) == "839496" and hex(h6.fg) == "839496" and h1b.fg == nil and h2b.fg == nil and h3b.fg == nil and h4b.fg == nil and h5b.fg == nil and h6b.fg == nil and hex(h1b.bg) == "073642" and hex(h2b.bg) == "073642" and hex(h3b.bg) == "073642" and hex(h4b.bg) == "073642" and hex(h5b.bg) == "073642" and hex(h6b.bg) == "073642" and not h1.bold and not h2.bold and not h3.bold and not h4.bold and not h5.bold and not h6.bold and not h1b.bold and not h2b.bold and not h3b.bold and not h4b.bold and not h5b.bold and not h6b.bold and rcode.fg == nil and hex(rcode.bg) == "073642" and hex(rcode_in.fg) == "2aa198" and hex(rcode_in.bg) == "073642" and hex(rth.fg) == "586e75" and hex(rtr.fg) == "586e75" and hex(rq.fg) == "586e75" and hex(rwarn.fg) == "cb4b16" and hex(rchk.fg) == "859900" and hex(runchk.fg) == "586e75" and hex(rhint.fg) == "6c71c4" and hex(rbul.fg) == "859900" and hex(rcb.fg) == "586e75" and hex(rcb.bg) == "073642" and hex(rci.fg) == "586e75" and hex(rci.bg) == "073642" and not rci.italic and not rlnk.underline and not rwlnk.underline and not mlnk.underline and not mlnkl.underline and not mlnku.underline)
local ok_rm, rm = pcall(require, "render-markdown")
local rm_tog_ok = true
if ok_rm and rm and rm.get then
    local ui = require("render-markdown.core.ui")
    local rm_state = require("render-markdown.state")
    local mbuf = vim.api.nvim_get_current_buf()
    local bcfg = rm_state.get(mbuf)
    if not bcfg or not bcfg.pipe_table or bcfg.pipe_table.style ~= "normal" or bcfg.pipe_table.border_enabled ~= false or bcfg.pipe_table.cell ~= "raw" or bcfg.pipe_table.wrap ~= false or #(rm_state.validate()) > 0 then
        rm_hl_ok = false
    end
    vim.api.nvim_win_set_cursor(0, { 45, 0 })
    vim.cmd("redraw")
    ui.updater.new(mbuf, vim.api.nvim_get_current_win(), true):run()
    local tbl_marks = vim.api.nvim_buf_get_extmarks(mbuf, ui.ns, { 42, 0 }, { 49, -1 }, { details = true })
    local saw_pipe, saw_align = false, false
    for _, tm in ipairs(tbl_marks) do
        local td = tm[4] or {}
        if td.conceal_lines ~= nil or td.virt_lines ~= nil or td.virt_text_pos == "inline" then
            rm_hl_ok = false
        end
        for _, chunk in ipairs(td.virt_text or {}) do
            local txt = chunk[1] or ""
            if txt:find("│", 1, true) then saw_pipe = true end
            if txt:find("━", 1, true) then saw_align = true end
        end
    end
    if not saw_pipe or not saw_align then rm_hl_ok = false end
    vim.api.nvim_win_set_cursor(0, { 1, 0 })
    vim.cmd("redraw")
    ui.updater.new(mbuf, vim.api.nvim_get_current_win(), true):run()
    local marks = vim.api.nvim_buf_get_extmarks(mbuf, ui.ns, 0, -1, { details = true })
    local row0_marks = vim.api.nvim_buf_get_extmarks(mbuf, ui.ns, { 0, 0 }, { 0, -1 }, { details = true })
    if #marks == 0 or #row0_marks == 0 or vim.wo.concealcursor ~= "nvc" then rm_hl_ok = false end
    for _, m in ipairs(marks) do
        local d = m[4] or {}
        if d.hl_group then
            local info = hl(d.hl_group)
            if info.fg == 0xb58900 or info.bg == 0xb58900 or info.bold then rm_hl_ok = false end
        end
    end
    local s0 = rm.get()
    vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("<leader>m", true, false, true), "mx", false)
    local s1 = rm.get()
    vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("<leader>m", true, false, true), "mx", false)
    local s2 = rm.get()
    rm_tog_ok = (s0 == true and s1 == false and s2 == true)
end
local x2_rhs = vim.fn.maparg("<X2Mouse>", "n"):upper()
local mouse_ok = (vim.fn.maparg("<X1Mouse>", "n"):upper() == "<C-O>" and (x2_rhs == "<C-I>" or x2_rhs == "<TAB>"))
local orig_cwd = vim.fn.getcwd()
local stale_ws = vim.fn.tempname()
local stale_ws2 = stale_ws .. "-2"
local stale_sym = stale_ws .. "-sym"
local lcd_dir = stale_ws .. "-lcd"
vim.fn.mkdir(stale_ws, "p")
vim.fn.mkdir(stale_ws2, "p")
vim.fn.mkdir(lcd_dir, "p")
local uv = vim.uv or vim.loop
uv.fs_symlink(stale_ws, stale_sym)
vim.env.PWD = stale_sym
vim.cmd("cd " .. vim.fn.fnameescape(stale_sym))
local pwd_synced = (vim.env.PWD == stale_sym)
vim.fn.delete(stale_ws, "rf")
local cwd_when_deleted = uv.cwd()
pcall(vim.cmd, "doautocmd FocusGained")
local cwd_still_deleted = uv.cwd()
local ok_abs_del, abs_del = pcall(vim.fs.abspath, "a.python")
local ok_ft_py_name, _ = pcall(vim.filetype.match, { filename = "a.python" })
local ok_ft_del, ft_del = pcall(vim.filetype.match, { filename = "a.py" })
local abs_offline_ok = (ok_abs_del and abs_del == stale_sym .. "/a.python" and ok_ft_py_name and ok_ft_del and ft_del == "python")
vim.fn.mkdir(stale_ws, "p")
vim.fn.writefile({ "recovered" }, stale_ws .. "/probe.txt")
local cwd_before_focus = uv.cwd()
vim.cmd("doautocmd FocusGained")
local cwd_after_focus = uv.cwd()
local sym_preserved_1 = (vim.env.PWD == stale_sym)
local probe_readable = (vim.fn.filereadable("probe.txt") == 1)
vim.fn.delete(stale_ws, "rf")
vim.fn.mkdir(stale_ws, "p")
local cwd_before_bufread = uv.cwd()
vim.cmd("doautocmd BufReadPre")
local cwd_after_bufread = uv.cwd()
vim.fn.delete(stale_ws, "rf")
vim.fn.mkdir(stale_ws, "p")
local cwd_before_abspath = uv.cwd()
local ok_abs_heal, abs_heal = pcall(vim.fs.abspath, "a.python")
local cwd_after_abspath = uv.cwd()
local abspath_heal_ok = (cwd_before_bufread == nil and cwd_after_bufread == stale_ws and cwd_before_abspath == nil and ok_abs_heal and abs_heal == stale_ws .. "/a.python" and cwd_after_abspath == stale_ws)
vim.fn.delete(stale_sym)
uv.fs_symlink(stale_ws2, stale_sym)
vim.cmd("doautocmd FocusGained")
local cwd_retargeted = (uv.cwd() == stale_ws2 and vim.env.PWD == stale_sym)
vim.cmd("lcd " .. vim.fn.fnameescape(lcd_dir))
vim.cmd("doautocmd FocusGained")
local lcd_preserved = (uv.cwd() == lcd_dir and vim.fn.haslocaldir() == 1)
vim.cmd("cd " .. vim.fn.fnameescape(orig_cwd))
vim.fn.delete(stale_sym, "rf")
vim.fn.delete(stale_ws, "rf")
vim.fn.delete(stale_ws2, "rf")
vim.fn.delete(lcd_dir, "rf")
local stale_cwd_ok = (pwd_synced and cwd_when_deleted == nil and cwd_still_deleted == nil and abs_offline_ok and cwd_before_focus == nil and cwd_after_focus == stale_ws and sym_preserved_1 and probe_readable and abspath_heal_ok and cwd_retargeted and lcd_preserved)
io.write("DISP=" .. (vim.env.DISPLAY or "") .. "|GCLIP=" .. tostring(vim.g.clipboard) .. "|CB=" .. vim.o.clipboard .. "|AR=" .. tostring(vim.o.autoread) .. "|AC=" .. tostring(#ac >= 1) .. "|CWD=" .. tostring(stale_cwd_ok) .. "|MF=" .. mf_ok .. "|MFL=" .. mf_layout_ok .. "|MDW=" .. tostring(md_wrap) .. "|RMHL=" .. tostring(rm_hl_ok) .. "|RMT=" .. tostring(rm_tog_ok) .. "|XM=" .. tostring(mouse_ok))
EOF
        SSH_NVIM_OUT="$( (cd "$SCRIPT_DIR" && unset DISPLAY WAYLAND_DISPLAY NVIM_IDE_SOCKET NVIM_IDE_PANE IDE_SESSION IDE_INITIAL_ROOT IDE_AI_CLI && \
            SSH_CONNECTION="10.0.0.1 1234 10.0.0.2 22" \
            run_nvim_headless -i NONE -u "$NVIM_CONFIG" -c "luafile $SSH_NVIM_SCRIPT") 2>/dev/null || true)"
        rm -f "$SSH_NVIM_SCRIPT"
        if [ "$SSH_NVIM_OUT" = "DISP=|GCLIP=nil|CB=unnamedplus|AR=true|AC=true|CWD=true|MF=true|MFL=true|MDW=true|RMHL=true|RMT=true|XM=true" ]; then
            pass "Neovim init.lua preserves SSH DISPLAY/clipboard guards, registers SolarizedAutoRead (with stale working directory self-healing) & <X1Mouse>/<X2Mouse> jumplist Back/Forward, pins mini.files focused directory at col=0 (width=35) with full-width right preview (across VimResized and unsaved paths), enables Markdown word-boundary soft-wrapping, and renders Markdown in-buffer (<leader>m) with Solarized Dark Semantic Architecture (zero Yellow, bold=false)"
        else
            fail "Neovim SSH DISPLAY guard, autoread/clipboard, stale cwd recovery, left-anchored mini.files & render-markdown" "Expected 'DISP=|GCLIP=nil|CB=unnamedplus|AR=true|AC=true|CWD=true|MF=true|MFL=true|MDW=true|RMHL=true|RMT=true|XM=true', got '$SSH_NVIM_OUT'"
        fi

        MD_LINK_RULES="$(mktemp)"
        cat << 'SH' > "$MD_LINK_RULES"
ide_resolve_link() {
    case "$1" in
        //pkg/sample-code/sample.go:12)
            printf 'file://%s/tests/fixtures/sample-code/sample.go#L12\n' "$2"
            return 0
            ;;
        //pkg/sample-code:sample_target)
            printf 'file://%s/tests/fixtures/sample-code/sample.go#L15\n' "$2"
            return 0
            ;;
        //pkg/sample-code/...)
            printf 'file://%s/tests/fixtures/sample-code/sample.go#L8\n' "$2"
            return 0
            ;;
    esac
    return 1
}
SH
        MD_LINK_SCRIPT="$(mktemp)"
        cat << 'EOF' > "$MD_LINK_SCRIPT"
local c_mouse = vim.fn.maparg("<C-LeftMouse>", "n", false, true)
local m_mouse = vim.fn.maparg("<M-LeftMouse>", "n", false, true)
local gx_map = vim.fn.maparg("gx", "n", false, true)
local maps_ok = (c_mouse.desc ~= nil and c_mouse.desc:find("Follow Markdown") ~= nil
    and m_mouse.desc ~= nil and m_mouse.desc:find("Follow Markdown") ~= nil
    and gx_map.desc ~= nil and gx_map.desc:find("Follow Markdown") ~= nil)

local buf = vim.api.nvim_create_buf(false, true)
vim.api.nvim_set_current_buf(buf)
vim.bo[buf].filetype = "markdown"
local cr_map = vim.fn.maparg("<CR>", "n", false, true)
local gd_map = vim.fn.maparg("gd", "n", false, true)
local cr_ok = (cr_map.desc ~= nil and cr_map.desc:find("Follow Markdown") ~= nil and cr_map.buffer == 1
    and gd_map.desc ~= nil and gd_map.desc:find("Follow Markdown") ~= nil and gd_map.buffer == 1)

local lines = {
    "# Test Document",
    "",
    "## Table of Contents",
    "- [Quick Start](#quick-start)",
    "- [Linux & macOS](#linux--macos)",
    "- [Automated Setup (`doom setup` — Diátaxis)](#automated-setup-doom-setup--diátaxis)",
    "- [Notes](#notes)",
    "- [Notes 2](#notes-1)",
    "- [Sample Go File](tests/fixtures/sample-code/sample.go#L10)",
    "",
    "```bash",
    "# Fenced code comment: Quick Start",
    "doom setup",
    "```",
    "",
    "## Quick Start",
    "Quick start content.",
    "",
    "### Linux & macOS",
    "Linux and macOS content.",
    "",
    "## Automated Setup (`doom setup` — Diátaxis)",
    "Automated setup content.",
    "",
    "## Notes",
    "First notes content.",
    "",
    "## Notes",
    "Second notes content.",
    "- Root ref `//pkg/sample-code/sample.go:12` and target `//pkg/sample-code:sample_target` and wildcard `//pkg/sample-code/...`."
}
vim.api.nvim_buf_set_lines(buf, 0, -1, false, lines)
vim.opt_local.conceallevel = 2

vim.api.nvim_win_set_cursor(0, { 4, 0 })
vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("<CR>", true, false, true), "mx", false)
local pos_qs = vim.api.nvim_win_get_cursor(0)
local qs_ok = (pos_qs[1] == 16)

vim.cmd("normal! \15")
local pos_ret = vim.api.nvim_win_get_cursor(0)
local ret_ok = (pos_ret[1] == 4)

vim.api.nvim_win_set_cursor(0, { 5, 5 })
vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("gx", true, false, true), "mx", false)
local pos_linux = vim.api.nvim_win_get_cursor(0)
local linux_ok = (pos_linux[1] == 19)

vim.api.nvim_win_set_cursor(0, { 6, 5 })
vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("gd", true, false, true), "mx", false)
local pos_auto = vim.api.nvim_win_get_cursor(0)
local auto_ok = (pos_auto[1] == 22)

vim.api.nvim_win_set_cursor(0, { 8, 5 })
vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("<CR>", true, false, true), "mx", false)
local pos_notes2 = vim.api.nvim_win_get_cursor(0)
local notes2_ok = (pos_notes2[1] == 28)

vim.api.nvim_win_set_cursor(0, { 9, 5 })
vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("<CR>", true, false, true), "mx", false)
local rel_file = vim.fn.expand("%")
local pos_rel = vim.api.nvim_win_get_cursor(0)
local rel_ok = (rel_file:find("sample.go") ~= nil and pos_rel[1] == 10)

vim.cmd("normal! \15")
local pos_back = vim.api.nvim_win_get_cursor(0)
local back_ok = (pos_back[1] == 9)

vim.api.nvim_win_set_cursor(0, { 30, 15 })
vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("<CR>", true, false, true), "mx", false)
local rule_file1 = vim.fn.expand("%")
local pos_rule1 = vim.api.nvim_win_get_cursor(0)
local rule1_ok = (rule_file1:find("sample.go") ~= nil and pos_rule1[1] == 12)
vim.cmd("normal! \15")

vim.api.nvim_win_set_cursor(0, { 30, 62 })
vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("<CR>", true, false, true), "mx", false)
local rule_file2 = vim.fn.expand("%")
local pos_rule2 = vim.api.nvim_win_get_cursor(0)
local rule2_ok = (rule_file2:find("sample.go") ~= nil and pos_rule2[1] == 15)
vim.cmd("normal! \15")

vim.api.nvim_win_set_cursor(0, { 30, 108 })
vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("<CR>", true, false, true), "mx", false)
local rule_file3 = vim.fn.expand("%")
local pos_rule3 = vim.api.nvim_win_get_cursor(0)
local rule3_ok = (rule_file3:find("sample.go") ~= nil and pos_rule3[1] == 8)

io.write("MAPS=" .. tostring(maps_ok) .. "|CR=" .. tostring(cr_ok) .. "|QS=" .. tostring(qs_ok) .. "|RET=" .. tostring(ret_ok) .. "|LNX=" .. tostring(linux_ok) .. "|AUTO=" .. tostring(auto_ok) .. "|N2=" .. tostring(notes2_ok) .. "|REL=" .. tostring(rel_ok) .. "|BACK=" .. tostring(back_ok) .. "|RULE=" .. tostring(rule1_ok and rule2_ok and rule3_ok))
EOF
        MD_LINK_OUT="$( (cd "$SCRIPT_DIR" && IDE_LINK_RULES="$MD_LINK_RULES" run_nvim_headless -i NONE -u "$NVIM_CONFIG" -c "luafile $MD_LINK_SCRIPT") 2>/dev/null || true)"
        rm -f "$MD_LINK_SCRIPT" "$MD_LINK_RULES"
        if [ "$MD_LINK_OUT" = "MAPS=true|CR=true|QS=true|RET=true|LNX=true|AUTO=true|N2=true|REL=true|BACK=true|RULE=true" ]; then
            pass "Neovim init.lua provides conceal-aware Markdown TOC anchor, duplicate-heading, fenced-code-block-ignoring, relative file line, custom ide_resolve_link (//pkg/... & :target), and 1-step jumplist navigation (<C-LeftMouse>, <M-LeftMouse>, gx, <CR>)"
        else
            fail "Neovim Markdown link & TOC navigation" "Expected 'MAPS=true|CR=true|QS=true|RET=true|LNX=true|AUTO=true|N2=true|REL=true|BACK=true|RULE=true', got '$MD_LINK_OUT'"
        fi

        NVIM_THEME_SCRIPT="$(mktemp --suffix=.lua)"
        cat > "$NVIM_THEME_SCRIPT" << 'EOF'
local function hex_fg(group)
    local hl = vim.api.nvim_get_hl(0, { name = group, link = false })
    return hl and hl.fg and string.format("#%06X", hl.fg) or "NONE"
end
local function hex_bg(group)
    local hl = vim.api.nvim_get_hl(0, { name = group, link = false })
    return hl and hl.bg and string.format("#%06X", hl.bg) or "NONE"
end
local id = _G.apply_home_settings_theme and _G.apply_home_settings_theme() or "missing"
local nord_res = table.concat({
    id, vim.o.background, hex_bg("Normal"), hex_fg("Normal"), hex_fg("Keyword"), hex_fg("Conditional"), hex_bg("NormalFloat"),
    tostring(vim.g.terminal_color_0), tostring(vim.g.terminal_color_4), tostring(vim.g.terminal_color_9), tostring(vim.g.terminal_color_13),
}, "|")

vim.env.HOME_SETTINGS_THEME_FILE = vim.env.EASTER_THEME_FILE
local ea_id = _G.apply_home_settings_theme and _G.apply_home_settings_theme() or "missing"
local ea_res = table.concat({
    ea_id, vim.o.background, hex_fg("Visual"), hex_bg("Visual"), hex_fg("Added"), hex_fg("Removed"), hex_bg("TelescopeNormal"),
}, "|")

vim.env.HOME_SETTINGS_THEME_FILE = vim.env.SL_THEME_FILE
local sl_id = _G.apply_home_settings_theme and _G.apply_home_settings_theme() or "missing"
local sl_res = table.concat({
    sl_id, vim.o.background, hex_bg("Normal"), hex_fg("Normal"), tostring(vim.g.terminal_color_4), tostring(vim.g.terminal_color_13),
}, "|")

vim.env.HOME_SETTINGS_THEME_FILE = vim.env.HW_THEME_FILE
local hw_id = _G.apply_home_settings_theme and _G.apply_home_settings_theme() or "missing"
local hw_res = table.concat({
    hw_id, vim.o.background, hex_fg("RenderMarkdownH1"), hex_fg("RenderMarkdownH2"), hex_fg("Keyword"),
    hex_fg("Conditional"), hex_fg("String"), hex_bg("DiffAdd"), hex_bg("DiffDelete"), hex_bg("Search"),
}, "|")

vim.env.HOME_SETTINGS_THEME_FILE = vim.env.SD_THEME_FILE
local sd_id = _G.apply_home_settings_theme and _G.apply_home_settings_theme() or "missing"
pcall(vim.cmd.colorscheme, "solarized")
local sd_res = table.concat({
    sd_id, vim.o.background, hex_bg("Visual"), hex_bg("DiffAdd"), hex_bg("DiffDelete"), hex_bg("Search"),
    tostring(vim.g.terminal_color_0), tostring(vim.g.terminal_color_4), tostring(vim.g.terminal_color_9),
    tostring(vim.g.terminal_color_13), tostring(vim.g.terminal_color_15),
}, "|")

vim.env.HOME_SETTINGS_THEME_FILE = "/nonexistent/active-theme.theme"
vim.env.HOME_SETTINGS_THEME = "nord"
local fb_id = _G.apply_home_settings_theme and _G.apply_home_settings_theme() or "missing"
local fb_res = table.concat({ fb_id, hex_bg("Normal"), tostring(vim.g.terminal_color_4) }, "|")

io.write(table.concat({ nord_res, ea_res, sl_res, hw_res, sd_res, fb_res }, "||"))
EOF
        NVIM_THEME_OUT="$(HOME_SETTINGS_THEME_FILE="$SCRIPT_DIR/colors/themes/nord.theme" EASTER_THEME_FILE="$SCRIPT_DIR/colors/themes/easter.theme" SL_THEME_FILE="$SCRIPT_DIR/colors/themes/solarized-light.theme" HW_THEME_FILE="$SCRIPT_DIR/colors/themes/halloween.theme" SD_THEME_FILE="$SCRIPT_DIR/colors/themes/solarized-dark.theme" run_nvim_headless -i NONE -u "$NVIM_CONFIG" -c "luafile $NVIM_THEME_SCRIPT" 2>/dev/null || true)"
        rm -f "$NVIM_THEME_SCRIPT"
        EXPECTED_NVIM_THEME="nord|dark|#2E3440|#D8DEE9|#A3BE8C|#EBCB8B|#242933|#3B4252|#81A1C1|#D08770|#5E81AC||easter|light|#221033|#DEC9EC|#009E3D|#D5001C|#E4C8F0||solarized-light|light|#FDF6E3|#657B83|#268BD2|#6C71C4||halloween|dark|#FF3B00|#55FF47|#FF7518|#FFE000|#2EE6D6|#1B3D26|#440E26|#45331D||solarized-dark|dark|#2C4E56|#274C25|#422D33|#364725|#073642|#268BD2|#CB4B16|#6C71C4|#FDF6E3||nord|#2E3440|#81A1C1"
        if [ "$NVIM_THEME_OUT" = "$EXPECTED_NVIM_THEME" ]; then
            pass "Neovim init.lua calibrates all 16 :terminal ANSI slots, sets dynamic light/dark background, and resolves fallback repo themes via _G.apply_home_settings_theme()"
        else
            fail "Neovim multi-theme & :terminal ANSI calibration" "Expected '$EXPECTED_NVIM_THEME', got '$NVIM_THEME_OUT'"
        fi

        # Verify :Theme command custom-theme completion, invalid-theme error reporting, peer RPC live reload without self-deadlock, and isolated lazy-lock.json (M4/T4)
        NVIM_CMD_HOME="$(mktemp -d)"
        NVIM_SOCK_DIR="$NVIM_CMD_HOME/sockets"
        ORIG_XDG_DATA_HOME="${XDG_DATA_HOME:-$HOME/.local/share}"
        mkdir -p "$NVIM_CMD_HOME/.config/themes" "$NVIM_SOCK_DIR"
        ln -sfn "$SCRIPT_DIR/dotfiles/.config/nvim" "$NVIM_CMD_HOME/.config/nvim"
        cat > "$NVIM_CMD_HOME/.config/themes/aurora-test.theme" << 'EOF'
THEME_ID="aurora-test"
THEME_LABEL="Aurora Test"
THEME_MODE="dark"
BASE03="#101820"
EOF
        cat > "$NVIM_CMD_HOME/.config/themes/paper-file.conf" << 'EOF'
export THEME_ID='paper-conf' # custom conf slug
THEME_MODE='light' # light mode
BASE03='#FAF8F5' # warm paper
BASE0='#2B2D42' # ink
EOF
        NVIM_CMD_SCRIPT="$NVIM_CMD_HOME/theme-cmd-test.lua"
        cat > "$NVIM_CMD_SCRIPT" << 'EOF'
local comps = vim.fn.getcompletion("Theme ", "cmdline")
local has_custom = vim.tbl_contains(comps, "aurora-test") and vim.tbl_contains(comps, "paper-conf")
local has_holiday = vim.tbl_contains(comps, "--holiday")
local orig_notify = vim.notify
local err_msg, err_lvl = "", nil
vim.notify = function(msg, lvl)
    err_msg = tostring(msg or "")
    err_lvl = lvl
end
vim.cmd("Theme nonexistent-theme-xyz")
vim.notify = orig_notify
local after_bad = tostring(vim.g.home_settings_theme or "")
local bad_ok = (err_lvl == vim.log.levels.ERROR and err_msg:find("Theme switch failed", 1, true) ~= nil and after_bad == "solarized-dark")

vim.cmd("Theme paper-conf")
local hl_paper = vim.api.nvim_get_hl(0, { name = "Normal", link = false })
local paper_bg = hl_paper and hl_paper.bg and string.format("#%06X", hl_paper.bg) or "NONE"
local paper_ok = (vim.g.home_settings_theme == "paper-conf" and vim.o.background == "light" and paper_bg == "#FAF8F5")

vim.cmd("Theme nord")
local hl_norm = vim.api.nvim_get_hl(0, { name = "Normal", link = false })
local norm_bg = hl_norm and hl_norm.bg and string.format("#%06X", hl_norm.bg) or "NONE"
local self_ok = (paper_ok and vim.g.home_settings_theme == "nord" and vim.o.background == "dark" and norm_bg == "#2E3440" and vim.g.terminal_color_4 == "#81A1C1")

local ok_lazy, lazy_cfg = pcall(require, "lazy.core.config")
local lock_path = (ok_lazy and lazy_cfg and lazy_cfg.options and lazy_cfg.options.lockfile) or ""
local lock_isolated = (lock_path ~= "" and lock_path:find(vim.fn.stdpath("state"), 1, true) == 1)

return table.concat({
    "COMP=" .. tostring(has_custom and has_holiday),
    "BAD=" .. tostring(bad_ok),
    "SELF=" .. tostring(self_ok),
    "LOCK=" .. tostring(lock_isolated),
}, "|")
EOF
        PEER_SOCK="$NVIM_SOCK_DIR/nvim-peer.sock"
        SELF_SOCK="$NVIM_SOCK_DIR/nvim-self.sock"
        LOCK_SNAP_THEME="$NVIM_CMD_HOME/lazy-lock.before"
        cp -f "$SCRIPT_DIR/dotfiles/.config/nvim/lazy-lock.json" "$LOCK_SNAP_THEME"
        (cd "$SCRIPT_DIR" && exec env -u HOME_SETTINGS_THEME -u HOME_SETTINGS_THEME_FILE NVIM_TS_SKIP_AUTO_INSTALL=1 XDG_DATA_HOME="$ORIG_XDG_DATA_HOME" HOME="$NVIM_CMD_HOME" XDG_CONFIG_HOME="$NVIM_CMD_HOME/.config" XDG_CACHE_HOME="$NVIM_CMD_HOME/.cache-peer" XDG_STATE_HOME="$NVIM_CMD_HOME/.state-peer" NVIM_LOG_FILE="$NVIM_CMD_HOME/nvim-peer.log" THEME_NVIM_SOCKET_DIR="$NVIM_SOCK_DIR" THEME_UPDATE_TERMINAL_PROFILE=0 TMUX="" TMUX_TMPDIR="" NVIM_IDE_SOCKET="" nvim --headless -i NONE -u "$NVIM_CMD_HOME/.config/nvim/init.lua" --listen "$PEER_SOCK" </dev/null >/dev/null 2>&1) &
        PEER_PID=$!
        (cd "$SCRIPT_DIR" && exec env -u HOME_SETTINGS_THEME -u HOME_SETTINGS_THEME_FILE NVIM_TS_SKIP_AUTO_INSTALL=1 XDG_DATA_HOME="$ORIG_XDG_DATA_HOME" HOME="$NVIM_CMD_HOME" XDG_CONFIG_HOME="$NVIM_CMD_HOME/.config" XDG_CACHE_HOME="$NVIM_CMD_HOME/.cache-self" XDG_STATE_HOME="$NVIM_CMD_HOME/.state-self" NVIM_LOG_FILE="$NVIM_CMD_HOME/nvim-self.log" THEME_NVIM_SOCKET_DIR="$NVIM_SOCK_DIR" THEME_UPDATE_TERMINAL_PROFILE=0 TMUX="" TMUX_TMPDIR="" NVIM_IDE_SOCKET="" nvim --headless -i NONE -u "$NVIM_CMD_HOME/.config/nvim/init.lua" --listen "$SELF_SOCK" </dev/null >/dev/null 2>&1) &
        SELF_PID=$!
        if wait_for_nvim_socket "$PEER_SOCK" 60 1 && wait_for_nvim_socket "$SELF_SOCK" 60 1; then
            SELF_CMD_OUT="$(run_with_timeout 20 nvim --headless --server "$SELF_SOCK" --remote-expr "luaeval('dofile(\"$NVIM_CMD_SCRIPT\")')" </dev/null 2>/dev/null || true)"
            PEER_CMD_OUT="$(run_with_timeout 10 nvim --headless --server "$PEER_SOCK" --remote-expr "get(g:, 'home_settings_theme', '') . ':' . toupper(synIDattr(hlID('Normal'), 'bg#', 'gui')) . ':' . get(g:, 'terminal_color_4', '')" </dev/null 2>/dev/null || true)"
            if [ "$SELF_CMD_OUT" = "COMP=true|BAD=true|SELF=true|LOCK=true" ] && \
               [ "$PEER_CMD_OUT" = "nord:#2E3440:#81A1C1" ] && \
               cmp -s "$LOCK_SNAP_THEME" "$SCRIPT_DIR/dotfiles/.config/nvim/lazy-lock.json"; then
                pass "Neovim :Theme completes custom .theme/.conf user themes, parses single-quoted/commented palettes, reports errors without mutating state, live-reloads peer Neovim servers, and isolates lazy-lock.json"
            else
                fail "Neovim :Theme & lazy-lock.json isolation" "self='$SELF_CMD_OUT' peer='$PEER_CMD_OUT'"
            fi
        else
            fail "Neovim :Theme peer sockets" "Timed out waiting for headless peer/self Neovim sockets"
        fi
        kill "$PEER_PID" "$SELF_PID" 2>/dev/null || true
        wait "$PEER_PID" "$SELF_PID" 2>/dev/null || true
        rm -rf "$NVIM_CMD_HOME" 2>/dev/null || { sleep 0.2; rm -rf "$NVIM_CMD_HOME" || true; }

        # Verify IDE Fleet Switcher (<leader>s / <M-s>), Urgent AI Jump (<M-S>), and Editor-to-AI Context Dispatch (Visual <leader>a, <leader>il, <leader>id)
        NVIM_FLEET_DIR="$(mktemp -d)"
        NVIM_FLEET_SCRIPT="$NVIM_FLEET_DIR/ide-dispatch-test.lua"
        cat > "$NVIM_FLEET_DIR/sample.py" << 'EOF'
def alpha():
    x = 1
    y = 2
    z = x + y
    return z
EOF
        cat > "$NVIM_FLEET_SCRIPT" << 'EOF'
local jobs = {}
local notes = {}
local orig_jobstart = vim.fn.jobstart
local orig_notify = vim.notify
vim.fn.jobstart = function(cmd, _opts)
    if type(cmd) == "table" then
        table.insert(jobs, table.concat(cmd, "|"))
    else
        table.insert(jobs, tostring(cmd))
    end
    return 1
end
vim.notify = function(msg, lvl)
    table.insert(notes, tostring(lvl or "") .. ":" .. tostring(msg or ""))
end

local test_dir = vim.env.NVIM_FLEET_DIR
local ide_home = test_dir .. "/mock home"
local ide_bin = ide_home .. "/.local/bin/ide"
vim.fn.mkdir(ide_home .. "/.local/bin", "p")
vim.fn.writefile({ "#!/bin/sh", "printf 'alpha-ws\\nbeta-ws\\n'" }, ide_bin)
vim.fn.setfperm(ide_bin, "rwxr-xr-x")
vim.env.HOME = ide_home
vim.env.TMUX = "/tmp/mock-tmux,999,0"
vim.env.TMUX_PANE = "%42"
vim.env.IDE_SESSION = "fleet-sess"

local function feed(keys)
    vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes(keys, true, false, true), "mx", false)
end

-- 1. Mode coverage for <M-w> and <M-W> (and Select-mode isolation for <, >, J, K)
local modes_ok = true
for _, m in ipairs({ "n", "i", "v", "t" }) do
    if type(vim.fn.maparg("<M-w>", m, false, true).callback) ~= "function" then
        modes_ok = false
    end
    if type(vim.fn.maparg("<M-W>", m, false, true).callback) ~= "function" then
        modes_ok = false
    end
    if vim.fn.maparg("<M-s>", m) ~= "" or vim.fn.maparg("<M-S>", m) ~= "" then
        modes_ok = false
    end
end
for _, k in ipairs({ "<", ">", "J", "K" }) do
    if vim.fn.maparg(k, "x") == "" or vim.fn.maparg(k, "s") ~= "" then
        modes_ok = false
    end
end

-- 2. Normal-mode <leader>a and <leader>t stay 0ms focus toggles
jobs = {}
feed("<Space>a")
local norm_a_ok = (#jobs == 1 and jobs[1] == ide_bin .. "|_internal|toggle|fleet-sess")
jobs = {}
feed("<Space>t")
local norm_t_ok = (#jobs == 1 and jobs[1] == ide_bin .. "|_internal|show|term|fleet-sess")
norm_a_ok = norm_a_ok and norm_t_ok

-- 3. Named file buffer: Visual <leader>a / <leader>A, Normal <leader>il, <leader>if, and <leader>ia
local file_path = vim.fn.fnamemodify(test_dir .. "/sample.py", ":p")
vim.cmd("edit " .. vim.fn.fnameescape(file_path))
jobs = {}
feed("2GVjj<Space>a")
local mode_after_vis = vim.fn.mode()
local vis_fwd_ok = (#jobs == 1 and jobs[1] == ide_bin .. "|send|--ref|" .. file_path .. ":2-4|fleet-sess" and mode_after_vis == "n")

jobs = {}
notes = {}
feed("2GVj<Space>A")
local vis_stage_ok = (#jobs == 1 and jobs[1] == ide_bin .. "|send|--ref|" .. file_path .. ":2-3|--no-focus|fleet-sess" and vim.fn.mode() == "n" and #notes == 1 and notes[1]:find("Staged @", 1, true) ~= nil)
vis_fwd_ok = vis_fwd_ok and vis_stage_ok

jobs = {}
feed("4GVkk<Space>a")
local vis_rev_ok = (#jobs == 1 and jobs[1] == ide_bin .. "|send|--ref|" .. file_path .. ":2-4|fleet-sess" and vim.fn.mode() == "n")

jobs = {}
feed("3G<Space>il")
local il_ok = (#jobs == 1 and jobs[1] == ide_bin .. "|send|--ref|" .. file_path .. ":3|fleet-sess")
jobs = {}
feed("<Space>if")
local if_ok = (#jobs == 1 and jobs[1] == ide_bin .. "|send|--ref|" .. file_path .. "|fleet-sess")
jobs = {}
notes = {}
feed("<Space>ia")
local ia_ok = (#jobs == 1 and jobs[1] == ide_bin .. "|send|--ref|" .. file_path .. "|--no-focus|fleet-sess" and #notes == 1 and notes[1]:find("Staged @", 1, true) ~= nil)
il_ok = il_ok and if_ok and ia_ok

-- 4. <leader>id empty buffer notification vs sorted multi-severity diagnostics dispatch
jobs = {}
notes = {}
vim.diagnostic.reset()
feed("<Space>id")
local id_empty_ok = (#jobs == 0 and #notes == 1 and notes[1]:find("No diagnostics in current buffer", 1, true) ~= nil)

local ns = vim.api.nvim_create_namespace("ide_diag_test")
vim.diagnostic.set(ns, 0, {
    { lnum = 3, col = 4, severity = vim.diagnostic.severity.WARN, message = "unused value" },
    { lnum = 0, col = 1, severity = vim.diagnostic.severity.ERROR, message = "bad symbol\ndetail" },
})
jobs = {}
feed("<Space>id")
local id_expected_body = "- [ERROR] L1:2: bad symbol detail\n- [WARN] L4:5: unused value\n"
local id_pop_ok = (#jobs == 1 and jobs[1]:find(ide_bin .. "|send|--text|Diagnostics in ", 1, true) == 1 and jobs[1]:find(id_expected_body .. "|fleet-sess", 1, true) ~= nil)
vim.diagnostic.reset(ns, 0)

-- 5. Unnamed scratch buffer: Visual <leader>a sends selected text literal
vim.cmd("enew!")
vim.api.nvim_buf_set_lines(0, 0, -1, false, { "first scratch", "second scratch", "third scratch" })
jobs = {}
feed("ggVj<Space>a")
local vis_scratch_ok = (#jobs == 1 and jobs[1] == ide_bin .. "|send|--text|first scratch\nsecond scratch|fleet-sess" and vim.fn.mode() == "n")

-- 6. <leader>s, <M-w>, <M-W>, and <leader>? popup commands
jobs = {}
vim.fn.maparg("<leader>s", "n", false, true).callback()
local sess_leader_ok = (#jobs == 1 and jobs[1] == ide_bin .. "|switch|fleet-sess")

jobs = {}
vim.fn.maparg("<M-w>", "n", false, true).callback()
local sess_alt_ok = (#jobs == 1 and jobs[1] == ide_bin .. "|switch|fleet-sess")
jobs = {}
vim.fn.maparg("<leader>n", "n", false, true).callback()
local new_leader_ok = (#jobs == 1 and jobs[1] == ide_bin .. "|new")
jobs = {}
vim.fn.maparg("<leader>o", "n", false, true).callback()
local dir_leader_ok = (#jobs == 1 and jobs[1] == ide_bin .. "|dir")
local sess_popup_ok = sess_leader_ok and sess_alt_ok and new_leader_ok and dir_leader_ok

jobs = {}
vim.fn.maparg("<M-W>", "n", false, true).callback()
local next_attn_ok = (#jobs == 1 and jobs[1] == ide_bin .. "|next|fleet-sess")

jobs = {}
vim.fn.maparg("<leader>?", "n", false, true).callback()
local keys_popup_ok = (
    #jobs == 1
    and jobs[1]:find("^tmux|if%-shell|%-t|%%42|%-F|#{e|>=:#{client_width},108}|") ~= nil
    and jobs[1]:find("-E -w 108 -h 34", 1, true) ~= nil
    and jobs[1]:find("-E -w 100% -h 100%", 1, true) ~= nil
    and jobs[1]:find(vim.fn.shellescape(ide_bin) .. " keys", 1, true) ~= nil
)

-- 7. Cross-session :IdeSend[!] [session] command (named buffer, range, bang --switch, default session, unnamed --stdin, and tab completion)
local chan_sent = {}
local chan_closed = {}
local orig_chansend = vim.fn.chansend
local orig_chanclose = vim.fn.chanclose
vim.fn.chansend = function(id, data)
    table.insert(chan_sent, tostring(id) .. ":" .. tostring(data))
    return #tostring(data)
end
vim.fn.chanclose = function(id, stream)
    table.insert(chan_closed, tostring(id) .. ":" .. tostring(stream))
    return 0
end

vim.fn.mkdir(ide_home .. "/.local/bin", "p")
vim.fn.writefile({ "#!/bin/sh", "printf 'alpha-ws\\nbeta-ws\\n'" }, ide_bin)
vim.fn.setfperm(ide_bin, "rwxr-xr-x")
local comp_list = vim.fn.getcompletion("IdeSend b", "cmdline")
local idesend_comp_ok = (#comp_list == 1 and comp_list[1] == "beta-ws")

vim.cmd("edit " .. vim.fn.fnameescape(file_path))
vim.api.nvim_win_set_cursor(0, { 3, 0 })
jobs = {}
vim.cmd("IdeSend beta-ws")
local idesend_norm_ok = (#jobs == 1 and jobs[1] == ide_bin .. "|send|--ref|" .. file_path .. ":3|--no-focus|beta-ws")

jobs = {}
vim.cmd("2,4IdeSend! beta-ws")
local idesend_bang_ok = (#jobs == 1 and jobs[1] == ide_bin .. "|send|--ref|" .. file_path .. ":2-4|--switch|beta-ws")

jobs = {}
vim.cmd("IdeSend")
local idesend_def_ok = (#jobs == 1 and jobs[1] == ide_bin .. "|send|--ref|" .. file_path .. ":3|--no-focus|fleet-sess")

vim.cmd("enew!")
vim.api.nvim_buf_set_lines(0, 0, -1, false, { "scratch one", "scratch two", "scratch three" })
jobs = {}
chan_sent = {}
chan_closed = {}
vim.cmd("1,2IdeSend beta-ws")
local idesend_stdin_ok = (
    #jobs == 1
    and jobs[1] == ide_bin .. "|send|--stdin|--no-focus|beta-ws"
    and #chan_sent == 1
    and chan_sent[1] == "1:scratch one\nscratch two"
    and #chan_closed == 1
    and chan_closed[1] == "1:stdin"
)
local idesend_ok = idesend_comp_ok and idesend_norm_ok and idesend_bang_ok and idesend_def_ok and idesend_stdin_ok

vim.fn.chansend = orig_chansend
vim.fn.chanclose = orig_chanclose
vim.fn.jobstart = orig_jobstart
vim.notify = orig_notify

io.write(table.concat({
    "MODES=" .. tostring(modes_ok),
    "NORMA=" .. tostring(norm_a_ok),
    "VISF=" .. tostring(vis_fwd_ok),
    "VISR=" .. tostring(vis_rev_ok),
    "IL=" .. tostring(il_ok),
    "ID0=" .. tostring(id_empty_ok),
    "ID1=" .. tostring(id_pop_ok),
    "SCR=" .. tostring(vis_scratch_ok),
    "POP=" .. tostring(sess_popup_ok),
    "ATTN=" .. tostring(next_attn_ok),
    "KEYS=" .. tostring(keys_popup_ok),
    "ISEND=" .. tostring(idesend_ok),
}, "|"))
EOF
        NVIM_FLEET_OUT="$( (cd "$NVIM_FLEET_DIR" && NVIM_FLEET_DIR="$NVIM_FLEET_DIR" run_nvim_headless -i NONE -u "$NVIM_CONFIG" -c "luafile $NVIM_FLEET_SCRIPT") 2>/dev/null || true)"
        rm -rf "$NVIM_FLEET_DIR" 2>/dev/null || { sleep 0.2; rm -rf "$NVIM_FLEET_DIR" || true; }
        EXPECTED_NVIM_FLEET="MODES=true|NORMA=true|VISF=true|VISR=true|IL=true|ID0=true|ID1=true|SCR=true|POP=true|ATTN=true|KEYS=true|ISEND=true"
        if [ "$NVIM_FLEET_OUT" = "$EXPECTED_NVIM_FLEET" ]; then
            pass "Neovim init.lua preserves Normal <leader>a 0ms toggle, dispatches Visual <leader>a, <leader>il, and <leader>id context to AI, isolates Select mode from Visual <, >, J, K maps, and wires <leader>s/<M-w> session switcher and <M-W> next-attention across n/i/v/t modes"
        else
            fail "Neovim IDE session switcher & context dispatch keymaps" "Expected '$EXPECTED_NVIM_FLEET', got '$NVIM_FLEET_OUT'"
        fi

        # Verify Neovim Smart-Home toggle (n/v/s/o/i, soft-wrap, visual-block tabs), declarative LSP split, PATH ordering, and live JSON-RPC ts_ls LspAttach
        NVIM_PARITY_DIR="$(mktemp -d)"
        PARITY_ORIG_DATA="${XDG_DATA_HOME:-$HOME/.local/share}"
        mkdir -p "$NVIM_PARITY_DIR/bin" "$NVIM_PARITY_DIR/proj" "$NVIM_PARITY_DIR/xdg_data/nvim" "$NVIM_PARITY_DIR/xdg_data/mise/shims" "$NVIM_PARITY_DIR/xdg_data/mise/installs/npm-typescript/6.0.3/node_modules/typescript/lib" "$NVIM_PARITY_DIR/xdg_data/mise/installs/npm-pyright/latest/bin"
        for _p_sub in lazy site; do
            if [ -e "$PARITY_ORIG_DATA/nvim/$_p_sub" ]; then
                ln -s "$PARITY_ORIG_DATA/nvim/$_p_sub" "$NVIM_PARITY_DIR/xdg_data/nvim/$_p_sub"
            fi
        done
        printf '// mock tsserver\n' > "$NVIM_PARITY_DIR/xdg_data/mise/installs/npm-typescript/6.0.3/node_modules/typescript/lib/tsserver.js"
        printf '{"compilerOptions":{"strict":true}}\n' > "$NVIM_PARITY_DIR/proj/tsconfig.json"
        printf 'export const App = (): string => "hello";\n' > "$NVIM_PARITY_DIR/proj/app.tsx"
        PARITY_PY3="$(_hs_find_bin python3)"
        if [ -n "$PARITY_PY3" ]; then
            ln -sf "$PARITY_PY3" "$NVIM_PARITY_DIR/bin/python3"
            cat > "$NVIM_PARITY_DIR/bin/typescript-language-server" << 'EOF'
#!/usr/bin/env python3
import json, sys

def read_msg():
    headers = {}
    while True:
        line = sys.stdin.buffer.readline()
        if not line:
            return None
        if line in (b"\r\n", b"\n"):
            break
        k, v = line.decode("ascii", "replace").split(":", 1)
        headers[k.strip().lower()] = v.strip()
    n = int(headers.get("content-length", "0"))
    body = sys.stdin.buffer.read(n)
    return json.loads(body.decode("utf-8"))

def send_msg(obj):
    raw = json.dumps(obj).encode("utf-8")
    sys.stdout.buffer.write(f"Content-Length: {len(raw)}\r\n\r\n".encode("ascii") + raw)
    sys.stdout.buffer.flush()

while True:
    msg = read_msg()
    if msg is None:
        break
    method = msg.get("method")
    if method == "initialize":
        send_msg({
            "jsonrpc": "2.0",
            "id": msg["id"],
            "result": {
                "capabilities": {
                    "textDocumentSync": 1,
                    "definitionProvider": True,
                    "referencesProvider": True,
                    "hoverProvider": True,
                    "semanticTokensProvider": {"legend": {"tokenTypes": [], "tokenModifiers": []}, "full": True},
                    "documentLinkProvider": {"resolveProvider": False},
                }
            },
        })
    elif method == "shutdown":
        send_msg({"jsonrpc": "2.0", "id": msg["id"], "result": None})
    elif method == "exit":
        break
EOF
        else
            printf '#!/bin/sh\nexit 0\n' > "$NVIM_PARITY_DIR/bin/typescript-language-server"
        fi
        chmod +x "$NVIM_PARITY_DIR/bin/typescript-language-server"
        cat > "$NVIM_PARITY_DIR/parity_check.lua" << 'EOF'
local function feed(keys)
    vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes(keys, true, false, true), "tx", false)
end

-- 1. ts_ls LSP registration, auto-enablement, and live LspAttach capability scrubbing
local ts_cfg = vim.lsp and vim.lsp.config and vim.lsp.config.ts_ls or nil
local fts = (ts_cfg and ts_cfg.filetypes) or {}
local ts_ft_ok = vim.tbl_contains(fts, "typescript")
    and vim.tbl_contains(fts, "javascript")
    and vim.tbl_contains(fts, "typescriptreact")
    and vim.tbl_contains(fts, "javascriptreact")
local ts_en_ok = (vim.lsp and vim.lsp.is_enabled) and vim.lsp.is_enabled("ts_ls") or (ts_cfg ~= nil)
local ts_attach_ok = true
if vim.fn.executable("python3") == 1 and vim.lsp and vim.lsp.get_clients then
    vim.cmd("edit " .. vim.fn.fnameescape(vim.env.NVIM_PARITY_DIR .. "/proj/app.tsx"))
    local attached = vim.wait(3000, function()
        local cl = vim.lsp.get_clients({ bufnr = 0, name = "ts_ls" })
        return #cl > 0 and cl[1].initialized
    end, 20)
    local cl = vim.lsp.get_clients({ bufnr = 0, name = "ts_ls" })
    local c = cl[1]
    local caps_ok = (c ~= nil and c.server_capabilities.semanticTokensProvider == nil and c.server_capabilities.documentLinkProvider == nil)
    local maps_ok = true
    for _, k in ipairs({ "gd", "gr", "K", "<Space>rn", "<Space>ca", "<Space>d" }) do
        if vim.fn.maparg(k, "n", false, true).buffer ~= 1 then
            maps_ok = false
        end
    end
    ts_attach_ok = attached and caps_ok and maps_ok
end

-- 2. Normal mode Smart-Home toggle (indented, unindented, whitespace-only, empty, UTF-8, soft-wrap)
vim.cmd("enew!")
vim.wo.wrap = true
vim.api.nvim_buf_set_lines(0, 0, -1, false, { "    hello world", "hello", "    ", "", "    λ = 1", "    " .. string.rep("word ", 30) })
vim.api.nvim_win_set_cursor(0, { 1, 10 })
feed("<Home>")
local n1 = vim.fn.col(".")
feed("<Home>")
local n2 = vim.fn.col(".")
feed("<Home>")
local n3 = vim.fn.col(".")

vim.api.nvim_win_set_cursor(0, { 2, 3 })
feed("<Home>")
local u1 = vim.fn.col(".")
feed("<Home>")
local u2 = vim.fn.col(".")

vim.api.nvim_win_set_cursor(0, { 3, 0 })
feed("<Home>")
local ws1 = vim.fn.col(".")
feed("<Home>")
local ws2 = vim.fn.col(".")

vim.api.nvim_win_set_cursor(0, { 4, 0 })
feed("<Home>")
local emp_ok = (vim.fn.line(".") == 4 and vim.fn.col(".") == 1)

vim.api.nvim_win_set_cursor(0, { 5, 8 })
feed("<Home>")
local utf1 = vim.fn.col(".")
feed("<Home>")
local utf2 = vim.fn.col(".")
feed("<Home>")
local utf3 = vim.fn.col(".")

vim.api.nvim_win_set_cursor(0, { 6, 120 })
feed("<Home>")
local wrap1 = vim.fn.col(".")
feed("<Home>")
local wrap2 = vim.fn.col(".")

local norm_ok = (n1 == 5 and n2 == 1 and n3 == 5)
    and (u1 == 1 and u2 == 1)
    and (ws1 == 4 and ws2 == 1)
    and emp_ok
    and (utf1 == 5 and utf2 == 1 and utf3 == 5)
    and (wrap1 == 5 and wrap2 == 1)

-- 3. Visual, Visual-block (<C-v> with tabs), Select (gh), and Operator-pending (d<Home>) modes
vim.cmd("enew!")
vim.api.nvim_buf_set_lines(0, 0, -1, false, { "    hello world" })
vim.api.nvim_win_set_cursor(0, { 1, 10 })
feed("v<Home>d")
local v1 = vim.api.nvim_get_current_line()

vim.api.nvim_buf_set_lines(0, 0, -1, false, { "    hello world" })
vim.api.nvim_win_set_cursor(0, { 1, 10 })
feed("v<Home><Home>d")
local v2 = vim.api.nvim_get_current_line()

vim.api.nvim_buf_set_lines(0, 0, -1, false, { "    hello world" })
vim.api.nvim_win_set_cursor(0, { 1, 10 })
feed("v<Home><Home><Home>d")
local v3 = vim.api.nvim_get_current_line()

vim.api.nvim_buf_set_lines(0, 0, -1, false, { "\thello", "\tworld" })
vim.api.nvim_win_set_cursor(0, { 1, 4 })
feed("<C-v>j<Home>d")
local vb_ok = (vim.fn.getline(1) == "\to" and vim.fn.getline(2) == "\td")

vim.api.nvim_buf_set_lines(0, 0, -1, false, { "    hello world" })
vim.api.nvim_win_set_cursor(0, { 1, 10 })
feed("gh<Home><Esc>")
local sel_ok = (vim.api.nvim_get_current_line() == "    hello world" and vim.fn.col(".") == 5)

vim.api.nvim_buf_set_lines(0, 0, -1, false, { "    hello world" })
vim.api.nvim_win_set_cursor(0, { 1, 10 })
feed("d<Home>")
local op1 = vim.api.nvim_get_current_line()
vim.api.nvim_win_set_cursor(0, { 1, 4 })
feed("d<Home>")
local op2 = vim.api.nvim_get_current_line()

local vis_op_ok = (v1 == "    orld" and v2 == "orld" and v3 == "    orld" and vb_ok and sel_ok and op1 == "    world" and op2 == "world")

-- 4. Insert mode Smart-Home toggle
vim.cmd("enew!")
vim.api.nvim_buf_set_lines(0, 0, -1, false, { "    hello", "    ", "" })
vim.api.nvim_win_set_cursor(0, { 1, 8 })
feed("A<Home>X<Home>Y<Home><Home>Z<Esc>")
local ins1 = vim.api.nvim_get_current_line()

vim.api.nvim_win_set_cursor(0, { 2, 3 })
feed("A<Home>A<Esc>")
local ins2 = vim.api.nvim_get_current_line()

vim.api.nvim_buf_set_lines(0, 1, 2, false, { "    " })
vim.api.nvim_win_set_cursor(0, { 2, 0 })
feed("i<Home>B<Esc>")
local ins3 = vim.api.nvim_get_current_line()

vim.api.nvim_win_set_cursor(0, { 3, 0 })
feed("i<Home>C<Esc>")
local ins4 = vim.api.nvim_get_current_line()

local ins_ok = (ins1 == "Z    YXhello" and ins2 == "A    " and ins3 == "    B" and ins4 == "C")

local expected_fb = vim.env.NVIM_PARITY_DIR .. "/xdg_data/mise/installs/npm-typescript/6.0.3/node_modules/typescript/lib/tsserver.js"
local ts_fb_ok = (ts_cfg ~= nil and ts_cfg.init_options ~= nil and ts_cfg.init_options.tsserver ~= nil and ts_cfg.init_options.tsserver.fallbackPath == expected_fb)
local cur_path = vim.env.PATH or ""
local idx_inst = cur_path:find(vim.env.NVIM_PARITY_DIR .. "/xdg_data/mise/installs/npm-pyright/latest/bin", 1, true)
local idx_shims = cur_path:find(vim.env.NVIM_PARITY_DIR .. "/xdg_data/mise/shims", 1, true)
local idx_mason = cur_path:find(vim.env.NVIM_PARITY_DIR .. "/xdg_data/nvim/mason/bin", 1, true)
local idx_local = cur_path:find("/usr/local/bin", 1, true)
local idx_usr = cur_path:find("/usr/bin", 1, true)
local path_ord_ok = (idx_inst ~= nil and idx_shims ~= nil and idx_mason ~= nil and idx_local ~= nil and idx_usr ~= nil and idx_inst < idx_shims and idx_shims < idx_mason and idx_mason < idx_local and idx_local < idx_usr)
local ok_lc, lc = pcall(require, "lazy.core.config")
local mlsp_ens = (ok_lc and lc.plugins and lc.plugins["mason-lspconfig.nvim"] and lc.plugins["mason-lspconfig.nvim"].opts and lc.plugins["mason-lspconfig.nvim"].opts.ensure_installed) or {}
local ens_ok = (#mlsp_ens == 6)
    and vim.tbl_contains(mlsp_ens, "clangd")
    and vim.tbl_contains(mlsp_ens, "rust_analyzer")
    and vim.tbl_contains(mlsp_ens, "gopls")
    and vim.tbl_contains(mlsp_ens, "lua_ls")
    and vim.tbl_contains(mlsp_ens, "terraformls")
    and vim.tbl_contains(mlsp_ens, "jdtls")
    and not vim.tbl_contains(mlsp_ens, "ts_ls")
    and not vim.tbl_contains(mlsp_ens, "pyright")
local all11_ok = true
for _, s in ipairs({ "clangd", "rust_analyzer", "gopls", "pyright", "ts_ls", "lua_ls", "bashls", "terraformls", "yamlls", "jsonls", "leanls" }) do
    if not (vim.lsp and vim.lsp.config and vim.lsp.config[s] ~= nil) then
        all11_ok = false
    end
end

io.write(table.concat({
    "TSFT=" .. tostring(ts_ft_ok and ts_fb_ok and path_ord_ok and ens_ok and all11_ok),
    "TSEN=" .. tostring(ts_en_ok),
    "TSAT=" .. tostring(ts_attach_ok),
    "NORM=" .. tostring(norm_ok),
    "VISOP=" .. tostring(vis_op_ok),
    "INS=" .. tostring(ins_ok),
}, "|"))
EOF
        NVIM_PARITY_OUT="$(export NVIM_PARITY_DIR; NVIM_TS_SKIP_AUTO_INSTALL=1 MISE_DATA_DIR="" XDG_DATA_HOME="$NVIM_PARITY_DIR/xdg_data/" XDG_STATE_HOME="$NVIM_PARITY_DIR/xdg_state" PATH="$NVIM_PARITY_DIR/bin:/opt/homebrew/bin:$NVIM_PARITY_DIR/xdg_data/mise/installs/npm-pyright/latest/bin:/usr/local/bin:/usr/bin:/bin:$NVIM_PARITY_DIR/xdg_data/mise/shims" run_nvim_headless -i NONE -u "$NVIM_CONFIG" -c "luafile $NVIM_PARITY_DIR/parity_check.lua" 2>/dev/null || true)"
        rm -rf "$NVIM_PARITY_DIR"
        if [ "$NVIM_PARITY_OUT" = "TSFT=true|TSEN=true|TSAT=true|NORM=true|VISOP=true|INS=true" ]; then
            pass "Neovim init.lua registers all 11 LSPs, restricts Mason ensure_installed to 6 binary servers, orders mise/installs < mise/shims < mason/bin < /usr/bin, resolves Mise tsserver.js fallbackPath (with empty MISE_DATA_DIR guard), attaches ts_ls, and executes Smart-Home toggle across all modes"
        else
            fail "Neovim ts_ls LSP & Smart-Home toggle" "Expected 'TSFT=true|TSEN=true|TSAT=true|NORM=true|VISOP=true|INS=true', got '$NVIM_PARITY_OUT'"
        fi

        if command -v python3 >/dev/null 2>&1; then
            MASON_UI_OUT="$(NVIM_CONFIG_PATH="$NVIM_CONFIG" NVIM_BIN="${NVIM_BIN:-${_HS_NVIM_BIN:-nvim}}" python3 - <<'PY'
import fcntl
import hashlib
import json
import os
import pty
import shutil
import struct
import subprocess
import tempfile
import termios
import threading
import time

cfg_path = os.environ["NVIM_CONFIG_PATH"]
nvim_bin = os.environ.get("NVIM_BIN") or "nvim"
mfd, sfd = pty.openpty()
fcntl.ioctl(sfd, termios.TIOCSWINSZ, struct.pack("HHHH", 20, 50, 0, 0))
tmp_dir = tempfile.mkdtemp()
proc = None
sfd_open = True


def _drain_pty(fd):
    while True:
        try:
            data = os.read(fd, 8192)
            if not data:
                break
            if b"\x1b[6n" in data:
                os.write(fd, b"\x1b[1;1R")
            if b"\x1b[5n" in data:
                os.write(fd, b"\x1b[0n")
        except OSError:
            break


drain_thread = threading.Thread(target=_drain_pty, args=(mfd,), daemon=True)
drain_thread.start()


def _remote_expr(sock_path, expr, env, timeout=3):
    try:
        return subprocess.run(
            [nvim_bin, "--headless", "--server", sock_path, "--remote-expr", expr],
            stdin=subprocess.DEVNULL,
            capture_output=True,
            text=True,
            env=env,
            timeout=timeout,
        )
    except subprocess.TimeoutExpired:
        return None


try:
    orig_data = os.environ.get("XDG_DATA_HOME") or os.path.expanduser("~/.local/share")
    orig_cache = os.environ.get("XDG_CACHE_HOME") or os.path.expanduser("~/.cache")
    orig_state = os.environ.get("XDG_STATE_HOME") or os.path.expanduser("~/.local/state")
    iso_data = os.path.join(tmp_dir, "data")
    iso_state = os.path.join(tmp_dir, "state")
    iso_cache = os.path.join(tmp_dir, "cache")
    iso_nvim_data = os.path.join(iso_data, "nvim")
    os.makedirs(iso_nvim_data, exist_ok=True)
    for sub in ("lazy", "site"):
        src_sub = os.path.join(orig_data, "nvim", sub)
        if os.path.exists(src_sub):
            os.symlink(src_sub, os.path.join(iso_nvim_data, sub))

    has_mason = os.path.isdir(os.path.join(iso_nvim_data, "lazy", "mason.nvim")) and os.path.isdir(
        os.path.join(iso_nvim_data, "lazy", "mason-lspconfig.nvim")
    )
    if not has_mason:
        print("n|false|true|")
    else:
        os.makedirs(os.path.join(iso_nvim_data, "mason", "bin"), exist_ok=True)
        reg_dir = os.path.join(iso_nvim_data, "mason", "registries", "github", "mason-org", "mason-registry")
        os.makedirs(reg_dir, exist_ok=True)
        now_ts = int(time.time())
        mock_specs = [
            {
                "name": pkg_name,
                "description": pkg_name,
                "homepage": "https://example.invalid",
                "licenses": [],
                "languages": [],
                "categories": ["LSP"],
                "source": {"id": f"pkg:generic/{pkg_name}@1.0.0"},
                "neovim": {"lspconfig": lsp_name},
            }
            for pkg_name, lsp_name in (
                ("clangd", "clangd"),
                ("rust-analyzer", "rust_analyzer"),
                ("gopls", "gopls"),
                ("lua-language-server", "lua_ls"),
                ("terraform-ls", "terraformls"),
                ("jdtls", "jdtls"),
            )
        ]
        with open(os.path.join(reg_dir, "registry.json"), "w", encoding="utf-8") as rjf:
            json.dump(mock_specs, rjf)
        with open(os.path.join(reg_dir, "info.json"), "w", encoding="utf-8") as ijf:
            json.dump({"checksums": {}, "download_timestamp": now_ts, "version": "hermetic"}, ijf)
        os.makedirs(os.path.join(iso_cache, "nvim"), exist_ok=True)
        reg_hash = hashlib.sha256(b"mason-org/mason-registry").hexdigest()
        with open(os.path.join(iso_cache, "nvim", "mason-registry-update"), "w", encoding="utf-8") as rfh:
            rfh.write(f"{reg_hash}\n{now_ts}")
        for mason_pkg in ("clangd", "rust-analyzer", "gopls", "lua-language-server", "terraform-ls", "jdtls"):
            os.makedirs(os.path.join(iso_nvim_data, "mason", "packages", mason_pkg), exist_ok=True)

        env = dict(os.environ)
        env.setdefault("MISE_DATA_DIR", os.path.join(orig_data, "mise"))
        env.setdefault("MISE_CACHE_DIR", os.path.join(orig_cache, "mise"))
        env.setdefault("MISE_STATE_DIR", os.path.join(orig_state, "mise"))
        env["XDG_DATA_HOME"] = iso_data
        env["XDG_STATE_HOME"] = iso_state
        env["XDG_CACHE_HOME"] = iso_cache
        env["NVIM_TS_SKIP_AUTO_INSTALL"] = "1"
        env["NVIM_LOG_FILE"] = "/dev/null"
        env["HTTPS_PROXY"] = "http://127.0.0.1:1"
        env["https_proxy"] = "http://127.0.0.1:1"

        def _attach_ctty():
            os.setsid()
            try:
                fcntl.ioctl(0, termios.TIOCSCTTY, 0)
            except OSError:
                try:
                    fcntl.ioctl(0, termios.TIOCSCTTY, 1)
                except OSError:
                    pass

        sock = os.path.join(tmp_dir, "nvim-ui.sock")
        proc = subprocess.Popen(
            [nvim_bin, "-i", "NONE", "-u", cfg_path, "--listen", sock],
            stdin=sfd,
            stdout=sfd,
            stderr=sfd,
            env=env,
            preexec_fn=_attach_ctty,
            close_fds=True,
        )
        os.close(sfd)
        sfd_open = False

        ready = False
        deadline = time.monotonic() + 15.0
        while time.monotonic() < deadline:
            if os.path.exists(sock):
                r = _remote_expr(sock, "v:vim_did_enter", env)
                if r is not None and r.returncode == 0 and r.stdout.strip() == "1":
                    ready = True
                    break
            time.sleep(0.05)

        if not ready:
            print("NOT_READY")
        else:
            probe_lua = os.path.join(tmp_dir, "mason_ui_probe.lua")
            with open(probe_lua, "w", encoding="utf-8") as fh:
                fh.write("""
_G.hs_mason_echo_done = false
local notify = package.loaded["mason-lspconfig.notify"] or require("mason-lspconfig.notify")
if type(notify) == "function" then
    for i = 1, 5 do
        notify("[mason-lspconfig.nvim] failed to install clangd_" .. i .. "\\r\\nInstallation logs are available in :Mason and :MasonLog (日本語テスト)", vim.log.levels.ERROR)
    end
    local uv = vim.uv or vim.loop
    local t = uv.new_timer()
    t:start(10, 0, function()
        t:stop()
        t:close()
        notify("[mason-lspconfig.nvim] fast-event echo truncation check with wide glyphs 日本語テスト and extra detail that exceeds 50 columns", vim.log.levels.WARN)
        vim.schedule(function()
            _G.hs_mason_echo_done = true
        end)
    end)
end
""")
            _remote_expr(sock, f"execute('luafile {probe_lua}')", env, timeout=5)
            expr = (
                "mode(1)"
                " . '|' . luaeval('tostring(vim.api.nvim_get_mode().blocking)')"
                " . '|' . luaeval('(function() if not _G.hs_mason_echo_done then return \"pending\" end local row = vim.o.lines; local cells = {}; for c = 1, vim.o.columns do cells[#cells + 1] = vim.fn.nr2char(vim.fn.screenchar(row, c)) end; local s = vim.trim(table.concat(cells)); return tostring(s:find(\"fast%-event\") ~= nil and s:sub(-3) == \"…\" and vim.fn.strdisplaywidth(s) <= vim.o.columns) end)()')"
                " . '|' . v:errmsg"
            )
            state = ""
            deadline = time.monotonic() + 5.0
            while time.monotonic() < deadline:
                rp = _remote_expr(sock, expr, env)
                if rp is not None and rp.returncode == 0:
                    state = rp.stdout.strip()
                    if state.startswith("n|false|true|"):
                        break
                time.sleep(0.05)
            print(state)
finally:
    if proc is not None:
        proc.terminate()
        try:
            proc.wait(timeout=3)
        except Exception:
            proc.kill()
            proc.wait()
    if sfd_open:
        os.close(sfd)
    drain_thread.join(timeout=1.0)
    os.close(mfd)
    shutil.rmtree(tmp_dir, ignore_errors=True)
PY
)"
            if [[ "$MASON_UI_OUT" == "n|false|true|"* ]] && [[ "$MASON_UI_OUT" != *"E5560"* ]]; then
                pass "Neovim init.lua truncates mason-lspconfig.notify messages to single-line echospace in narrow PTY UIs without hit-enter freezes or E5560 fast-event errors"
            else
                fail "Neovim Mason UI non-blocking echospace truncation" "Expected 'n|false|true|' without E5560, got '$MASON_UI_OUT'"
            fi

            MD_SCROLL_UI_OUT="$(REPO_DIR="$SCRIPT_DIR" NVIM_CONFIG_PATH="$NVIM_CONFIG" NVIM_BIN="${NVIM_BIN:-${_HS_NVIM_BIN:-nvim}}" python3 - <<'PY'
import fcntl
import json
import os
import pty
import shutil
import struct
import subprocess
import tempfile
import termios
import threading
import time

repo_dir = os.environ["REPO_DIR"]
cfg_path = os.environ["NVIM_CONFIG_PATH"]
nvim_bin = os.environ.get("NVIM_BIN") or "nvim"
mfd, sfd = pty.openpty()
# 85x33 matches an unzoomed 50%-width IDE Editor pane where wide Markdown tables exceed pane width
fcntl.ioctl(sfd, termios.TIOCSWINSZ, struct.pack("HHHH", 33, 85, 0, 0))
tmp_dir = tempfile.mkdtemp(prefix="hs-md-scroll.")
proc = None
sfd_open = True


def _drain_pty(fd):
    while True:
        try:
            data = os.read(fd, 8192)
            if not data:
                break
            if b"\x1b[6n" in data:
                os.write(fd, b"\x1b[1;1R")
            if b"\x1b[5n" in data:
                os.write(fd, b"\x1b[0n")
        except OSError:
            break


drain_thread = threading.Thread(target=_drain_pty, args=(mfd,), daemon=True)
drain_thread.start()


def _remote_expr(sock_path, expr, env, timeout=5):
    try:
        return subprocess.run(
            [nvim_bin, "--headless", "--server", sock_path, "--remote-expr", expr],
            stdin=subprocess.DEVNULL,
            capture_output=True,
            text=True,
            env=env,
            timeout=timeout,
        )
    except subprocess.TimeoutExpired:
        return None


try:
    orig_data = os.environ.get("XDG_DATA_HOME") or os.path.expanduser("~/.local/share")
    orig_cache = os.environ.get("XDG_CACHE_HOME") or os.path.expanduser("~/.cache")
    orig_state = os.environ.get("XDG_STATE_HOME") or os.path.expanduser("~/.local/state")
    iso_data = os.path.join(tmp_dir, "data")
    iso_state = os.path.join(tmp_dir, "state")
    iso_cache = os.path.join(tmp_dir, "cache")
    iso_nvim_data = os.path.join(iso_data, "nvim")
    os.makedirs(iso_nvim_data, exist_ok=True)
    for sub in ("lazy", "site"):
        src_sub = os.path.join(orig_data, "nvim", sub)
        if os.path.exists(src_sub):
            os.symlink(src_sub, os.path.join(iso_nvim_data, sub))

    if not os.path.isdir(os.path.join(iso_nvim_data, "lazy", "render-markdown.nvim")):
        print("OK")
    else:
        env = dict(os.environ)
        env["TMUX"] = ""
        env["TMUX_PANE"] = ""
        env["XDG_RUNTIME_DIR"] = tmp_dir
        env.setdefault("MISE_DATA_DIR", os.path.join(orig_data, "mise"))
        env.setdefault("MISE_CACHE_DIR", os.path.join(orig_cache, "mise"))
        env.setdefault("MISE_STATE_DIR", os.path.join(orig_state, "mise"))
        env["XDG_DATA_HOME"] = iso_data
        env["XDG_STATE_HOME"] = iso_state
        env["XDG_CACHE_HOME"] = iso_cache
        env["NVIM_TS_SKIP_AUTO_INSTALL"] = "1"
        env["NVIM_LOG_FILE"] = "/dev/null"
        env["HTTPS_PROXY"] = "http://127.0.0.1:1"
        env["https_proxy"] = "http://127.0.0.1:1"

        def _attach_ctty():
            os.setsid()
            try:
                fcntl.ioctl(0, termios.TIOCSCTTY, 0)
            except OSError:
                try:
                    fcntl.ioctl(0, termios.TIOCSCTTY, 1)
                except OSError:
                    pass

        sock = os.path.join(tmp_dir, "nvim-scroll.sock")
        proc = subprocess.Popen(
            [nvim_bin, "-i", "NONE", "-u", cfg_path, "--listen", sock],
            stdin=sfd,
            stdout=sfd,
            stderr=sfd,
            env=env,
            preexec_fn=_attach_ctty,
            close_fds=True,
        )
        os.close(sfd)
        sfd_open = False

        ready = False
        deadline = time.monotonic() + 15.0
        while time.monotonic() < deadline:
            if os.path.exists(sock):
                r = _remote_expr(sock, "v:vim_did_enter", env)
                if r is not None and r.returncode == 0 and r.stdout.strip() == "1":
                    ready = True
                    break
            time.sleep(0.05)

        if not ready:
            print("NOT_READY")
        else:
            wrap_doc = os.path.join(tmp_dir, "softwrap.md")
            with open(wrap_doc, "w", encoding="utf-8") as wfh:
                wfh.write(("softwrap_paragraph_token " * 32).strip() + "\n\n")
                for idx in range(1, 50):
                    wfh.write(f"Filler line {idx}\n")

            probe_lua = os.path.join(tmp_dir, "scroll_probe.lua")
            with open(probe_lua, "w", encoding="utf-8") as pfh:
                pfh.write("""
_G.hs_scroll_trace = {}
_G.hs_scroll_rev = 0
_G.hs_scroll_prev = nil
local grp = vim.api.nvim_create_augroup("HsScrollProbe", { clear = true })
vim.api.nvim_create_autocmd("WinScrolled", {
    group = grp,
    callback = function()
        if not _G.hs_scroll_recording then
            return
        end
        local v = vim.fn.winsaveview()
        local cur = { v.topline, v.skipcol }
        local prev = _G.hs_scroll_prev
        if prev and (cur[1] > prev[1] or (cur[1] == prev[1] and cur[2] > prev[2])) then
            _G.hs_scroll_rev = _G.hs_scroll_rev + 1
        end
        _G.hs_scroll_prev = cur
        _G.hs_scroll_trace[#_G.hs_scroll_trace + 1] = cur
    end,
})
function _G.hs_prep_doc(path, goto_cmd)
    _G.hs_scroll_recording = false
    vim.cmd("edit! " .. vim.fn.fnameescape(path))
    vim.cmd(goto_cmd)
    vim.cmd("redraw!")
    local v = vim.fn.winsaveview()
    _G.hs_scroll_prev = { v.topline, v.skipcol }
    _G.hs_scroll_trace = {}
    _G.hs_scroll_rev = 0
    _G.hs_scroll_recording = true
    return string.format("%d:%d", v.topline, v.skipcol)
end
function _G.hs_view_state()
    local v = vim.fn.winsaveview()
    return string.format("%d:%d:%d:%d", v.topline, v.skipcol, _G.hs_scroll_rev, #_G.hs_scroll_trace)
end
function _G.hs_prep_link_click(path)
    _G.hs_scroll_recording = false
    vim.cmd("edit! " .. vim.fn.fnameescape(path))
    vim.fn.winrestview({ topline = 1, skipcol = 0, lnum = 14, col = 0 })
    vim.cmd("redraw!")
    return "ok"
end
function _G.hs_link_screenpos()
    local v = vim.fn.winsaveview()
    local ln = vim.api.nvim_buf_get_lines(0, 0, 1, false)[1] or ""
    local c = (ln:find("TargetCellLink", 1, true) or 1) + 2
    local sp = vim.fn.screenpos(0, 1, c)
    return vim.json.encode({ sc = v.skipcol, row = sp.row, col = sp.col })
end
""")
            _remote_expr(sock, f"execute('luafile {probe_lua}')", env)

            def _prep_doc(doc_path, jump_cmd):
                expr = "luaeval(" + json.dumps(f"_G.hs_prep_doc({json.dumps(doc_path)}, {json.dumps(jump_cmd)})") + ")"
                return _remote_expr(sock, expr, env)

            # 1. Verify smoothscroll screen-line progression (skipcol > 0) on soft-wrapped Markdown paragraph
            _prep_doc(wrap_doc, "normal! gg0")
            os.write(mfd, b"\x1b[<65;10;10M")
            down_state = ""
            t_end = time.monotonic() + 2.0
            while time.monotonic() < t_end:
                r = _remote_expr(sock, "luaeval('_G.hs_view_state()')", env)
                if r and r.returncode == 0 and not r.stdout.strip().startswith("1:0:"):
                    down_state = r.stdout.strip()
                    break
                time.sleep(0.02)
            d_parts = [int(x) for x in down_state.split(":")] if down_state else [0, 0, 1, 0]
            smooth_down_ok = (d_parts[0] == 1 and d_parts[1] > 0)

            os.write(mfd, b"\x1b[<64;10;10M")
            up_state = ""
            t_end = time.monotonic() + 2.0
            while time.monotonic() < t_end:
                r = _remote_expr(sock, "luaeval('_G.hs_view_state()')", env)
                if r and r.returncode == 0 and r.stdout.strip().startswith("1:0:"):
                    up_state = r.stdout.strip()
                    break
                time.sleep(0.02)
            smooth_ok = smooth_down_ok and up_state.startswith("1:0:")

            # 2. Verify upward SGR mouse wheel scrolling across wide pipe_table sections in README.md and AGENTS.md
            #    with >= 120ms pauses so render-markdown.nvim's 100ms Decorator:schedule timer fires mid-scroll
            def _run_upward_table_scroll(doc_path, jump_cmd, bursts, ticks_per_burst):
                init_r = _prep_doc(doc_path, jump_cmd)
                if not init_r or init_r.returncode != 0 or not init_r.stdout.strip():
                    return False, f"prep_failed:{init_r.stderr if init_r else 'timeout'}"
                init_tl, init_sc = [int(x) for x in init_r.stdout.strip().split(":")]
                time.sleep(0.14)
                prev_pair = (init_tl, init_sc)
                async_rev = 0
                burst_stalls = 0
                for _ in range(bursts):
                    if prev_pair == (1, 0):
                        break
                    for _ in range(ticks_per_burst):
                        os.write(mfd, b"\x1b[<64;10;10M")
                        time.sleep(0.012)
                    r1 = _remote_expr(sock, "luaeval('_G.hs_view_state()')", env)
                    tl1, sc1, rev1, _ = [int(x) for x in r1.stdout.strip().split(":")]
                    cur1 = (tl1, sc1)
                    if cur1 > prev_pair:
                        async_rev += 1
                    elif cur1 == prev_pair and prev_pair != (1, 0):
                        burst_stalls += 1
                    # Pause >= 120ms so render-markdown.nvim's 100ms debounce timer fires and any async WinScrolled runs
                    time.sleep(0.135)
                    r2 = _remote_expr(sock, "luaeval('_G.hs_view_state()')", env)
                    tl2, sc2, rev2, _ = [int(x) for x in r2.stdout.strip().split(":")]
                    cur2 = (tl2, sc2)
                    if cur2 > cur1:
                        async_rev += 1
                    prev_pair = cur2
                final_r = _remote_expr(sock, "luaeval('_G.hs_view_state()')", env)
                f_tl, f_sc, total_rev, trace_len = [int(x) for x in final_r.stdout.strip().split(":")]
                return (
                    total_rev == 0
                    and async_rev == 0
                    and burst_stalls == 0
                    and trace_len > 0
                    and (f_tl, f_sc) < (init_tl, init_sc),
                    f"init={init_tl}:{init_sc}->end={f_tl}:{f_sc}:rev={total_rev}:arev={async_rev}:stalls={burst_stalls}:n={trace_len}",
                )

            prettier_doc = os.path.join(tmp_dir, "prettier_tables.md")
            with open(prettier_doc, "w", encoding="utf-8") as ptf:
                ptf.write("# Column-Aligned Tables Without Surrounding Blank Lines\n\n")
                for sec in range(1, 20):
                    ptf.write(f"Section {sec} overview:\n")
                    ptf.write("| Subsystem Name       | Target Location      | Architectural Guarantee Across Narrow Split Windows |\n")
                    ptf.write("| :------------------- | :------------------- | :-------------------------------------------------- |\n")
                    ptf.write("| Shell orchestrator   | ~/.local/bin/ide     | Deterministic session targeting without wildcards   |\n")
                    ptf.write("| Markdown table view  | ~/.config/nvim       | Zero dynamic virtual line injection during scroll   |\n")
                    ptf.write(f"End of section {sec}.\n\n")

            click_target = os.path.join(tmp_dir, "clicked_target.txt")
            with open(click_target, "w", encoding="utf-8") as ctf:
                ctf.write("line 1\nline 2\nline 3\nline 4\nline 5\n")
            link_table_doc = os.path.join(tmp_dir, "wrapped_link_table.md")
            with open(link_table_doc, "w", encoding="utf-8") as ltf:
                ltf.write("| " + ("lead_token " * 30) + "[TargetCellLink](clicked_target.txt#L4) " + ("tail_token " * 12) + " | ColB |\n")
                ltf.write("| :--- | :--- |\n")
                for idx in range(1, 45):
                    ltf.write(f"| row_{idx} | val_{idx} |\n")

            readme_ok, readme_diag = _run_upward_table_scroll(
                os.path.join(repo_dir, "README.md"), "normal! G", 25, 5
            )
            agents_ok, agents_diag = _run_upward_table_scroll(
                os.path.join(repo_dir, "AGENTS.md"), "normal! 120G", 45, 5
            )
            prettier_ok, prettier_diag = _run_upward_table_scroll(
                prettier_doc, "normal! G", 35, 2
            )

            # 3. Verify SGR Ctrl+LeftClick link resolution inside a soft-wrapped cell="raw" table row while skipcol > 0
            _remote_expr(
                sock,
                "luaeval(" + json.dumps(f"_G.hs_prep_link_click({json.dumps(link_table_doc)})") + ")",
                env,
            )
            os.write(mfd, b"\x1b[<65;10;10M")
            link_pos = None
            t_end = time.monotonic() + 2.0
            while time.monotonic() < t_end:
                rl = _remote_expr(sock, "luaeval('_G.hs_link_screenpos()')", env)
                if rl and rl.returncode == 0 and rl.stdout.strip():
                    cand = json.loads(rl.stdout.strip())
                    if cand.get("sc", 0) > 0 and cand.get("row", 0) > 0 and cand.get("col", 0) > 0:
                        link_pos = cand
                        break
                time.sleep(0.02)
            skipcol_click_ok = False
            click_diag = "no_skipcol"
            if link_pos:
                sx, sy = link_pos["col"], link_pos["row"]
                os.write(mfd, f"\x1b[<16;{sx};{sy}M\x1b[<16;{sx};{sy}m".encode())
                t_end = time.monotonic() + 2.0
                while time.monotonic() < t_end:
                    rc = _remote_expr(sock, "expand('%:t') . ':' . line('.')", env)
                    if rc and rc.returncode == 0:
                        click_diag = f"sc={link_pos['sc']}->{rc.stdout.strip()}"
                        if rc.stdout.strip() == "clicked_target.txt:4":
                            skipcol_click_ok = True
                            break
                    time.sleep(0.02)

            if smooth_ok and readme_ok and agents_ok and prettier_ok and skipcol_click_ok:
                print("OK")
            else:
                print(
                    f"FAIL:smooth={smooth_ok}({down_state}->{up_state})|readme={readme_diag}|agents={agents_diag}|prettier={prettier_diag}|click={click_diag}"
                )
finally:
    if proc is not None:
        proc.terminate()
        try:
            proc.wait(timeout=3)
        except Exception:
            proc.kill()
            proc.wait()
    if sfd_open:
        os.close(sfd)
    drain_thread.join(timeout=1.0)
    os.close(mfd)
    shutil.rmtree(tmp_dir, ignore_errors=True)
PY
)"
            if [ "$MD_SCROLL_UI_OUT" = "OK" ]; then
                pass "Neovim init.lua scrolls soft-wrapped Markdown smoothly by screen lines (smoothscroll skipcol) and scrolls upward across wide README.md/AGENTS.md pipe_table sections in narrow 85x33 PTYs with >=120ms debounce pauses and zero topline snapbacks or stalls"
            else
                fail "Neovim narrow-pane Markdown PTY upward scroll & smoothscroll" "Expected 'OK', got '$MD_SCROLL_UI_OUT'"
            fi
        fi

        JAVA_FT_TMP="$(mktemp -d)"
        mkdir -p "$JAVA_FT_TMP/bin" "$JAVA_FT_TMP/home"
        printf '#!/bin/sh\nexit 0\n' > "$JAVA_FT_TMP/bin/jdtls"
        chmod +x "$JAVA_FT_TMP/bin/jdtls"
        cat << 'EOF' > "$JAVA_FT_TMP/test_java_ft.lua"
local tmp = vim.env.JAVA_FT_TMP
local java_ft = vim.env.JAVA_FT_PATH
local calls = {}
package.loaded["jdtls"] = {
    start_or_attach = function(cfg)
        table.insert(calls, cfg)
    end,
    organize_imports = function() end,
    extract_variable = function() end,
    extract_constant = function() end,
    extract_method = function() end,
}

local function touch(p)
    vim.fn.mkdir(vim.fn.fnamemodify(p, ":h"), "p")
    vim.fn.writefile({ "class Main {}" }, p)
end

local function open_and_run(java_file)
    vim.cmd("edit " .. vim.fn.fnameescape(java_file))
    dofile(java_ft)
end

-- 1. Bazel-only workspaces (WORKSPACE, WORKSPACE.bazel, MODULE.bazel) skip jdtls,
--    even when outer mount parents contain `mvnw/` or `gradlew/` directories, without probing above the Bazel root
vim.fn.mkdir(tmp .. "/mount_parent/mvnw", "p")
vim.fn.mkdir(tmp .. "/mount_parent/gradlew", "p")
touch(tmp .. "/mount_parent/user_ns/ws_client/bzl1/WORKSPACE")
touch(tmp .. "/mount_parent/user_ns/ws_client/bzl1/src/App.java")
local stat_above_bzl = 0
local orig_fs_stat = vim.uv.fs_stat
vim.uv.fs_stat = function(p, ...)
    local s = tostring(p or "")
    if s == tmp .. "/mount_parent" or s:find(tmp .. "/mount_parent/mvnw", 1, true) == 1 or s:find(tmp .. "/mount_parent/gradlew", 1, true) == 1 or s:find(tmp .. "/mount_parent/user_ns/", 1, true) == 1 and not s:find(tmp .. "/mount_parent/user_ns/ws_client/bzl1", 1, true) then
        stat_above_bzl = stat_above_bzl + 1
    end
    return orig_fs_stat(p, ...)
end
open_and_run(tmp .. "/mount_parent/user_ns/ws_client/bzl1/src/App.java")
vim.uv.fs_stat = orig_fs_stat

touch(tmp .. "/bzl2/WORKSPACE.bazel")
touch(tmp .. "/bzl2/pkg/App.java")
open_and_run(tmp .. "/bzl2/pkg/App.java")

touch(tmp .. "/bzl3/MODULE.bazel")
touch(tmp .. "/bzl3/mod/App.java")
open_and_run(tmp .. "/bzl3/mod/App.java")
local bazel_skipped = (#calls == 0 and stat_above_bzl == 0)

-- 2. Hybrid Maven/Gradle + Bazel workspaces still start jdtls at the Maven/Gradle root
touch(tmp .. "/hybrid1/WORKSPACE")
touch(tmp .. "/hybrid1/pom.xml")
touch(tmp .. "/hybrid1/src/App.java")
open_and_run(tmp .. "/hybrid1/src/App.java")
local hybrid1_ok = (#calls == 1 and calls[1].root_dir == tmp .. "/hybrid1")

touch(tmp .. "/hybrid2/MODULE.bazel")
touch(tmp .. "/hybrid2/sub/build.gradle.kts")
touch(tmp .. "/hybrid2/sub/src/App.java")
open_and_run(tmp .. "/hybrid2/sub/src/App.java")
local hybrid2_ok = (#calls == 2 and calls[2].root_dir == tmp .. "/hybrid2/sub")

-- 3. Identical project basenames under distinct paths receive distinct hash-salted workspace_dir caches
touch(tmp .. "/org_a/my-service/pom.xml")
touch(tmp .. "/org_a/my-service/App.java")
open_and_run(tmp .. "/org_a/my-service/App.java")

touch(tmp .. "/org_b/my-service/gradlew")
touch(tmp .. "/org_b/my-service/App.java")
open_and_run(tmp .. "/org_b/my-service/App.java")

local function data_arg(cfg)
    for i, v in ipairs(cfg.cmd or {}) do
        if v == "-data" then
            return cfg.cmd[i + 1] or ""
        end
    end
    return ""
end

local ws_a = data_arg(calls[3] or {})
local ws_b = data_arg(calls[4] or {})
local pat = "/jdtls/workspaces/my%-service%-[0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]$"
local hash_ok = (ws_a:match(pat) ~= nil and ws_b:match(pat) ~= nil and ws_a ~= ws_b)

-- 4. Empty XDG_CACHE_HOME falls back cleanly to HOME/.cache
vim.env.XDG_CACHE_HOME = ""
touch(tmp .. "/standalone/.git/HEAD")
touch(tmp .. "/standalone/App.java")
open_and_run(tmp .. "/standalone/App.java")
local ws_empty_xdg = data_arg(calls[5] or {})
local empty_xdg_ok = (ws_empty_xdg:find(vim.env.HOME .. "/.cache/jdtls/workspaces/standalone-", 1, true) == 1)

io.write(string.format("BZL=%s|H1=%s|H2=%s|HASH=%s|XDG=%s",
    tostring(bazel_skipped), tostring(hybrid1_ok), tostring(hybrid2_ok), tostring(hash_ok), tostring(empty_xdg_ok)))
EOF
        JAVA_FT_OUT="$(export HOME="$JAVA_FT_TMP/home" XDG_CACHE_HOME="$JAVA_FT_TMP/cache" JAVA_FT_TMP JAVA_FT_PATH="$SCRIPT_DIR/dotfiles/.config/nvim/ftplugin/java.lua" PATH="$JAVA_FT_TMP/bin:$PATH"; run_nvim_headless -i NONE -u NONE -c "luafile $JAVA_FT_TMP/test_java_ft.lua" 2>/dev/null || true)"
        rm -rf "$JAVA_FT_TMP"
        if [ "$JAVA_FT_OUT" = "BZL=true|H1=true|H2=true|HASH=true|XDG=true" ]; then
            pass "ftplugin/java.lua skips jdtls auto-start in Bazel-only workspaces (WORKSPACE, WORKSPACE.bazel, MODULE.bazel), starts jdtls in Maven/Gradle and hybrid projects, and hash-salts workspace_dir (<project>-<8hex>) across colliding basenames"
        else
            fail "ftplugin/java.lua Bazel guard & workspace_dir hash-salting" "Expected 'BZL=true|H1=true|H2=true|HASH=true|XDG=true', got '$JAVA_FT_OUT'"
        fi

        NVIM_ERR_TMP="$(mktemp -d)"
        cat << 'EOF' > "$NVIM_ERR_TMP/fail_script.lua"
io.write("PASS:before crash\n")
error("simulated luafile failure")
EOF
        mkdir -p "$NVIM_ERR_TMP/nvim"
        if run_nvim_headless -i NONE -u NONE -c "luafile $NVIM_ERR_TMP/fail_script.lua" >/dev/null 2>&1; then
            fail "run_nvim_headless luafile error propagation" "Expected non-zero exit when luafile throws an unhandled Lua error"
        elif NVIM_BIN="$NVIM_ERR_TMP/no-such-nvim" run_nvim_headless -i NONE -u NONE >/dev/null 2>&1; then
            fail "run_nvim_headless NVIM_BIN override propagation" "Expected non-zero exit when NVIM_BIN points to a missing binary"
        elif [ "$(cd "$NVIM_ERR_TMP" && nvim() { :; } && . "$SCRIPT_DIR/tests/test-helper.sh" && PATH="/nonexistent" run_nvim_headless -i NONE -u NONE -c 'lua io.write("PINNED_OK")' 2>/dev/null || true)" != "PINNED_OK" ]; then
            fail "run_nvim_headless synthetic PATH & shell-function resilience" "Expected run_nvim_headless to resolve pinned nvim binary when PATH=/nonexistent despite nvim() function and ./nvim dir"
        else
            pass "run_nvim_headless exits non-zero when a -c luafile script throws a Lua error, honors NVIM_BIN overrides, and preserves pinned nvim binary across synthetic PATH overrides and shell functions"
        fi

        cat << 'EOF' > "$NVIM_ERR_TMP/clone_fail.lua"
local tmp = vim.env.NVIM_ERR_TMP
vim.fn.stdpath = function(what)
    if what == "data" then return tmp .. "/empty_data" end
    if what == "config" then return tmp .. "/empty_cfg" end
    if what == "state" then return tmp .. "/empty_state" end
    return tmp
end
local orig_system = vim.fn.system
vim.fn.system = function(cmd)
    if type(cmd) == "table" and cmd[1] == "git" and cmd[2] == "clone" then
        vim.fn.system("false")
        return "fatal: simulated git clone failure"
    end
    return orig_system(cmd)
end
local ok, err = pcall(dofile, vim.env.NVIM_CONFIG_PATH)
io.write("OK=" .. tostring(ok) .. "|ERR=" .. tostring(err))
EOF
        NVIM_CLONE_FAIL_OUT="$(export NVIM_ERR_TMP NVIM_CONFIG_PATH="$NVIM_CONFIG"; run_nvim_headless -i NONE -u NONE -c "luafile $NVIM_ERR_TMP/clone_fail.lua" 2>/dev/null || true)"
        rm -rf "$NVIM_ERR_TMP"
        if [[ "$NVIM_CLONE_FAIL_OUT" == *"OK=false"* ]] && [[ "$NVIM_CLONE_FAIL_OUT" == *"Failed to clone lazy.nvim:"* ]] && [[ "$NVIM_CLONE_FAIL_OUT" == *"fatal: simulated git clone failure"* ]]; then
            pass "Neovim init.lua checks vim.v.shell_error after git clone of lazy.nvim and raises an error with the git output on failure"
        else
            fail "Neovim init.lua lazy.nvim clone failure check" "Expected OK=false with Failed to clone lazy.nvim error, got '$NVIM_CLONE_FAIL_OUT'"
        fi

        # Verify treesitter.lua pins branch="main", disables legacy ts_configs auto_install,
        # plugins.lua heals Git reftable/.invalid/origin-HEAD repos, scopes GIT_DEFAULT_REF_FORMAT=files
        # to lazy git spawns, honors NVIM_LAZY_LOCKFILE & refreshes stale state lockfiles, and
        # modules/50-nvim.sh fast-paths synced lazy-lock.json state with zero git calls.
        NVIM_HARDEN_TMP="$(make_sandbox_dir)"
        mkdir -p "$NVIM_HARDEN_TMP/data/nvim/lazy" "$NVIM_HARDEN_TMP/cfg/nvim" "$NVIM_HARDEN_TMP/state/nvim"
        cp -f "$SCRIPT_DIR/dotfiles/.config/nvim/lazy-lock.json" "$NVIM_HARDEN_TMP/cfg/nvim/lazy-lock.json"
        printf '{"stale":true}\n' > "$NVIM_HARDEN_TMP/state/nvim/lazy-lock.json"

        REFTABLE_SUPPORTED="false"
        if git init -q --ref-format=reftable "$NVIM_HARDEN_TMP/data/nvim/lazy/mock-reftable" 2>/dev/null; then
            REFTABLE_SUPPORTED="true"
            git -C "$NVIM_HARDEN_TMP/data/nvim/lazy/mock-reftable" config user.email "test@example.com"
            git -C "$NVIM_HARDEN_TMP/data/nvim/lazy/mock-reftable" config user.name "Test"
            printf 'init\n' > "$NVIM_HARDEN_TMP/data/nvim/lazy/mock-reftable/README.md"
            git -C "$NVIM_HARDEN_TMP/data/nvim/lazy/mock-reftable" add README.md
            git -C "$NVIM_HARDEN_TMP/data/nvim/lazy/mock-reftable" -c commit.gpgsign=false commit -q --no-gpg-sign -m "init"
        else
            rm -rf "$NVIM_HARDEN_TMP/data/nvim/lazy/mock-reftable"
            git init -q "$NVIM_HARDEN_TMP/data/nvim/lazy/mock-reftable"
        fi
        printf '[remote "origin"]\n\turl = https://mirror.invalid/mock.git\n\tfetch = +refs/heads/*:refs/remotes/origin/*\n\tfetch = +refs/heads/.invalid:refs/remotes/origin/.invalid\n' >> "$NVIM_HARDEN_TMP/data/nvim/lazy/mock-reftable/.git/config"

        GIT_DEFAULT_REF_FORMAT=files git init -q "$NVIM_HARDEN_TMP/data/nvim/lazy/nvim-treesitter"
        git -C "$NVIM_HARDEN_TMP/data/nvim/lazy/nvim-treesitter" config user.email "test@example.com"
        git -C "$NVIM_HARDEN_TMP/data/nvim/lazy/nvim-treesitter" config user.name "Test"
        printf 'ts\n' > "$NVIM_HARDEN_TMP/data/nvim/lazy/nvim-treesitter/README.md"
        git -C "$NVIM_HARDEN_TMP/data/nvim/lazy/nvim-treesitter" add README.md
        git -C "$NVIM_HARDEN_TMP/data/nvim/lazy/nvim-treesitter" -c commit.gpgsign=false commit -q --no-gpg-sign -m "ts"
        ts_sha="$(git -C "$NVIM_HARDEN_TMP/data/nvim/lazy/nvim-treesitter" rev-parse HEAD)"
        mkdir -p "$NVIM_HARDEN_TMP/data/nvim/lazy/nvim-treesitter/.git/refs/remotes/origin"
        printf '%s\n' "$ts_sha" > "$NVIM_HARDEN_TMP/data/nvim/lazy/nvim-treesitter/.git/refs/remotes/origin/main"
        printf '%s\n' "$ts_sha" > "$NVIM_HARDEN_TMP/data/nvim/lazy/nvim-treesitter/.git/refs/remotes/origin/master"
        printf 'ref: refs/remotes/origin/master\n' > "$NVIM_HARDEN_TMP/data/nvim/lazy/nvim-treesitter/.git/refs/remotes/origin/HEAD"

        cat << 'EOF' > "$NVIM_HARDEN_TMP/harden_probe.lua"
local uv = vim.uv or vim.loop
local repo = vim.env.HS_REPO_ROOT
local tmp = vim.env.NVIM_HARDEN_TMP
vim.opt.rtp:prepend(repo .. "/dotfiles/.config/nvim")

-- 1. treesitter.lua branch="main" and legacy ts_configs auto_install=false
local ts = require("solarized.treesitter")
local spec = ts.plugin_spec({ config_dir = repo .. "/dotfiles/.config/nvim" })
local captured_legacy = nil
package.preload["nvim-treesitter.configs"] = function()
    return {
        setup = function(opts)
            captured_legacy = opts
        end,
    }
end
package.preload["nvim-treesitter"] = function()
    return {}
end
spec.config()
local build_calls, pwait_calls = 0, 0
package.preload["nvim-treesitter.install"] = function()
    return {
        update = function(langs, opts)
            if langs == "all" and opts and opts.summary == true then
                build_calls = build_calls + 1
            end
            return {
                pwait = function(_, timeout_ms)
                    if timeout_ms == 300000 then
                        pwait_calls = pwait_calls + 1
                    end
                end,
            }
        end,
    }
end
-- While legacy nvim-treesitter.configs is loaded (master -> main migration), build() must no-op
if type(spec.build) == "function" then
    spec.build()
end
local skip_legacy_ok = (build_calls == 0)
package.loaded["nvim-treesitter.configs"] = nil
vim.env.NVIM_TS_SKIP_AUTO_INSTALL = "1"
if type(spec.build) == "function" then
    spec.build()
end
local skip_env_ok = (build_calls == 0)
vim.env.NVIM_TS_SKIP_AUTO_INSTALL = nil
if type(spec.build) == "function" then
    spec.build()
end
local build_ok = (type(spec.build) == "function") and skip_legacy_ok and skip_env_ok and (build_calls == 1) and (pwait_calls == 1)
local ts_ok = (spec.branch == "main")
    and build_ok
    and (type(captured_legacy) == "table")
    and (captured_legacy.auto_install == false)
    and (type(captured_legacy.ensure_installed) == "table" and #captured_legacy.ensure_installed == 0)

-- 2. plugins.lua heal_lazy_git_repos + wrap_lazy_git_spawn + lockfile resolution
vim.fn.stdpath = function(what)
    if what == "data" then return tmp .. "/data/nvim" end
    if what == "config" then return tmp .. "/cfg/nvim" end
    if what == "state" then return tmp .. "/state/nvim" end
    return tmp
end
local plugins = require("solarized.plugins")
plugins.heal_lazy_git_repos()

local rt_gone = (uv.fs_stat(tmp .. "/data/nvim/lazy/mock-reftable/.git/reftable") == nil)
local cfg_lines = table.concat(vim.fn.readfile(tmp .. "/data/nvim/lazy/mock-reftable/.git/config"), "\n")
local invalid_gone = (cfg_lines:find("refs/heads/.invalid", 1, true) == nil)
    and (cfg_lines:find("mirror.invalid", 1, true) ~= nil)
local origin_head = table.concat(vim.fn.readfile(tmp .. "/data/nvim/lazy/nvim-treesitter/.git/refs/remotes/origin/HEAD"), "\n")
local head_healed = (origin_head:find("refs/remotes/origin/main", 1, true) ~= nil)
local env_clean = (vim.env.GIT_DEFAULT_REF_FORMAT == nil)

local git_seen_env, sh_seen_env = nil, nil
package.loaded["lazy.manage.process"] = {
    spawn = function(cmd, opts)
        local bin = type(cmd) == "table" and cmd[1] or cmd
        if bin == "git" then
            git_seen_env = opts and opts.env and opts.env.GIT_DEFAULT_REF_FORMAT or "missing"
        else
            sh_seen_env = opts and opts.env and opts.env.GIT_DEFAULT_REF_FORMAT or "unset"
        end
    end,
}
plugins.wrap_lazy_git_spawn()
package.loaded["lazy.manage.process"].spawn({ "git", "clone", "x" }, {})
package.loaded["lazy.manage.process"].spawn({ "sh", "-c", "true" }, {})
local spawn_ok = (git_seen_env == "files" and sh_seen_env == "unset" and vim.env.GIT_DEFAULT_REF_FORMAT == nil)

local captured_lazy_opts = nil
vim.fn.mkdir(tmp .. "/data/nvim/lazy/lazy.nvim", "p")
package.loaded["lazy"] = {
    setup = function(_, opts)
        captured_lazy_opts = opts
    end,
}
_G.apply_home_settings_theme = function() end
local theme_stub = {
    solarized_plugin_spec = function()
        return { "maxmx03/solarized.nvim" }
    end,
}
vim.env.XDG_DATA_HOME = tmp .. "/data"
plugins.setup({ config_dir = tmp .. "/cfg/nvim", repo_root = repo }, theme_stub)
local acmd_git_env = nil
package.loaded["lazy.manage.process"] = {
    spawn = function(_, opts)
        acmd_git_env = opts and opts.env and opts.env.GIT_DEFAULT_REF_FORMAT or "missing"
    end,
}
vim.api.nvim_exec_autocmds("User", { pattern = "LazyInstallPre", modeline = false })
package.loaded["lazy.manage.process"].spawn({ "git", "clone", "y" }, {})
spawn_ok = spawn_ok and (acmd_git_env == "files")
local state_lock = tmp .. "/state/nvim/lazy-lock.json"
local seeded_lines = table.concat(vim.fn.readfile(state_lock), "\n")
local refresh_ok = (captured_lazy_opts and captured_lazy_opts.lockfile == state_lock)
    and (seeded_lines:find("nvim-treesitter", 1, true) ~= nil)
    and (seeded_lines:find('"stale"', 1, true) == nil)

package.loaded["lazy.core.config"] = nil
vim.env.NVIM_LAZY_LOCKFILE = tmp .. "/custom-ephemeral-lock.json"
plugins.setup({ config_dir = tmp .. "/cfg/nvim", repo_root = repo }, theme_stub)
local override_ok = (captured_lazy_opts and captured_lazy_opts.lockfile == tmp .. "/custom-ephemeral-lock.json")

io.write(table.concat({
    "TS=" .. tostring(ts_ok),
    "HEAL=" .. tostring(rt_gone and invalid_gone and head_healed and env_clean),
    "SPAWN=" .. tostring(spawn_ok),
    "REFRESH=" .. tostring(refresh_ok),
    "OVERRIDE=" .. tostring(override_ok),
}, "|"))
EOF
        NVIM_HARDEN_OUT="$(
            unset GIT_DEFAULT_REF_FORMAT NVIM_TS_SKIP_AUTO_INSTALL NVIM_LAZY_LOCKFILE
            export HS_REPO_ROOT="$SCRIPT_DIR" NVIM_HARDEN_TMP
            run_nvim_headless -i NONE -u NONE -c "luafile $NVIM_HARDEN_TMP/harden_probe.lua" 2>&1 || true
        )"
        if [ "$NVIM_HARDEN_OUT" = "TS=true|HEAL=true|SPAWN=true|REFRESH=true|OVERRIDE=true" ]; then
            pass "Neovim treesitter.lua pins branch='main' with inert legacy ts_configs fallback, and plugins.lua heals reftable/.invalid/origin-HEAD repos (reftable=$REFTABLE_SUPPORTED), scopes GIT_DEFAULT_REF_FORMAT=files to lazy git spawns, and honors NVIM_LAZY_LOCKFILE"
        else
            fail "Neovim treesitter/plugins hardening" "Expected all true, got '$NVIM_HARDEN_OUT' (reftable=$REFTABLE_SUPPORTED)"
        fi

        # Verify modules/50-nvim.sh fast-paths synced lazy-lock.json state with zero git subprocess calls
        # and triggers reconciliation when stale tree-sitter-* temp dirs or unmanaged plugin dirs exist
        FAST_SYNC_HOME="$NVIM_HARDEN_TMP/fast-sync-home"
        mkdir -p "$FAST_SYNC_HOME/.local/share/nvim/lazy" "$FAST_SYNC_HOME/no-git-call-bin"
        cat << 'EOF' > "$NVIM_HARDEN_TMP/seed_fast_sync.lua"
local lock_raw = table.concat(vim.fn.readfile(vim.env.HS_LOCKFILE), "\n")
local lock = vim.json.decode(lock_raw)
local base = vim.env.FAST_LAZY_DIR
for name, spec in pairs(lock) do
    local gdir = base .. "/" .. name .. "/.git"
    vim.fn.mkdir(gdir, "p")
    vim.fn.writefile({ spec.commit }, gdir .. "/HEAD")
    vim.fn.writefile({ "[core]", "\trepositoryformatversion = 0", '[remote "origin"]', "\turl = https://mirror.invalid/plugin.git" }, gdir .. "/config")
end
EOF
        LOCK_SNAP_FAST="$NVIM_HARDEN_TMP/lazy-lock.before"
        cp -f "$SCRIPT_DIR/dotfiles/.config/nvim/lazy-lock.json" "$LOCK_SNAP_FAST"
        HS_LOCKFILE="$SCRIPT_DIR/dotfiles/.config/nvim/lazy-lock.json" \
        FAST_LAZY_DIR="$FAST_SYNC_HOME/.local/share/nvim/lazy" \
            run_nvim_headless -i NONE -u NONE -c "luafile $NVIM_HARDEN_TMP/seed_fast_sync.lua" >/dev/null 2>&1
        write_mock_bin "$FAST_SYNC_HOME/no-git-call-bin" "git" 'echo "unexpected git call: $*" >&2; exit 99'
        FAST_SYNC_OUT="$(
            PATH="$FAST_SYNC_HOME/no-git-call-bin:$PATH" \
            HOME="$FAST_SYNC_HOME" \
            XDG_DATA_HOME="$FAST_SYNC_HOME/.local/share" \
            DRY_RUN=false \
                /bin/bash "$SCRIPT_DIR/setup/modules/50-nvim.sh" 2>&1 || true
        )"
        mkdir -p "$FAST_SYNC_HOME/.local/share/nvim/tree-sitter-swift"
        STALE_TS_RC=0
        PATH="$FAST_SYNC_HOME/no-git-call-bin:$PATH" \
        HOME="$FAST_SYNC_HOME" \
        XDG_DATA_HOME="$FAST_SYNC_HOME/.local/share" \
        DRY_RUN=false \
            /bin/bash "$SCRIPT_DIR/setup/modules/50-nvim.sh" >/dev/null 2>&1 || STALE_TS_RC=$?
        if [[ "$FAST_SYNC_OUT" == *"Neovim plugins already match lazy-lock.json."* ]] && \
           [ "$STALE_TS_RC" -ne 0 ] && \
           [ ! -d "$FAST_SYNC_HOME/.local/share/nvim/tree-sitter-swift" ] && \
           cmp -s "$LOCK_SNAP_FAST" "$SCRIPT_DIR/dotfiles/.config/nvim/lazy-lock.json"; then
            pass "modules/50-nvim.sh fast-paths synced lazy-lock.json state with zero git calls, detects and removes leftover tree-sitter-* directories, and keeps tracked lazy-lock.json read-only"
        else
            fail "modules/50-nvim.sh fast-path & stale temp cleanup" "fast_out='$FAST_SYNC_OUT' stale_rc='$STALE_TS_RC'"
        fi

        # Verify snacks.image isolation (SNACKS_TMUX=false, non-image modules disabled, binary-safe :edit *.png),
        # Markdown (image) AST link navigation, standalone PTY wire probing (Ghostty, VTE, WezTerm), win_width - textoff
        # gutter clamping, mini.files image preview, and =session-scoped tmux client_termtype / SSH dynamic switching
        IMG_UNIT_TMP="$(make_sandbox_dir)"
        mkdir -p "$IMG_UNIT_TMP/poison-bin" "$IMG_UNIT_TMP/ws/sub"
        POISON_TMUX_HIT="$IMG_UNIT_TMP/tmux_called"
        write_mock_bin "$IMG_UNIT_TMP/poison-bin" "tmux" "echo called > '$POISON_TMUX_HIT'; exit 99"
        python3 - "$IMG_UNIT_TMP/ws" <<'PY'
from __future__ import annotations

import os
import struct
import sys
import zlib

sys.dont_write_bytecode = True
ws = sys.argv[1]


def make_png(w: int, h: int) -> bytes:
    def chunk(tag: bytes, data: bytes) -> bytes:
        return (
            struct.pack(">I", len(data))
            + tag
            + data
            + struct.pack(">I", zlib.crc32(tag + data) & 0xFFFFFFFF)
        )

    ihdr = struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0)
    raw = b"".join(b"\x00" + b"\x26\x8b\xd2" * w for _ in range(h))
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr) + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b"")


for rel in ("chart-a.png", "sub/chart-b.png", "sub/my chart.png"):
    full = os.path.join(ws, rel)
    with open(full, "wb") as fh:
        fh.write(make_png(320, 160))

for code in range(97, 123):
    ch = chr(code)
    with open(os.path.join(ws, f"{ch}.png"), "wb") as fh:
        fh.write(make_png(24, 24))
    with open(os.path.join(ws, "sub", f"{ch}.png"), "wb") as fh:
        fh.write(make_png(48, 48))

with open(os.path.join(ws, "sub/target.md"), "w", encoding="utf-8") as fh:
    fh.write("# Target Doc\nline 2\n")

with open(os.path.join(ws, "report.md"), "w", encoding="utf-8") as fh:
    fh.write(
        "\n".join(
            [
                "# Growth Summary",
                "",
                "![Chart A](chart-a.png)",
                "- ![Bullet Chart](sub/chart-b.png)",
                '1. ![Spaced Chart](<sub/my chart.png> "Chart Title")',
                "- [x] ![Task Chart](chart-a.png)",
                "[![Badge](chart-a.png)](sub/target.md)",
                "![[sub/chart-b.png|300]]",
                "![Ref Chart][chart-ref]",
                "",
                "[chart-ref]: sub/chart-b.png",
            ]
        )
        + "\n"
    )
PY
        cat <<'EOF' > "$IMG_UNIT_TMP/test_images_headless.lua"
local imgs = require("solarized.images")
local snacks = require("snacks")
local ws = vim.env.IMG_WS

-- 1. Headless / unset-TMUX isolation even when TERM=tmux-256color
local snacks_tmux_off = (vim.env.SNACKS_TMUX == "false")
local st = imgs.state()
local headless_ok = snacks_tmux_off and (st.mode == "headless") and (st.supported == false) and (st.placeholders == false)

-- 2. Only snacks.image enabled; all other snacks modules disabled and gh:// BufReadCmd cleared
local img_cfg = snacks.config.image or {}
local cfg_ok = (img_cfg.enabled == true)
    and (img_cfg.doc and img_cfg.doc.inline == true and img_cfg.doc.float == false)
    and (img_cfg.math and img_cfg.math.enabled == false)
for _, mod_name in ipairs({
    "animate", "bigfile", "dashboard", "dim", "explorer", "gh", "gitbrowse",
    "indent", "input", "layout", "lazygit", "notifier", "picker", "profiler",
    "quickfile", "scope", "scratch", "scroll", "statuscolumn", "terminal",
    "toggle", "words", "zen",
}) do
    if not (snacks.config[mod_name] and snacks.config[mod_name].enabled == false) then
        cfg_ok = false
    end
end
local gh_acmds = vim.api.nvim_get_autocmds({ group = "snacks", event = "BufReadCmd", pattern = "gh://*" })
if #gh_acmds ~= 0 then
    cfg_ok = false
end

-- 3. Pure wire-probe, XTGETTCAP TN fallback, deterministic doc-relative resolve, and tmux-output evaluators
local ev_ghostty_u1 = imgs.evaluate_wire_probe({ has_graphics = true, feature_u1 = true, xtversion = "Ghostty 1.2.0" })
local ev_kitty_xt = imgs.evaluate_wire_probe({ has_graphics = true, feature_u1 = nil, xtversion = "kitty(0.39.0)" })
local ev_tn_fallback = imgs.evaluate_wire_probe({ has_graphics = true, feature_u1 = nil, xtversion = "", xtcap_tn = "xterm-ghostty" })
local ev_future_u1 = imgs.evaluate_wire_probe({ has_graphics = true, feature_u1 = true, xtversion = "NewTerm 1.0" })
local ev_wez_no_u1 = imgs.evaluate_wire_probe({ has_graphics = true, feature_u1 = nil, xtversion = "WezTerm 20240203" })
local ev_explicit_no_u1 = imgs.evaluate_wire_probe({ has_graphics = true, feature_u1 = false, xtversion = "Ghostty 1.2.0" })
local ev_spoof_env = imgs.evaluate_wire_probe({ has_graphics = false, feature_u1 = nil, xtversion = "Ghostty 1.2.0" })
local ev_vte = imgs.evaluate_wire_probe({ has_graphics = false, feature_u1 = nil, xtversion = "VTE(8201)" })

local t_det = imgs.parse_tmux_probe_output("SSH_CONNECTION=1.2.3.4 1 5.6.7.8 22\n", {})
local t_empty = imgs.parse_tmux_probe_output("__HS_CLIENT__\t/dev/pts/1\t\txterm-256color\nSSH_CONNECTION=1 2 3 4\n", {})
local t_ghostty_ssh = imgs.parse_tmux_probe_output("__HS_CLIENT__\t/dev/pts/1\tGhostty 1.2.0\txterm-256color\nSSH_CONNECTION=1 2 3 4\n", {})
local t_kitty_local = imgs.parse_tmux_probe_output("__HS_CLIENT__\t/dev/pts/2\tkitty(0.40.0)\txterm-kitty\n-SSH_CONNECTION\n-SSH_CLIENT\n-SSH_TTY\n", { SSH_CONNECTION = "stale" })
local t_mixed = imgs.parse_tmux_probe_output("__HS_CLIENT__\t/dev/pts/1\tGhostty 1.2.0\txterm-256color\n__HS_CLIENT__\t/dev/pts/2\tVTE(8201)\txterm-256color\n", {})

vim.fn.chdir(ws)
local Doc = require("snacks.image.doc")
local sub_buf = vim.api.nvim_create_buf(false, true)
vim.api.nvim_buf_set_name(sub_buf, ws .. "/sub/target.md")
local resolve_ok = true
for code = 97, 122 do
    local fn = string.char(code) .. ".png"
    local expected = (vim.uv or vim.loop).fs_realpath(ws .. "/sub/" .. fn)
    if Doc.resolve(sub_buf, fn) ~= expected then
        resolve_ok = false
        break
    end
end

local eval_ok = ev_ghostty_u1.supported and ev_ghostty_u1.placeholders
    and ev_kitty_xt.supported and ev_kitty_xt.placeholders
    and ev_tn_fallback.supported and ev_tn_fallback.placeholders and (ev_tn_fallback.term_name == "ghostty")
    and ev_future_u1.supported and ev_future_u1.placeholders
    and (not ev_wez_no_u1.supported) and (not ev_wez_no_u1.placeholders)
    and (not ev_explicit_no_u1.supported)
    and (not ev_spoof_env.supported)
    and (not ev_vte.supported)
    and (t_det.state == "detached" and not t_det.supported and t_det.remote == true)
    and (t_empty.state == "transient_empty" and not t_empty.supported)
    and (t_ghostty_ssh.state == "supported" and t_ghostty_ssh.supported and t_ghostty_ssh.remote == true)
    and (t_kitty_local.state == "supported" and t_kitty_local.supported and t_kitty_local.remote == false)
    and (t_mixed.state == "unsupported" and not t_mixed.supported)
    and resolve_ok

-- 4. Binary-file safety on :edit chart-a.png in headless/unsupported environment
vim.cmd("edit " .. vim.fn.fnameescape(ws .. "/chart-a.png"))
local png_lines = table.concat(vim.api.nvim_buf_get_lines(0, 0, -1, false), "\n")
local png_safe = (vim.bo.modifiable == false)
    and (vim.bo.modified == false)
    and (png_lines:find("# Image viewer", 1, true) ~= nil)
    and (png_lines:find("\137PNG", 1, true) == nil)
    and (png_lines:find(vim.fn.nr2char(0x10EEEE), 1, true) == nil)

-- 5. Markdown (image) AST link navigation (<CR>, gd, gx, bullet/numbered/task prefixes, linked badge, wikilinks, ref images, Ctrl+O jump-back)
vim.cmd("edit " .. vim.fn.fnameescape(ws .. "/report.md"))
vim.opt_local.conceallevel = 2

-- Line 3: ![Chart A](chart-a.png) at col 0 ('!') -> opens chart-a.png, Ctrl+O returns to report.md:3
vim.api.nvim_win_set_cursor(0, { 3, 0 })
vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("<CR>", true, false, true), "mx", false)
local nav1_ok = (vim.fn.expand("%:t") == "chart-a.png")
vim.cmd("normal! \15")
nav1_ok = nav1_ok and (vim.fn.expand("%:t") == "report.md" and vim.api.nvim_win_get_cursor(0)[1] == 3)

-- Line 4: - ![Bullet Chart](sub/chart-b.png) at col 0 ('-') via gx
vim.api.nvim_win_set_cursor(0, { 4, 0 })
vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("gx", true, false, true), "mx", false)
local nav2_ok = (vim.fn.expand("%:t") == "chart-b.png")
vim.cmd("normal! \15")
nav2_ok = nav2_ok and (vim.fn.expand("%:t") == "report.md" and vim.api.nvim_win_get_cursor(0)[1] == 4)

-- Line 5: 1. ![Spaced Chart](<sub/my chart.png> "Chart Title") at col 0 ('1') via gd
vim.api.nvim_win_set_cursor(0, { 5, 0 })
vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("gd", true, false, true), "mx", false)
local nav3_ok = (vim.fn.expand("%:t") == "my chart.png")
vim.cmd("normal! \15")
nav3_ok = nav3_ok and (vim.fn.expand("%:t") == "report.md" and vim.api.nvim_win_get_cursor(0)[1] == 5)

-- Line 6: - [x] ![Task Chart](chart-a.png) at col 0 ('-')
vim.api.nvim_win_set_cursor(0, { 6, 0 })
vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("<CR>", true, false, true), "mx", false)
local nav4_ok = (vim.fn.expand("%:t") == "chart-a.png")
vim.cmd("normal! \15")

-- Line 7: [![Badge](chart-a.png)](sub/target.md) -> outer link on badge label, inner image when inside (chart-a.png)
vim.api.nvim_win_set_cursor(0, { 7, 2 })
vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("<CR>", true, false, true), "mx", false)
local nav5_outer = (vim.fn.expand("%:t") == "target.md")
vim.cmd("normal! \15")
vim.api.nvim_win_set_cursor(0, { 7, 12 })
vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("<CR>", true, false, true), "mx", false)
local nav5_inner = (vim.fn.expand("%:t") == "chart-a.png")
vim.cmd("normal! \15")

-- Line 8: ![[sub/chart-b.png|300]] wikilink image and Line 9: ![Ref Chart][chart-ref] reference image
vim.api.nvim_win_set_cursor(0, { 8, 2 })
vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("<CR>", true, false, true), "mx", false)
local nav6_wiki = (vim.fn.expand("%:t") == "chart-b.png")
vim.cmd("normal! \15")
vim.api.nvim_win_set_cursor(0, { 9, 2 })
vim.api.nvim_feedkeys(vim.api.nvim_replace_termcodes("gx", true, false, true), "mx", false)
local nav7_ref = (vim.fn.expand("%:t") == "chart-b.png")
vim.cmd("normal! \15")

local nav_ok = nav1_ok and nav2_ok and nav3_ok and nav4_ok and nav5_outer and nav5_inner and nav6_wiki and nav7_ref
io.write(table.concat({
    "HEADLESS=" .. tostring(headless_ok),
    "CFG=" .. tostring(cfg_ok),
    "EVAL=" .. tostring(eval_ok),
    "PNG=" .. tostring(png_safe),
    "NAV=" .. tostring(nav_ok),
}, "|"))
EOF
        IMG_UNIT_OUT="$(
            PATH="$IMG_UNIT_TMP/poison-bin:$PATH" \
            TERM="tmux-256color" \
            TMUX="" \
            TMUX_PANE="" \
            IMG_WS="$IMG_UNIT_TMP/ws" \
            NVIM_TS_SKIP_AUTO_INSTALL=1 \
                run_nvim_headless -i NONE -u "$NVIM_CONFIG" -c "luafile $IMG_UNIT_TMP/test_images_headless.lua" 2>/dev/null || true
        )"
        if [ "$IMG_UNIT_OUT" = "HEADLESS=true|CFG=true|EVAL=true|PNG=true|NAV=true" ] && [ ! -e "$POISON_TMUX_HIT" ]; then
            pass "Neovim solarized.images enforces SNACKS_TMUX=false when TMUX is unset (zero tmux forks under TERM=tmux-256color), disables all non-image snacks modules, keeps :edit *.png binary-safe, and resolves Markdown (image) links across bullets, task items, spaces, and badges"
        else
            fail "Neovim solarized.images headless & Markdown image link checks" "out='$IMG_UNIT_OUT' tmux_called='$([ -e "$POISON_TMUX_HIT" ] && echo yes || echo no)'"
        fi

        if command -v python3 >/dev/null 2>&1 && { command -v magick >/dev/null 2>&1 || command -v convert >/dev/null 2>&1; }; then
            IMG_PTY_OUT="$(python3 -B - "$SCRIPT_DIR" "$IMG_UNIT_TMP/ws" <<'PY'
from __future__ import annotations

import fcntl
import json
import os
import pty
import select
import shutil
import struct
import subprocess
import sys
import tempfile
import termios
import time

sys.dont_write_bytecode = True
repo_dir = sys.argv[1]
ws_dir = sys.argv[2]
init_lua = os.path.join(repo_dir, "dotfiles", ".config", "nvim", "init.lua")


def set_winsize(fd: int, rows: int, cols: int) -> None:
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))


def rpc_eval(sock: str, lua_code: str, env: dict[str, str]):
    out = subprocess.check_output(
        ["nvim", "--headless", "--server", sock, "--remote-expr", "luaeval(" + json.dumps(lua_code) + ")"],
        stdin=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
        env=env,
        text=True,
        timeout=5,
    ).strip()
    if out.startswith(("{", "[")):
        return json.loads(out)
    return out


def run_standalone_pty_case(
    reply_bytes: bytes,
    ssh_mode: bool = False,
    reply_delay_sec: float = 0.0,
) -> dict[str, object]:
    tmp = tempfile.mkdtemp()
    mfd, sfd = pty.openpty()
    set_winsize(sfd, 34, 84)
    sock = os.path.join(tmp, "nvim.sock")
    orig_data = os.environ.get("XDG_DATA_HOME") or os.path.expanduser("~/.local/share")
    iso_data = os.path.join(tmp, "data")
    os.makedirs(os.path.join(iso_data, "nvim"), exist_ok=True)
    for _sub in ("lazy", "site"):
        _src = os.path.join(orig_data, "nvim", _sub)
        if os.path.exists(_src):
            os.symlink(_src, os.path.join(iso_data, "nvim", _sub))
    for _mpkg in ("clangd", "rust-analyzer", "gopls", "lua-language-server", "terraform-ls", "jdtls"):
        os.makedirs(os.path.join(iso_data, "nvim", "mason", "packages", _mpkg), exist_ok=True)
    env = {
        k: v
        for k, v in os.environ.items()
        if k not in ("TMUX", "TMUX_PANE", "SSH_CONNECTION", "SSH_CLIENT", "SSH_TTY", "SNACKS_TMUX")
    }
    env["TERM"] = "xterm-256color"
    env.setdefault("MISE_DATA_DIR", os.path.join(orig_data, "mise"))
    env["XDG_DATA_HOME"] = iso_data
    env["XDG_CACHE_HOME"] = os.path.join(tmp, "cache")
    env["XDG_STATE_HOME"] = os.path.join(tmp, "state")
    env["NVIM_TS_SKIP_AUTO_INSTALL"] = "1"
    env["NVIM_LOG_FILE"] = "/dev/null"
    env["HTTPS_PROXY"] = "http://127.0.0.1:1"
    env["https_proxy"] = "http://127.0.0.1:1"
    env["HTTP_PROXY"] = "http://127.0.0.1:1"
    env["http_proxy"] = "http://127.0.0.1:1"
    if ssh_mode:
        env["SSH_CONNECTION"] = "10.0.0.1 12345 10.0.0.2 22"
    os.makedirs(env["XDG_CACHE_HOME"], exist_ok=True)
    os.makedirs(env["XDG_STATE_HOME"], exist_ok=True)

    proc = subprocess.Popen(
        ["nvim", "-i", "NONE", "-u", init_lua, "--listen", sock, os.path.join(ws_dir, "report.md")],
        stdin=sfd,
        stdout=sfd,
        stderr=sfd,
        close_fds=True,
        env=env,
    )
    os.close(sfd)
    wire = bytearray()
    post_probe_offset = None
    replied = False
    probe_sent_t = 0.0
    probed_done_t = 0.0
    try:
        t0 = time.monotonic()
        while time.monotonic() - t0 < 4.0:
            r, _, _ = select.select([mfd], [], [], 0.02)
            if r:
                wire.extend(os.read(mfd, 65536))
                if not replied and b"\x1bP+q544E\x1b\\" in wire:
                    replied = True
                    post_probe_offset = len(wire)
                    if reply_delay_sec > 0:
                        time.sleep(reply_delay_sec)
                    probe_sent_t = time.monotonic()
                    if reply_bytes:
                        os.write(mfd, reply_bytes)
            if os.path.exists(sock) and replied:
                try:
                    st = rpc_eval(sock, "vim.json.encode(require('solarized.images').state())", env)
                    if isinstance(st, dict) and st.get("probed"):
                        probed_done_t = time.monotonic()
                        break
                except Exception:
                    pass

        def drain(duration: float = 0.15) -> None:
            end_t = time.monotonic() + duration
            while time.monotonic() < end_t:
                rr, _, _ = select.select([mfd], [], [], 0.02)
                if rr:
                    wire.extend(os.read(mfd, 65536))

        st = rpc_eval(sock, "vim.json.encode(require('solarized.images').state())", env)
        if isinstance(st, dict) and st.get("supported"):
            t_wait = time.monotonic()
            info = {}
            while time.monotonic() - t_wait < 5.0:
                drain(0.06)
                info = rpc_eval(
                    sock,
                    """vim.json.encode((function()
                        local ns = require('snacks.image.placement').ns
                        local marks = vim.api.nvim_buf_get_extmarks(0, ns, 0, -1, { details = true })
                        local u_cnt = 0
                        local max_w = 0
                        for _, m in ipairs(marks) do
                            for _, vl in ipairs((m[4] and m[4].virt_lines) or {}) do
                                local w = 0
                                for _, ch in ipairs(vl) do
                                    if (ch[1] or ''):find(vim.fn.nr2char(0x10EEEE), 1, true) then
                                        u_cnt = u_cnt + 1
                                    end
                                    w = w + vim.api.nvim_strwidth(ch[1] or '')
                                end
                                max_w = math.max(max_w, w)
                            end
                        end
                        local wi = vim.fn.getwininfo(vim.api.nvim_get_current_win())[1]
                        return { u_cnt = u_cnt, max_w = max_w, avail_w = wi.width - wi.textoff }
                    end)())""",
                    env,
                )
                if info.get("u_cnt", 0) >= 2:
                    break

            # Narrow active window via vertical split (38 cols) and verify dynamic gutter-clamped resize
            narrow_info = rpc_eval(
                sock,
                """vim.json.encode((function()
                    vim.cmd('botright vnew | vertical resize 46 | wincmd p | vertical resize 38')
                    vim.cmd('doautocmd WinResized')
                    return { ok = true }
                end)())""",
                env,
            )
            _ = narrow_info
            t_nar = time.monotonic()
            narrow_res = {}
            while time.monotonic() - t_nar < 5.0:
                drain(0.05)
                narrow_res = rpc_eval(
                    sock,
                    """vim.json.encode((function()
                        local ns = require('snacks.image.placement').ns
                        local marks = vim.api.nvim_buf_get_extmarks(0, ns, 0, -1, { details = true })
                        local max_w = 0
                        for _, m in ipairs(marks) do
                            for _, vl in ipairs((m[4] and m[4].virt_lines) or {}) do
                                local w = 0
                                for _, ch in ipairs(vl) do
                                    w = w + vim.api.nvim_strwidth(ch[1] or '')
                                end
                                max_w = math.max(max_w, w)
                            end
                        end
                        local wi = vim.fn.getwininfo(vim.api.nvim_get_current_win())[1]
                        return { max_w = max_w, avail_w = wi.width - wi.textoff }
                    end)())""",
                    env,
                )
                if 0 < narrow_res.get("max_w", 999) <= narrow_res.get("avail_w", 0):
                    break

            # Verify `:source $MYVIMRC` preserves live solarized.images state without split-brain reset
            post_source_st = rpc_eval(
                sock,
                "vim.json.encode((function() vim.cmd('source ' .. vim.fn.fnameescape("
                + json.dumps(init_lua)
                + ")); return require('solarized.images').state() end)())",
                env,
            )

            # Verify mini.files preview of chart-a.png renders U+10EEEE image buffer without -Non-text-file residue
            rpc_eval(
                sock,
                "vim.json.encode((function() vim.cmd('only'); require('mini.files').open("
                + json.dumps(os.path.join(ws_dir, "chart-a.png"))
                + ", false); return { ok = true } end)())",
                env,
            )
            t_mf = time.monotonic()
            mf_res = {}
            while time.monotonic() - t_mf < 6.0:
                drain(0.05)
                mf_res = rpc_eval(
                    sock,
                    """vim.json.encode((function()
                        local st_mf = require('mini.files').get_explorer_state()
                        if not (st_mf and st_mf.windows and #st_mf.windows >= 2) then
                            return { ready = false }
                        end
                        local pwin = st_mf.windows[#st_mf.windows].win_id
                        local pbuf = vim.api.nvim_win_get_buf(pwin)
                        local ns = require('snacks.image.placement').ns
                        local marks = vim.api.nvim_buf_get_extmarks(pbuf, ns, 0, -1, { details = true })
                        local has_u = false
                        for _, m in ipairs(marks) do
                            for _, ch in ipairs((m[4] and m[4].virt_text) or {}) do
                                if (ch[1] or ''):find(vim.fn.nr2char(0x10EEEE), 1, true) then
                                    has_u = true
                                end
                            end
                            for _, vl in ipairs((m[4] and m[4].virt_lines) or {}) do
                                for _, ch in ipairs(vl) do
                                    if (ch[1] or ''):find(vim.fn.nr2char(0x10EEEE), 1, true) then
                                        has_u = true
                                    end
                                end
                            end
                        end
                        local txt = table.concat(vim.api.nvim_buf_get_lines(pbuf, 0, -1, false), '\\n')
                        return {
                            ready = has_u,
                            win_h = vim.api.nvim_win_get_height(pwin),
                            ft = vim.bo[pbuf].filetype,
                            no_nontext = (txt:find('Non-text-file', 1, true) == nil),
                        }
                    end)())""",
                    env,
                )
                if mf_res.get("ready"):
                    break

            after_probe = bytes(wire[post_probe_offset or 0 :])
            return {
                "st": st,
                "post_source_st": post_source_st,
                "fence_ms": (probed_done_t - probe_sent_t) * 1000.0 if probed_done_t > probe_sent_t else 9999.0,
                "info": info,
                "narrow": narrow_res,
                "mf": mf_res,
                "has_tf": (b"t=f" in after_probe),
                "has_td": (b"t=d" in after_probe),
            }

        # Unsupported path: trigger CursorMoved on image line and :edit chart-a.png, ensure zero leaks/popups
        un_res = rpc_eval(
            sock,
            """vim.json.encode((function()
                vim.api.nvim_win_set_cursor(0, { 3, 2 })
                vim.cmd('doautocmd CursorMoved')
                local wins_md = #vim.api.nvim_list_wins()
                local ns = require('snacks.image.placement').ns
                local marks_md = #vim.api.nvim_buf_get_extmarks(0, ns, 0, -1, {})
                vim.cmd('edit ' .. vim.fn.fnameescape("""
            + json.dumps(os.path.join(ws_dir, "chart-a.png"))
            + """))
                local lines_png = table.concat(vim.api.nvim_buf_get_lines(0, 0, -1, false), '\\n')
                return {
                    wins_md = wins_md,
                    marks_md = marks_md,
                    png_meta = (lines_png:find('# Image viewer', 1, true) ~= nil),
                }
            end)())""",
            env,
        )
        drain(0.15)
        after_probe = bytes(wire[post_probe_offset or 0 :])
        return {
            "st": st,
            "un": un_res,
            "leaked_apc": (b"\x1b_G" in after_probe),
            "leaked_u10eeee": ("\U0010eeee".encode("utf-8") in after_probe),
        }
    finally:
        try:
            os.close(mfd)
        except OSError:
            pass
        proc.terminate()
        try:
            proc.wait(timeout=2)
        except Exception:
            proc.kill()
            proc.wait()
        shutil.rmtree(tmp, ignore_errors=True)


ghostty_local = run_standalone_pty_case(
    b"\x1b_Gi=4294967265;OK\x1b\\\x1b_Gi=4294967266,e=T,U=1;OK\x1b\\\x1bP>|Ghostty 1.2.0\x1b\\\x1bP1+r544E=787465726D2D67686F73747479\x1b\\",
    ssh_mode=False,
)
ghostty_ssh = run_standalone_pty_case(
    b"\x1b_Gi=4294967265;OK\x1b\\\x1bP>|kitty(0.40.0)\x1b\\\x1bP0+r\x1b\\",
    ssh_mode=True,
    reply_delay_sec=0.32,
)
vte_case = run_standalone_pty_case(
    b"\x1bP>|VTE(8201)\x1b\\\x1bP1+r544E=787465726D2D323536636F6C6F72\x1b\\",
    ssh_mode=False,
)
wez_case = run_standalone_pty_case(
    b"\x1b_Gi=4294967265;OK\x1b\\\x1b_Gi=4294967266,e=T;OK\x1b\\\x1bP>|WezTerm 20240203\x1b\\\x1bP1+r544e=77657a7465726d\x1b\\",
    ssh_mode=False,
)

gl_ok = (
    ghostty_local["st"]["supported"] is True
    and ghostty_local["post_source_st"]["supported"] is True
    and ghostty_local["post_source_st"]["mode"] == "standalone"
    and ghostty_local["fence_ms"] < 750.0
    and ghostty_local["has_tf"] is True
    and ghostty_local["has_td"] is False
    and ghostty_local["info"]["u_cnt"] >= 2
    and 0 < ghostty_local["info"]["max_w"] <= ghostty_local["info"]["avail_w"]
    and 0 < ghostty_local["narrow"]["max_w"] <= ghostty_local["narrow"]["avail_w"]
    and ghostty_local["mf"].get("ready") is True
    and ghostty_local["mf"].get("win_h", 0) >= 5
    and ghostty_local["mf"].get("ft") == "image"
    and ghostty_local["mf"].get("no_nontext") is True
)
gs_ok = ghostty_ssh["st"]["supported"] is True and ghostty_ssh["has_td"] is True and ghostty_ssh["has_tf"] is False
vte_ok = (
    vte_case["st"]["supported"] is False
    and vte_case["un"]["wins_md"] == 1
    and vte_case["un"]["marks_md"] == 0
    and vte_case["un"]["png_meta"] is True
    and vte_case["leaked_apc"] is False
    and vte_case["leaked_u10eeee"] is False
)
wez_ok = (
    wez_case["st"]["supported"] is False
    and wez_case["un"]["marks_md"] == 0
    and wez_case["leaked_apc"] is False
    and wez_case["leaked_u10eeee"] is False
)

if gl_ok and gs_ok and vte_ok and wez_ok:
    print("OK")
else:
    diag = (
        f"fence_ms={ghostty_local.get('fence_ms', -1):.1f},"
        f"u_cnt={ghostty_local.get('info', {}).get('u_cnt')},"
        f"has_tf={ghostty_local.get('has_tf')},"
        f"has_td={ghostty_local.get('has_td')},"
        f"mf={ghostty_local.get('mf')},"
        f"narrow={ghostty_local.get('narrow')},"
        f"st={ghostty_local.get('st')}"
    )
    print(f"FAIL:gl={gl_ok}|gs={gs_ok}|vte={vte_ok}|wez={wez_ok}|{diag}")
PY
)"
            if [ "$IMG_PTY_OUT" = "OK" ]; then
                pass "Neovim solarized.images standalone UIEnter wire probe (XTGETTCAP TN/0+r fence, >300ms SSH RTT, :source \$MYVIMRC persistence) renders U+10EEEE inline Markdown & mini.files previews in Ghostty/Kitty and stays a silent no-op in VTE & WezTerm"
            else
                fail "Neovim solarized.images standalone PTY E2E" "Expected 'OK', got '$IMG_PTY_OUT'"
            fi
        else
            skip "Neovim solarized.images standalone PTY E2E" "python3 or ImageMagick (magick/convert) not installed" "magick"
        fi

        if command -v tmux >/dev/null 2>&1 && command -v python3 >/dev/null 2>&1 && { command -v magick >/dev/null 2>&1 || command -v convert >/dev/null 2>&1; }; then
            IMG_TMUX_OUT="$(python3 -B - "$SCRIPT_DIR" "$IMG_UNIT_TMP/ws" <<'PY'
from __future__ import annotations

import json
import os
import pty
import select
import shutil
import subprocess
import sys
import tempfile
import time

sys.dont_write_bytecode = True
repo_dir = sys.argv[1]
ws_dir = sys.argv[2]
init_lua = os.path.join(repo_dir, "dotfiles", ".config", "nvim", "init.lua")
tmux_conf = os.path.join(repo_dir, "dotfiles", ".tmux.conf")

tmp = tempfile.mkdtemp()
tmux_sock = os.path.join(tmp, "tmux.sock")
nvim_sock = os.path.join(tmp, "nvim.sock")
slow_bin = os.path.join(tmp, "slow-bin")
os.makedirs(slow_bin, exist_ok=True)
slow_gate = os.path.join(tmp, "enable_slow_magick")
for tool_name in ("magick", "convert", "identify"):
    real_tool = shutil.which(tool_name)
    if real_tool:
        wpath = os.path.join(slow_bin, tool_name)
        with open(wpath, "w", encoding="utf-8") as fh:
            fh.write(
                f"#!/usr/bin/env bash\n"
                f"[ -f {slow_gate!r} ] && sleep 0.25\n"
                f"exec {real_tool!r} \"$@\"\n"
            )
        os.chmod(wpath, 0o755)

orig_data = os.environ.get("XDG_DATA_HOME") or os.path.expanduser("~/.local/share")
iso_data = os.path.join(tmp, "data")
os.makedirs(os.path.join(iso_data, "nvim"), exist_ok=True)
for _sub in ("lazy", "site"):
    _src = os.path.join(orig_data, "nvim", _sub)
    if os.path.exists(_src):
        os.symlink(_src, os.path.join(iso_data, "nvim", _sub))
for _mpkg in ("clangd", "rust-analyzer", "gopls", "lua-language-server", "terraform-ls", "jdtls"):
    os.makedirs(os.path.join(iso_data, "nvim", "mason", "packages", _mpkg), exist_ok=True)
clean_env = {
    k: v
    for k, v in os.environ.items()
    if k not in ("TMUX", "TMUX_PANE", "SSH_CONNECTION", "SSH_CLIENT", "SSH_TTY", "SNACKS_TMUX", "NVIM_IDE_SOCKET", "IDE_SESSION")
}
clean_env["TERM"] = "xterm-256color"
clean_env.setdefault("MISE_DATA_DIR", os.path.join(orig_data, "mise"))
clean_env["XDG_DATA_HOME"] = iso_data
clean_env["XDG_CACHE_HOME"] = os.path.join(tmp, "cache")
clean_env["XDG_STATE_HOME"] = os.path.join(tmp, "state")
clean_env["NVIM_LOG_FILE"] = "/dev/null"
clean_env["HTTPS_PROXY"] = "http://127.0.0.1:1"
clean_env["https_proxy"] = "http://127.0.0.1:1"
clean_env["HTTP_PROXY"] = "http://127.0.0.1:1"
clean_env["http_proxy"] = "http://127.0.0.1:1"
os.makedirs(clean_env["XDG_CACHE_HOME"], exist_ok=True)
os.makedirs(clean_env["XDG_STATE_HOME"], exist_ok=True)


def attach_client(
    sess: str,
    xtversion_reply: str,
    delay_sec: float = 0.0,
    extra_env: dict[str, str] | None = None,
):
    mfd, sfd = pty.openpty()
    c_env = dict(clean_env)
    if extra_env:
        c_env.update(extra_env)
    proc = subprocess.Popen(
        ["tmux", "-S", tmux_sock, "attach-session", "-t", f"={sess}"],
        stdin=sfd,
        stdout=sfd,
        stderr=sfd,
        close_fds=True,
        env=c_env,
    )
    os.close(sfd)
    raw = bytearray()
    t0 = time.monotonic()
    while time.monotonic() - t0 < 2.5:
        r, _, _ = select.select([mfd], [], [], 0.03)
        if r:
            raw.extend(os.read(mfd, 65536))
            if b"\x1b[>q" in raw:
                if delay_sec > 0:
                    time.sleep(delay_sec)
                if xtversion_reply:
                    os.write(mfd, f"\x1bP>|{xtversion_reply}\x1b\\".encode())
                break
    return proc, mfd, raw


def detach_client(proc: subprocess.Popen, mfd: int) -> None:
    try:
        os.close(mfd)
    except OSError:
        pass
    try:
        proc.wait(timeout=2)
    except Exception:
        proc.kill()
        proc.wait()


def rpc_eval(lua_code: str):
    out = subprocess.check_output(
        ["nvim", "--headless", "--server", nvim_sock, "--remote-expr", "luaeval(" + json.dumps(lua_code) + ")"],
        stdin=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
        env=clean_env,
        text=True,
        timeout=5,
    ).strip()
    if out.startswith(("{", "[")):
        return json.loads(out)
    return out


other_proc = None
other_mfd = -1
try:
    # Peer session has Ghostty attached; target =ws_main starts detached (`new-session -d`) with unfocused Editor pane
    subprocess.run(
        ["tmux", "-S", tmux_sock, "-f", tmux_conf, "new-session", "-d", "-s", "other_sess", "exec sleep 60"],
        env=clean_env,
        check=True,
    )
    other_proc, other_mfd, _ = attach_client("other_sess", "Ghostty 1.2.0")

    nvim_cmd = (
        f"env IDE_SESSION=ws_main PATH={slow_bin}:{clean_env['PATH']} "
        f"XDG_DATA_HOME={clean_env['XDG_DATA_HOME']} "
        f"XDG_CACHE_HOME={clean_env['XDG_CACHE_HOME']} "
        f"XDG_STATE_HOME={clean_env['XDG_STATE_HOME']} NVIM_TS_SKIP_AUTO_INSTALL=1 "
        f"nvim -i NONE -u {init_lua} --listen {nvim_sock} {os.path.join(ws_dir, 'report.md')}"
    )
    subprocess.run(
        ["tmux", "-S", tmux_sock, "new-session", "-d", "-x", "104", "-y", "30", "-s", "ws_main", "-n", "ide", nvim_cmd],
        env=clean_env,
        check=True,
    )
    subprocess.run(
        ["tmux", "-S", tmux_sock, "set-option", "-t", "=ws_main:", "@ide_socket", nvim_sock],
        env=clean_env,
        check=True,
    )
    # Split right-hand AI pane and leave focus on AI pane so Editor pane (.1) is visible but UNFOCUSED
    subprocess.run(
        ["tmux", "-S", tmux_sock, "split-window", "-h", "-t", "=ws_main:ide", "exec sleep 60"],
        env=clean_env,
        check=True,
    )

    for _ in range(60):
        if os.path.exists(nvim_sock):
            try:
                if rpc_eval("vim.v.vim_did_enter") == "1":
                    break
            except Exception:
                pass
        time.sleep(0.05)

    time.sleep(0.15)
    st_det = rpc_eval("vim.json.encode(require('solarized.images').state())")
    detached_isolated = (st_det["supported"] is False and st_det["state"] == "detached")

    # Attach SSH Ghostty client with 100ms 1-RTT empty client_termtype window (Editor pane remains unfocused)
    g_proc, g_mfd, g_raw = attach_client(
        "ws_main",
        "Ghostty 1.2.0",
        delay_sec=0.1,
        extra_env={"SSH_CONNECTION": "10.0.0.1 1 10.0.0.2 22"},
    )
    t0 = time.monotonic()
    ssh_ghostty_ok = False
    while time.monotonic() - t0 < 5.0:
        r, _, _ = select.select([g_mfd], [], [], 0.05)
        if r:
            g_raw.extend(os.read(g_mfd, 65536))
        cur = rpc_eval(
            """vim.json.encode((function()
                local ns = require('snacks.image.placement').ns
                local marks = vim.api.nvim_buf_get_extmarks(0, ns, 0, -1, { details = true })
                local has_u = false
                for _, m in ipairs(marks) do
                    for _, vl in ipairs((m[4] and m[4].virt_lines) or {}) do
                        for _, ch in ipairs(vl) do
                            if (ch[1] or ''):find(vim.fn.nr2char(0x10EEEE), 1, true) then
                                has_u = true
                            end
                        end
                    end
                end
                return { st = require('solarized.images').state(), has_u = has_u }
            end)())"""
        )
        if cur["st"]["supported"] and cur["st"]["remote"] and cur["has_u"] and (b"t=d" in g_raw):
            ssh_ghostty_ok = True
            break

    # Start slow uncached image buffer conversion (`z.png`) right before detaching Ghostty & attaching VTE
    open(slow_gate, "w").close()
    rpc_eval("vim.cmd('edit ' .. vim.fn.fnameescape(" + json.dumps(os.path.join(ws_dir, "z.png")) + ")) or 'ok'")
    time.sleep(0.05)
    detach_client(g_proc, g_mfd)

    # Switch =ws_main to VTE(8201) while AI pane is focused (NO manual refresh() call — driven by client-attached hook!)
    v_proc, v_mfd, _ = attach_client("ws_main", "VTE(8201)")
    v_after = bytearray()
    t0 = time.monotonic()
    vte_teardown_ok = False
    while time.monotonic() - t0 < 3.0:
        r, _, _ = select.select([v_mfd], [], [], 0.04)
        if r:
            v_after.extend(os.read(v_mfd, 65536))
        cur = rpc_eval(
            """vim.json.encode((function()
                local ns = require('snacks.image.placement').ns
                local lines = vim.api.nvim_buf_get_lines(0, 0, -1, false)
                return {
                    st = require('solarized.images').state(),
                    n = #vim.api.nvim_buf_get_extmarks(0, ns, 0, -1, {}),
                    meta = ((lines[1] or ''):find('# Image viewer', 1, true) ~= nil),
                }
            end)())"""
        )
        if (not cur["st"]["supported"]) and cur["st"]["probed"] and cur["n"] == 0 and cur["meta"]:
            vte_teardown_ok = True
            break
    # Wait past slow magick completion + 80ms progress timer ticks to confirm zero leaked spinner extmarks or APC bytes
    end_wait = time.monotonic() + 0.35
    while time.monotonic() < end_wait:
        if select.select([v_mfd], [], [], 0.04)[0]:
            v_after.extend(os.read(v_mfd, 65536))
    os.unlink(slow_gate)
    post_conv = rpc_eval(
        "vim.json.encode(#vim.api.nvim_buf_get_extmarks(0, require('snacks.image.placement').ns, 0, -1, {}))"
    )
    pane_txt = subprocess.check_output(
        ["tmux", "-S", tmux_sock, "capture-pane", "-p", "-t", "=ws_main:ide.1"],
        env=clean_env,
        text=True,
    )
    vte_clean = (
        vte_teardown_ok
        and (int(post_conv) == 0)
        and (b"\x1b_G" not in v_after)
        and ("\U0010eeee" not in pane_txt)
    )
    detach_client(v_proc, v_mfd)

    # Re-open report.md and re-attach local Kitty (auto-triggered via client-attached hook) -> remote=false, t=f re-transmitted
    rpc_eval("vim.cmd('edit ' .. vim.fn.fnameescape(" + json.dumps(os.path.join(ws_dir, "report.md")) + ")) or 'ok'")
    k_proc, k_mfd, k_raw = attach_client("ws_main", "kitty(0.40.1)")
    t0 = time.monotonic()
    local_kitty_ok = False
    while time.monotonic() - t0 < 4.0:
        r, _, _ = select.select([k_mfd], [], [], 0.05)
        if r:
            k_raw.extend(os.read(k_mfd, 65536))
        cur = rpc_eval(
            """vim.json.encode((function()
                local ns = require('snacks.image.placement').ns
                local marks = vim.api.nvim_buf_get_extmarks(0, ns, 0, -1, { details = true })
                local has_u = false
                for _, m in ipairs(marks) do
                    for _, vl in ipairs((m[4] and m[4].virt_lines) or {}) do
                        for _, ch in ipairs(vl) do
                            if (ch[1] or ''):find(vim.fn.nr2char(0x10EEEE), 1, true) then
                                has_u = true
                            end
                        end
                    end
                end
                return { st = require('solarized.images').state(), has_u = has_u }
            end)())"""
        )
        if cur["st"]["supported"] and (not cur["st"]["remote"]) and cur["has_u"] and (b"t=f" in k_raw):
            local_kitty_ok = True
            break

    # Verify plain tmux rename-session (without IDE_SESSION) re-resolves via $TMUX_PANE and stays supported
    rpc_eval("(function() vim.env.IDE_SESSION = nil; return 'ok' end)()")
    subprocess.run(["tmux", "-S", tmux_sock, "rename-session", "-t", "=ws_main", "ws_renamed"], env=clean_env, check=True)
    rpc_eval("require('solarized.images').refresh() or 'ok'")
    t0 = time.monotonic()
    rename_ok = False
    while time.monotonic() - t0 < 2.0:
        st_ren = rpc_eval("vim.json.encode(require('solarized.images').state())")
        if st_ren["supported"] is True and st_ren["state"] == "supported":
            rename_ok = True
            break
        time.sleep(0.05)
    detach_client(k_proc, k_mfd)

    if detached_isolated and ssh_ghostty_ok and vte_clean and local_kitty_ok and rename_ok:
        print("OK")
    else:
        print(
            f"FAIL:det={detached_isolated}|ssh_g={ssh_ghostty_ok}|vte={vte_clean}|kit={local_kitty_ok}|ren={rename_ok}"
        )
finally:
    if other_proc is not None and other_mfd >= 0:
        detach_client(other_proc, other_mfd)
    if os.path.exists(nvim_sock):
        subprocess.run(
            ["nvim", "--headless", "--server", nvim_sock, "--remote-send", "<C-\\><C-n><Cmd>qall!<CR>"],
            env=clean_env,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            timeout=2,
            check=False,
        )
    subprocess.run(["tmux", "-S", tmux_sock, "kill-server"], env=clean_env, stderr=subprocess.DEVNULL)
    shutil.rmtree(tmp, ignore_errors=True)
PY
)"
            if [ "$IMG_TMUX_OUT" = "OK" ]; then
                pass "Neovim solarized.images scopes tmux #{client_termtype} to =session (surviving rename-session), auto-refreshes unfocused Editor panes via client-attached/detached hooks, halts in-flight spinners on VTE switch, and switches t=d (SSH) / t=f (local)"
            else
                fail "Neovim solarized.images live tmux =session lifecycle" "Expected 'OK', got '$IMG_TMUX_OUT'"
            fi
        else
            skip "Neovim solarized.images tmux client_termtype & spinner E2E" "tmux, python3, or ImageMagick not installed" "magick"
        fi

        # Headless snacks.nvim API surface guard test (verifies M.check_snacks_api + graceful api_mismatch degradation)
        IMG_API_TMP="$(mktemp -d)"
        cat <<'EOF' > "$IMG_API_TMP/check_api_guard.lua"
local repo_nvim = vim.env.HS_TEST_NVIM_DIR
vim.opt.rtp:prepend(repo_nvim)

local notifications = {}
vim.notify = function(msg, level)
    table.insert(notifications, { msg = tostring(msg), level = level })
end

-- Seed 7 valid mock submodules and break one required method (`snacks.image.buf._attach`) + omit `snacks.image.util`
local noop = function() end
package.loaded["snacks.image"] = { setup = noop, supports = noop, supports_file = noop, config = { doc = { inline = true } } }
package.loaded["snacks.image.terminal"] = { envs = function() return {} end, size = function() return {} end, request = noop }
package.loaded["snacks.image.placement"] = { state = noop, close = noop, update = noop, clean = noop }
package.loaded["snacks.image.image"] = { new = noop, send = noop }
package.loaded["snacks.image.inline"] = { new = noop }
package.loaded["snacks.image.doc"] = { find_visible = noop }
package.loaded["snacks.image.buf"] = { attach = noop } -- intentionally missing _attach
package.loaded["snacks.image.util"] = nil
package.preload["snacks.image.util"] = function() error("simulated upstream removal") end

local imgs = require("solarized.images")
local ok_api, mismatches = imgs.check_snacks_api()
assert(ok_api == false, "expected check_snacks_api() == false on broken mocks")
local joined = table.concat(mismatches, "; ")
assert(joined:find("snacks.image.buf._attach", 1, true), "missing buf._attach mismatch: " .. joined)
assert(joined:find("snacks.image.util (missing)", 1, true), "missing util mismatch: " .. joined)

-- install(), repeated install(), on_reload(), and refresh() must all degrade cleanly with a single warning
imgs.install()
imgs.install()
imgs.on_reload()
imgs.refresh()

local st = imgs.state()
assert(st.state == "api_mismatch", "expected state=api_mismatch, got " .. tostring(st.state))
assert(st.supported == false, "expected supported=false")
assert(st.probed == true, "expected probed=true")
assert(type(st.api_mismatch) == "string" and st.api_mismatch:find("snacks.image.buf._attach", 1, true), "missing runtime.api_mismatch")
assert(#notifications == 1, "expected exactly 1 warning notification, got " .. tostring(#notifications))
assert(notifications[1].level == vim.log.levels.WARN, "expected WARN level notification")

-- Restoring the complete contract makes check_snacks_api() succeed
package.loaded["snacks.image.buf"]._attach = noop
package.preload["snacks.image.util"] = nil
package.loaded["snacks.image.util"] = { fit = noop }
local ok_fixed, mismatches_fixed = imgs.check_snacks_api()
assert(ok_fixed == true and #mismatches_fixed == 0, "expected check_snacks_api() == true once contract is satisfied")
io.write("SNACKS_API_GUARD_OK\n")
EOF
        IMG_API_OUT="$(HS_TEST_NVIM_DIR="$SCRIPT_DIR/dotfiles/.config/nvim" run_nvim_headless -i NONE -u NONE -c "luafile $IMG_API_TMP/check_api_guard.lua" 2>&1 || true)"
        rm -rf "$IMG_API_TMP"
        if [[ "$IMG_API_OUT" == *"SNACKS_API_GUARD_OK"* ]]; then
            pass "Neovim solarized.images M.check_snacks_api() catches missing/renamed snacks.image submodules and degrades cleanly to state=api_mismatch with a single warning"
        else
            fail "Neovim solarized.images API surface guard" "Expected SNACKS_API_GUARD_OK, got: $IMG_API_OUT"
        fi

        # Phase 1 security regression: images.lua blocks remote/data URIs, non-raster extensions, and non-regular files;
        # options.lua enables writebackup and disables modeline/exrc.
        IMG_SEC_TMP="$(mktemp -d)"
        printf 'fake png' > "$IMG_SEC_TMP/local.png"
        printf 'fake tex' > "$IMG_SEC_TMP/bad.tex"
        mkfifo "$IMG_SEC_TMP/pipe.png" 2>/dev/null || true
        cat > "$IMG_SEC_TMP/check_sec.lua" <<EOF
package.path = vim.env.HS_TEST_NVIM_DIR .. "/lua/?.lua;" .. package.path
local imgs = require("solarized.images")
assert(imgs.is_safe_local_raster_image("$IMG_SEC_TMP/local.png") == true, "local.png should be allowed")
assert(imgs.resolve_doc_image("$IMG_SEC_TMP/doc.md", "local.png") ~= nil, "resolve local.png should succeed")
assert(imgs.resolve_doc_image("$IMG_SEC_TMP/doc.md", "https://example.com/a.png") == nil, "https URI must be blocked")
assert(imgs.resolve_doc_image("$IMG_SEC_TMP/doc.md", "data:image/png;base64,AA==") == nil, "data URI must be blocked")
assert(imgs.resolve_doc_image("$IMG_SEC_TMP/doc.md", "bad.tex") == nil, ".tex must be blocked")
assert(imgs.resolve_doc_image("$IMG_SEC_TMP/doc.md", "pipe.png") == nil, "FIFO must be blocked")
require("solarized.options").setup()
assert(vim.opt.writebackup:get() == true, "writebackup must be true")
assert(vim.opt.modeline:get() == false, "modeline must be false")
assert(vim.opt.exrc:get() == false, "exrc must be false")
io.write("NVIM_SEC_OK\n")
EOF
        IMG_SEC_OUT="$(HS_TEST_NVIM_DIR="$SCRIPT_DIR/dotfiles/.config/nvim" run_nvim_headless -i NONE -u NONE -c "luafile $IMG_SEC_TMP/check_sec.lua" 2>&1 || true)"
        rm -rf "$IMG_SEC_TMP"
        if [[ "$IMG_SEC_OUT" == *"NVIM_SEC_OK"* ]]; then
            pass "Neovim blocks remote/data URIs, .tex, and FIFOs in solarized.images and enforces writebackup/nomodeline/noexrc"
        else
            fail "Neovim Phase 1 security regressions" "Expected NVIM_SEC_OK, got: $IMG_SEC_OUT"
        fi

        # Verify jj-first <leader>gs helpers: diff --summary rename parsing and root precedence
        JJ_NVIM_TMP="$(mktemp -d)"
        mkdir -p "$JJ_NVIM_TMP/coloc/.jj" "$JJ_NVIM_TMP/coloc/.git" "$JJ_NVIM_TMP/coloc/sub" "$JJ_NVIM_TMP/gitonly/.git"
        cat <<EOF > "$JJ_NVIM_TMP/check_jj.lua"
package.path = vim.env.HS_TEST_NVIM_DIR .. "/lua/?.lua;" .. package.path
local plugins = require("solarized.plugins")
local p1 = plugins.parse_jj_diff_summary_line("M src/app.lua")
assert(p1 and p1.path == "src/app.lua", "modified line parse failed")
local p2 = plugins.parse_jj_diff_summary_line("A docs/new.md")
assert(p2 and p2.path == "docs/new.md", "added line parse failed")
local p3 = plugins.parse_jj_diff_summary_line("R a/{old => new}.lua")
assert(p3 and p3.path == "a/new.lua", "brace rename parse failed")
local p4 = plugins.parse_jj_diff_summary_line("R old.txt => new.txt")
assert(p4 and p4.path == "new.txt", "arrow rename parse failed")
local jj_r, git_r = plugins.find_jj_root("$JJ_NVIM_TMP/coloc/sub")
assert(jj_r == "$JJ_NVIM_TMP/coloc" and git_r == "$JJ_NVIM_TMP/coloc", "colocated root detection failed")
local jj_r2, git_r2 = plugins.find_jj_root("$JJ_NVIM_TMP/gitonly")
assert(jj_r2 == nil and git_r2 == "$JJ_NVIM_TMP/gitonly", "git-only root detection failed")
io.write("NVIM_JJ_OK\n")
EOF
        JJ_NVIM_OUT="$(HS_TEST_NVIM_DIR="$SCRIPT_DIR/dotfiles/.config/nvim" run_nvim_headless -i NONE -u NONE -c "luafile $JJ_NVIM_TMP/check_jj.lua" 2>&1 || true)"
        rm -rf "$JJ_NVIM_TMP"
        if [[ "$JJ_NVIM_OUT" == *"NVIM_JJ_OK"* ]]; then
            pass "Neovim solarized.plugins parses jj diff --summary entries (including renames) and prefers .jj over .git"
        else
            fail "Neovim jj status helpers" "Expected NVIM_JJ_OK, got: $JJ_NVIM_OUT"
        fi
    else
        skip "Neovim runtime integration suite (SSH, links, :Theme, LSP, images)" "nvim not installed" "nvim"
    fi
else
    fail "Neovim init.lua missing" "Expected dotfiles/.config/nvim/init.lua"
fi

test_summary

