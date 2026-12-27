package nvimrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/envpath"
	"github.com/lock14/home-settings/internal/proc"
	"github.com/lock14/home-settings/internal/shellutil"
	"github.com/lock14/home-settings/internal/tmux"
)

var (
	nvimCacheMu sync.Mutex
	nvimCache   = map[string]string{}
)

func isMiseShimPath(binPath string) bool {
	if binPath == "" {
		return false
	}
	if strings.Contains(filepath.ToSlash(binPath), "/mise/shims/") {
		return true
	}
	if rp, err := filepath.EvalSymlinks(binPath); err == nil {
		return filepath.Base(rp) == "mise"
	}
	return false
}

// ResolveNvimBin locates Neovim bypassing Mise shim overhead when possible.
func ResolveNvimBin() string {
	cand := envpath.ResolveMiseToolBin("nvim", "neovim", "")
	if cand != "" && !isMiseShimPath(cand) {
		return cand
	}
	key := os.Getenv("PATH") + "\x00" + os.Getenv("MISE_DATA_DIR")
	nvimCacheMu.Lock()
	if cached, ok := nvimCache[key]; ok {
		nvimCacheMu.Unlock()
		return cached
	}
	nvimCacheMu.Unlock()

	if envpath.WhichExecutable("mise") != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "mise", "which", "nvim")
		env := os.Environ()
		if cand != "" && os.Getenv("MISE_DATA_DIR") == "" {
			if abs, err := filepath.Abs(cand); err == nil {
				miseRoot := filepath.Dir(filepath.Dir(abs))
				if st, err := os.Stat(miseRoot); err == nil && st.IsDir() {
					env = append(env, "MISE_DATA_DIR="+miseRoot)
				}
			}
		}
		cmd.Env = env
		var out bytes.Buffer
		cmd.Stdout = &out
		if cmd.Run() == nil {
			p := strings.TrimSpace(out.String())
			if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
				nvimCacheMu.Lock()
				nvimCache[key] = p
				nvimCacheMu.Unlock()
				return p
			}
		}
	}
	nvimCacheMu.Lock()
	nvimCache[key] = cand
	nvimCacheMu.Unlock()
	return cand
}

func nvimRPCEnv() []string {
	env := os.Environ()
	if os.Getenv("NVIM_LOG_FILE") == "" {
		env = append(env, "NVIM_LOG_FILE=/dev/null")
	}
	return env
}

func runNvimHeadlessExpr(nvimBin, sock, expr string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, nvimBin, "--headless", "--server", sock, "--remote-expr", expr)
	cmd.Env = nvimRPCEnv()
	var out bytes.Buffer
	cmd.Stdout = &out
	if cmd.Run() == nil {
		return strings.TrimSpace(out.String()), true
	}
	return "", false
}

func marshalJSONNoEscape(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimRight(buf.String(), "\n")
}

// EvalWithFallback evaluates expr via AF_UNIX MsgPack-RPC with headless nvim CLI fallback.
func EvalWithFallback(sock, expr string) string {
	if sock == "" || !envpath.IsSocketPath(sock) {
		return ""
	}
	status, res := Call(sock, "nvim_eval", []string{expr}, 5*time.Second)
	if status == StatusOK {
		return FormatEvalResult(res)
	}
	if status == StatusRPCErr {
		return ""
	}
	nvimBin := ResolveNvimBin()
	if nvimBin == "" {
		return ""
	}
	out, _ := runNvimHeadlessExpr(nvimBin, sock, expr)
	return out
}

// ExecLuaWithFallback executes a Lua chunk with structured args via nvim_exec_lua RPC (with CLI fallback).
func ExecLuaWithFallback(sock, code string, args ...any) (string, bool) {
	if sock == "" || !envpath.IsSocketPath(sock) {
		return "", false
	}
	if args == nil {
		args = []any{}
	}
	status, res := CallAny(sock, "nvim_exec_lua", []any{code, args}, 5*time.Second)
	if status == StatusOK {
		return FormatEvalResult(res), true
	}
	if status == StatusRPCErr {
		return "", false
	}
	nvimBin := ResolveNvimBin()
	if nvimBin == "" {
		return "", false
	}
	payload := append([]any{code}, args...)
	jsonLit := strings.ReplaceAll(marshalJSONNoEscape(payload), "'", "''")
	expr := `luaeval("(function() local fn=assert(loadstring(_A[1])); return fn(unpack(_A,2)) end)()", json_decode('` +
		jsonLit + `'))`
	return runNvimHeadlessExpr(nvimBin, sock, expr)
}

