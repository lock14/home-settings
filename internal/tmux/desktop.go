package tmux

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/envpath"
	"github.com/lock14/home-settings/internal/shellutil"
)

// DiscoverDisplayEnv populates DISPLAY, WAYLAND_DISPLAY, XAUTHORITY, DBUS_SESSION_BUS_ADDRESS locally.
func (c *Client) DiscoverDisplayEnv(targetArg string, ignoreTmuxEnv bool) {
	for _, v := range []string{"SSH_CONNECTION", "SSH_TTY", "SSH_CLIENT"} {
		if os.Getenv(v) != "" {
			return
		}
	}
	if !ignoreTmuxEnv && c.IsSSHSession(targetArg) {
		return
	}
	hasTmuxEnv := os.Getenv("TMUX") != "" || os.Getenv("TMUX_TMPDIR") != "" || allowTmuxEnvFallback.Load()
	if !ignoreTmuxEnv && hasTmuxEnv && envpath.WhichExecutable("tmux") != "" {
		envLines := c.collectTmuxEnvLines(targetArg)
		seen := make(map[string]bool)
		for _, ln := range envLines {
			for _, v := range []string{"DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY", "DBUS_SESSION_BUS_ADDRESS"} {
				if seen[v] || os.Getenv(v) != "" {
					continue
				}
				pfx := v + "="
				if strings.HasPrefix(ln, pfx) {
					if val := ln[len(pfx):]; val != "" {
						_ = os.Setenv(v, val)
						seen[v] = true
					}
				}
			}
		}
	}
	hasExplicit := os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
	if !hasExplicit && envpath.IsSocketPath("/tmp/.X11-unix/X0") {
		_ = os.Setenv("DISPLAY", ":0")
	}
	runDir := fmt.Sprintf("/run/user/%d", os.Getuid())
	if envpath.IsDir(runDir) {
		waylandSock := filepath.Join(runDir, "wayland-0")
		if !hasExplicit && os.Getenv("WAYLAND_DISPLAY") == "" && envpath.IsSocketPath(waylandSock) {
			_ = os.Setenv("WAYLAND_DISPLAY", "wayland-0")
		}
		if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" && envpath.IsSocketPath(filepath.Join(runDir, "bus")) {
			_ = os.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+filepath.Join(runDir, "bus"))
		}
		if os.Getenv("DISPLAY") != "" && os.Getenv("XAUTHORITY") == "" {
			matches, _ := filepath.Glob(filepath.Join(runDir, ".mutter-Xwaylandauth.*"))
			sort.Strings(matches)
			for _, m := range matches {
				if st, err := os.Stat(m); err == nil && !st.IsDir() {
					_ = os.Setenv("XAUTHORITY", m)
					break
				}
			}
		}
	}
}

// OpenBrowserURL opens a sanitized HTTP(S) URL locally or copies via OSC 52 over SSH.
func (c *Client) OpenBrowserURL(rawURL, targetArg string) bool {
	url := shellutil.SanitizeHTTPURL(rawURL)
	if url == "" {
		return false
	}
	sess := ""
	if os.Getenv("TMUX") != "" || os.Getenv("TMUX_TMPDIR") != "" || targetArg != "" {
		sess = c.ResolveTargetSession(targetArg)
	}
	hasTmux := os.Getenv("TMUX") != "" || (sess != "" && c.SessionExists(sess))
	effTarget := sess
	if effTarget == "" {
		effTarget = targetArg
	}
	sshActive := c.IsSSHSession(effTarget)
	if hasTmux && envpath.WhichExecutable("tmux") != "" {
		if _, rc := c.RunInput([]byte(url), "load-buffer", "-w", "-"); rc != 0 {
			c.RunInput([]byte(url), "load-buffer", "-")
		}
		if sshActive {
			msg := EscapeTmuxFormat("Copied URL to clipboard (OSC 52): " + url)
			activeCl := ""
			if os.Getenv("TMUX") != "" || os.Getenv("IDE_CLIENT") != "" {
				activeCl = c.ResolveActiveClient("")
			}
			switch {
			case activeCl != "" && constants.IsSwitcherSessionName(targetArg):
				c.Runner.Run("display-message", "-c", activeCl, "-d", "4000", msg)
			case sess != "" && c.SessionExists(sess):
				c.Runner.Run("display-message", "-d", "4000", "-t", "="+sess+":", msg)
			case os.Getenv("TMUX_PANE") != "":
				c.Runner.Run("display-message", "-d", "4000", "-t", os.Getenv("TMUX_PANE"), msg)
			}
		}
	}
	if !sshActive {
		c.DiscoverDisplayEnv(effTarget, false)
	}
	if ideBrowser := strings.TrimSpace(os.Getenv("IDE_BROWSER")); ideBrowser != "" {
		var parts []string
		if st, err := os.Stat(ideBrowser); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			parts = []string{ideBrowser}
		} else {
			parts = shellutil.SplitShellWords(ideBrowser)
		}
		if len(parts) > 0 && envpath.WhichExecutable(parts[0]) != "" {
			return SpawnDetached(append(parts, url), nil)
		}
	}
	hasDisplay := !sshActive && (os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "")
	var candidates []string
	if hasDisplay {
		candidates = append(candidates, "xdg-open", "google-chrome")
	}
	if !sshActive {
		candidates = append(candidates, "open")
	}
	for _, b := range candidates {
		if envpath.WhichExecutable(b) != "" {
			return SpawnDetached([]string{b, url}, nil)
		}
	}
	return sshActive && hasTmux
}

