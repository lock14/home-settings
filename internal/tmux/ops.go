package tmux

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/hooks"
	"github.com/lock14/home-settings/internal/proc"
)

// TmuxThemeV2Header identifies generated v2 tmux-theme.conf files.
const TmuxThemeV2Header = "# tmux-theme-v2"

var allowTmuxEnvFallback atomic.Bool

// SetAllowTmuxEnvFallback controls whether SSH/display discovery inspects tmux env without $TMUX.
func SetAllowTmuxEnvFallback(enabled bool) {
	allowTmuxEnvFallback.Store(enabled)
}

// MissingSessionMsg formats a user-facing diagnostic for a missing or unspecified IDE session.
func MissingSessionMsg(sess string) string {
	if sess != "" {
		return fmt.Sprintf("No active IDE session named '%s'.", sess)
	}
	return "Not inside an ide session (pass a session name, such as 'ide quit <session>')."
}

// CheckIsIdeSession queries tmux to confirm sess is a live ide-managed workspace session.
func (c *Client) CheckIsIdeSession(sess string) bool {
	if sess == "" || IsPopupSessionName(sess) {
		return false
	}
	fmtStr := strings.Join(
		[]string{"#{session_name}", "#{@ide_session}", "#{@ide_socket}", "#{@ide_main_win}"},
		constants.TmuxSep,
	)
	info := c.Out("display-message", "-p", "-t", "="+sess+":", fmtStr)
	if !strings.Contains(info, constants.TmuxSep) {
		return false
	}
	parts := splitPad(info, constants.TmuxSep, 4)
	return IsIdeSessionMeta(parts[0], parts[1], parts[2], parts[3])
}

// ResolveSwitcherContext returns (activeSess, outerClient, resultFile) for swSess.
func (c *Client) ResolveSwitcherContext(swSess string) (string, string, string) {
	if !constants.IsSwitcherSessionName(swSess) {
		return "", "", ""
	}
	fmtStr := strings.Join([]string{
		"#{@ide_sw_docked_sess}",
		"#{@ide_sw_selected_sess}",
		"#{@ide_sw_client}",
		"#{@ide_sw_result_file}",
	}, constants.TmuxSep)
	raw := c.Out("display-message", "-p", "-t", "="+swSess+":", fmtStr)
	if !strings.Contains(raw, constants.TmuxSep) {
		return "", "", ""
	}
	parts := splitPad(raw, constants.TmuxSep, 4)
	active := strings.TrimSpace(parts[0])
	if active == "" {
		active = strings.TrimSpace(parts[1])
	}
	return active, strings.TrimSpace(parts[2]), strings.TrimSpace(parts[3])
}

// ResolveTargetSession resolves an explicit session/dir token or infers the caller's session.
func (c *Client) ResolveTargetSession(arg string) string {
	if strings.HasPrefix(arg, "#{") && strings.HasSuffix(arg, "}") {
		arg = ""
	}
	if arg != "" {
		if constants.IsSwitcherSessionName(arg) {
			docked, _, _ := c.ResolveSwitcherContext(arg)
			return docked
		}
		isDir := isDirPath(arg)
		if !isDir && constants.SanitizeNameToken(arg) == arg {
			return arg
		}
		if c.SessionExists(arg) {
			return arg
		}
		if isDir {
			abs, err := filepath.Abs(arg)
			if err != nil {
				abs = arg
			}
			return hooks.SanitizeSessionName(abs)
		}
		return constants.SanitizeNameToken(arg)
	}
	if os.Getenv("TMUX") != "" {
		return c.CurrentIdeSession()
	}
	return hooks.SanitizeSessionName(constants.SafeGetwd())
}

// GetIdeVar reads an IDE workspace setting from @ide_* user option with session env fallback.
func (c *Client) GetIdeVar(sess, optName, envName string) string {
	val := c.Out("show-options", "-qv", "-t", "="+sess+":", optName)
	if val == "" && envName != "" {
		envLine := c.Out("show-environment", "-t", "="+sess, envName)
		prefix := envName + "="
		if strings.HasPrefix(envLine, prefix) {
			val = envLine[len(prefix):]
		}
	}
	return val
}

// SetIdeVar atomically persists a workspace setting to both @ide_* option and session env.
func (c *Client) SetIdeVar(sess, optName, envName, val string) {
	c.Runner.Run(
		"set-option", "-q", "-t", "="+sess+":", optName, val,
		";",
		"set-environment", "-t", "="+sess, envName, val,
	)
}

