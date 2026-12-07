// Package keymap holds the canonical TUI keybinding registry, width-fitted
// footers, and top-bar hitbox specifications shared across ide surfaces.
package keymap

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/lock14/home-settings/internal/constants"
)

// Canonical interactive picker prompts and modal navigation keys.
const (
	SessionsPrompt     = "IDE > "
	NewWorkspacePrompt = "New IDE > "
	OpenDirPrompt      = "Open IDE > "

	SwitcherAbortKey     = "alt-w"
	SwitcherFocusListKey = "alt-h"
	SwitcherFocusAIKey   = "alt-l"
	DirPickerFlipNewKey  = "alt-n"
	CreateWSFlipOpenKey  = "alt-o"
	CreateWSLayoutKey    = "alt-2"
	AgentModalKey        = "alt-r"

	TopbarZoomChord = "Alt+z"
)

// DialogCancelKinds lists raw keypresses that cancel dialog cards.
var DialogCancelKinds = map[string]bool{
	"esc":            true,
	SwitcherAbortKey: true,
	"ctrl-c":         true,
	"eof":            true,
}

// AgentPickerCancelText lists single-key text inputs that cancel the agent picker.
var AgentPickerCancelText = map[string]bool{"q": true, "Q": true}

// PaneJumpModeByKey maps switcher pane-jump keys to toggle_main_pane modes.
var PaneJumpModeByKey = map[string]string{
	"ctrl-a": "focus-ai",
	"alt-a":  "focus-ai",
	"ctrl-e": "focus-editor",
	"alt-e":  "focus-editor",
	"ctrl-t": "focus-term",
	"alt-t":  "focus-term",
}

// RoleSpec defines top-bar chords and compact park badge for a pane role.
type RoleSpec struct {
	FocusChord       string `json:"focus_chord"`
	ParkChord        string `json:"park_chord"`
	CompactParkBadge string `json:"compact_park_badge"`
}

// TopbarRoleSpecs holds canonical top-bar role chords matching dotfiles/.tmux.conf.
var TopbarRoleSpecs = map[string]RoleSpec{
	"ai":     {FocusChord: "Alt+a", ParkChord: "Alt+A", CompactParkBadge: "A"},
	"editor": {FocusChord: "Alt+e", ParkChord: "Alt+E", CompactParkBadge: "E"},
	"term":   {FocusChord: "Alt+t", ParkChord: "Alt+T", CompactParkBadge: "T"},
}

var specialKeyDisplay = map[string]string{
	"enter":  "Enter",
	"tab":    "Tab",
	"btab":   "Shift+Tab",
	"esc":    "Esc",
	"escape": "Esc",
	"space":  "Space",
}

// IsASCIIUI returns true on monochrome (TERM=dumb) or ASCII (TERM=linux, IDE_ASCII=1) terminals.
func IsASCIIUI() bool {
	termLC := strings.ToLower(strings.TrimSpace(os.Getenv("TERM")))
	ascLC := strings.ToLower(strings.TrimSpace(os.Getenv("IDE_ASCII")))
	return termLC == "dumb" || termLC == "linux" || ascLC == "1" || ascLC == "true" || ascLC == "on" || ascLC == "yes"
}

// UIHintSep returns " | " on ASCII/monochrome terminals, else " · ".
func UIHintSep() string {
	if IsASCIIUI() {
		return " | "
	}
	return " · "
}

func truncSfx(sep string) string {
	if sep == " | " {
		return "."
	}
	return "…"
}

// FzfKeyToDisplayChord converts an fzf key token (alt-o, ctrl-y, f1) to display notation.
func FzfKeyToDisplayChord(fzfKey string, compact bool) string {
	trimmed := strings.TrimSpace(fzfKey)
	raw := strings.ToLower(trimmed)
	if disp, ok := specialKeyDisplay[raw]; ok {
		return disp
	}
	if strings.HasPrefix(raw, "f") && len(raw) > 1 {
		if _, err := strconv.Atoi(raw[1:]); err == nil {
			return strings.ToUpper(raw)
		}
	}
	if strings.HasPrefix(raw, "alt-") && len(trimmed) > 4 {
		tail := trimmed[4:]
		if compact {
			return "M-" + tail
		}
		return "Alt+" + tail
	}
	if strings.HasPrefix(raw, "ctrl-") && len(trimmed) > 5 {
		tail := trimmed[5:]
		if compact {
			return "C-" + tail
		}
		return "Ctrl+" + tail
	}
	return trimmed
}

