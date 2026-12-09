package links

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/nvimrpc"
	"github.com/lock14/home-settings/internal/tmux"
)

type fakeRunner struct {
	calls  [][]string
	inputs [][]byte
	fn     func(args ...string) (string, int)
}

func (f *fakeRunner) Run(args ...string) (string, int) {
	f.calls = append(f.calls, append([]string(nil), args...))
	if f.fn != nil {
		return f.fn(args...)
	}
	return "", 0
}

func (f *fakeRunner) RunWithInput(in []byte, args ...string) (string, int) {
	f.inputs = append(f.inputs, append([]byte(nil), in...))
	return f.Run(args...)
}

func shortSockDir(t *testing.T) string {
	t.Helper()
	base := "/tmp"
	if resolved, err := filepath.EvalSymlinks(base); err == nil && len(resolved) < 32 {
		base = resolved
	}
	dir, err := os.MkdirTemp(base, "hs-")
	if err != nil {
		return t.TempDir()
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func startFakeNvimSock(t *testing.T, onReq func(method string, args []any)) string {
	t.Helper()
	sock := filepath.Join(shortSockDir(t), "nvim.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	t.Cleanup(func() {
		_ = ln.Close()
		wg.Wait()
	})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			buf := make([]byte, 8192)
			n, err := conn.Read(buf)
			if err == nil && n > 0 {
				if v, _, derr := nvimrpc.Decode(buf[:n], 0); derr == nil {
					if req, ok := v.([]any); ok && len(req) >= 4 {
						m, _ := req[2].(string)
						a, _ := req[3].([]any)
						if onReq != nil {
							onReq(m, a)
						}
					}
				}
				resp := append([]byte{0x94, 0x01, 0x01, 0xC0}, nvimrpc.EncodeStr("1")...)
				_, _ = conn.Write(resp)
			}
			_ = conn.Close()
		}
	}()
	return sock
}

