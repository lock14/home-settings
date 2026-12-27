# Standalone Bash Color Theme CLI, Interactive Preview, Wrapper, & Tab Completion (Bash 3.2+ compatible)
# shellcheck shell=bash
# Provides full built-in + custom user theme switching when bin/theme is absent, and wraps bin/theme when installed.

_hs_bash_nth_weekday_num() {
    local y="$1" m="$2" nth="$3" dow="$4"
    local leap=0 max_d=31
    (( (y % 4 == 0 && y % 100 != 0) || (y % 400 == 0) )) && leap=1
    case "$m" in
        4|6|9|11) max_d=30 ;;
        2) max_d=$(( 28 + leap )) ;;
    esac
    local -a t_tab=(0 3 2 5 0 3 5 1 4 6 2 4)
    local sy="$y"
    (( m < 3 )) && sy=$(( sy - 1 ))
    local sun0_first=$(( (sy + sy / 4 - sy / 100 + sy / 400 + t_tab[m - 1] + 1) % 7 ))
    local mon0_first=$(( (sun0_first + 6) % 7 ))
    local day=1
    if [ "$nth" -eq -1 ]; then
        local mon0_last=$(( (mon0_first + max_d - 1) % 7 ))
        day=$(( max_d - ((mon0_last - dow + 7) % 7) ))
    else
        day=$(( 1 + ((dow - mon0_first + 7) % 7) + (nth - 1) * 7 ))
    fi
    printf '%d' "$(( y * 10000 + m * 100 + day ))"
}