// SendWithFallback sends keys via AF_UNIX MsgPack-RPC with headless nvim CLI fallback.
func SendWithFallback(sock, keys string) bool {
	if sock == "" || !envpath.IsSocketPath(sock) {
		return false
	}
	status, _ := Call(sock, "nvim_input", []string{keys}, 5*time.Second)
	if status == StatusOK {
		return true
	}
	if status == StatusRPCErr {
		return false
	}
	nvimBin := ResolveNvimBin()
	if nvimBin == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, nvimBin, "--headless", "--server", sock, "--remote-send", keys)
	cmd.Env = nvimRPCEnv()
	return cmd.Run() == nil
}

const recoverCWDLuaFn = `local function hs_recover_cwd(fb)
  local u = vim.uv or vim.loop
  if not u then return end
  local function rec()
    local cands = {
      vim.env.PWD or "", vim.env.IDE_WORKDIR or "",
      vim.env.IDE_INITIAL_ROOT or "", fb or "", vim.env.HOME or "",
    }
    for _, c in ipairs(cands) do
      if c and c ~= "" and vim.fn.isdirectory(c) == 1 then
        local d, s = u.fs_stat("."), u.fs_stat(c)
        local no_local = vim.fn.haslocaldir() == 0 and vim.fn.haslocaldir(-1, 0) == 0
        if not u.cwd() or not d or d.nlink == 0 or (no_local and s and (d.dev ~= s.dev or d.ino ~= s.ino)) then
          pcall(vim.fn.chdir, c)
          vim.env.PWD = c
        end
        return c
      end
    end
    return nil
  end
  rec()
  if vim.fs and type(vim.fs.abspath) == "function" and not vim.fs._hs_abspath_wrapped then
    local orig = vim.fs.abspath
    vim.fs._hs_abspath_wrapped = true
    vim.fs.abspath = function(p)
      if not u.cwd() then rec() end
      local ok, r = pcall(orig, p)
      if ok then return r end
      local f = rec() or vim.env.HOME or "/"
      if type(p) == "string" then
        if p:sub(1, 1) == "~" then p = vim.fs.normalize(p) end
        if p:sub(1, 1) == "/" then return vim.fs.normalize(p) end
        return vim.fs.normalize(f:gsub("/+$", "") .. "/" .. p)
      end
      return orig(p)
    end
  end
end`

const recoverChecktimeLua = recoverCWDLuaFn + `
local fb, extra = ...
hs_recover_cwd(fb)
vim.cmd("silent! checktime")
if type(extra) == "string" and extra ~= "" then
  pcall(vim.cmd, extra)
end
return 1`

// RecoverAndChecktime heals stale Neovim server cwd over RPC and triggers checktime.
func RecoverAndChecktime(sock, fallbackDir, extraEx string) {
	ExecLuaWithFallback(sock, recoverChecktimeLua, fallbackDir, extraEx)
}

const refreshImagesExpr = `luaeval("(_G.refresh_home_settings_images and _G.refresh_home_settings_images()) or 0")`

const aiDoneLua = recoverCWDLuaFn + `
local fb = ...
if type(_G.hs_on_ai_done) == "function" then
  return _G.hs_on_ai_done()
end
hs_recover_cwd(fb)
vim.cmd("silent! checktime")
return 0`

// RefreshSessionEditorOnAIDone refreshes Editor buffers and explorer when an AI turn completes.
func RefreshSessionEditorOnAIDone(tc *tmux.Client, sess, workdir, sock string) bool {
	if os.Getenv("IDE_SKIP_CHECKTIME") == "1" {
		return false
	}
	effSock := sock
	if effSock == "" && sess != "" && tc != nil {
		effSock = tc.GetIdeVar(sess, "@ide_socket", "NVIM_IDE_SOCKET")
	}
	if effSock == "" || !envpath.IsLiveSocket(effSock) {
		return false
	}
	status, _ := CallAny(effSock, "nvim_exec_lua", []any{aiDoneLua, []any{workdir}}, 500*time.Millisecond)
	return status == StatusOK
}

// RefreshTargetSessionImages triggers capability-gated refresh_home_settings_images().
func RefreshTargetSessionImages(tc *tmux.Client, targetArg string) int {
	sess := tc.ResolveTargetSession(targetArg)
	if sess == "" || !tc.SessionExists(sess) {
		return 0
	}
	rawSock := tc.GetIdeVar(sess, "@ide_socket", "NVIM_IDE_SOCKET")
	if rawSock == "" {
		return 0
	}
	sock := EnsureSessionEditorSocket(tc, sess, rawSock, "")
	if sock == "" || !envpath.IsLiveSocket(sock) {
		return 0
	}
	status, _ := Call(sock, "nvim_eval", []string{refreshImagesExpr}, 3*time.Second)
	if status == StatusConnErr {
		EvalWithFallback(sock, refreshImagesExpr)
	}
	return 0
}

