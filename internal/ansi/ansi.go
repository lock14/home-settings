// Package ansi provides ANSI escape handling, terminal cell-width math,
// sanitization, and Nerd Font display gating for the ide workspace CLI.
package ansi

import (
	"os"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	sgrRe     = regexp.MustCompile(`\x1b\[[0-9;:]*m`)
	ansiEscRe = regexp.MustCompile(
		`(?s)\x1b(?:\][^\x07\x1b]*(?:\x07|\x1b\\)|[P^_].*?\x1b\\|` +
			`\[[0-?]*[ -/]*[@-~]|[@-_])|\x9b[0-?]*[ -/]*[@-~]`,
	)
	ctlWsRe = regexp.MustCompile(`[\x00-\x1f\x7f-\x9f]`)
)

// SanitizeAgentMsg strips ANSI/control sequences, collapses whitespace, and caps rune length.
func SanitizeAgentMsg(raw string, maxChars int) string {
	if raw == "" {
		return ""
	}
	if maxChars <= 0 {
		maxChars = 160
	}
	stripped := ctlWsRe.ReplaceAllString(ansiEscRe.ReplaceAllString(raw, ""), " ")
	collapsed := strings.Join(strings.Fields(stripped), " ")
	runes := []rune(collapsed)
	if len(runes) > maxChars {
		return string(runes[:maxChars-1]) + "…"
	}
	return collapsed
}

// CharCellWidth returns the terminal column width of a rune (Nerd Font PUA = 1 cell).
func CharCellWidth(r rune) int {
	if r < 0x20 || (r >= 0x7F && r < 0xA0) {
		return 0
	}
	if r >= 0x20 && r < 0x7F {
		return 1
	}
	if (r >= 0xE000 && r <= 0xF8FF) || (r >= 0xF0000 && r <= 0x10FFFF) {
		return 1
	}
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) {
		return 0
	}
	if r >= 0x1F300 || isWideEastAsian(r) {
		return 2
	}
	return 1
}

// SanitizeTerminalText strips all ANSI/CSI/OSC escape sequences and replaces control bytes with spaces.
func SanitizeTerminalText(raw string) string {
	if raw == "" {
		return ""
	}
	return ctlWsRe.ReplaceAllString(ansiEscRe.ReplaceAllString(raw, ""), " ")
}

// StripANSI removes all ANSI/CSI/OSC escape sequences from text.
func StripANSI(text string) string {
	return ansiEscRe.ReplaceAllString(text, "")
}

// FindSGRMatches returns all SGR escape sequences (ESC[...m) inside text in order.
func FindSGRMatches(text string) []string {
	return sgrRe.FindAllString(text, -1)
}

// MatchSGRPrefix returns the leading SGR escape sequence at s[0:], or empty if none.
func MatchSGRPrefix(s string) string {
	loc := sgrRe.FindStringIndex(s)
	if loc != nil && loc[0] == 0 {
		return s[:loc[1]]
	}
	return ""
}

// IsWideEastAsian reports whether r has East Asian Width W or F.
func IsWideEastAsian(r rune) bool {
	return isWideEastAsian(r)
}

func isWideEastAsian(r rune) bool {
	return (r >= 0x1100 && r <= 0x115F) ||
		(r >= 0x2329 && r <= 0x232A) ||
		(r >= 0x2E80 && r <= 0xA4CF && r != 0x303F) ||
		(r >= 0xAC00 && r <= 0xD7A3) ||
		(r >= 0xF900 && r <= 0xFAFF) ||
		(r >= 0xFE10 && r <= 0xFE19) ||
		(r >= 0xFE30 && r <= 0xFE6F) ||
		(r >= 0xFF00 && r <= 0xFF60) ||
		(r >= 0xFFE0 && r <= 0xFFE6) ||
		(r >= 0x20000 && r <= 0x3FFFD)
}

// VisibleWidth returns terminal column width after stripping SGR escape sequences.
func VisibleWidth(text string) int {
	clean := sgrRe.ReplaceAllString(text, "")
	w := 0
	for _, r := range clean {
		w += CharCellWidth(r)
	}
	return w
}

// PadVisible right-pads text with spaces to width visible terminal columns.
func PadVisible(text string, width int) string {
	pad := width - VisibleWidth(text)
	if pad <= 0 {
		return text
	}
	return text + strings.Repeat(" ", pad)
}

// TruncVisible truncates text to at most maxW visible terminal columns, preserving SGR escapes.
func TruncVisible(text string, maxW int, suffix string) string {
	if maxW <= 0 {
		return ""
	}
	// Strip non-SGR escape sequences (OSC/DCS/CSI non-SGR) and C0/C1 controls even on the fast path.
	if strings.ContainsAny(text, "\x1b\x9b\x00\x01\x02\x03\x04\x05\x06\x07\x08\x0b\x0c\x0d\x0e\x0f") {
		var sb strings.Builder
		sb.Grow(len(text))
		for pos := 0; pos < len(text); {
			if text[pos] == '\x1b' {
				if m := MatchSGRPrefix(text[pos:]); m != "" {
					sb.WriteString(m)
					pos += len(m)
					continue
				}
				if loc := ansiEscRe.FindStringIndex(text[pos:]); loc != nil && loc[0] == 0 {
					pos += loc[1]
					continue
				}
				pos++
				continue
			}
			r, sz := utf8.DecodeRuneInString(text[pos:])
			pos += sz
			if r < 0x20 || (r >= 0x7F && r < 0xA0) {
				continue
			}
			sb.WriteRune(r)
		}
		text = sb.String()
	}
	if VisibleWidth(text) <= maxW {
		return text
	}
	budget := maxW - VisibleWidth(suffix)
	if budget < 0 {
		budget = 0
	}
	var b strings.Builder
	used := 0
	for pos := 0; pos < len(text); {
		if text[pos] == '\x1b' {
			if m := MatchSGRPrefix(text[pos:]); m != "" {
				b.WriteString(m)
				pos += len(m)
				continue
			}
		}
		r, sz := utf8.DecodeRuneInString(text[pos:])
		pos += sz
		if r < 0x20 || (r >= 0x7F && r < 0xA0) {
			continue
		}
		cw := CharCellWidth(r)
		if cw == 0 && used == 0 && budget == 0 {
			continue
		}
		if used+cw > budget {
			break
		}
		b.WriteRune(r)
		used += cw
	}
	b.WriteString(suffix)
	return b.String()
}

// UseNerdFonts returns false when Nerd Font icons are disabled or TERM=dumb.
func UseNerdFonts() bool {
	nf := strings.ToLower(strings.TrimSpace(os.Getenv("IDE_NERD_FONTS")))
	switch nf {
	case "0", "false", "off", "no", "ascii":
		return false
	}
	asc := strings.ToLower(strings.TrimSpace(os.Getenv("IDE_ASCII")))
	switch asc {
	case "1", "true", "on", "yes":
		return false
	}
	return strings.ToLower(strings.TrimSpace(os.Getenv("TERM"))) != "dumb"
}
