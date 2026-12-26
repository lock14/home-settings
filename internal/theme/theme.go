// Package theme loads the active home-settings palette and maps semantic roles
// to terminal-capability-degraded SGR escape sequences.
package theme

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/shellutil"
)

var (
	themeKVRe = regexp.MustCompile(`^([A-Z0-9_]+)="?(#[0-9A-Fa-f]{6})"?$`)
	cubeSteps = [6]int{0, 95, 135, 175, 215, 255}
)

var ansi16SGR = map[string]string{
	"BASE03":  "\x1b[30m",
	"BASE02":  "\x1b[90m",
	"BASE01":  "\x1b[90m",
	"BASE00":  "\x1b[37m",
	"BASE0":   "\x1b[37m",
	"BASE1":   "\x1b[97m",
	"BASE2":   "\x1b[97m",
	"BASE3":   "\x1b[97m",
	"YELLOW":  "\x1b[33m",
	"ORANGE":  "\x1b[91m",
	"RED":     "\x1b[31m",
	"MAGENTA": "\x1b[35m",
	"VIOLET":  "\x1b[95m",
	"BLUE":    "\x1b[34m",
	"CYAN":    "\x1b[36m",
	"GREEN":   "\x1b[32m",
}

var monoSGR = map[string]string{
	"BASE03":  "",
	"BASE02":  "\x1b[7m",
	"BASE01":  "\x1b[2m",
	"BASE00":  "\x1b[2m",
	"BASE0":   "",
	"BASE1":   "\x1b[1m",
	"BASE2":   "\x1b[1m",
	"BASE3":   "\x1b[1m",
	"YELLOW":  "\x1b[1m",
	"ORANGE":  "\x1b[1m",
	"RED":     "\x1b[1;7m",
	"MAGENTA": "\x1b[4m",
	"VIOLET":  "\x1b[4m",
	"BLUE":    "\x1b[1m",
	"CYAN":    "\x1b[4m",
	"GREEN":   "",
}

var truecolorTerms = map[string]bool{
	"xterm-256color": true,
	"tmux-256color":  true,
	"xterm-ghostty":  true,
	"xterm-kitty":    true,
	"wezterm":        true,
	"alacritty":      true,
}

// DetectColorTier classifies active terminal color capability.
func DetectColorTier() string {
	if os.Getenv("NO_COLOR") != "" {
		return "nocolor"
	}
	term := strings.ToLower(strings.TrimSpace(os.Getenv("TERM")))
	if term == "dumb" {
		return "mono"
	}
	ct := strings.ToLower(strings.TrimSpace(os.Getenv("COLORTERM")))
	switch ct {
	case "truecolor", "24bit":
		return "truecolor"
	case "256color", "8bit":
		return "256color"
	case "16color", "ansi", "4bit":
		return "16color"
	}
	if term == "" || truecolorTerms[term] || strings.HasPrefix(term, "foot") {
		return "truecolor"
	}
	if strings.Contains(term, "256") {
		return "256color"
	}
	return "16color"
}

func rgbToANSI256(r, g, b int) int {
	nearestCube := func(v int) int {
		bestI, bestD := 0, 999
		for i, step := range cubeSteps {
			d := v - step
			if d < 0 {
				d = -d
			}
			if d < bestD {
				bestD = d
				bestI = i
			}
		}
		return bestI
	}
	cir, cig, cib := nearestCube(r), nearestCube(g), nearestCube(b)
	cr, cg, cb := cubeSteps[cir], cubeSteps[cig], cubeSteps[cib]
	cubeDist := (r-cr)*(r-cr) + (g-cg)*(g-cg) + (b-cb)*(b-cb)
	cubeIdx := 16 + 36*cir + 6*cig + cib

	avg := (r + g + b) / 3
	var grayStep int
	switch {
	case avg <= 8:
		grayStep = 0
	case avg >= 238:
		grayStep = 23
	default:
		grayStep = (avg - 8 + 5) / 10
	}
	gv := 8 + 10*grayStep
	grayDist := (r-gv)*(r-gv) + (g-gv)*(g-gv) + (b-gv)*(b-gv)
	if grayDist < cubeDist {
		return 232 + grayStep
	}
	return cubeIdx
}