# Pure-Bash Gregorian Easter + movable/fixed US holiday schedule (1:1 with bin/theme)
_hs_bash_nearest_holiday() {
    local ymd="${THEME_HOLIDAY_DATE:-}"
    ymd="${ymd#"${ymd%%[![:space:]]*}"}"
    ymd="${ymd%"${ymd##*[![:space:]]}"}"
    if [ -z "$ymd" ]; then
        printf -v ymd '%(%Y-%m-%d)T' -1 2>/dev/null || ymd="$(date +%Y-%m-%d 2>/dev/null || echo 2026-01-01)"
    fi
    if ! [[ "$ymd" =~ ^([0-9]{4})-([0-9]{2})-([0-9]{2})$ ]]; then
        echo "Error: invalid THEME_HOLIDAY_DATE '$ymd' (expected YYYY-MM-DD)." >&2
        return 1
    fi
    local yr=$((10#${BASH_REMATCH[1]})) mo=$((10#${BASH_REMATCH[2]})) da=$((10#${BASH_REMATCH[3]}))
    local max_da=31
    case "$mo" in
        4|6|9|11) max_da=30 ;;
        2)
            if (( (yr % 4 == 0 && yr % 100 != 0) || (yr % 400 == 0) )); then
                max_da=29
            else
                max_da=28
            fi
            ;;
    esac
    if [ "$mo" -lt 1 ] || [ "$mo" -gt 12 ] || [ "$da" -lt 1 ] || [ "$da" -gt "$max_da" ]; then
        echo "Error: invalid THEME_HOLIDAY_DATE '$ymd'." >&2
        return 1
    fi
    local today_num=$(( yr * 10000 + mo * 100 + da )) cy
    local best_num=99999999 best_slug="" cand_num=0
    for cy in "$yr" $((yr + 1)); do
        local ea=$(( cy % 19 )) eb=$(( cy / 100 )) ec=$(( cy % 100 ))
        local ed=$(( eb / 4 )) ee=$(( eb % 4 )) ef=$(( (eb + 8) / 25 ))
        local eg=$(( (eb - ef + 1) / 3 ))
        local eh=$(( (19 * ea + eb - ed - eg + 15) % 30 ))
        local ei=$(( ec / 4 )) ek=$(( ec % 4 ))
        local el=$(( ((32 + 2 * ee + 2 * ei - eh - ek) % 7 + 7) % 7 ))
        local em=$(( (ea + 11 * eh + 22 * el) / 451 ))
        local emon=$(( (eh + el - 7 * em + 114) / 31 ))
        local eday=$(( ((eh + el - 7 * em + 114) % 31) + 1 ))
        local easter_num=$(( cy * 10000 + emon * 100 + eday ))
        local nov1_dow=$(( (cy + cy / 4 - cy / 100 + cy / 400 + 3) % 7 ))
        local tg_day=$(( 1 + ((4 - nov1_dow + 7) % 7) + 21 ))
        local tg_num=$(( cy * 10000 + 1100 + tg_day ))

# BEGIN GENERATED HOLIDAY SCHEDULE
        cand_num=$(( cy * 10000 + 101 )); if [ "$cand_num" -ge "$today_num" ] && [ "$cand_num" -lt "$best_num" ]; then best_num="$cand_num"; best_slug="new-years"; fi
        cand_num=$(( cy * 10000 + 214 )); if [ "$cand_num" -ge "$today_num" ] && [ "$cand_num" -lt "$best_num" ]; then best_num="$cand_num"; best_slug="valentines"; fi
        cand_num=$(( cy * 10000 + 317 )); if [ "$cand_num" -ge "$today_num" ] && [ "$cand_num" -lt "$best_num" ]; then best_num="$cand_num"; best_slug="st-patricks"; fi
        cand_num=$easter_num; if [ "$cand_num" -ge "$today_num" ] && [ "$cand_num" -lt "$best_num" ]; then best_num="$cand_num"; best_slug="easter"; fi
        cand_num=$(( cy * 10000 + 704 )); if [ "$cand_num" -ge "$today_num" ] && [ "$cand_num" -lt "$best_num" ]; then best_num="$cand_num"; best_slug="independence-day"; fi
        cand_num=$(( cy * 10000 + 1031 )); if [ "$cand_num" -ge "$today_num" ] && [ "$cand_num" -lt "$best_num" ]; then best_num="$cand_num"; best_slug="halloween"; fi
        cand_num=$tg_num; if [ "$cand_num" -ge "$today_num" ] && [ "$cand_num" -lt "$best_num" ]; then best_num="$cand_num"; best_slug="thanksgiving"; fi
        cand_num=$(( cy * 10000 + 1225 )); if [ "$cand_num" -ge "$today_num" ] && [ "$cand_num" -lt "$best_num" ]; then best_num="$cand_num"; best_slug="christmas"; fi
# END GENERATED HOLIDAY SCHEDULE
    done
    REPLY="${best_slug:-new-years}"
    return 0
}

_hs_bash_collect_all_slugs() {
    _HS_ALL_SLUGS=("${_HS_BUILTIN_THEME_ORDER[@]}")
    _hs_bash_user_theme_dirs
    local -a custom_slugs=() cands=() repo_cands=()
    local udir cand stem cid s d_idx dup had_fg=0 had_ng=0
    shopt -q failglob && had_fg=1
    shopt -q nullglob && had_ng=1
    shopt -u failglob
    shopt -s nullglob
    if [ -n "${_HS_BASHRC_REPO_ROOT:-}" ] && [ -d "$_HS_BASHRC_REPO_ROOT/colors/themes" ]; then
        repo_cands=("$_HS_BASHRC_REPO_ROOT/colors/themes"/*.theme)
    fi
    for ((d_idx = 0; d_idx < ${#_HS_USER_DIRS[@]}; d_idx++)); do
        udir="${_HS_USER_DIRS[$d_idx]}"
        [ -d "$udir" ] && cands+=("$udir"/*.theme "$udir"/*.conf)
    done
    (( had_ng == 0 )) && shopt -u nullglob
    (( had_fg == 1 )) && shopt -s failglob
    for cand in ${repo_cands[@]+"${repo_cands[@]}"}; do
        [ -r "$cand" ] || continue
        stem="${cand##*/}"
        stem="${stem%.*}"
        _hs_bash_parse_file "$cand" || continue
        _hs_bash_norm_slug "${_HS_RAW_ID:-$stem}"
        cid="$REPLY"
        [[ "$cid" =~ ^[a-z0-9][a-z0-9-]*$ ]] || continue
        dup=0
        for s in "${_HS_ALL_SLUGS[@]}"; do
            if [ "$s" = "$cid" ]; then dup=1; break; fi
        done
        [ "$dup" -eq 0 ] && _HS_ALL_SLUGS+=("$cid")
    done
    for cand in ${cands[@]+"${cands[@]}"}; do
        [ -r "$cand" ] || continue
        stem="${cand##*/}"
        stem="${stem%.*}"
        [ "$stem" = "active-theme" ] && continue
        _hs_bash_parse_file "$cand" || continue
        _hs_bash_norm_slug "${_HS_RAW_ID:-$stem}"
        cid="$REPLY"
        [[ "$cid" =~ ^[a-z0-9][a-z0-9-]*$ && "$cid" != "active-theme" ]] || continue
        dup=0
        for s in "${_HS_ALL_SLUGS[@]}" ${custom_slugs[@]+"${custom_slugs[@]}"}; do
            if [ "$s" = "$cid" ]; then dup=1; break; fi
        done
        [ "$dup" -eq 0 ] && custom_slugs+=("$cid")
    done
    if [ "${#custom_slugs[@]}" -gt 0 ]; then
        local i j tmp
        for ((i = 0; i < ${#custom_slugs[@]}; i++)); do
            for ((j = i + 1; j < ${#custom_slugs[@]}; j++)); do
                if [[ "${custom_slugs[j]}" < "${custom_slugs[i]}" ]]; then
                    tmp="${custom_slugs[i]}"
                    custom_slugs[i]="${custom_slugs[j]}"
                    custom_slugs[j]="$tmp"
                fi
            done
        done
        _HS_ALL_SLUGS+=("${custom_slugs[@]}")
    fi
}

_hs_bash_emit_active_theme_file() {
    cat <<EOF
# Generated by standalone theme() — Active Theme: $_HS_C_ID
THEME_ID="$_HS_C_ID"
THEME_LABEL="$_HS_C_LABEL"
THEME_MODE="$_HS_C_MODE"
BAT_THEME_NAME="$_HS_C_BAT"
BASE03="$_HS_C_B03"
BASE02="$_HS_C_B02"
BASE04="$_HS_C_B04"
BASE01="$_HS_C_B01"
BASE00="$_HS_C_B00"
BASE0="$_HS_C_B0"
BASE1="$_HS_C_B1"
BASE2="$_HS_C_B2"
BASE3="$_HS_C_B3"
YELLOW="$_HS_C_YEL"
ORANGE="$_HS_C_ORA"
RED="$_HS_C_RED"
MAGENTA="$_HS_C_MAG"
VIOLET="$_HS_C_VIO"
BLUE="$_HS_C_BLU"
CYAN="$_HS_C_CYA"
GREEN="$_HS_C_GRN"
MIX_GREEN="$_HS_C_MGRN"
MIX_RED="$_HS_C_MRED"
MIX_YELLOW="$_HS_C_MYEL"
MIX_BLUE="$_HS_C_MBLU"
MIX_MAGENTA="$_HS_C_MMAG"
MIX_BASE1="$_HS_C_MB1"
EOF
}

_hs_bash_emit_theme_env_sh() {
    local b03 b02 b01 b00 b0 b1 b2 yel ora red mag vio blu cya grn ls_str
    _hs_bash_rgb_semi "$_HS_C_B03"; b03="$REPLY"
    _hs_bash_rgb_semi "$_HS_C_B02"; b02="$REPLY"
    _hs_bash_rgb_semi "$_HS_C_B01"; b01="$REPLY"
    _hs_bash_rgb_semi "$_HS_C_B00"; b00="$REPLY"
    _hs_bash_rgb_semi "$_HS_C_B0";  b0="$REPLY"
    _hs_bash_rgb_semi "$_HS_C_B1";  b1="$REPLY"
    _hs_bash_rgb_semi "$_HS_C_B2";  b2="$REPLY"
    _hs_bash_rgb_semi "$_HS_C_YEL"; yel="$REPLY"
    _hs_bash_rgb_semi "$_HS_C_ORA"; ora="$REPLY"
    _hs_bash_rgb_semi "$_HS_C_RED"; red="$REPLY"
    _hs_bash_rgb_semi "$_HS_C_MAG"; mag="$REPLY"
    _hs_bash_rgb_semi "$_HS_C_VIO"; vio="$REPLY"
    _hs_bash_rgb_semi "$_HS_C_BLU"; blu="$REPLY"
    _hs_bash_rgb_semi "$_HS_C_CYA"; cya="$REPLY"
    _hs_bash_rgb_semi "$_HS_C_GRN"; grn="$REPLY"
    _hs_bash_build_truecolor_ls_colors "$b03" "$b02" "$b01" "$b0" "$b2" "$yel" "$ora" "$red" "$mag" "$vio" "$blu" "$cya" "$grn"
    ls_str="$REPLY"
    local os_icon_line="unset _HS_PROMPT_OS_ICON"
    if _hs_bash_holiday_icon "$_HS_C_ID"; then
        local _esc_icon="${REPLY//\'/\'\\\'\'}"
        os_icon_line="export _HS_PROMPT_OS_ICON='${_esc_icon}'"
    fi
    cat <<EOF
# Generated by standalone theme() — Active Theme: $_HS_C_ID
export HOME_SETTINGS_THEME='${_HS_C_ID}'
export HOME_SETTINGS_THEME_MODE='${_HS_C_MODE}'
export BAT_THEME='${_HS_C_BAT}'
export FZF_DEFAULT_OPTS='--color=bg+:${_HS_C_B02},bg:${_HS_C_B03},spinner:${_HS_C_GRN},hl:${_HS_C_B01} --color=fg:${_HS_C_B0},header:${_HS_C_B01},info:${_HS_C_YEL},pointer:${_HS_C_GRN} --color=marker:${_HS_C_GRN},fg+:${_HS_C_B1},prompt:${_HS_C_YEL},hl+:${_HS_C_BLU} --color=border:${_HS_C_B01},separator:${_HS_C_B01},label:${_HS_C_B01},gutter:${_HS_C_B03} --layout=reverse --border=rounded --info=inline'
export EZA_COLORS="di=38;2;${blu}:ex=38;2;${grn}:fi=38;2;${b0}:pi=38;2;${yel}:so=38;2;${mag}:bd=38;2;${mag}:cd=38;2;${mag}:ln=38;2;${cya}:or=38;2;${red}:xx=38;2;${b01}:da=38;2;${b0}:hd=4;38;2;${b1}:lp=38;2;${b0}:cc=38;2;${ora}:bO=38;2;${red}:in=38;2;${b01}:bl=38;2;${b01}:oc=38;2;${b0}:ur=38;2;${b0}:uw=38;2;${b0}:ux=38;2;${b0}:ue=38;2;${b0}:gr=38;2;${b0}:gw=38;2;${b0}:gx=38;2;${b0}:tr=38;2;${b0}:tw=38;2;${b0}:tx=38;2;${b0}:su=38;2;${b0}:sf=38;2;${b0}:xa=38;2;${b0}:sn=38;2;${b0}:nb=38;2;${b01}:nk=38;2;${b0}:nm=38;2;${yel}:ng=38;2;${ora}:nt=38;2;${red}:sb=38;2;${b0}:ub=38;2;${b01}:uk=38;2;${b0}:um=38;2;${yel}:ug=38;2;${ora}:ut=38;2;${red}:df=38;2;${b0}:ds=38;2;${b0}:uu=38;2;${b0}:uR=38;2;${red}:un=38;2;${b0}:gu=38;2;${b0}:gR=38;2;${red}:gn=38;2;${b0}:lc=38;2;${b0}:lm=38;2;${yel}:ga=38;2;${grn}:gm=38;2;${yel}:gd=38;2;${red}:gv=38;2;${b0}:gt=38;2;${b0}:gi=38;2;${b01}:gc=38;2;${red}:Gm=38;2;${grn}:Go=38;2;${blu}:Gc=38;2;${grn}:Gd=38;2;${yel}:sp=38;2;${ora}:mp=38;2;${blu}:im=38;2;${vio}:vi=38;2;${vio}:mu=38;2;${vio}:lo=38;2;${vio}:cr=38;2;${mag}:do=38;2;${b0}:co=38;2;${ora}:tm=38;2;${b01}:cm=38;2;${b01}:bu=38;2;${grn}:sc=38;2;${b0}:Sn=38;2;${b01}:Su=38;2;${b0}:Sr=38;2;${b0}:St=38;2;${b0}:Sl=38;2;${b0}:ff=38;2;${b0}"
export EXA_COLORS="\$EZA_COLORS"
export JQ_COLORS="38;2;${mag}:38;2;${mag}:38;2;${mag}:38;2;${mag}:38;2;${cya}:38;2;${b0}:38;2;${b0}:38;2;${grn}"
export LESS="\${LESS:--R}"
export GROFF_NO_SGR=1
_hs_esc="\$(printf '\\033')"
export LESS_TERMCAP_mb="\${_hs_esc}[38;2;${red}m"
export LESS_TERMCAP_md="\${_hs_esc}[1;38;2;${blu}m"
export LESS_TERMCAP_me="\${_hs_esc}[0m"
export LESS_TERMCAP_so="\${_hs_esc}[38;2;${b1};48;2;${b02}m"
export LESS_TERMCAP_se="\${_hs_esc}[0m"
export LESS_TERMCAP_us="\${_hs_esc}[4;38;2;${cya}m"
export LESS_TERMCAP_ue="\${_hs_esc}[0m"
export _HS_ESC_ORANGE="\${_hs_esc}[38;2;${ora}m"
export _HS_ESC_BLUE="\${_hs_esc}[38;2;${blu}m"
export _HS_ESC_CYAN="\${_hs_esc}[38;2;${cya}m"
export _HS_ESC_BASE0="\${_hs_esc}[38;2;${b0}m"
export _HS_ESC_BASE01="\${_hs_esc}[38;2;${b01}m"
unset _hs_esc
export LS_COLORS='${ls_str}'
export LSCOLORS="exgxfxdxcxfxfxegedabagacad"
${os_icon_line}
export _HS_PROMPT_BG_BASE02='\[\e[48;2;${b02}m\]'
export _HS_PROMPT_CAP_BASE02='\[\e[0m\e[38;2;${b02}m\]'
export _HS_PROMPT_CAP_RED='\[\e[0m\e[38;2;${red}m\]'
export _HS_PROMPT_FG_BASE02='\[\e[38;2;${b02}m\]'
export _HS_PROMPT_FG_BASE01='\[\e[38;2;${b01}m\]'
export _HS_PROMPT_FG_BASE00='\[\e[38;2;${b00}m\]'
export _HS_PROMPT_FG_BASE0='\[\e[38;2;${b0}m\]'
export _HS_PROMPT_FG_BASE1='\[\e[38;2;${b1}m\]'
export _HS_PROMPT_FG_YELLOW='\[\e[38;2;${yel}m\]'
export _HS_PROMPT_FG_ORANGE='\[\e[38;2;${ora}m\]'
export _HS_PROMPT_FG_RED='\[\e[38;2;${red}m\]'
export _HS_PROMPT_FG_VIOLET='\[\e[38;2;${vio}m\]'
export _HS_PROMPT_FG_BLUE='\[\e[38;2;${blu}m\]'
export _HS_PROMPT_FG_CYAN='\[\e[38;2;${cya}m\]'
export _HS_PROMPT_FG_GREEN='\[\e[38;2;${grn}m\]'
export _HS_LOADED_THEME='${_HS_C_ID}'
EOF
}

_hs_bash_emit_live_osc() {
    [ -z "${NO_COLOR:-}" ] || return 0
    [ "${TERM:-}" != "linux" ] && [ "${TERM:-}" != "dumb" ] || return 0
    if [ ! -t 1 ] && [ "${THEME_FORCE_OSC:-0}" != "1" ]; then
        return 0
    fi
    local -a slots=(
        "$_HS_C_B02" "$_HS_C_RED" "$_HS_C_GRN" "$_HS_C_YEL"
        "$_HS_C_BLU" "$_HS_C_MAG" "$_HS_C_CYA" "$_HS_C_B2"
        "$_HS_C_B01" "$_HS_C_ORA" "$_HS_C_B01" "$_HS_C_B00"
        "$_HS_C_B0"  "$_HS_C_VIO" "$_HS_C_B1"  "$_HS_C_B3"
    )
    local out="" s idx
    local _hs_ap_saved="" _hs_ap_had=0
    if [ -n "${TMUX:-}" ] && [ -n "${TMUX_PANE:-}" ] && command -v tmux >/dev/null 2>&1; then
        _hs_ap_saved="$(tmux show-options -p -v -t "$TMUX_PANE" allow-passthrough 2>/dev/null || true)"
        if [ -n "$_hs_ap_saved" ]; then
            _hs_ap_had=1
        fi
        if [ "$_hs_ap_saved" != "on" ] && [ "$_hs_ap_saved" != "all" ]; then
            tmux set-option -p -q -t "$TMUX_PANE" allow-passthrough on >/dev/null 2>&1 || true
        fi
    fi
    for s in $'\033]10;'"${_HS_C_B0}"$'\007' $'\033]11;'"${_HS_C_B03}"$'\007' $'\033]12;'"${_HS_C_B0}"$'\007'; do
        if [ -n "${TMUX:-}" ]; then
            out="${out}"$'\033Ptmux;\033'"${s}"$'\033\\'
        else
            out="${out}${s}"
        fi
    done
    for ((idx = 0; idx < 16; idx++)); do
        s=$'\033]4;'"${idx};${slots[$idx]}"$'\007'
        if [ -n "${TMUX:-}" ]; then
            out="${out}"$'\033Ptmux;\033'"${s}"$'\033\\'
        else
            out="${out}${s}"
        fi
    done
    printf '%s' "$out"
    if [ -n "${TMUX:-}" ] && [ -n "${TMUX_PANE:-}" ] && command -v tmux >/dev/null 2>&1; then
        if [ "$_hs_ap_saved" != "on" ] && [ "$_hs_ap_saved" != "all" ]; then
            if [ "$_hs_ap_had" -eq 1 ]; then
                tmux set-option -p -q -t "$TMUX_PANE" allow-passthrough "$_hs_ap_saved" >/dev/null 2>&1 || true
            else
                tmux set-option -p -qu -t "$TMUX_PANE" allow-passthrough >/dev/null 2>&1 || true
            fi
        fi
    fi
}

_hs_bash_swatch_strip() {
    local out="" hex c
    for hex in "$_HS_C_B03" "$_HS_C_B0" "$_HS_C_GRN" "$_HS_C_BLU" "$_HS_C_YEL" "$_HS_C_VIO" "$_HS_C_CYA" "$_HS_C_MAG" "$_HS_C_ORA" "$_HS_C_RED"; do
        _hs_bash_rgb_semi "$hex"
        c="$REPLY"
        out="${out}"$'\033[38;2;'"${c}m██"
    done
    REPLY="${out}"$'\033[0m'
}

_hs_bash_list_themes() {
    local current_slug="$1" plain="${2:-0}"
    _hs_bash_collect_all_slugs
    local s mark disp_label src_kind
    if [ "$plain" -eq 1 ]; then
        for s in "${_HS_ALL_SLUGS[@]}"; do
            printf '%s\n' "$s"
        done
        return 0
    fi
    local use_color=0
    if [ -t 1 ] && [ -z "${NO_COLOR:-}" ] && [ "${TERM:-}" != "linux" ]; then
        use_color=1
    fi
    for s in "${_HS_ALL_SLUGS[@]}"; do
        _hs_bash_resolve_slug_to_raw "$s" || continue
        src_kind="builtin"
        [ -n "${_HS_RESOLVED_UFILE:-}" ] && src_kind="user"
        _hs_bash_finalize_palette "$s"
        mark=" "
        [ "$s" = "$current_slug" ] && mark="*"
        disp_label="$_HS_C_LABEL"
        if _hs_bash_holiday_icon "$s"; then
            disp_label="$REPLY $disp_label"
        fi
        if [ "$use_color" -eq 1 ]; then
            _hs_bash_swatch_strip
            printf '%s %-18s %-6s %-7s %s  %s\n' "$mark" "$s" "[$_HS_C_MODE]" "$src_kind" "$REPLY" "$disp_label"
        else
            printf '%s %-20s %-6s %s\n' "$mark" "$s" "[$_HS_C_MODE]" "$disp_label"
        fi
    done
    return 0
}

_hs_bash_create_user_theme() {
    local new_name="${1:-}" base_name="${2:-solarized-dark}" force="${3:-0}"
    _hs_bash_norm_slug "$new_name"
    local slug="$REPLY"
    if [[ ! "$slug" =~ ^[a-z0-9][a-z0-9-]*$ ]] || [ "$slug" = "active-theme" ]; then
        echo "theme: invalid theme name '$new_name' (use lowercase letters, numbers, and hyphens)" >&2
        return 1
    fi
    _hs_bash_norm_slug "$base_name"
    local base_slug="$REPLY"
    if [ -z "$base_slug" ] || ! _hs_bash_resolve_slug_to_raw "$base_slug"; then
        echo "theme: unknown base theme '$base_name'" >&2
        return 1
    fi
    _hs_bash_finalize_palette "$base_slug"
    local base_id="$_HS_C_ID" base_label="$_HS_C_LABEL" base_mode="$_HS_C_MODE"
    local user_dir="${HOME_SETTINGS_USER_THEMES_DIR:-${XDG_CONFIG_HOME:-$HOME/.config}/themes}"
    local target_path="$user_dir/$slug.theme"
    if [ -e "$target_path" ] && [ "$force" -eq 0 ]; then
        echo "theme: custom theme file already exists: $target_path (use --force to overwrite)" >&2
        return 1
    fi
    local part="" cap="" label="" pascal="" rest_slug="$slug"
    while [ -n "$rest_slug" ]; do
        if [[ "$rest_slug" == *-* ]]; then
            part="${rest_slug%%-*}"
            rest_slug="${rest_slug#*-}"
        else
            part="$rest_slug"
            rest_slug=""
        fi
        if [ -n "$part" ]; then
            cap="${part:0:1}"
            case "$cap" in
                a) cap=A ;; b) cap=B ;; c) cap=C ;; d) cap=D ;; e) cap=E ;; f) cap=F ;;
                g) cap=G ;; h) cap=H ;; i) cap=I ;; j) cap=J ;; k) cap=K ;; l) cap=L ;;
                m) cap=M ;; n) cap=N ;; o) cap=O ;; p) cap=P ;; q) cap=Q ;; r) cap=R ;;
                s) cap=S ;; t) cap=T ;; u) cap=U ;; v) cap=V ;; w) cap=W ;; x) cap=X ;;
                y) cap=Y ;; z) cap=Z ;;
            esac
            label="${label:+$label }${cap}${part:1}"
            pascal="${pascal:+$pascal-}${cap}${part:1}"
        fi
    done
    local snake_slug="${slug//-/_}"
    local tmp_target="$target_path.tmp.$$.${BASHPID:-0}"
    if ! mkdir -p "$user_dir" 2>/dev/null || ! (
        cat > "$tmp_target" <<EOF
# Custom User Theme: $slug (based on $base_id)
THEME_ID="$slug"
THEME_LABEL="$label"
THEME_DESCRIPTION="Custom $base_mode theme based on $base_label"
THEME_MODE="$base_mode"
BAT_THEME_NAME="${pascal}-TrueColor"
BTOP_THEME_NAME="$snake_slug"
GHOSTTY_THEME_NAME="$label"

# Monotone Surface & Content Ramp
BASE03="$_HS_C_B03"
BASE02="$_HS_C_B02"
BASE04="$_HS_C_B04"
BASE01="$_HS_C_B01"
BASE00="$_HS_C_B00"
BASE0="$_HS_C_B0"
BASE1="$_HS_C_B1"
BASE2="$_HS_C_B2"
BASE3="$_HS_C_B3"

# Semantic Accent Palette
YELLOW="$_HS_C_YEL"
ORANGE="$_HS_C_ORA"
RED="$_HS_C_RED"
MAGENTA="$_HS_C_MAG"
VIOLET="$_HS_C_VIO"
BLUE="$_HS_C_BLU"
CYAN="$_HS_C_CYA"
GREEN="$_HS_C_GRN"

# Diff & Search Surface Tints
MIX_GREEN="$_HS_C_MGRN"
MIX_RED="$_HS_C_MRED"
MIX_YELLOW="$_HS_C_MYEL"
MIX_BLUE="$_HS_C_MBLU"
MIX_MAGENTA="$_HS_C_MMAG"
MIX_BASE1="$_HS_C_MB1"
EOF
    ) 2>/dev/null || ! mv -f "$tmp_target" "$target_path" 2>/dev/null; then
        rm -f "$tmp_target" 2>/dev/null || true
        echo "theme: cannot write custom theme file: $target_path" >&2
        return 1
    fi
    printf '%s\n' "$target_path"
    return 0
}