// IdeVarPair defines a single (@option, ENV, value) triple for batch persistence.
type IdeVarPair struct {
	Opt string
	Env string
	Val string
}

// SetIdeVars batch-sets multiple (@option, ENV, value) pairs in one tmux invocation.
func (c *Client) SetIdeVars(sess string, pairs []IdeVarPair) {
	if len(pairs) == 0 {
		return
	}
	var cmd []string
	for _, p := range pairs {
		if len(cmd) > 0 {
			cmd = append(cmd, ";")
		}
		cmd = append(cmd,
			"set-option", "-q", "-t", "="+sess+":", p.Opt, p.Val,
			";",
			"set-environment", "-t", "="+sess, p.Env, p.Val,
		)
	}
	c.Runner.Run(cmd...)
}

// NormalizePaneCWD resolves rawCWD or remaps a detached FUSE/mount path onto live anchors.
func (c *Client) NormalizePaneCWD(rawCWD, sess, targetArg, workdirHint, initRootHint string) string {
	if rawCWD != "" && isDirPath(rawCWD) {
		return rawCWD
	}
	if sess == "" && (os.Getenv("TMUX") != "" || targetArg != "") {
		sess = c.ResolveTargetSession(targetArg)
	}
	workdir := workdirHint
	initRoot := initRootHint
	if sess != "" && (workdir == "" || initRoot == "") && c.SessionExists(sess) {
		if workdir == "" {
			workdir = c.GetIdeVar(sess, "@ide_workdir", "IDE_WORKDIR")
		}
		if initRoot == "" {
			initRoot = c.GetIdeVar(sess, "@ide_initial_root", "IDE_INITIAL_ROOT")
		}
	}
	if workdir == "" {
		workdir = os.Getenv("IDE_WORKDIR")
	}
	if initRoot == "" {
		initRoot = os.Getenv("IDE_INITIAL_ROOT")
	}
	var anchors []string
	for _, a := range []string{workdir, initRoot, os.Getenv("PWD")} {
		if a != "" && isDirPath(a) {
			anchors = append(anchors, strings.TrimRight(a, "/"))
		}
	}
	cleanRaw := strings.TrimRight(rawCWD, "/")
	if strings.HasPrefix(cleanRaw, "/") {
		for _, anc := range anchors {
			if strings.HasSuffix(anc, cleanRaw) {
				return anc
			}
			cur := filepath.Dir(cleanRaw)
			for cur != "" && cur != "/" {
				if strings.HasSuffix(anc, cur) {
					cand := anc + cleanRaw[len(cur):]
					if isDirPath(cand) {
						return cand
					}
				}
				next := filepath.Dir(cur)
				if next == cur {
					break
				}
				cur = next
			}
		}
	}
	if len(anchors) > 0 {
		return anchors[0]
	}
	return constants.SafeGetwd()
}

// PaneExists returns true when pane ID exists.
func (c *Client) PaneExists(pane string) bool {
	return pane != "" && c.Out("display-message", "-p", "-t", pane, "#{pane_id}") == pane
}

// WindowExists returns true when window ID exists.
func (c *Client) WindowExists(win string) bool {
	return win != "" && c.Out("display-message", "-p", "-t", win, "#{window_id}") == win
}

// PaneInWin returns true when pane currently resides inside win.
func (c *Client) PaneInWin(pane, win string) bool {
	return pane != "" && win != "" && c.Out("display-message", "-p", "-t", pane, "#{window_id}") == win
}

// PaneIsParked returns true when pane is alive in a hidden _ide_park_* window outside win.
func (c *Client) PaneIsParked(pane, win string) bool {
	if pane == "" || win == "" {
		return false
	}
	info := c.Out("display-message", "-p", "-t", pane,
		strings.Join([]string{"#{pane_id}", "#{window_id}", "#{session_name}"}, constants.TmuxSep))
	parts := strings.Split(info, constants.TmuxSep)
	if len(parts) < 2 {
		return false
	}
	sname := ""
	if len(parts) > 2 {
		sname = parts[2]
	}
	return parts[0] == pane && parts[1] != win && !constants.IsSwitcherSessionName(sname)
}