// CopyToSystemClipboard broadcasts stdin bytes to tmux OSC 52 buffer and local clipboards.
func (c *Client) CopyToSystemClipboard(r io.Reader, targetArg string) {
	data, _ := io.ReadAll(r)
	tf, err := os.CreateTemp("", "ide-clip.*")
	if err != nil {
		return
	}
	tmpPath := tf.Name()
	_, _ = tf.Write(data)
	_ = tf.Close()
	defer func() { _ = os.Remove(tmpPath) }()

	runClipIn := func(args ...string) {
		f, err := os.Open(tmpPath)
		if err != nil {
			return
		}
		defer func() { _ = f.Close() }()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Stdin = f
		_ = cmd.Run()
	}

	if envpath.WhichExecutable("tmux") != "" {
		if _, rc := c.Runner.Run("load-buffer", "-w", tmpPath); rc != 0 {
			c.Runner.Run("load-buffer", tmpPath)
		}
	}
	if !c.IsSSHSession(targetArg) {
		if os.Getenv("DISPLAY") != "" {
			if envpath.WhichExecutable("xsel") != "" {
				runClipIn("xsel", "-ip")
				runClipIn("xsel", "-ib")
			} else if envpath.WhichExecutable("xclip") != "" {
				for _, sel := range []string{"primary", "clipboard"} {
					if fx, err := os.Open(tmpPath); err == nil {
						cmd := exec.Command("xclip", "-selection", sel, "-i")
						cmd.Stdin = fx
						cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
						_ = cmd.Start()
						_ = fx.Close()
					}
				}
			}
		}
		if os.Getenv("WAYLAND_DISPLAY") != "" && envpath.WhichExecutable("wl-copy") != "" {
			runClipIn("wl-copy", "--primary")
			runClipIn("wl-copy")
		}
		if envpath.WhichExecutable("pbcopy") != "" {
			runClipIn("pbcopy")
		}
	}
}