// PaneJumpModeForKey returns the toggle_main_pane mode for pressed, or "".
func PaneJumpModeForKey(pressed string) string {
	return PaneJumpModeByKey[pressed]
}

// KeyAction defines a TUI shortcut's labels, width-tier priorities, and fzf keys.
type KeyAction struct {
	ActionID     string   `json:"action_id"`
	FullLabel    string   `json:"full_label"`
	CompactLabel string   `json:"compact_label"`
	TinyLabel    string   `json:"tiny_label"`
	Priority1P   *int     `json:"priority_1p"`
	Priority2P   *int     `json:"priority_2p"`
	FzfExpect1P  []string `json:"fzf_expect_1p"`
	FzfExpect2P  []string `json:"fzf_expect_2p"`
	FzfKeys      []string `json:"fzf_keys"`
}

func intPtr(v int) *int { return &v }

// LabelForWidth selects the modifier-consistent label tier for paneW.
func (a KeyAction) LabelForWidth(paneW int) string {
	if paneW >= 58 {
		return a.FullLabel
	}
	if paneW >= 54 {
		return a.CompactLabel
	}
	return a.TinyLabel
}

// SwitcherSessionActions is the canonical ordered registry of switcher shortcuts.
var SwitcherSessionActions = []KeyAction{
	{
		ActionID:     "switch",
		FullLabel:    "Enter: switch",
		CompactLabel: "Enter: switch",
		TinyLabel:    "Enter: go",
		Priority1P:   intPtr(0),
		Priority2P:   intPtr(0),
		FzfKeys:      []string{"enter"},
	},
	{
		ActionID:     "focus_ai",
		FullLabel:    "Alt+l: AI",
		CompactLabel: "M-l: AI",
		TinyLabel:    "M-l: AI",
		Priority1P:   nil,
		Priority2P:   intPtr(1),
		FzfKeys:      []string{SwitcherFocusAIKey},
	},
	{
		ActionID:     "select",
		FullLabel:    "Tab: select",
		CompactLabel: "Tab: sel",
		TinyLabel:    "Tab: sel",
		Priority1P:   intPtr(10),
		Priority2P:   intPtr(11),
		FzfKeys:      []string{"tab"},
	},
	{
		ActionID:     "pane",
		FullLabel:    "Ctrl+a/e/t: pane",
		CompactLabel: "C-a/e/t: pane",
		TinyLabel:    "C-a/e/t: pane",
		Priority1P:   intPtr(8),
		Priority2P:   intPtr(12),
		FzfExpect1P:  []string{"ctrl-a", "alt-a", "ctrl-e", "alt-e", "ctrl-t", "alt-t"},
		FzfExpect2P:  []string{"ctrl-a", "ctrl-e", "ctrl-t"},
	},
	{
		ActionID:     "ack",
		FullLabel:    "Ctrl+y: ack",
		CompactLabel: "C-y: ack",
		TinyLabel:    "C-y: ack",
		Priority1P:   intPtr(3),
		Priority2P:   intPtr(4),
		FzfKeys:      []string{"ctrl-y"},
	},
	{
		ActionID:     "pr",
		FullLabel:    "Ctrl+o: PR",
		CompactLabel: "C-o: PR",
		TinyLabel:    "C-o: PR",
		Priority1P:   intPtr(9),
		Priority2P:   intPtr(9),
		FzfKeys:      []string{"ctrl-o"},
	},
	{
		ActionID:     "new",
		FullLabel:    "Alt+n: new",
		CompactLabel: "M-n: new",
		TinyLabel:    "M-n: new",
		Priority1P:   intPtr(4),
		Priority2P:   intPtr(5),
		FzfExpect1P:  []string{DirPickerFlipNewKey},
		FzfExpect2P:  []string{DirPickerFlipNewKey},
	},
	{
		ActionID:     "open",
		FullLabel:    "Alt+o: open",
		CompactLabel: "M-o: open",
		TinyLabel:    "M-o: open",
		Priority1P:   intPtr(5),
		Priority2P:   intPtr(6),
		FzfExpect1P:  []string{CreateWSFlipOpenKey},
		FzfExpect2P:  []string{CreateWSFlipOpenKey},
	},
	{
		ActionID:     "agent",
		FullLabel:    "Alt+r: agent",
		CompactLabel: "M-r: agent",
		TinyLabel:    "M-r: agent",
		Priority1P:   intPtr(7),
		Priority2P:   intPtr(8),
		FzfExpect1P:  []string{AgentModalKey},
		FzfExpect2P:  []string{AgentModalKey},
	},
	{
		ActionID:     "quit",
		FullLabel:    "Ctrl+x: quit",
		CompactLabel: "C-x: quit",
		TinyLabel:    "C-x: quit",
		Priority1P:   intPtr(6),
		Priority2P:   intPtr(7),
		FzfKeys:      []string{"ctrl-x"},
	},
	{
		ActionID:     "reload",
		FullLabel:    "Ctrl+r/F5: reload",
		CompactLabel: "C-r/F5: reload",
		TinyLabel:    "F5: sync",
		Priority1P:   intPtr(11),
		Priority2P:   intPtr(10),
		FzfKeys:      []string{"ctrl-r", "f5"},
	},
	{
		ActionID:     "help",
		FullLabel:    "F1: help",
		CompactLabel: "F1: help",
		TinyLabel:    "F1: ?",
		Priority1P:   intPtr(2),
		Priority2P:   intPtr(3),
		FzfKeys:      []string{"f1", "alt-?"},
	},
	{
		ActionID:     "close",
		FullLabel:    "Alt+w: close",
		CompactLabel: "M-w: close",
		TinyLabel:    "M-w: close",
		Priority1P:   intPtr(1),
		Priority2P:   intPtr(2),
		FzfKeys:      []string{SwitcherAbortKey},
	},
}