_hs_bash_render_preview() {
    local slug="${1:-}"
    (
        _hs_bash_resolve_slug_to_raw "$slug" || { echo "Error: unknown theme '$slug'." >&2; exit 1; }
        _hs_bash_finalize_palette "$slug"
        if [ -n "${NO_COLOR:-}" ] || [ "${TERM:-}" = "linux" ] || [ "${TERM:-}" = "dumb" ]; then
            printf 'Theme: %s (%s) [%s]\n  bg=%s surface=%s fg=%s comment=%s\n  green=%s yellow=%s blue=%s cyan=%s magenta=%s violet=%s orange=%s red=%s\n' \
                "$_HS_C_LABEL" "$_HS_C_ID" "$_HS_C_MODE" "$_HS_C_B03" "$_HS_C_B02" "$_HS_C_B0" "$_HS_C_B01" \
                "$_HS_C_GRN" "$_HS_C_YEL" "$_HS_C_BLU" "$_HS_C_CYA" "$_HS_C_MAG" "$_HS_C_VIO" "$_HS_C_ORA" "$_HS_C_RED"
            exit 0
        fi
        local b03 b02 b01 b0 b1 yel ora red mag vio blu cya grn
        _hs_bash_rgb_semi "$_HS_C_B03"; b03="$REPLY"
        _hs_bash_rgb_semi "$_HS_C_B02"; b02="$REPLY"
        _hs_bash_rgb_semi "$_HS_C_B01"; b01="$REPLY"
        _hs_bash_rgb_semi "$_HS_C_B0";  b0="$REPLY"
        _hs_bash_rgb_semi "$_HS_C_B1";  b1="$REPLY"
        _hs_bash_rgb_semi "$_HS_C_YEL"; yel="$REPLY"
        _hs_bash_rgb_semi "$_HS_C_ORA"; ora="$REPLY"
        _hs_bash_rgb_semi "$_HS_C_RED"; red="$REPLY"
        _hs_bash_rgb_semi "$_HS_C_MAG"; mag="$REPLY"
        _hs_bash_rgb_semi "$_HS_C_VIO"; vio="$REPLY"
        _hs_bash_rgb_semi "$_HS_C_BLU"; blu="$REPLY"
        _hs_bash_rgb_semi "$_HS_C_CYA"; cya="$REPLY"
        _hs_bash_rgb_semi "$_HS_C_GRN"; grn="$REPLY"
        printf '\033[48;2;%sm\033[38;2;%sm  %s (%s) [%s]  \033[0m\n' "$b02" "$b1" "$_HS_C_LABEL" "$_HS_C_ID" "$_HS_C_MODE"
        printf '\033[48;2;%sm  \033[38;2;%sm// Comment %s\033[0m\n' "$b03" "$b01" "$_HS_C_B01"
        printf '\033[48;2;%sm  \033[38;2;%smfunc\033[38;2;%sm \033[38;2;%smServe\033[38;2;%sm(port \033[38;2;%smint\033[38;2;%sm) { \033[38;2;%smif\033[38;2;%sm port == \033[38;2;%sm443\033[38;2;%sm { \033[38;2;%smreturn\033[38;2;%sm \033[38;2;%sm"tls"\033[38;2;%sm } }  \033[0m\n' \
            "$b03" "$grn" "$b0" "$blu" "$b0" "$grn" "$b0" "$yel" "$b0" "$mag" "$b0" "$yel" "$b0" "$cya" "$b0"
        printf '  \033[38;2;%sm██\033[0m GRN \033[38;2;%sm██\033[0m YEL \033[38;2;%sm██\033[0m BLU \033[38;2;%sm██\033[0m CYA \033[38;2;%sm██\033[0m MAG \033[38;2;%sm██\033[0m VIO \033[38;2;%sm██\033[0m ORA \033[38;2;%sm██\033[0m RED\n' \
            "$grn" "$yel" "$blu" "$cya" "$mag" "$vio" "$ora" "$red"
    )
}