func TestParseFileTargetAndTokenWrappers(t *testing.T) {
	tmp := t.TempDir()
	sample := filepath.Join(tmp, "main.go")
	if err := os.WriteFile(sample, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	p, line := ParseFileTarget("file://localhost"+sample+"#L42-L50", tmp)
	if p != sample || line != "42" {
		t.Fatalf("got (%q, %q), want (%q, %q)", p, line, sample, "42")
	}

	p2, line2 := ParseFileTarget("main.go:19:4", tmp)
	if p2 != "main.go" || line2 != "19" {
		t.Fatalf("got (%q, %q), want (%q, %q)", p2, line2, "main.go", "19")
	}

	if got := StripTokenWrappers("(`src/app.go:12`),"); got != "src/app.go:12" {
		t.Fatalf("StripTokenWrappers got %q", got)
	}
	if got := StripTokenWrappers("//path/to/..."); got != "//path/to/..." {
		t.Fatalf("expected //path/to/... preserved, got %q", got)
	}

	if got := StripBracketedPasteEscapes("hi\x1b[200~injected\x1b[201~!"); got != "hiinjected!" {
		t.Fatalf("StripBracketedPasteEscapes got %q", got)
	}
}

func TestResolveWorkspaceFileScandirCapAndGit(t *testing.T) {
	t.Setenv("TMUX", "")
	t.Setenv("TMUX_PANE", "")
	tmp := t.TempDir()

	// Root (1) + 127 child dirs (sub_000..sub_126) = 128 visited dirs; sub_126 is within budget.
	dir128 := filepath.Join(tmp, "exact_128")
	for i := 0; i < 128; i++ {
		if err := os.MkdirAll(filepath.Join(dir128, fmt.Sprintf("sub_%03d", i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	leaf126 := filepath.Join(dir128, "sub_126", "exact128.txt")
	if err := os.WriteFile(leaf126, []byte("ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	leafBeyond := filepath.Join(dir128, "sub_127", "beyond128.txt")
	if err := os.WriteFile(leafBeyond, []byte("skip\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 129 child directories exceeds the per-directory cap and skips scanning even sub_000.
	dir129 := filepath.Join(tmp, "over_129")
	for i := 0; i < 129; i++ {
		if err := os.MkdirAll(filepath.Join(dir129, fmt.Sprintf("sub_%03d", i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	leaf129 := filepath.Join(dir129, "sub_000", "over129.txt")
	if err := os.WriteFile(leaf129, []byte("skip\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	tc := tmux.Default()
	if got := ResolveWorkspaceFile(tc, "exact128.txt", dir128, ""); got != leaf126 {
		t.Fatalf("exact_128 resolved %q, want %q", got, leaf126)
	}
	if got := ResolveWorkspaceFile(tc, "beyond128.txt", dir128, ""); got != "" {
		t.Fatalf("beyond128 resolved %q, want empty (128-dir total walk cap)", got)
	}
	if got := ResolveWorkspaceFile(tc, "over129.txt", dir129, ""); got != "" {
		t.Fatalf("over_129 resolved %q, want empty (capped at 128 entries)", got)
	}

	// git ls-files resolution
	gitRepo := filepath.Join(tmp, "gitrepo")
	if err := os.MkdirAll(filepath.Join(gitRepo, "deep", "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(gitRepo, "deep", "pkg", "unique_target.go")
	_ = os.WriteFile(target, []byte("package pkg\n"), 0o644)
	for _, args := range [][]string{{"init"}, {"add", "deep/pkg/unique_target.go"}} {
		c := exec.Command("git", append([]string{"-C", gitRepo}, args...)...)
		if err := c.Run(); err != nil {
			t.Skipf("git unavailable: %v", err)
		}
	}
	if got := ResolveWorkspaceFile(tc, "unique_target.go", gitRepo, ""); got != target {
		t.Fatalf("git ResolveWorkspaceFile = %q, want %q", got, target)
	}
}

func TestOpenIdeLinkAndMarkdownAnchorRPC(t *testing.T) {
	tmp := t.TempDir()
	doc := filepath.Join(tmp, "README.md")
	_ = os.WriteFile(doc, []byte("# Title\n\n## Quote 'A' \"B\"\n"), 0o644)

	var mu sync.Mutex
	var luaArgs [][]any
	sock := startFakeNvimSock(t, func(method string, args []any) {
		if method == "nvim_exec_lua" {
			mu.Lock()
			luaArgs = append(luaArgs, args)
			mu.Unlock()
		}
	})

	rules := filepath.Join(tmp, "links.sh")
	_ = os.WriteFile(rules, []byte("ide_resolve_link() {\n  echo \"file://"+doc+"#Quote-'A'-\\\"B\\\"\"\n}\n"), 0o600)
	t.Setenv("IDE_LINK_RULES", rules)
	t.Setenv("TMUX", "")
	t.Setenv("TMUX_PANE", "")

	fr := &fakeRunner{}
	fr.fn = func(args ...string) (string, int) {
		joined := strings.Join(args, " ")
		switch args[0] {
		case "has-session":
			return "", 0
		case "show-options":
			switch args[len(args)-1] {
			case "@ide_socket":
				return sock, 0
			case "@ide_editor_pane":
				return "%2", 0
			case "@ide_main_win":
				return "@1", 0
			case "@ide_workdir":
				return tmp, 0
			}
		case "display-message":
			if strings.Contains(joined, "#{pane_id}") {
				return "%2", 0
			}
			if strings.Contains(joined, "#{window_id}") {
				return "@1", 0
			}
			if strings.Contains(joined, "#{window_name}") {
				return "ide" + constants.TmuxSep + "ws", 0
			}
		case "capture-pane":
			return "Check https://example.com/\nvery-long-wrapped\n", 0
		}
		return "", 0
	}
	tc := &tmux.Client{Runner: fr}
	var stderr bytes.Buffer

	// P1-3 regression: private link resolving to markdown anchor with quotes sends structured RPC without breaking.
	if rc := OpenIdeLink(tc, "", "PRIV-123", tmp, "ws", &stderr); rc != 0 {
		t.Fatalf("OpenIdeLink(PRIV-123) = %d (%s)", rc, stderr.String())
	}
	mu.Lock()
	gotCalls := len(luaArgs)
	mu.Unlock()
	if gotCalls < 2 {
		t.Fatalf("expected >=2 nvim_exec_lua calls (RemoteFile + anchor), got %d", gotCalls)
	}

	// OpenIdeLink SSH HTTP URL
	t.Setenv("SSH_CONNECTION", "1.2.3.4 22 5.6.7.8 22")
	t.Setenv("TMUX", "/tmp/tmux-1000/default,1,0")
	if rc := OpenIdeLink(tc, "https://example.com/a/b", "link", tmp, "ws", &stderr); rc != 0 {
		t.Fatalf("OpenIdeLink(https) = %d", rc)
	}
}

func TestSendToAIAndNoFocusZoomPreservation(t *testing.T) {
	tmp := t.TempDir()
	srcFile := filepath.Join(tmp, "main.go")
	_ = os.WriteFile(srcFile, []byte("package main\n"), 0o644)

	t.Setenv("TMUX", "")
	t.Setenv("TMUX_PANE", "")
	fr := &fakeRunner{}
	fr.fn = func(args ...string) (string, int) {
		joined := strings.Join(args, " ")
		switch args[0] {
		case "has-session":
			return "", 0
		case "show-options":
			switch args[len(args)-1] {
			case "@ide_ai_pane":
				return "%1", 0
			case "@ide_editor_pane":
				return "%2", 0
			case "@ide_term_pane":
				return "%3", 0
			case "@ide_main_win":
				return "@1", 0
			case "@ide_workdir":
				return tmp, 0
			case "@ide_ai_w":
				return "32", 0
			}
		case "display-message":
			switch {
			case strings.Contains(joined, "#{pane_current_command}"):
				return "9999999" + constants.TmuxSep + "agy", 0
			case strings.Contains(joined, "#{window_zoomed_flag}"):
				if len(fr.calls) > 0 {
					for _, prev := range fr.calls {
						if len(prev) > 0 && prev[0] == "select-pane" {
							return "0", 0
						}
					}
				}
				return "1", 0
			case strings.Contains(joined, "#{session_name}"):
				return "%1" + constants.TmuxSep + "@9" + constants.TmuxSep + "ws", 0
			case strings.Contains(joined, "#{window_name}"):
				return "ide" + constants.TmuxSep + "ws", 0
			case strings.Contains(joined, "#{pane_id}"):
				for _, a := range args {
					if a == "%1" || a == "%2" || a == "%3" {
						return a, 0
					}
				}
				return "%2", 0
			case strings.Contains(joined, "#{window_id}"):
				return "@1", 0
			}
		case "list-panes":
			return "%2\teditor\n", 0
		}
		return "", 0
	}
	tc := &tmux.Client{Runner: fr}
	var stderr bytes.Buffer

	// Refusal when empty stdin -> 0, valid text -> 0, and zoom re-applied when unparking AI under --no-focus
	rc := SendToAI(tc, "stdin", "", true, false, "ws", strings.NewReader("hello\nworld"), &stderr)
	if rc != 0 {
		t.Fatalf("SendToAI(stdin, noFocus) = %d (%s)", rc, stderr.String())
	}
	var sawResizeZoom bool
	for _, c := range fr.calls {
		if len(c) >= 4 && c[0] == "resize-pane" && c[1] == "-Z" && c[3] == "%2" {
			sawResizeZoom = true
		}
	}
	if !sawResizeZoom {
		t.Fatalf("expected resize-pane -Z -t %%2 zoom restoration, calls=%v", fr.calls)
	}

	if rc := SendToAI(tc, "ref", srcFile+":1-2", true, false, "ws", nil, &stderr); rc != 0 {
		t.Fatalf("SendToAI(ref) = %d (%s)", rc, stderr.String())
	}
}