const remoteFileLua = recoverCWDLuaFn + `
local fp, line_n, fb = ...
hs_recover_cwd(fb)
if package.loaded["mini.files"] then
  pcall(function() require("mini.files").close() end)
end
if vim.bo.filetype == "netrw" and vim.fn.winnr("$") > 1 then
  vim.cmd("wincmd p")
end
vim.cmd("stopinsert")
vim.cmd("silent! normal! m'")
if vim.fn.fnamemodify(vim.api.nvim_buf_get_name(0), ":p") ~= vim.fn.fnamemodify(fp, ":p") then
  if type(fp) == "string" and not fp:find("[\r\n]") then
    vim.cmd("keepjumps silent! edit " .. vim.fn.fnameescape(fp))
  end
end
if type(line_n) == "number" and line_n > 0 then
  vim.cmd(string.format("keepjumps silent! call cursor(%d, 1) | silent! normal! zz", line_n))
end
return 1`

// RemoteFile opens filepath (at optional line) in Neovim over RPC, recording a single m' jump mark.
func RemoteFile(sock, filePath, line, fallbackDir string) {
	fbDir := fallbackDir
	if fbDir == "" && strings.HasPrefix(filePath, "/") {
		cand := filepath.Dir(filePath)
		if envpath.IsDir(cand) {
			fbDir = cand
		}
	}
	lineNum := 0
	if n, err := strconv.Atoi(line); err == nil && n > 0 {
		lineNum = n
	}
	ExecLuaWithFallback(sock, remoteFileLua, filePath, lineNum, fbDir)
}

// ModifiedBufCount returns the count of non-empty modified file buffers open on sock.
func ModifiedBufCount(sock string) int {
	if sock == "" || !envpath.IsSocketPath(sock) {
		return 0
	}
	modExpr := `len(filter(getbufinfo({"bufmodified": 1}), ` +
		`"getbufvar(v:val.bufnr, \"&buftype\") ==# \"\" && ` +
		`(!empty(v:val.name) || join(getbufline(v:val.bufnr, 1, \"$\"), \"\") !~# \"^\\\\s*$\")"))`
	raw := EvalWithFallback(sock, modExpr)
	var digits strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	if digits.Len() == 0 {
		return 0
	}
	n, _ := strconv.Atoi(digits.String())
	return n
}

// SendEditorLaunchKeys sends leading-space nvim --listen <sock> (or vim fallback) to paneID.
func SendEditorLaunchKeys(tc *tmux.Client, paneID, sock, initialFile string) {
	nvimBin := ResolveNvimBin()
	if nvimBin != "" {
		if sock != "" {
			if parent := filepath.Dir(sock); parent != "" {
				_ = os.MkdirAll(parent, 0o700)
			}
			if envpath.IsSocketPath(sock) && !envpath.IsLiveSocket(sock) {
				_ = os.Remove(sock)
			}
		}
		tc.Runner.Run("set-option", "-p", "-t", paneID, "@ide_nvim_launch_ts", strconv.FormatInt(time.Now().Unix(), 10))
		pathNvim := envpath.WhichExecutable("nvim")
		useBare := filepath.Base(nvimBin) == "nvim" && !strings.Contains(nvimBin, "/mise/") && nvimBin == pathNvim
		cmdName := shellutil.ShellQuote(nvimBin)
		if useBare {
			cmdName = "nvim"
		}
		launchCmd := " " + cmdName + " --listen " + shellutil.ShellQuote(sock)
		if initialFile != "" {
			launchCmd += " " + shellutil.ShellQuote(initialFile)
		}
		tc.Runner.Run("send-keys", "-t", paneID, launchCmd, "C-m")
	} else if envpath.WhichExecutable("vim") != "" {
		tc.Runner.Run("set-option", "-p", "-t", paneID, "@ide_nvim_launch_ts", strconv.FormatInt(time.Now().Unix(), 10))
		tc.Runner.Run("send-keys", "-t", paneID, " vim", "C-m")
	}
}