_hs_bash_standalone_current_slug() {
    local hs_dir="${XDG_CONFIG_HOME:-$HOME/.config}/home-settings" cur=""
    if [ -r "$hs_dir/theme" ]; then
        IFS= read -r cur < "$hs_dir/theme" || true
        cur="${cur//$'\r'/}"
        _hs_bash_norm_slug "$cur"
        cur="$REPLY"
    fi
    if [ -z "$cur" ]; then
        cur="${_HS_LOADED_THEME:-${HOME_SETTINGS_THEME:-solarized-dark}}"
        _hs_bash_norm_slug "$cur"
        cur="${REPLY:-solarized-dark}"
    fi
    REPLY="$cur"
}

# Zero-dependency standalone theme manager (used when bin/theme is absent on 2-file remote servers)
_hs_bash_standalone_theme() {
    local act="" target="" base_name="solarized-dark" force=0 plain=0 no_live=0 dry_run=0 end_opts=0
    while [ $# -gt 0 ]; do
        if [ "$end_opts" -eq 0 ] && [ "$1" = "--" ]; then
            end_opts=1
            shift
            continue
        fi
        if [ "$end_opts" -eq 0 ]; then
            case "$1" in
                -h|--help)
                    printf "Usage: theme [OPTIONS] [THEME_NAME]\n\nStandalone Bash color theme manager (%d built-in + custom \${XDG_CONFIG_HOME:-\$HOME/.config}/themes/*.{theme,conf}).\n\n" "${#_HS_BUILTIN_THEME_ORDER[@]}"
                    cat <<'EOF'
Options:
  -s, --set <NAME>       Apply theme <NAME>
  --holiday              Apply nearest upcoming or active US Holiday theme
  -l, --list             List all available themes
  --plain                Print theme slugs only (one per line)
  -c, --current          Print currently active theme slug
  -p, --preview [NAME]   Render a TrueColor palette preview
  --env [NAME]           Output shell export commands for [NAME]
  --create <NAME>        Create a custom user theme file
  --from <BASE>          Base theme when used with --create (default: solarized-dark)
  -f, --force            Overwrite existing custom theme file with --create
  --path                 Print user custom themes directory path
  --no-live              Write state without emitting live terminal OSC sequences
  -n, --dry-run [NAME]   Validate and preview target updates without modifying state
  -h, --help             Show this help message
EOF
                    return 0
                    ;;
                --path)
                    printf '%s\n' "${HOME_SETTINGS_USER_THEMES_DIR:-${XDG_CONFIG_HOME:-$HOME/.config}/themes}"
                    return 0
                    ;;
                -c|--current)
                    act="current"
                    shift
                    continue
                    ;;
                -l|--list)
                    act="list"
                    shift
                    continue
                    ;;
                --plain)
                    plain=1
                    [ -z "$act" ] && act="list"
                    shift
                    continue
                    ;;
                --no-live)
                    no_live=1
                    shift
                    continue
                    ;;
                -f|--force)
                    force=1
                    shift
                    continue
                    ;;
                --holiday)
                    act="holiday"
                    shift
                    continue
                    ;;
                -n|--dry-run)
                    dry_run=1
                    if [ $# -ge 2 ] && [[ "${2:-}" != -* ]]; then
                        target="$2"
                        shift 2
                    else
                        shift
                    fi
                    continue
                    ;;
                --dry-run=*)
                    dry_run=1
                    target="${1#*=}"
                    shift
                    continue
                    ;;
                -p|--preview)
                    act="preview"
                    if [ $# -ge 2 ] && [[ "${2:-}" != -* ]]; then
                        target="$2"
                        shift 2
                    else
                        shift
                    fi
                    continue
                    ;;
                --preview=*)
                    act="preview"
                    target="${1#*=}"
                    shift
                    continue
                    ;;
                --env)
                    act="env"
                    if [ $# -ge 2 ] && [[ "${2:-}" != -* ]]; then
                        target="$2"
                        shift 2
                    else
                        shift
                    fi
                    continue
                    ;;
                --env=*)
                    act="env"
                    target="${1#*=}"
                    shift
                    continue
                    ;;
                --create)
                    if [ $# -lt 2 ] || [ -z "${2:-}" ] || [[ "${2:-}" == -* ]]; then
                        echo "theme: option '--create' requires a new theme name" >&2
                        return 1
                    fi
                    act="create"
                    target="$2"
                    shift 2
                    continue
                    ;;
                --create=*)
                    act="create"
                    target="${1#*=}"
                    if [ -z "$target" ]; then
                        echo "theme: option '--create' requires a new theme name" >&2
                        return 1
                    fi
                    shift
                    continue
                    ;;
                --from)
                    if [ $# -lt 2 ] || [ -z "${2:-}" ] || [[ "${2:-}" == -* ]]; then
                        echo "theme: option '--from' requires a base theme name" >&2
                        return 1
                    fi
                    base_name="$2"
                    shift 2
                    continue
                    ;;
                --from=*)
                    base_name="${1#*=}"
                    if [ -z "$base_name" ]; then
                        echo "theme: option '--from' requires a base theme name" >&2
                        return 1
                    fi
                    shift
                    continue
                    ;;
                -s|--set)
                    if [ $# -lt 2 ] || [ -z "${2:-}" ] || [[ "${2:-}" == -* ]]; then
                        echo "Error: '$1' requires a theme name." >&2
                        return 1
                    fi
                    act="set"
                    target="$2"
                    shift 2
                    continue
                    ;;
                --set=*)
                    act="set"
                    target="${1#*=}"
                    if [ -z "$target" ]; then
                        echo "Error: '--set=' requires a theme name." >&2
                        return 1
                    fi
                    shift
                    continue
                    ;;
                -*)
                    echo "Error: unsupported option '$1' in standalone mode." >&2
                    return 1
                    ;;
            esac
        fi
        if [ -n "$target" ] || { [ -n "$act" ] && [ "$act" != "set" ] && [ "$act" != "preview" ] && [ "$act" != "env" ]; }; then
            echo "Error: unexpected argument '$1'." >&2
            return 1
        fi
        [ -z "$act" ] && act="set"
        target="$1"
        shift
    done

    _hs_bash_standalone_current_slug
    local current_slug="$REPLY"

    if [ "$act" = "current" ]; then
        printf '%s\n' "$current_slug"
        return 0
    fi

    if [ "$act" = "list" ]; then
        _hs_bash_list_themes "$current_slug" "$plain"
        return 0
    fi

    if [ "$act" = "create" ]; then
        _hs_bash_create_user_theme "$target" "$base_name" "$force"
        return $?
    fi

    if [ "$act" = "preview" ]; then
        [ -z "$target" ] && target="$current_slug"
        _hs_bash_render_preview "$target"
        return $?
    fi

    if [ "$act" = "env" ]; then
        [ -z "$target" ] && target="$current_slug"
        (
            _hs_bash_resolve_slug_to_raw "$target" || { echo "Error: unknown theme '$target'." >&2; exit 1; }
            _hs_bash_finalize_palette "$target"
            _hs_bash_emit_theme_env_sh
        )
        return $?
    fi

    if [ "$act" = "holiday" ]; then
        _hs_bash_nearest_holiday || return 1
        target="$REPLY"
        act="set"
    fi

    if [ "$dry_run" -eq 1 ] && { [ -n "$target" ] || { { [ ! -t 0 ] || [ ! -t 1 ]; } && [ "${THEME_FORCE_FZF:-0}" != "1" ]; }; }; then
        [ -z "$target" ] && target="$current_slug"
        (
            _hs_bash_resolve_slug_to_raw "$target" || { echo "Error: unknown theme '$target'." >&2; exit 1; }
            _hs_bash_finalize_palette "$target"
            local hs_dir="${XDG_CONFIG_HOME:-$HOME/.config}/home-settings"
            printf '[DRY-RUN] Theme: %s (%s, %s)\n  Would write: %s/active-theme.theme\n  Would write: %s/theme-env.sh\n  Would write: %s/theme\n' \
                "$_HS_C_ID" "$_HS_C_LABEL" "$_HS_C_MODE" "$hs_dir" "$hs_dir" "$hs_dir"
        )
        return $?
    fi

    if [ -z "$act" ] && [ -z "$target" ]; then
        if { [ -t 0 ] && [ -t 1 ]; } || [ "${THEME_FORCE_FZF:-0}" = "1" ]; then
            if command -v fzf >/dev/null 2>&1; then
                _hs_bash_collect_all_slugs
                local fzf_lines="" s act_tag src_kind disp_label strip use_tc=1 row_idx=0 active_pos=1
                if [ -n "${NO_COLOR:-}" ] || [ "${TERM:-}" = "linux" ] || [ "${TERM:-}" = "dumb" ]; then
                    use_tc=0
                fi
                for s in "${_HS_ALL_SLUGS[@]}"; do
                    _hs_bash_resolve_slug_to_raw "$s" || continue
                    row_idx=$((row_idx + 1))
                    src_kind="builtin"
                    [ -n "${_HS_RESOLVED_UFILE:-}" ] && src_kind="user"
                    _hs_bash_finalize_palette "$s"
                    act_tag="        "
                    if [ "$s" = "$current_slug" ]; then
                        act_tag="(active)"
                        active_pos="$row_idx"
                    fi
                    disp_label="$_HS_C_LABEL"
                    if [ "${TERM:-}" != "dumb" ] && [ "${IDE_NERD_FONTS:-1}" != "0" ] && _hs_bash_holiday_icon "$s"; then
                        disp_label="$REPLY $disp_label"
                    fi
                    local row=""
                    if [ "$use_tc" -eq 1 ]; then
                        _hs_bash_swatch_strip
                        strip="$REPLY"
                        printf -v row '%-18s  %-8s  %-5s  %-7s  %s  %s\n' "$s" "$act_tag" "$_HS_C_MODE" "$src_kind" "$strip" "$disp_label"
                    else
                        printf -v row '%-18s  %-8s  %-5s  %-7s  %s\n' "$s" "$act_tag" "$_HS_C_MODE" "$src_kind" "$disp_label"
                    fi
                    fzf_lines="${fzf_lines}${row}"
                done
                if ! _hs_bash_resolve_slug_to_raw "$current_slug"; then
                    _hs_bash_builtin_spec "solarized-dark" && _hs_bash_unpack_spec_to_raw "solarized-dark" "$REPLY"
                fi
                _hs_bash_finalize_palette "$current_slug"
                local fzf_exe="" fzf_ver_raw="" fzf_probed=0 fzf_maj=0 fzf_min=0
                fzf_exe="$(type -P fzf 2>/dev/null || true)"
                if [ -n "${THEME_FZF_VERSION:-}" ]; then
                    fzf_ver_raw="$THEME_FZF_VERSION"
                elif [ -n "$fzf_exe" ] && [ -f "$fzf_exe" ] && [ "$(wc -c < "$fzf_exe" 2>/dev/null || echo 0)" -gt 65536 ]; then
                    fzf_ver_raw="$("$fzf_exe" --version 2>/dev/null || true)"
                fi
                if [ -n "$fzf_ver_raw" ] && [[ "$fzf_ver_raw" =~ ^[[:space:]]*v?([0-9]+)\.([0-9]+) ]]; then
                    fzf_probed=1
                    fzf_maj="${BASH_REMATCH[1]}"
                    fzf_min="${BASH_REMATCH[2]}"
                fi
                local has_bdr_lbl=1 has_no_sb=1
                if [ "$fzf_probed" -eq 1 ] && [ "$fzf_maj" -eq 0 ]; then
                    [ "$fzf_min" -lt 35 ] && has_bdr_lbl=0
                    [ "$fzf_min" -lt 36 ] && has_no_sb=0
                fi
                local fzf_colors="--no-color"
                if [ -n "${NO_COLOR:-}" ]; then
                    fzf_colors="--no-color"
                elif [ "${TERM:-}" = "dumb" ]; then
                    fzf_colors="--color=bw"
                elif [ "${TERM:-}" = "linux" ]; then
                    fzf_colors="--color=16"
                elif [ "$has_bdr_lbl" -eq 1 ]; then
                    fzf_colors="--color=bg+:${_HS_C_B02},bg:${_HS_C_B03},spinner:${_HS_C_GRN},hl:${_HS_C_B01},fg:${_HS_C_B0},header:${_HS_C_B01},border:${_HS_C_B01},separator:${_HS_C_B01},label:${_HS_C_B01},gutter:${_HS_C_B03},info:${_HS_C_YEL},pointer:${_HS_C_GRN},marker:${_HS_C_GRN},fg+:${_HS_C_B1},prompt:${_HS_C_YEL},hl+:${_HS_C_BLU}"
                else
                    fzf_colors="--color=bg+:${_HS_C_B02},bg:${_HS_C_B03},spinner:${_HS_C_GRN},hl:${_HS_C_B01},fg:${_HS_C_B0},header:${_HS_C_B01},border:${_HS_C_B01},info:${_HS_C_YEL},pointer:${_HS_C_GRN},marker:${_HS_C_GRN},fg+:${_HS_C_B1},prompt:${_HS_C_YEL},hl+:${_HS_C_BLU}"
                fi
                local term_cols=120
                if [[ "${COLUMNS:-}" =~ ^[0-9]+$ ]] && [ "${COLUMNS:-0}" -gt 0 ]; then
                    term_cols="$COLUMNS"
                fi
                local fzf_prev_win="--preview-window=right:60%:nowrap:noinfo" fzf_height="--height=80%"
                if [ "$term_cols" -lt 90 ]; then
                    fzf_prev_win="--preview-window=down:58%:nowrap:noinfo"
                    fzf_height="--height=95%"
                elif [ "$term_cols" -lt 110 ]; then
                    fzf_prev_win="--preview-window=right:56%:nowrap:noinfo"
                    fzf_height="--height=90%"
                fi
                local -a preview_args=()
                if [ -n "${_HS_BASHRC_SELF_PATH:-}" ] && [ -r "$_HS_BASHRC_SELF_PATH" ]; then
                    local sq_bash="'${BASH//\'/\'\\\'\'}'"
                    local sq_self="'${_HS_BASHRC_SELF_PATH//\'/\'\\\'\'}'"
                    preview_args=(
                        "--preview=${sq_bash} -c '. \"\$1\" >/dev/null 2>&1 && _hs_bash_render_preview \"\$2\"' _ ${sq_self} {1}"
                        "$fzf_prev_win"
                    )
                    if [ "${THEME_FZF_RESIZE:-}" = "1" ]; then
                        preview_args+=("--bind=resize:refresh-preview")
                    elif [ "${THEME_FZF_RESIZE:-}" != "0" ] && [ "$fzf_probed" -eq 1 ] && { [ "$fzf_maj" -gt 0 ] || [ "$fzf_min" -ge 46 ]; }; then
                        preview_args+=("--bind=resize:refresh-preview")
                    fi
                fi
                if [ "$active_pos" -gt 1 ]; then
                    if [ "${THEME_FZF_POS:-}" = "1" ]; then
                        preview_args+=("--bind=load:pos(${active_pos})")
                    elif [ "${THEME_FZF_POS:-}" != "0" ] && [ "$fzf_probed" -eq 1 ] && { [ "$fzf_maj" -gt 0 ] || [ "$fzf_min" -ge 36 ]; }; then
                        preview_args+=("--bind=load:pos(${active_pos})")
                    fi
                fi
                local fzf_sep="·"
                case "${TERM:-}" in
                    dumb|linux) fzf_sep="|" ;;
                esac
                case "${IDE_ASCII:-}" in
                    1|[Tt][Rr][Uu][Ee]|[Oo][Nn]|[Yy][Ee][Ss]) fzf_sep="|" ;;
                esac
                local fzf_ftr_lbl=" Enter: apply ${fzf_sep} Esc: cancel "
                if [ "$term_cols" -lt 34 ]; then
                    fzf_ftr_lbl=" Enter ${fzf_sep} Esc "
                fi
                local -a sb_args=() label_args=()
                if [ "$has_no_sb" -eq 1 ]; then
                    sb_args=("--no-scrollbar")
                fi
                if [ "$has_bdr_lbl" -eq 1 ]; then
                    label_args=("--border-label=$fzf_ftr_lbl" "--border-label-pos=bottom")
                fi
                local picked="" fzf_rc=0
                if [ "$has_no_sb" -eq 1 ] && [ "$has_bdr_lbl" -eq 1 ]; then
                    picked="$(printf '%s' "$fzf_lines" | SHELL=/bin/sh fzf --ansi --no-multi --reverse ${sb_args[@]+"${sb_args[@]}"} "$fzf_height" --border=rounded ${label_args[@]+"${label_args[@]}"} --prompt="Theme > " ${preview_args[@]+"${preview_args[@]}"} "$fzf_colors")" || fzf_rc=$?
                else
                    picked="$(printf '%s' "$fzf_lines" | SHELL=/bin/sh FZF_DEFAULT_OPTS="" fzf --ansi --no-multi --reverse ${sb_args[@]+"${sb_args[@]}"} "$fzf_height" --border=rounded ${label_args[@]+"${label_args[@]}"} --prompt="Theme > " ${preview_args[@]+"${preview_args[@]}"} "$fzf_colors")" || fzf_rc=$?
                fi
                if [ "$fzf_rc" -eq 1 ] || [ "$fzf_rc" -eq 130 ]; then
                    return 0
                fi
                if [ "$fzf_rc" -ne 0 ]; then
                    return "$fzf_rc"
                fi
                if [ -z "$picked" ]; then
                    return 0
                fi
                picked="${picked#"${picked%%[![:space:]]*}"}"
                if [[ "$picked" == "* "* ]]; then
                    picked="${picked#\* }"
                    picked="${picked#"${picked%%[![:space:]]*}"}"
                fi
                target="${picked%%[[:space:]]*}"
                act="set"
            else
                _hs_bash_list_themes "$current_slug" 0
                return 0
            fi
        else
            _hs_bash_list_themes "$current_slug" 0
            return 0
        fi
    fi

    if [ "$dry_run" -eq 1 ]; then
        [ -z "$target" ] && target="$current_slug"
        (
            _hs_bash_resolve_slug_to_raw "$target" || { echo "Error: unknown theme '$target'." >&2; exit 1; }
            _hs_bash_finalize_palette "$target"
            local hs_dir="${XDG_CONFIG_HOME:-$HOME/.config}/home-settings"
            printf '[DRY-RUN] Theme: %s (%s, %s)\n  Would write: %s/active-theme.theme\n  Would write: %s/theme-env.sh\n  Would write: %s/theme\n' \
                "$_HS_C_ID" "$_HS_C_LABEL" "$_HS_C_MODE" "$hs_dir" "$hs_dir" "$hs_dir"
        )
        return $?
    fi

    _hs_bash_norm_slug "$target"
    local norm_target="$REPLY"
    if [ -z "$norm_target" ] || ! ( _hs_bash_resolve_slug_to_raw "$norm_target" >/dev/null 2>&1 ); then
        echo "Error: unknown theme '$target'." >&2
        return 1
    fi

    _hs_bash_resolve_slug_to_raw "$norm_target" || return 1
    _hs_bash_finalize_palette "$norm_target"

    local hs_dir="${XDG_CONFIG_HOME:-$HOME/.config}/home-settings"
    local tmp_sfx="$$.${BASHPID:-0}"
    if ! mkdir -p "$hs_dir" 2>/dev/null || \
       ! ( _hs_bash_emit_active_theme_file > "$hs_dir/active-theme.theme.tmp.$tmp_sfx" ) 2>/dev/null || \
       ! mv -f "$hs_dir/active-theme.theme.tmp.$tmp_sfx" "$hs_dir/active-theme.theme" 2>/dev/null || \
       ! ( _hs_bash_emit_theme_env_sh > "$hs_dir/theme-env.sh.tmp.$tmp_sfx" ) 2>/dev/null || \
       ! mv -f "$hs_dir/theme-env.sh.tmp.$tmp_sfx" "$hs_dir/theme-env.sh" 2>/dev/null || \
       ! ( printf '%s\n' "$_HS_C_ID" > "$hs_dir/theme.tmp.$tmp_sfx" ) 2>/dev/null || \
       ! mv -f "$hs_dir/theme.tmp.$tmp_sfx" "$hs_dir/theme" 2>/dev/null; then
        rm -f "$hs_dir/active-theme.theme.tmp.$tmp_sfx" "$hs_dir/theme-env.sh.tmp.$tmp_sfx" "$hs_dir/theme.tmp.$tmp_sfx" 2>/dev/null || true
        echo "Error: cannot write theme state in '$hs_dir'." >&2
        return 1
    fi

    local applied_label="$_HS_C_LABEL" applied_id="$_HS_C_ID"
    unset HOME_SETTINGS_THEME_FILE
    _HS_USER_ENV_THEME=""
    _HS_USER_ENV_TFILE=""
    _HS_LAST_SEEN_TFILE="__UNSET__"
    _HS_LOADED_TFILE_RAW=""
    _HS_LOADED_TFILE_PATH=""
    _hs_bash_apply_finalized_palette
    local env_raw=""
    IFS= read -r -d '' env_raw < "$hs_dir/theme-env.sh" || true
    _HS_LOADED_ENV_RAW="$env_raw"
    _HS_LOADED_UFILE_RAW=""
    if [ -n "${_HS_RESOLVED_UFILE:-}" ] && [ -r "$_HS_RESOLVED_UFILE" ]; then
        IFS= read -r -d '' _HS_LOADED_UFILE_RAW < "$_HS_RESOLVED_UFILE" || true
    fi

    if [ "$no_live" -eq 0 ]; then
        _hs_bash_emit_live_osc
    fi
    _solarized_bash_prompt
    printf 'Applied theme: %s (%s)\n' "$applied_label" "$applied_id"
    return 0
}