// PasteFromSystemClipboard pastes from local system clipboard or tmux buffer into targetPane.
func (c *Client) PasteFromSystemClipboard(targetPane string) {
	rawTarget := targetPane
	if rawTarget == "" {
		rawTarget = os.Getenv("TMUX_PANE")
	}
	if targetPane == "" {
		targetPane = rawTarget
		if targetPane == "" {
			if sess := c.CurrentIdeSession(); sess != "" {
				targetPane = "=" + sess + ":"
				rawTarget = sess
			}
		}
	}

	tryCmd := func(args ...string) []byte {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		var out bytes.Buffer
		cmd.Stdout = &out
		if cmd.Run() == nil && out.Len() > 0 {
			return out.Bytes()
		}
		return nil
	}

	var data []byte
	sshActive := c.IsSSHSession(rawTarget)
	hasDisplay := os.Getenv("DISPLAY") != ""
	if sshActive && envpath.WhichExecutable("tmux") != "" {
		data = tryCmd("tmux", "show-buffer")
	}
	if !sshActive {
		if len(data) == 0 && hasDisplay {
			if envpath.WhichExecutable("xsel") != "" {
				data = tryCmd("xsel", "-ob")
				if len(data) == 0 {
					data = tryCmd("xsel", "-op")
				}
			}
			if len(data) == 0 && envpath.WhichExecutable("xclip") != "" {
				for _, args := range [][]string{
					{"xclip", "-selection", "clipboard", "-t", "UTF8_STRING", "-o"},
					{"xclip", "-selection", "clipboard", "-o"},
					{"xclip", "-selection", "primary", "-t", "UTF8_STRING", "-o"},
					{"xclip", "-selection", "primary", "-o"},
				} {
					if data = tryCmd(args...); len(data) > 0 {
						break
					}
				}
			}
		}
		if len(data) == 0 && os.Getenv("WAYLAND_DISPLAY") != "" && envpath.WhichExecutable("wl-paste") != "" {
			wlPasteText := func(primary bool) []byte {
				base := []string{"wl-paste"}
				if primary {
					base = append(base, "--primary")
				}
				rawTypes := tryCmd(append(append([]string{}, base...), "--list-types")...)
				if len(rawTypes) > 0 {
					var lines []string
					for _, ln := range strings.Split(string(rawTypes), "\n") {
						if t := strings.TrimSpace(ln); t != "" {
							lines = append(lines, t)
						}
					}
					looksLikeMimes := len(lines) > 0
					for _, ln := range lines {
						if !strings.ContainsRune(ln, '/') &&
							ln != "TEXT" && ln != "STRING" && ln != "UTF8_STRING" && ln != "COMPOUND_TEXT" {
							looksLikeMimes = false
							break
						}
					}
					if looksLikeMimes {
						lineSet := make(map[string]bool, len(lines))
						for _, ln := range lines {
							lineSet[ln] = true
						}
						chosen := ""
						preferred := []string{
							"text/plain;charset=utf-8", "text/plain", "UTF8_STRING", "TEXT", "STRING",
						}
						for _, m := range preferred {
							if lineSet[m] {
								chosen = m
								break
							}
						}
						if chosen == "" {
							for _, ln := range lines {
								if strings.HasPrefix(strings.ToLower(ln), "text/") {
									chosen = ln
									break
								}
							}
						}
						if chosen == "" {
							return nil
						}
						return tryCmd(append(append([]string{}, base...), "--type", chosen, "--no-newline")...)
					}
				}
				for _, m := range []string{"text/plain;charset=utf-8", "text/plain", "UTF8_STRING"} {
					args := append(append([]string{}, base...), "--type", m, "--no-newline")
					if cand := tryCmd(args...); len(cand) > 0 {
						return cand
					}
				}
				fb := tryCmd(append(append([]string{}, base...), "--no-newline")...)
				if bytes.HasPrefix(fb, []byte("\x89PNG\r\n\x1a\n")) || bytes.HasPrefix(fb, []byte("\xff\xd8\xff")) ||
					bytes.HasPrefix(fb, []byte("GIF87a")) || bytes.HasPrefix(fb, []byte("GIF89a")) ||
					(len(fb) >= 12 && bytes.Equal(fb[:4], []byte("RIFF")) && bytes.Equal(fb[8:12], []byte("WEBP"))) {
					return nil
				}
				return fb
			}
			data = wlPasteText(false)
			if len(data) == 0 {
				data = wlPasteText(true)
			}
		}
		if len(data) == 0 && envpath.WhichExecutable("pbpaste") != "" {
			data = tryCmd("pbpaste")
		}
	}
	if len(data) == 0 && envpath.WhichExecutable("tmux") != "" {
		data = tryCmd("tmux", "show-buffer")
	}
	if len(data) > 0 && envpath.WhichExecutable("tmux") != "" {
		c.RunInput(data, "load-buffer", "-")
		if targetPane != "" {
			if c.Out("display-message", "-p", "-t", targetPane, "#{pane_in_mode}") == "1" {
				c.Runner.Run("copy-mode", "-q", "-t", targetPane)
			}
			c.Runner.Run("paste-buffer", "-p", "-t", targetPane)
		}
	}
}

// ConfDiskVersion returns ino:mtime_ns:size fingerprint for ~/.tmux.conf.
func ConfDiskVersion(path string) string {
	target := path
	if target == "" {
		target = envpath.ExpandUser("~/.tmux.conf")
	}
	st, err := os.Stat(target)
	if err != nil {
		return ""
	}
	ino := uint64(0)
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		ino = uint64(sys.Ino)
	}
	return fmt.Sprintf("%d:%d:%d", ino, st.ModTime().UnixNano(), st.Size())
}

// IsV2TmuxThemeConf returns true iff path starts with "# tmux-theme-v2".
func IsV2TmuxThemeConf(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return false
	}
	return strings.TrimRight(sc.Text(), "\r\n") == TmuxThemeV2Header
}

func readPersistedThemeID(activeThemeFile string) string {
	f, err := os.Open(activeThemeFile)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		s := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(s, "THEME_ID=") {
			return strings.Trim(strings.TrimSpace(s[len("THEME_ID="):]), `"'`)
		}
	}
	return ""
}

