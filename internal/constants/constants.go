// Package constants provides shared CLI usage specs, path helpers, and pure
// ANSI/Unicode display utilities for the ide workspace CLI.
package constants

import (
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
)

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

var (
	sgrRe     = regexp.MustCompile(`\x1b\[[0-9;:]*m`)
	ansiEscRe = regexp.MustCompile(
		`(?s)\x1b(?:\][^\x07\x1b]*(?:\x07|\x1b\\)|[P^_].*?\x1b\\|` +
			`\[[0-?]*[ -/]*[@-~]|[@-_])|\x9b[0-?]*[ -/]*[@-~]`,
	)
	ctlWsRe       = regexp.MustCompile(`[\x00-\x1f\x7f-\x9f]`)
	safeHTTPURLRe = regexp.MustCompile(`(?i)^https?://[^\s\x00-\x1f\x7f]+$`)
	nameDashRe    = regexp.MustCompile(`[.: ]`)
	nameUnsafeRe  = regexp.MustCompile(`[^A-Za-z0-9_-]`)
	verNumRe      = regexp.MustCompile(`[0-9]+`)
)

// IsSocketPath returns true when path exists on disk as a Unix domain socket.
func IsSocketPath(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	if err != nil {
		return false
	}
	return st.Mode()&os.ModeSocket != 0
}

// IsLiveSocket returns true when path is a Unix socket with an active listener.
func IsLiveSocket(path string) bool {
	if !IsSocketPath(path) {
		return false
	}
	conn, err := net.DialTimeout("unix", path, 200*time.Millisecond)
	if err == nil {
		_ = conn.Close()
		return true
	}
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		return true
	}
	return false
}