// ActionByID indexes SwitcherSessionActions by ActionID.
var ActionByID = func() map[string]KeyAction {
	m := make(map[string]KeyAction, len(SwitcherSessionActions))
	for _, a := range SwitcherSessionActions {
		m[a.ActionID] = a
	}
	return m
}()

// AllSessionExpectKeys contains every expected key returned by fzf --expect.
var AllSessionExpectKeys = func() map[string]bool {
	m := map[string]bool{"": true, "enter": true}
	for _, a := range SwitcherSessionActions {
		for _, k := range a.FzfExpect1P {
			m[k] = true
		}
		for _, k := range a.FzfExpect2P {
			m[k] = true
		}
	}
	return m
}()

// NoMatchLauncherExpectKeys holds launcher flip keys accepted even with zero matches.
var NoMatchLauncherExpectKeys = map[string]bool{
	DirPickerFlipNewKey: true,
	CreateWSFlipOpenKey: true,
}

// BuildActionFzfBinds builds --bind=<key>:<rhs> flags for actionID.
func BuildActionFzfBinds(actionID, rhs string) []string {
	act, ok := ActionByID[actionID]
	if !ok {
		return nil
	}
	out := make([]string, 0, len(act.FzfKeys))
	for _, k := range act.FzfKeys {
		out = append(out, fmt.Sprintf("--bind=%s:%s", k, rhs))
	}
	return out
}

// SessionsExpectSpec returns comma-separated fzf --expect=... key list.
func SessionsExpectSpec(inTwoPane bool) string {
	var keys []string
	seen := make(map[string]bool)
	for _, act := range SwitcherSessionActions {
		seq := act.FzfExpect1P
		if inTwoPane {
			seq = act.FzfExpect2P
		}
		for _, k := range seq {
			if !seen[k] {
				seen[k] = true
				keys = append(keys, k)
			}
		}
	}
	return strings.Join(keys, ",")
}

// FormatSessionsFooterLabel packs separator-joined key hints within paneW.
func FormatSessionsFooterLabel(paneW int, inTwoPane bool, sep string) string {
	if paneW > 0 && paneW < 5 {
		return ""
	}
	effW := paneW
	if effW <= 0 {
		effW = 120
	}
	if sep == "" {
		sep = " · "
	}
	type item struct {
		pri, idx int
		act      KeyAction
	}
	var active []item
	for idx, act := range SwitcherSessionActions {
		pri := act.Priority1P
		if inTwoPane {
			pri = act.Priority2P
		}
		if pri != nil {
			active = append(active, item{pri: *pri, idx: idx, act: act})
		}
	}
	sort.Slice(active, func(i, j int) bool { return active[i].pri < active[j].pri })

	budget := effW - 4
	if budget < 4 {
		budget = 4
	}
	if effW-2 < budget {
		budget = effW - 2
	}

	labelByOrder := make(map[int]string, len(active))
	for _, it := range active {
		labelByOrder[it.idx] = it.act.LabelForWidth(effW)
	}
	chosen := make(map[int]bool)
	joinOrders := func(ords []int) string {
		parts := make([]string, len(ords))
		for i, o := range ords {
			parts[i] = labelByOrder[o]
		}
		return strings.Join(parts, sep)
	}
	for _, it := range active {
		ords := make([]int, 0, len(chosen)+1)
		for o := range chosen {
			ords = append(ords, o)
		}
		ords = append(ords, it.idx)
		sort.Ints(ords)
		cand := " " + joinOrders(ords) + " "
		if constants.VisibleWidth(cand) <= budget || len(chosen) == 0 {
			chosen[it.idx] = true
		}
	}
	ords := make([]int, 0, len(chosen))
	for o := range chosen {
		ords = append(ords, o)
	}
	sort.Ints(ords)
	joined := joinOrders(ords)
	out := " " + joined + " "
	if constants.VisibleWidth(out) > budget {
		capW := budget - 2
		if capW < 1 {
			capW = 1
		}
		return " " + constants.TruncVisible(joined, capW, truncSfx(sep)) + " "
	}
	return out
}