// ResolveMainWin locates and records the primary ide window ID for sess, skipping _ide_park_* windows.
func (c *Client) ResolveMainWin(sess, editorPane, aiPane, termPane string) string {
	mainWin := c.GetIdeVar(sess, "@ide_main_win", "IDE_MAIN_WIN")
	if c.WindowExists(mainWin) {
		info0 := c.Out("display-message", "-p", "-t", mainWin, "#{window_name}"+constants.TmuxSep+"#{session_name}")
		parts0 := splitPad(info0, constants.TmuxSep, 2)
		if !strings.HasPrefix(parts0[0], "_ide_park_") && (parts0[1] == "" || parts0[1] == sess) {
			return mainWin
		}
	}
	for _, p := range []string{editorPane, aiPane, termPane} {
		if !c.PaneExists(p) {
			continue
		}
		info := c.Out("display-message", "-p", "-t", p,
			strings.Join([]string{"#{window_id}", "#{window_name}", "#{session_name}"}, constants.TmuxSep))
		parts := splitPad(info, constants.TmuxSep, 3)
		if parts[0] != "" && !strings.HasPrefix(parts[1], "_ide_park_") && (parts[2] == "" || parts[2] == sess) {
			c.SetIdeVar(sess, "@ide_main_win", "IDE_MAIN_WIN", parts[0])
			return parts[0]
		}
	}
	winOut := c.Out("list-windows", "-t", "="+sess, "-F", "#{window_id}\t#{window_name}")
	winLines := strings.Split(winOut, "\n")
	mainWin = ""
	for _, ln := range winLines {
		if wid, wname, ok := strings.Cut(ln, "\t"); ok {
			if !strings.HasPrefix(wname, "_ide_park_") {
				mainWin = wid
				break
			}
		}
	}
	if mainWin == "" && len(winLines) > 0 && winLines[0] != "" {
		mainWin, _, _ = strings.Cut(winLines[0], "\t")
	}
	if mainWin != "" {
		c.SetIdeVar(sess, "@ide_main_win", "IDE_MAIN_WIN", mainWin)
	}
	return mainWin
}

// ResolveRolePane resolves the pane ID for role (ai, editor, term), healing stale references.
func (c *Client) ResolveRolePane(sess, role, optName, envName string) string {
	pane := c.GetIdeVar(sess, optName, envName)
	if !c.PaneExists(pane) {
		pane = ""
		out := c.Out("list-panes", "-s", "-t", "="+sess+":", "-F", "#{pane_id}\t#{@ide_role}")
		for _, ln := range strings.Split(out, "\n") {
			if pid, prole, ok := strings.Cut(ln, "\t"); ok && prole == role {
				pane = pid
				break
			}
		}
		if pane == "" && role == "ai" {
			dockedIn := strings.TrimSpace(c.Out("show-options", "-qv", "-t", "="+sess+":", "@ide_docked_in"))
			if constants.IsSwitcherSessionName(dockedIn) {
				candDP := strings.TrimSpace(c.Out("show-options", "-qv", "-t", "="+dockedIn+":", "@ide_sw_docked_pane"))
				candDS := strings.TrimSpace(c.Out("show-options", "-qv", "-t", "="+dockedIn+":", "@ide_sw_docked_sess"))
				if candDS == sess && c.PaneExists(candDP) {
					pane = candDP
				}
			}
		}
		if pane != "" {
			c.SetIdeVar(sess, optName, envName, pane)
		}
	}
	return pane
}

// MostRecentClient returns the most recently active tmux client attached to target.
func (c *Client) MostRecentClient(target string) string {
	if target == "" {
		return ""
	}
	tmuxTarget := "=" + target
	if strings.HasPrefix(target, "$") {
		tmuxTarget = target
	}
	out := c.Out("list-clients", "-t", tmuxTarget, "-F", "#{client_activity}\t#{client_name}")
	bestAct := int64(-1)
	bestClient := ""
	for _, ln := range strings.Split(out, "\n") {
		actStr, cname, ok := strings.Cut(ln, "\t")
		cname = strings.TrimSpace(cname)
		if !ok || cname == "" {
			continue
		}
		act, _ := strconv.ParseInt(strings.TrimSpace(actStr), 10, 64)
		if act >= bestAct {
			bestAct = act
			bestClient = cname
		}
	}
	return bestClient
}