// SafeGetwd returns a live working directory path, healing stale descriptors.
func SafeGetwd() string {
	pwd := os.Getenv("PWD")
	if cwd, err := os.Getwd(); err == nil {
		if stDot, errDot := os.Stat("."); errDot == nil {
			if strings.HasPrefix(pwd, "/") {
				if stPwd, errPwd := os.Stat(pwd); errPwd == nil && stPwd.IsDir() {
					if !os.SameFile(stDot, stPwd) {
						_ = os.Chdir(pwd)
						return pwd
					}
				}
			}
			if sys, ok := stDot.Sys().(*syscall.Stat_t); !ok || sys.Nlink > 0 {
				return cwd
			}
		}
	}
	home, _ := os.UserHomeDir()
	for _, cand := range []string{pwd, os.Getenv("IDE_WORKDIR"), os.Getenv("IDE_INITIAL_ROOT"), home, "/"} {
		if strings.HasPrefix(cand, "/") {
			if st, err := os.Stat(cand); err == nil && st.IsDir() {
				_ = os.Chdir(cand)
				return cand
			}
		}
	}
	return "/"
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

// ShortenHome replaces a leading $HOME prefix with "~" for display.
func ShortenHome(path string) string {
	if path == "" {
		return "-"
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	home = strings.TrimRight(home, "/")
	if home != "" && (path == home || strings.HasPrefix(path, home+"/")) {
		return "~" + path[len(home):]
	}
	return path
}

// SanitizeHTTPURL returns rawURL trimmed if it is a safe HTTP(S) URL, else empty.
func SanitizeHTTPURL(rawURL string) string {
	cand := strings.TrimSpace(rawURL)
	if cand != "" && safeHTTPURLRe.MatchString(cand) {
		return cand
	}
	return ""
}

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

// TruncVisible truncates text to at most maxW visible terminal columns.
func TruncVisible(text string, maxW int, suffix string) string {
	if VisibleWidth(text) <= maxW {
		return text
	}
	budget := maxW - VisibleWidth(suffix)
	if budget < 0 {
		budget = 0
	}
	var b strings.Builder
	used := 0
	for _, r := range text {
		cw := CharCellWidth(r)
		if used+cw > budget {
			break
		}
		b.WriteRune(r)
		used += cw
	}
	b.WriteString(suffix)
	return b.String()
}

// IsSwitcherSessionName returns true when sess names an ephemeral ai-sw-* session.
func IsSwitcherSessionName(sess string) bool {
	return strings.HasPrefix(sess, SwitcherSessPrefix)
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

// SwitcherResult represents the atomic selection record persisted by `ide switch`.
type SwitcherResult struct {
	Action  string `json:"action"`
	Target  string `json:"target"`
	Pressed string `json:"pressed"`
	Agent   string `json:"agent,omitempty"`
	Layout  string `json:"layout,omitempty"`
}

// WriteSwitcherResult atomically persists res to resPath (mode 0600).
func WriteSwitcherResult(resPath string, res SwitcherResult) error {
	if resPath == "" {
		return nil
	}
	data, err := json.Marshal(res)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := resPath + ".tmp." + strconv.Itoa(os.Getpid())
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, resPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// ReadSwitcherResult reads a SwitcherResult JSON file if present and valid.
func ReadSwitcherResult(resPath string) (*SwitcherResult, bool) {
	if resPath == "" {
		return nil, false
	}
	raw, err := os.ReadFile(resPath)
	if err != nil {
		return nil, false
	}
	var res SwitcherResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, false
	}
	return &res, true
}

var systemBinDirs = map[string]bool{
	"/opt/homebrew/bin":  true,
	"/opt/homebrew/sbin": true,
	"/usr/local/sbin":    true,
	"/usr/local/bin":     true,
	"/usr/sbin":          true,
	"/usr/bin":           true,
	"/sbin":              true,
	"/bin":               true,
}

func stripTrailingSlashes(p string) string {
	if p == "" || p == "/" {
		return p
	}
	s := strings.TrimRight(p, "/")
	if s == "" {
		return "/"
	}
	return s
}

// CalibratePath keeps activated mise/installs ahead of mise/shims and mise/shims ahead of /usr/bin.
func CalibratePath() {
	if os.Getenv("IDE_STRICT_PATH") == "1" {
		return
	}
	home, _ := os.UserHomeDir()
	home = stripTrailingSlashes(home)
	miseDir := stripTrailingSlashes(os.Getenv("MISE_DATA_DIR"))
	if miseDir == "" {
		xdgData := stripTrailingSlashes(os.Getenv("XDG_DATA_HOME"))
		if xdgData != "" {
			miseDir = xdgData + "/mise"
		} else {
			miseDir = home + "/.local/share/mise"
		}
	}
	shims := miseDir + "/shims"
	instPfx := miseDir + "/installs/"
	rawPath := os.Getenv("PATH")
	framed := ":" + rawPath + ":"
	if strings.Contains(framed, "/mise/installs/") || strings.Contains(framed, instPfx) {
		type entry struct{ raw, clean string }
		var filtered []entry
		lastMise := 0
		for _, r := range strings.Split(rawPath, ":") {
			cp := stripTrailingSlashes(r)
			if cp == "" || cp == shims {
				continue
			}
			filtered = append(filtered, entry{raw: r, clean: cp})
			cpSlash := cp + "/"
			if strings.Contains(cpSlash, "/mise/installs/") || strings.HasPrefix(cpSlash, instPfx) {
				lastMise = len(filtered)
			}
		}
		var newParts []string
		shimsAdded := false
		for i, e := range filtered {
			idx := i + 1
			if !shimsAdded && idx > lastMise && systemBinDirs[e.clean] {
				newParts = append(newParts, shims)
				shimsAdded = true
			}
			newParts = append(newParts, e.raw)
		}
		if !shimsAdded {
			newParts = append(newParts, shims)
		}
		parts := append([]string{home + "/.local/bin"}, newParts...)
		parts = append(parts, "/usr/local/bin", "/usr/bin", "/bin")
		_ = os.Setenv("PATH", strings.Join(parts, ":"))
		return
	}
	mid := ""
	if rawPath != "" {
		mid = ":" + rawPath
	}
	_ = os.Setenv("PATH", shims+":"+home+"/.local/bin"+mid+":/usr/local/bin:/usr/bin:/bin")
}

// ResolveMiseToolBin locates toolName bypassing mise/shims overhead when installed under mise/installs.
func ResolveMiseToolBin(toolName, installDirName, envOverride string) string {
	if envOverride != "" {
		if ovr := strings.TrimSpace(os.Getenv(envOverride)); ovr != "" {
			if st, err := os.Stat(ovr); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
				return ovr
			}
			if p, err := exec.LookPath(ovr); err == nil {
				return p
			}
			return ""
		}
	}
	if p, err := exec.LookPath(toolName); err == nil {
		if !strings.Contains(filepath.ToSlash(p), "/mise/shims/") {
			return p
		}
	}
	miseDir := stripTrailingSlashes(os.Getenv("MISE_DATA_DIR"))
	if miseDir == "" {
		xdgData := stripTrailingSlashes(os.Getenv("XDG_DATA_HOME"))
		if xdgData != "" {
			miseDir = xdgData + "/mise"
		} else if home, err := os.UserHomeDir(); err == nil {
			miseDir = stripTrailingSlashes(home) + "/.local/share/mise"
		}
	}
	pkg := installDirName
	if pkg == "" {
		pkg = toolName
	}
	if found := findMiseInstalledBin(miseDir, pkg, toolName); found != "" {
		return found
	}
	if p, err := exec.LookPath(toolName); err == nil {
		return p
	}
	return ""
}

func findMiseInstalledBin(miseRoot, pkgName, toolName string) string {
	pkgDir := filepath.Join(miseRoot, "installs", pkgName)
	entries, err := os.ReadDir(pkgDir)
	if err != nil {
		return ""
	}
	type verDir struct {
		key  []int
		path string
	}
	var dirs []verDir
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") || !e.IsDir() {
			continue
		}
		dirs = append(dirs, verDir{key: miseVerKey(e.Name()), path: filepath.Join(pkgDir, e.Name())})
	}
	sort.Slice(dirs, func(i, j int) bool {
		a, b := dirs[i].key, dirs[j].key
		for k := 0; k < len(a) && k < len(b); k++ {
			if a[k] != b[k] {
				return a[k] > b[k]
			}
		}
		return len(a) > len(b)
	})
	for _, d := range dirs {
		for _, sub := range []string{filepath.Join(d.path, "bin", toolName), filepath.Join(d.path, toolName)} {
			if st, err := os.Stat(sub); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
				return sub
			}
		}
	}
	return ""
}

func miseVerKey(name string) []int {
	if name == "latest" {
		return []int{999999}
	}
	matches := verNumRe.FindAllString(name, -1)
	if len(matches) == 0 {
		return []int{0}
	}
	nums := make([]int, len(matches))
	for i, m := range matches {
		nums[i], _ = strconv.Atoi(m)
	}
	return nums
}