const bindServerLua = `local s, n = ...
if (vim.env.NVIM or "") ~= "" then return "0" end
if #vim.api.nvim_list_uis() == 0 then
  local argv = vim.v.argv or {}
  for _, a in ipairs(argv) do
    if a == "--headless" or a == "-es" or a == "-Es" or a == "-e" or a == "-E" then return "0" end
  end
  vim.wait(400, function() return #vim.api.nvim_list_uis() > 0 end, 15)
  if #vim.api.nvim_list_uis() == 0 then return "0" end
end
local u = vim.uv or vim.loop
for _, srv in ipairs(vim.fn.serverlist()) do
  if srv == s then
    if u and u.fs_stat(s) then
      vim.env.NVIM_IDE_SOCKET = s
      if n ~= "" then vim.env.IDE_SESSION = n end
      return "1"
    end
    pcall(vim.fn.serverstop, s)
    break
  end
end
local ok, res = pcall(vim.fn.serverstart, s)
if ok and res == s then
  vim.env.NVIM_IDE_SOCKET = s
  if n ~= "" then vim.env.IDE_SESSION = n end
  return "1"
end
return "0"`

// BindNvimServerSocket binds targetSock onto the running Neovim server at candSock via serverstart().
func BindNvimServerSocket(candSock, targetSock, sess string) bool {
	if candSock == "" || targetSock == "" {
		return false
	}
	if envpath.IsLiveSocket(targetSock) {
		return true
	}
	if parent := filepath.Dir(targetSock); parent != "" {
		if err := os.MkdirAll(parent, 0o700); err != nil {
			return false
		}
	}
	if envpath.IsSocketPath(targetSock) {
		_ = os.Remove(targetSock)
	}
	out, ok := ExecLuaWithFallback(candSock, bindServerLua, targetSock, sess)
	return ok && out == "1" && envpath.IsLiveSocket(targetSock)
}

// HealEditorNvimSocket ensures @ide_socket is bound if Neovim is already running in editorPane.
func HealEditorNvimSocket(tc *tmux.Client, editorPane, sock, sess, panePIDHint string) bool {
	if sock == "" {
		return false
	}
	if envpath.IsLiveSocket(sock) {
		return true
	}
	if editorPane == "" {
		return false
	}
	panePID := strings.TrimSpace(panePIDHint)
	if panePID == "" {
		panePID = strings.TrimSpace(tc.Out("display-message", "-p", "-t", editorPane, "#{pane_pid}"))
	}
	if panePID == "" {
		return false
	}
	for _, cand := range proc.DiscoverPaneNvimSockets(panePID, sock) {
		if BindNvimServerSocket(cand, sock, sess) {
			if sess != "" {
				tc.SetIdeVar(sess, "@ide_socket", "NVIM_IDE_SOCKET", sock)
			}
			return true
		}
	}
	return false
}

// EnsureSessionEditorSocket returns sess's @ide_socket, self-healing it over RPC if Editor Neovim is running.
func EnsureSessionEditorSocket(tc *tmux.Client, sess, sock, editorPane string) string {
	if sess == "" {
		return sock
	}
	if sock == "" {
		sock = tc.GetIdeVar(sess, "@ide_socket", "NVIM_IDE_SOCKET")
	}
	if sock == "" {
		sock = envpath.DefaultSessionSocketPath(sess)
	}
	if envpath.IsLiveSocket(sock) {
		return sock
	}
	edPane := editorPane
	if edPane == "" {
		edPane = tc.ResolveRolePane(sess, "editor", "@ide_editor_pane", "NVIM_IDE_PANE")
	}
	if edPane != "" {
		HealEditorNvimSocket(tc, edPane, sock, sess, "")
	}
	return sock
}

// HealTargetSessionSocket heals @ide_socket for targetArg without changing focus.
func HealTargetSessionSocket(tc *tmux.Client, targetArg string) int {
	sess := tc.ResolveTargetSession(targetArg)
	if sess == "" || !tc.SessionExists(sess) {
		return 1
	}
	sock := EnsureSessionEditorSocket(tc, sess, "", "")
	if sock != "" && envpath.IsLiveSocket(sock) {
		return 0
	}
	return 1
}