// ResolveActiveClient determines the target tmux client via $IDE_CLIENT, originSess, or $TMUX.
func (c *Client) ResolveActiveClient(originSess string) string {
	if ideClient := strings.TrimSpace(os.Getenv("IDE_CLIENT")); ideClient != "" && !strings.HasPrefix(ideClient, "#{") {
		return ideClient
	}
	if originSess != "" {
		if found := c.MostRecentClient(originSess); found != "" {
			return found
		}
	}
	if tmuxEnv := os.Getenv("TMUX"); tmuxEnv != "" {
		parts := strings.Split(tmuxEnv, ",")
		if len(parts) >= 3 {
			last := strings.TrimPrefix(parts[len(parts)-1], "$")
			if last != "" {
				if found := c.MostRecentClient("$" + last); found != "" {
					return found
				}
			}
		}
	}
	cl := strings.TrimSpace(c.Out("display-message", "-p", "#{client_name}"))
	if strings.HasPrefix(cl, "#{") {
		return ""
	}
	return cl
}

// SpawnDetached launches cmd detached from the current session with stdio redirected to /dev/null.
func SpawnDetached(args []string, env []string) bool {
	if len(args) == 0 {
		return false
	}
	cmd := exec.Command(args[0], args[1:]...)
	if env != nil {
		cmd.Env = env
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start() == nil
}

// NotifySessionEditorImages triggers capability-gated refresh_home_settings_images asynchronously.
func (c *Client) NotifySessionEditorImages(sess string) {
	rawSock := c.GetIdeVar(sess, "@ide_socket", "NVIM_IDE_SOCKET")
	sock := rawSock
	if sock == "" && sess != "" {
		rt := os.Getenv("XDG_RUNTIME_DIR")
		if rt == "" {
			rt = "/tmp"
		}
		sock = filepath.Join(rt, "nvim-ide-"+sess+".sock")
	}
	nvimBin := constants.ResolveMiseToolBin("nvim", "neovim", "")
	if sock == "" || nvimBin == "" {
		return
	}
	targetSrv := ""
	expr := "luaeval('(_G.refresh_home_settings_images and _G.refresh_home_settings_images()) or 0')"
	if constants.IsLiveSocket(sock) {
		targetSrv = sock
	} else {
		edPane := c.ResolveRolePane(sess, "editor", "@ide_editor_pane", "NVIM_IDE_PANE")
		if edPane != "" {
			edPID := c.Out("display-message", "-p", "-t", edPane, "#{pane_pid}")
			cands := proc.DiscoverPaneNvimSockets(edPID, sock)
			if len(cands) > 0 {
				if parent := filepath.Dir(sock); parent != "" {
					_ = os.MkdirAll(parent, 0o700)
				}
				targetSrv = cands[0]
				escS := strings.ReplaceAll(strings.ReplaceAll(sock, `\`, `\\`), `'`, `\'`)
				escN := strings.ReplaceAll(strings.ReplaceAll(sess, `\`, `\\`), `'`, `\'`)
				luaFn := "(function() if #vim.api.nvim_list_uis() > 0 and (vim.env.NVIM or '') == '' then " +
					"local s='" + escS + "'; local u=vim.uv or vim.loop; local has=false; " +
					"for _,v in ipairs(vim.fn.serverlist()) do if v==s then " +
					"if u and u.fs_stat(s) then has=true else pcall(vim.fn.serverstop,s) end; break end end; " +
					"if not has then " +
					"local st = u and u.fs_stat(s) or nil; " +
					"if st and st.type == 'socket' then pcall(u.fs_unlink, s) end; " +
					"local ok,r=pcall(vim.fn.serverstart,s); has=(ok and r==s) end; " +
					"if has then vim.env.NVIM_IDE_SOCKET=s; vim.env.IDE_SESSION='" + escN + "' end end; " +
					"return (_G.refresh_home_settings_images and _G.refresh_home_settings_images()) or 0 end)()"
				expr = `luaeval("` + strings.ReplaceAll(strings.ReplaceAll(luaFn, `\`, `\\`), `"`, `\"`) + `")`
				if rawSock == "" {
					c.SetIdeVar(sess, "@ide_socket", "NVIM_IDE_SOCKET", sock)
				}
			}
		}
	}
	if targetSrv == "" {
		return
	}
	cmd := []string{nvimBin, "--headless", "--server", targetSrv, "--remote-expr", expr}
	if tBin := constants.WhichExecutable("timeout"); tBin != "" {
		cmd = append([]string{tBin, "3"}, cmd...)
	}
	env := os.Environ()
	if os.Getenv("NVIM_LOG_FILE") == "" {
		env = append(env, "NVIM_LOG_FILE=/dev/null")
	}
	SpawnDetached(cmd, env)
}

func (c *Client) inferEnvSession() string {
	out := c.Out("list-clients", "-F", "#{client_activity}"+constants.TmuxSep+"#{session_name}")
	bestAct := int64(-1)
	bestSess := ""
	for _, ln := range strings.Split(out, "\n") {
		actStr, cand, ok := strings.Cut(ln, constants.TmuxSep)
		cand = strings.TrimSpace(cand)
		if !ok || cand == "" || IsPopupSessionName(cand) {
			continue
		}
		act, _ := strconv.ParseInt(strings.TrimSpace(actStr), 10, 64)
		if act >= bestAct {
			bestAct = act
			bestSess = cand
		}
	}
	if bestSess != "" && c.SessionExists(bestSess) {
		return bestSess
	}
	fmtStr := strings.Join([]string{
		"#{session_last_attached}",
		"#{session_activity}",
		"#{session_name}",
		"#{@ide_session}",
		"#{@ide_socket}",
		"#{@ide_main_win}",
	}, constants.TmuxSep)
	sOut := c.Out("list-sessions", "-F", fmtStr)
	bestTS := int64(-1)
	for _, ln := range strings.Split(sOut, "\n") {
		cols := splitPad(ln, constants.TmuxSep, 6)
		if !IsIdeSessionMeta(cols[2], cols[3], cols[4], cols[5]) {
			continue
		}
		la, _ := strconv.ParseInt(strings.TrimSpace(cols[0]), 10, 64)
		sa, _ := strconv.ParseInt(strings.TrimSpace(cols[1]), 10, 64)
		ts := la
		if sa > ts {
			ts = sa
		}
		if ts >= bestTS {
			bestTS = ts
			bestSess = cols[2]
		}
	}
	return bestSess
}

func (c *Client) collectTmuxEnvLines(targetArg string) []string {
	var lines []string
	if strings.HasPrefix(targetArg, "%") {
		lines = append(lines, strings.Split(c.Out("show-environment", "-t", targetArg), "\n")...)
	} else {
		sess := ""
		if targetArg != "" {
			if c.SessionExists(targetArg) {
				sess = targetArg
			} else {
				sess = c.ResolveTargetSession(targetArg)
			}
		} else {
			sess = c.CurrentIdeSession()
		}
		if sess == "" && os.Getenv("TMUX_PANE") == "" {
			sess = c.inferEnvSession()
		}
		if sess != "" && c.SessionExists(sess) {
			lines = append(lines, strings.Split(c.Out("show-environment", "-t", "="+sess), "\n")...)
		} else if pane := os.Getenv("TMUX_PANE"); pane != "" {
			lines = append(lines, strings.Split(c.Out("show-environment", "-t", pane), "\n")...)
		}
	}
	lines = append(lines, strings.Split(c.Out("show-environment", "-g"), "\n")...)
	return lines
}

// IsSSHSession returns true if the caller or target tmux session runs over SSH.
func (c *Client) IsSSHSession(targetArg string) bool {
	for _, v := range []string{"SSH_CONNECTION", "SSH_TTY", "SSH_CLIENT"} {
		if os.Getenv(v) != "" {
			return true
		}
	}
	hasTmuxEnv := os.Getenv("TMUX") != "" || os.Getenv("TMUX_TMPDIR") != "" || allowTmuxEnvFallback.Load()
	if hasTmuxEnv && constants.WhichExecutable("tmux") != "" {
		envLines := c.collectTmuxEnvLines(targetArg)
		seen := make(map[string]bool)
		for _, ln := range envLines {
			for _, v := range []string{"SSH_CONNECTION", "SSH_TTY", "SSH_CLIENT"} {
				if seen[v] {
					continue
				}
				if ln == "-"+v {
					seen[v] = true
					continue
				}
				pfx := v + "="
				if strings.HasPrefix(ln, pfx) {
					seen[v] = true
					if len(ln) > len(pfx) {
						return true
					}
				}
			}
		}
	}
	return false
}

func splitPad(s, sep string, n int) []string {
	parts := strings.Split(s, sep)
	for len(parts) < n {
		parts = append(parts, "")
	}
	return parts[:n]
}

func isDirPath(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func isFilePath(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