// HexToFG converts #RRGGBB into an SGR foreground sequence calibrated to tier.
func HexToFG(hexCode, tier, roleKey string) string {
	switch tier {
	case "nocolor":
		return ""
	case "mono":
		return monoSGR[roleKey]
	case "16color":
		return ansi16SGR[roleKey]
	}
	h := strings.TrimPrefix(hexCode, "#")
	if len(h) != 6 {
		return ""
	}
	rv, err1 := strconv.ParseInt(h[0:2], 16, 32)
	gv, err2 := strconv.ParseInt(h[2:4], 16, 32)
	bv, err3 := strconv.ParseInt(h[4:6], 16, 32)
	if err1 != nil || err2 != nil || err3 != nil {
		return ""
	}
	if tier == "256color" {
		return fmt.Sprintf("\x1b[38;5;%dm", rgbToANSI256(int(rv), int(gv), int(bv)))
	}
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", rv, gv, bv)
}

type paletteCacheEntry struct {
	key    string
	hexMap map[string]string
	escMap map[string]string
}

var (
	paletteMu    sync.RWMutex
	paletteCache *paletteCacheEntry
)

// LoadActivePalette loads (hexMap, escMap) from active-theme.theme degraded to active tier.
func LoadActivePalette() (map[string]string, map[string]string) {
	tier := DetectColorTier()
	xdgCfg := os.Getenv("XDG_CONFIG_HOME")
	if xdgCfg == "" {
		home, _ := os.UserHomeDir()
		xdgCfg = filepath.Join(home, ".config")
	}
	activeFile := filepath.Join(xdgCfg, "home-settings", "active-theme.theme")
	cacheKey := activeFile + "|missing|" + tier
	var exists bool
	if st, err := os.Stat(activeFile); err == nil {
		exists = true
		cacheKey = fmt.Sprintf("%s|%d|%d|%s", activeFile, st.ModTime().UnixNano(), st.Size(), tier)
	}

	paletteMu.RLock()
	if paletteCache != nil && paletteCache.key == cacheKey {
		hCopy := cloneMap(paletteCache.hexMap)
		eCopy := cloneMap(paletteCache.escMap)
		paletteMu.RUnlock()
		return hCopy, eCopy
	}
	paletteMu.RUnlock()

	hexMap := cloneMap(constants.DefaultThemeHex)
	if exists {
		if raw, err := os.ReadFile(activeFile); err == nil {
			for _, ln := range strings.Split(string(raw), "\n") {
				if m := themeKVRe.FindStringSubmatch(strings.TrimSpace(ln)); m != nil {
					if _, ok := hexMap[m[1]]; ok {
						hexMap[m[1]] = m[2]
					}
				}
			}
		}
	}
	escMap := make(map[string]string, len(hexMap)+1)
	for k, v := range hexMap {
		escMap[k] = HexToFG(v, tier, k)
	}
	if tier == "nocolor" {
		escMap["RESET"] = ""
	} else {
		escMap["RESET"] = "\x1b[0m"
	}

	paletteMu.Lock()
	paletteCache = &paletteCacheEntry{key: cacheKey, hexMap: cloneMap(hexMap), escMap: cloneMap(escMap)}
	paletteMu.Unlock()
	return hexMap, escMap
}

// StateColor maps a fleet urgency state label to its semantic palette escape sequence.
func StateColor(state string, esc map[string]string) string {
	switch state {
	case "ATTN":
		return esc["ORANGE"]
	case "QUOTA":
		return esc["YELLOW"]
	case "WORKING":
		return esc["CYAN"]
	case "DONE":
		return esc["GREEN"]
	case "IDLE":
		return esc["BASE0"]
	default:
		return esc["BASE01"]
	}
}

