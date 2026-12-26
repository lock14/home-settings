// Package constants provides shared CLI constants, theme defaults, and usage
// specs for the ide workspace CLI.
package constants

import "strings"

// TmuxSep is a printable tab-framed separator surviving tmux <= 3.4 C0 escaping
// as well as literal tab characters inside workspace directory paths.
const TmuxSep = "\t__IDE_SEP__\t"

// SwitcherSessPrefix identifies ephemeral 2-pane `ide switch` tmux sessions.
const SwitcherSessPrefix = "ai-sw-"

// DefaultThemeHex holds canonical Ethan Schoonover Solarized Dark hex slots.
var DefaultThemeHex = map[string]string{
	"BASE03":  "#002B36",
	"BASE02":  "#073642",
	"BASE01":  "#586E75",
	"BASE00":  "#657B83",
	"BASE0":   "#839496",
	"BASE1":   "#93A1A1",
	"BASE2":   "#EEE8D5",
	"BASE3":   "#FDF6E3",
	"YELLOW":  "#B58900",
	"ORANGE":  "#CB4B16",
	"RED":     "#DC322F",
	"MAGENTA": "#D33682",
	"VIOLET":  "#6C71C4",
	"BLUE":    "#268BD2",
	"CYAN":    "#2AA198",
	"GREEN":   "#859900",
}

// RoleParkVars maps IDE pane roles to their tmux option and environment variable names.
var RoleParkVars = map[string][2]string{
	"ai":     {"@ide_ai_parked", "IDE_AI_PARKED"},
	"editor": {"@ide_ed_parked", "IDE_ED_PARKED"},
	"term":   {"@ide_term_parked", "IDE_TERM_PARKED"},
}

// IsSwitcherSessionName returns true when sess names an ephemeral ai-sw-* session.
func IsSwitcherSessionName(sess string) bool {
	return strings.HasPrefix(sess, SwitcherSessPrefix)
}