# Color theme manager wrapper (`theme [name | options]`)
theme() {
    local theme_bin=""
    if [ -x "$HOME/.local/bin/theme" ]; then
        theme_bin="$HOME/.local/bin/theme"
    elif type -P theme >/dev/null 2>&1; then
        theme_bin="$(type -P theme)"
    else
        _hs_bash_standalone_theme "$@"
        return $?
    fi

    local is_query=0
    if _hs_theme_is_query_call "$@"; then
        is_query=1
    fi

    local rc=0
    THEME_SHELL_WRAPPER=1 "$theme_bin" "$@" || rc=$?
    if [ "$rc" -eq 130 ]; then
        return 0
    fi
    if [ "$rc" -eq 0 ] && [ "$is_query" -eq 0 ]; then
        unset HOME_SETTINGS_THEME_FILE
        _HS_USER_ENV_THEME=""
        _HS_USER_ENV_TFILE=""
        _HS_LAST_SEEN_TFILE="__UNSET__"
        _HS_LOADED_TFILE_RAW=""
        _HS_LOADED_TFILE_PATH=""
        local hs_dir="${XDG_CONFIG_HOME:-$HOME/.config}/home-settings"
        if [ -r "$hs_dir/theme-env.sh" ]; then
            local env_raw=""
            IFS= read -r -d '' env_raw < "$hs_dir/theme-env.sh" || true
            _HS_LOADED_ENV_RAW="$env_raw"
            # shellcheck source=/dev/null
            . "$hs_dir/theme-env.sh"
            [[ "${LS_COLORS:-}" == *"38;2;"* ]] && _HS_LAST_TC_LS_COLORS="$LS_COLORS"
            _HS_INTERNAL_ENV_THEME="${HOME_SETTINGS_THEME:-}"
            if ! _hs_bash_is_truecolor && [[ "${LS_COLORS:-}" == *"38;2;"* ]]; then
                _hs_bash_apply_ansi_ls_colors
            fi
        fi
        _solarized_bash_prompt
    fi
    return "$rc"
}