// BuildFzfEnv returns a copy of os.Environ() with FZF_DEFAULT_OPTS synchronized
// to the active theme and color tier. When tmuxFzfOptsFn is non-nil and needed,
// it is called to query `tmux show-environment -g FZF_DEFAULT_OPTS`.
func BuildFzfEnv(hexMap map[string]string, tmuxFzfOptsFn func() string) map[string]string {
	env := make(map[string]string)
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	tier := DetectColorTier()
	if tier == "nocolor" {
		env["FZF_DEFAULT_OPTS"] = "--no-color --layout=reverse --border=rounded --info=inline --no-scrollbar"
		return env
	}
	if tier == "mono" {
		env["FZF_DEFAULT_OPTS"] = "--color=bw --layout=reverse --border=rounded --info=inline --no-scrollbar"
		return env
	}
	xdgCfg := env["XDG_CONFIG_HOME"]
	if xdgCfg == "" {
		home, _ := os.UserHomeDir()
		xdgCfg = filepath.Join(home, ".config")
	}
	themeEnvPath := filepath.Join(xdgCfg, "home-settings", "theme-env.sh")
	loadedOpts := ""
	if tier == "truecolor" || tier == "256color" {
		if raw, err := os.ReadFile(themeEnvPath); err == nil {
			for _, ln := range strings.Split(string(raw), "\n") {
				stripped := strings.TrimSpace(ln)
				if strings.HasPrefix(stripped, "export FZF_DEFAULT_OPTS=") {
					rhs := stripped[len("export FZF_DEFAULT_OPTS="):]
					parts := shellutil.SplitShellWords(rhs)
					if len(parts) == 1 {
						loadedOpts = parts[0]
					}
					if loadedOpts == "" && len(rhs) >= 2 &&
						rhs[0] == rhs[len(rhs)-1] && (rhs[0] == '\'' || rhs[0] == '"') {
						loadedOpts = rhs[1 : len(rhs)-1]
					}
				}
			}
		}
	}
	if loadedOpts != "" {
		env["FZF_DEFAULT_OPTS"] = loadedOpts
	} else if (tier == "truecolor" || tier == "256color") && env["TMUX"] != "" && tmuxFzfOptsFn != nil {
		if tmuxFzf := tmuxFzfOptsFn(); strings.HasPrefix(tmuxFzf, "FZF_DEFAULT_OPTS=") && len(tmuxFzf) > 17 {
			env["FZF_DEFAULT_OPTS"] = tmuxFzf[17:]
		}
	}
	if tier == "16color" {
		env["FZF_DEFAULT_OPTS"] = "--color=16 --layout=reverse --border=rounded --info=inline --no-scrollbar"
	} else if env["FZF_DEFAULT_OPTS"] == "" {
		env["FZF_DEFAULT_OPTS"] = fmt.Sprintf(
			"--color=bg+:%s,bg:%s,spinner:%s,hl:%s,fg:%s,header:%s,"+
				"border:%s,separator:%s,label:%s,gutter:%s,"+
				"info:%s,pointer:%s,marker:%s,fg+:%s,prompt:%s,hl+:%s "+
				"--layout=reverse --border=rounded --info=inline --no-scrollbar",
			hexMap["BASE02"], hexMap["BASE03"], hexMap["GREEN"],
			hexMap["BASE01"], hexMap["BASE0"], hexMap["BASE01"],
			hexMap["BASE01"], hexMap["BASE01"], hexMap["BASE01"], hexMap["BASE03"],
			hexMap["YELLOW"], hexMap["GREEN"], hexMap["GREEN"],
			hexMap["BASE1"], hexMap["YELLOW"], hexMap["BLUE"],
		)
	}
	return env
}

// EnvMapToSlice converts an environment map into KEY=VAL pairs for exec.Cmd.Env.
func EnvMapToSlice(env map[string]string) []string {
	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	return out
}

func cloneMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
