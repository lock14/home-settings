// Package shellutil provides POSIX shell quoting, tokenization, URL validation,
// and small string helpers shared across ide packages.
package shellutil

import (
	"regexp"
	"strings"
)

var (
	safeHTTPURLRe = regexp.MustCompile(`(?i)^https?://[^\s\x00-\x1f\x7f]+$`)
	nameDashRe    = regexp.MustCompile(`[.: ]`)
	nameUnsafeRe  = regexp.MustCompile(`[^A-Za-z0-9_-]`)
)

// ShellQuote wraps s safely for POSIX shells (matching Python shlex.quote).
func ShellQuote(s string) string {
	if s == "" {
		return "''"
	}
	safe := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '_' || c == '@' || c == '%' || c == '+' || c == '=' ||
			c == ':' || c == ',' || c == '.' || c == '/' || c == '-') {
			safe = false
			break
		}
	}
	if safe {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

// SplitShellWords splits a simple command line respecting single/double quotes and backslashes.
func SplitShellWords(s string) []string {
	var out []string
	var cur strings.Builder
	inSingle, inDouble, escaped, hasToken := false, false, false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			cur.WriteByte(c)
			escaped = false
			hasToken = true
			continue
		}
		if inSingle {
			if c == '\'' {
				inSingle = false
			} else {
				cur.WriteByte(c)
			}
			continue
		}
		if inDouble {
			if c == '"' {
				inDouble = false
			} else if c == '\\' && i+1 < len(s) && strings.ContainsRune(`"$`+"\\`", rune(s[i+1])) {
				escaped = true
			} else {
				cur.WriteByte(c)
			}
			continue
		}
		switch c {
		case '\\':
			escaped = true
			hasToken = true
		case '\'':
			inSingle = true
			hasToken = true
		case '"':
			inDouble = true
			hasToken = true
		case ' ', '\t', '\n', '\r':
			if hasToken {
				out = append(out, cur.String())
				cur.Reset()
				hasToken = false
			}
		default:
			cur.WriteByte(c)
			hasToken = true
		}
	}
	if hasToken {
		out = append(out, cur.String())
	}
	return out
}

// SanitizeNameToken normalizes an arbitrary string into a safe tmux session name.
func SanitizeNameToken(raw string) string {
	cleaned := nameDashRe.ReplaceAllString(raw, "-")
	cleaned = nameUnsafeRe.ReplaceAllString(cleaned, "")
	cleaned = strings.TrimLeft(cleaned, "-")
	if cleaned == "" {
		return "workspace"
	}
	return cleaned
}

// SanitizeHTTPURL returns rawURL trimmed if it is a safe HTTP(S) URL, else empty.
func SanitizeHTTPURL(rawURL string) string {
	cand := strings.TrimSpace(rawURL)
	if cand != "" && safeHTTPURLRe.MatchString(cand) {
		return cand
	}
	return ""
}

// FirstNonEmpty returns the first non-empty string from vals, or "".
func FirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// SplitPad splits s by sep and pads or truncates the slice to exactly n elements.
func SplitPad(s, sep string, n int) []string {
	parts := strings.Split(s, sep)
	for len(parts) < n {
		parts = append(parts, "")
	}
	return parts[:n]
}

// SplitPadTrim splits s by sep, pads/truncates to n elements, and trims whitespace on each.
func SplitPadTrim(s, sep string, n int) []string {
	parts := SplitPad(s, sep, n)
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}