_theme_bash_complete() {
    local cur="${COMP_WORDS[COMP_CWORD]:-}"
    local prev="${COMP_WORDS[COMP_CWORD-1]:-}"
    local prev2=""
    (( COMP_CWORD >= 2 )) && prev2="${COMP_WORDS[COMP_CWORD-2]:-}"
    local opts="-l --list --plain -c --current -s --set --holiday -p --preview --env --create --from -f --force --path --no-live -n --dry-run -h --help"
    local is_val_opt=0
    case "$prev" in
        -s|--set|-p|--preview|--env|--from|-n|--dry-run) is_val_opt=1 ;;
        =)
            case "$prev2" in
                -s|--set|-p|--preview|--env|--from|-n|--dry-run) is_val_opt=1 ;;
            esac
            ;;
    esac
    COMPREPLY=()
    local _cand=""
    if (( ! is_val_opt )) && [[ "$cur" == -* ]] && [[ "$cur" != --set=* && "$cur" != --preview=* && "$cur" != --env=* && "$cur" != --from=* && "$cur" != --dry-run=* ]]; then
        for _cand in $opts; do
            if [[ "$_cand" == "$cur"* ]]; then
                COMPREPLY+=("$_cand")
            fi
        done
        return 0
    fi
    local themes=""
    local theme_bin=""
    if [ -x "$HOME/.local/bin/theme" ]; then
        theme_bin="$HOME/.local/bin/theme"
    elif type -P theme >/dev/null 2>&1; then
        theme_bin="$(type -P theme)"
    fi
    if [ -n "$theme_bin" ]; then
        themes="$("$theme_bin" --list --plain 2>/dev/null || true)"
    fi
    if [ -z "$themes" ]; then
        _hs_bash_collect_all_slugs
        themes="${_HS_ALL_SLUGS[*]}"
    fi
    case "$cur" in
        --set=*|--preview=*|--env=*|--from=*|--dry-run=*)
            local val_cur="${cur#*=}" opt_pfx=""
            if [[ "${COMP_WORDBREAKS:-}" != *"="* ]]; then
                opt_pfx="${cur%%=*}="
            fi
            for _cand in $themes; do
                if [[ "$_cand" == "$val_cur"* ]]; then
                    COMPREPLY+=("${opt_pfx}${_cand}")
                fi
            done
            return 0
            ;;
    esac
    if (( is_val_opt )); then
        local val_cur="$cur"
        [ "$val_cur" = "=" ] && val_cur=""
        for _cand in $themes; do
            if [[ "$_cand" == "$val_cur"* ]]; then
                COMPREPLY+=("$_cand")
            fi
        done
        return 0
    fi
    for _cand in $themes $opts; do
        if [[ "$_cand" == "$cur"* ]]; then
            COMPREPLY+=("$_cand")
        fi
    done
    return 0
}
complete -F _theme_bash_complete theme 2>/dev/null || true