// WaitForEditorSocket returns sess's live @ide_socket, awaiting freshly launched nvim --listen.
func WaitForEditorSocket(tc *tmux.Client, sess, sock string, timeout time.Duration) string {
	if sock != "" && envpath.IsLiveSocket(sock) {
		return sock
	}
	if sess == "" {
		return sock
	}
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	edPane := tc.ResolveRolePane(sess, "editor", "@ide_editor_pane", "NVIM_IDE_PANE")
	sock = EnsureSessionEditorSocket(tc, sess, sock, edPane)
	if sock != "" && envpath.IsLiveSocket(sock) {
		return sock
	}
	if edPane == "" || sock == "" {
		return sock
	}
	launchTS := strings.TrimSpace(tc.Out("display-message", "-p", "-t", edPane, "#{@ide_nvim_launch_ts}"))
	if ts, err := strconv.ParseInt(launchTS, 10, 64); err != nil || (time.Now().Unix()-ts) >= 5 {
		return sock
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		time.Sleep(25 * time.Millisecond)
		if envpath.IsLiveSocket(sock) {
			return sock
		}
	}
	return EnsureSessionEditorSocket(tc, sess, sock, edPane)
}

// NotifySessionEditorImages triggers capability-gated refresh_home_settings_images asynchronously.
func NotifySessionEditorImages(tc *tmux.Client, sess string) {
	if tc == nil {
		return
	}
	rawSock := tc.GetIdeVar(sess, "@ide_socket", "NVIM_IDE_SOCKET")
	sock := rawSock
	if sock == "" && sess != "" {
		sock = envpath.DefaultSessionSocketPath(sess)
	}
	nvimBin := ResolveNvimBin()
	if sock == "" || nvimBin == "" {
		return
	}
	targetSrv := ""
	expr := "luaeval('(_G.refresh_home_settings_images and _G.refresh_home_settings_images()) or 0')"
	if envpath.IsLiveSocket(sock) {
		targetSrv = sock
	} else {
		edPane := tc.ResolveRolePane(sess, "editor", "@ide_editor_pane", "NVIM_IDE_PANE")
		if edPane != "" {
			edPID := tc.Out("display-message", "-p", "-t", edPane, "#{pane_pid}")
			cands := proc.DiscoverPaneNvimSockets(edPID, sock)
			if len(cands) > 0 {
				if parent := filepath.Dir(sock); parent != "" {
					_ = os.MkdirAll(parent, 0o700)
				}
				targetSrv = cands[0]
				luaEsc := strings.NewReplacer(`\`, `\\`, `'`, `\'`, "\n", "", "\r", "")
				escS := luaEsc.Replace(sock)
				escN := luaEsc.Replace(sess)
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
					tc.SetIdeVar(sess, "@ide_socket", "NVIM_IDE_SOCKET", sock)
				}
			}
		}
	}
	if targetSrv == "" {
		return
	}
	cmd := []string{nvimBin, "--headless", "--server", targetSrv, "--remote-expr", expr}
	if tBin := envpath.WhichExecutable("timeout"); tBin != "" {
		cmd = append([]string{tBin, "3"}, cmd...)
	}
	tmux.SpawnDetached(cmd, nvimRPCEnv())
}

// EnsureEditorNvimRunning heals @ide_socket on a running Editor Neovim, or relaunches if exited to a shell.
func EnsureEditorNvimRunning(
	tc *tmux.Client,
	editorPane, sock, initialFile, cachedCmd, cachedLaunchTS, sess, panePIDHint string,
) bool {
	if editorPane == "" || sock == "" || envpath.IsLiveSocket(sock) || ResolveNvimBin() == "" {
		return false
	}
	var cmd, launchTS, panePID string
	if cachedCmd != "" || cachedLaunchTS != "" {
		cmd = strings.TrimSpace(cachedCmd)
		launchTS = strings.TrimSpace(cachedLaunchTS)
		panePID = strings.TrimSpace(panePIDHint)
		if panePID == "" {
			panePID = strings.TrimSpace(tc.Out("display-message", "-p", "-t", editorPane, "#{pane_pid}"))
		}
	} else {
		fmtStr := strings.Join(
			[]string{"#{pane_current_command}", "#{@ide_nvim_launch_ts}", "#{pane_pid}"},
			constants.TmuxSep,
		)
		info := tc.Out("display-message", "-p", "-t", editorPane, fmtStr)
		parts := strings.Split(info, constants.TmuxSep)
		for len(parts) < 3 {
			parts = append(parts, "")
		}
		cmd, launchTS, panePID = strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2])
	}
	if panePID != "" && HealEditorNvimSocket(tc, editorPane, sock, sess, panePID) {
		return false
	}
	if cmd == "" || !proc.IsBareShellCmd(cmd) {
		return false
	}
	if ts, err := strconv.ParseInt(launchTS, 10, 64); err == nil && (time.Now().Unix()-ts) < 5 {
		return false
	}
	if envpath.IsOwnedSocketPath(sock) {
		_ = os.Remove(sock)
	}
	SendEditorLaunchKeys(tc, editorPane, sock, initialFile)
	return true
}