func resolveThemeBin(ideSelf string) string {
	var cands []string
	if ideSelf != "" {
		if abs, err := filepath.Abs(ideSelf); err == nil {
			dir := filepath.Dir(abs)
			cands = append(cands, filepath.Join(dir, "theme"), filepath.Join(filepath.Dir(dir), "bin", "theme"))
		}
	}
	if envSelf := os.Getenv("IDE_SELF"); envSelf != "" {
		if abs, err := filepath.Abs(envSelf); err == nil {
			cands = append(cands, filepath.Join(filepath.Dir(abs), "theme"))
		}
	}
	if exe, err := os.Executable(); err == nil {
		if rp, err := filepath.EvalSymlinks(exe); err == nil {
			exe = rp
		}
		dir := filepath.Dir(exe)
		cands = append(cands, filepath.Join(dir, "theme"), filepath.Join(filepath.Dir(dir), "bin", "theme"))
	}
	for _, cand := range cands {
		if st, err := os.Stat(cand); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return cand
		}
	}
	return envpath.WhichExecutable("theme")
}

// EnsureConfOpts controls EnsureServerTmuxConf reload and theme migration behavior.
type EnsureConfOpts struct {
	AlreadyLoaded *bool
	LoadedVer     *string
	ForceReload   bool
	ForceTheme    bool
	RegenTheme    bool
	IdeSelf       string
}

// EnsureServerTmuxConf ensures the active tmux server has sourced ~/.tmux.conf and v2 tmux-theme.conf.
func (c *Client) EnsureServerTmuxConf(opts EnsureConfOpts) {
	tmuxConf := envpath.ExpandUser("~/.tmux.conf")
	diskVer := ConfDiskVersion(tmuxConf)

	alreadyLoaded := false
	loadedVer := ""
	if opts.AlreadyLoaded != nil {
		alreadyLoaded = *opts.AlreadyLoaded
	}
	if opts.LoadedVer != nil {
		loadedVer = *opts.LoadedVer
	}
	if !opts.ForceReload && (opts.AlreadyLoaded == nil || (diskVer != "" && opts.LoadedVer == nil)) {
		raw := c.Out("display-message", "-p", "#{@ide_tmux_conf_loaded}"+constants.TmuxSep+"#{@ide_tmux_conf_ver}")
		parts := shellutil.SplitPad(raw, constants.TmuxSep, 2)
		if opts.AlreadyLoaded == nil {
			alreadyLoaded = strings.TrimSpace(parts[0]) == "1"
		}
		if opts.LoadedVer == nil {
			loadedVer = strings.TrimSpace(parts[1])
		}
	}

	needSource := false
	switch {
	case opts.ForceReload:
		needSource = envpath.IsFile(tmuxConf)
	case diskVer != "":
		if !alreadyLoaded || loadedVer != diskVer {
			needSource = true
		}
	case !alreadyLoaded && envpath.IsFile(tmuxConf):
		needSource = true
	}

	if needSource {
		if diskVer != "" {
			c.Runner.Run("source-file", tmuxConf, ";", "set-option", "-gq", "@ide_tmux_conf_ver", diskVer)
		} else {
			c.Runner.Run("source-file", tmuxConf)
		}
	}

	xdgCfg := os.Getenv("XDG_CONFIG_HOME")
	if xdgCfg == "" {
		xdgCfg = envpath.ExpandUser("~/.config")
	}
	hsDir := filepath.Join(xdgCfg, "home-settings")
	activeThemeFile := filepath.Join(hsDir, "active-theme.theme")
	tmuxThemeConf := filepath.Join(hsDir, "tmux-theme.conf")
	migratedV2 := false

	if envpath.IsFile(activeThemeFile) {
		themeID := readPersistedThemeID(activeThemeFile)
		needsV2 := !IsV2TmuxThemeConf(tmuxThemeConf)
		if !needsV2 && themeID != "" && themeID != "solarized-dark" {
			activeGT := filepath.Join(hsDir, "active", "ghostty", "keybinds.conf")
			if !envpath.IsFile(activeGT) {
				themeBin := resolveThemeBin(opts.IdeSelf)
				if themeBin != "" {
					repoRoot := filepath.Dir(filepath.Dir(themeBin))
					repoGT := filepath.Join(repoRoot, "dotfiles", ".config", "ghostty", "keybinds.conf")
					if envpath.IsFile(repoGT) {
						needsV2 = true
					}
				}
			}
		}
		if themeID != "" && (opts.RegenTheme || needsV2) {
			if themeBin := resolveThemeBin(opts.IdeSelf); themeBin != "" {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, themeBin, "--set", themeID, "--no-live")
				if cmd.Run() == nil && needsV2 {
					migratedV2 = true
				}
			}
		}
	}

	if needSource || opts.ForceTheme || opts.RegenTheme || migratedV2 {
		if IsV2TmuxThemeConf(tmuxThemeConf) {
			c.Runner.Run("source-file", tmuxThemeConf)
		}
	}
}