// SwitcherPaneBorderHints returns (sessionsActive, sessionsInactive, liveFull, liveShort, previewFull).
func SwitcherPaneBorderHints(sep string) (string, string, string, string, string) {
	if sep == "" {
		sep = " · "
	}
	aiCh := FzfKeyToDisplayChord(SwitcherFocusAIKey, false)
	listCh := FzfKeyToDisplayChord(SwitcherFocusListKey, false)
	closeCh := FzfKeyToDisplayChord(SwitcherAbortKey, false)
	return fmt.Sprintf("(%s: interact)", aiCh),
		fmt.Sprintf("(%s: list)", listCh),
		fmt.Sprintf("(%s: list%s%s: close)", listCh, sep, closeCh),
		fmt.Sprintf("(%s)", listCh),
		fmt.Sprintf("(%s / click: interact)", aiCh)
}

// SwitcherSubmodalHint returns top-border hint for zoomed ai-sw-* sub-modals (new, dir, agent).
func SwitcherSubmodalHint(mode string, allowFlip, backToSessions bool, sep string) string {
	if sep == "" {
		sep = " · "
	}
	esc := "Esc: cancel"
	if backToSessions {
		esc = "Esc: back"
	}
	if mode == "new" && allowFlip {
		return fmt.Sprintf("(%s: open%s%s)", FzfKeyToDisplayChord(CreateWSFlipOpenKey, false), sep, esc)
	}
	if mode == "dir" && allowFlip {
		return fmt.Sprintf("(%s: new%s%s)", FzfKeyToDisplayChord(DirPickerFlipNewKey, false), sep, esc)
	}
	return fmt.Sprintf("(%s)", esc)
}

// FormatDirPickerFooter packs bottom --border-label hints for Open IDE > within cols.
func FormatDirPickerFooter(cols int, backToSessions, allowFlipNew bool, sep string) string {
	if cols > 0 && cols < 5 {
		return ""
	}
	if sep == "" {
		sep = " · "
	}
	fullEsc, shortEsc := "Esc: cancel", "Esc: cancel"
	if backToSessions {
		fullEsc, shortEsc = "Esc: back to sessions", "Esc: back"
	}
	newCh := FzfKeyToDisplayChord(DirPickerFlipNewKey, false)
	var cands []string
	if allowFlipNew {
		cands = []string{
			fmt.Sprintf(" Enter: launch%s%s: new%s%s ", sep, newCh, sep, fullEsc),
			fmt.Sprintf(" Enter: launch%s%s: new%s%s ", sep, newCh, sep, shortEsc),
			fmt.Sprintf(" Enter: launch%s%s ", sep, shortEsc),
			fmt.Sprintf(" Enter%s%s%sEsc ", sep, newCh, sep),
			fmt.Sprintf(" Enter%sEsc ", sep),
		}
	} else {
		cands = []string{
			fmt.Sprintf(" Enter: launch%s%s ", sep, fullEsc),
			fmt.Sprintf(" Enter: launch%s%s ", sep, shortEsc),
			fmt.Sprintf(" Enter%sEsc ", sep),
		}
	}
	budget := 116
	if cols > 0 {
		budget = cols - 4
		if budget < 4 {
			budget = 4
		}
		if cols-2 < budget {
			budget = cols - 2
		}
	}
	for _, cand := range cands {
		if constants.VisibleWidth(cand) <= budget {
			return cand
		}
	}
	fb := fmt.Sprintf("Enter%sEsc", sep)
	capW := budget - 2
	if capW < 1 {
		capW = 1
	}
	return " " + constants.TruncVisible(fb, capW, truncSfx(sep)) + " "
}

// CreateWorkspaceFooterHints returns ordered bottom-border hints for New IDE Workspace.
func CreateWorkspaceFooterHints(allowFlipOpen bool, backLabel string) []string {
	escShort := backLabel
	if strings.HasPrefix(backLabel, "back") {
		escShort = "back"
	}
	hints := []string{"Enter: create", "Tab: agent"}
	if allowFlipOpen {
		hints = append(hints, FzfKeyToDisplayChord(CreateWSFlipOpenKey, false)+": open")
	}
	hints = append(hints, FzfKeyToDisplayChord(CreateWSLayoutKey, false)+": layout", "Esc: "+escShort)
	return hints
}

// AgentPickerFooterHints returns ordered bottom-border hints for AI Agent dialog.
func AgentPickerFooterHints(backLabel string, numOptions int) []string {
	escShort := backLabel
	if strings.HasPrefix(backLabel, "back") {
		escShort = "back"
	}
	numPart := "1"
	if numOptions > 1 {
		numPart = fmt.Sprintf("1-%d", numOptions)
	}
	return []string{fmt.Sprintf("Enter/%s: apply", numPart), "j/k/Tab: select", "Esc: " + escShort}
}

// FormatCardFooter packs dialog card footer hints within innerW, keeping primary confirm and Esc visible.
func FormatCardFooter(hints []string, innerW int, sep string) string {
	if len(hints) == 0 || (innerW > 0 && innerW < 4) {
		return ""
	}
	if sep == "" {
		sep = " · "
	}
	var budget int
	switch {
	case innerW <= 0:
		budget = 116
	case innerW == 4:
		budget = 3
	case innerW < 14:
		budget = innerW - 2
	default:
		budget = innerW - 4
	}
	n := len(hints)
	var priOrder []int
	if n <= 2 {
		for i := 0; i < n; i++ {
			priOrder = append(priOrder, i)
		}
	} else {
		priOrder = append(priOrder, 0, n-1)
		for i := 1; i < n-1; i++ {
			priOrder = append(priOrder, i)
		}
	}
	chosen := make(map[int]bool)
	joinIdx := func(idxs []int) string {
		parts := make([]string, len(idxs))
		for i, k := range idxs {
			parts[i] = hints[k]
		}
		return strings.Join(parts, sep)
	}
	for _, idx := range priOrder {
		idxs := make([]int, 0, len(chosen)+1)
		for k := range chosen {
			idxs = append(idxs, k)
		}
		idxs = append(idxs, idx)
		sort.Ints(idxs)
		cand := " " + joinIdx(idxs) + " "
		if constants.VisibleWidth(cand) <= budget || len(chosen) == 0 {
			chosen[idx] = true
		}
	}
	idxs := make([]int, 0, len(chosen))
	for k := range chosen {
		idxs = append(idxs, k)
	}
	sort.Ints(idxs)
	joined := joinIdx(idxs)
	out := " " + joined + " "
	if constants.VisibleWidth(out) > budget {
		capW := budget - 2
		if capW < 1 {
			capW = 1
		}
		return " " + constants.TruncVisible(joined, capW, truncSfx(sep)) + " "
	}
	return out
}

// TopbarTabSuffixWidths returns (aiSfx, edSfx, termSfx, zoomW) matching dotfiles/.tmux.conf.
func TopbarTabSuffixWidths(compactTabs bool, role string, aiParked, edParked, termParked bool) (int, int, int, int) {
	aiSpec := TopbarRoleSpecs["ai"]
	edSpec := TopbarRoleSpecs["editor"]
	tmSpec := TopbarRoleSpecs["term"]
	if compactTabs {
		aiSfx, edSfx, termSfx := 0, 0, 1
		if role != "ai" && aiParked {
			aiSfx = len(" [" + aiSpec.CompactParkBadge + "]")
		}
		if role != "editor" && edParked {
			edSfx = len(" [" + edSpec.CompactParkBadge + "]")
		}
		if role != "term" && termParked {
			termSfx = len(" [" + tmSpec.CompactParkBadge + "] ")
		}
		return aiSfx, edSfx, termSfx, constants.VisibleWidth("󰁌 ZOOM ")
	}
	return len(" (" + aiSpec.FocusChord + ")"),
		len(" (" + edSpec.FocusChord + ")"),
		len(" (" + tmSpec.FocusChord + ") "),
		constants.VisibleWidth(fmt.Sprintf("󰁌 ZOOM (%s) ", TopbarZoomChord))
}
