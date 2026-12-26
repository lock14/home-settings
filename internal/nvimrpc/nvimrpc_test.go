package nvimrpc

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lock14/home-settings/internal/tmux"
)

func TestMsgPackCodecAndDepthGuard(t *testing.T) {
	for _, s := range []string{"", "hello", strings.Repeat("a", 40), strings.Repeat("b", 300)} {
		enc := EncodeStr(s)
		val, pos, err := Decode(enc, 0)
		if err != nil {
			t.Fatalf("Decode(%d chars) error: %v", len(s), err)
		}
		if val != s || pos != len(enc) {
			t.Fatalf("Decode mismatch: got (%v, %d), want (%q, %d)", val, pos, s, len(enc))
		}
	}

	// Test map + int64 + bool round-trip via encodeValue/Decode
	var encBuf bytes.Buffer
	encodeValue(&encBuf, []any{"a", int64(42), int64(-3), int64(1000), true, false, nil})
	encVal := encBuf.Bytes()
	decoded, pos, err := Decode(encVal, 0)
	if err != nil || pos != len(encVal) {
		t.Fatalf("Decode(encodeValue) err=%v pos=%d/%d", err, pos, len(encVal))
	}
	arr, ok := decoded.([]any)
	if !ok || len(arr) != 7 || arr[0] != "a" || arr[4] != true || arr[5] != false || arr[6] != nil {
		t.Fatalf("unexpected decoded slice: %#v", decoded)
	}
	if n, ok := asInt64(arr[1]); !ok || n != 42 {
		t.Fatalf("asInt64(42) = (%d, %v)", n, ok)
	}
	if n, ok := asInt64(arr[2]); !ok || n != -3 {
		t.Fatalf("asInt64(-3) = (%d, %v)", n, ok)
	}
	if n, ok := asInt64(arr[3]); !ok || n != 1000 {
		t.Fatalf("asInt64(1000) = (%d, %v)", n, ok)
	}
	// fixmap { "k": "v" } -> 0x81, "k", "v"
	mRaw := append(append([]byte{0x81}, EncodeStr("k")...), EncodeStr("v")...)
	mv, _, err := Decode(mRaw, 0)
	if err != nil {
		t.Fatalf("Decode(fixmap) error: %v", err)
	}
	if m, ok := mv.(map[string]any); !ok || m["k"] != "v" {
		t.Fatalf("Decode(fixmap) = %#v", mv)
	}

	deep := append(bytes.Repeat([]byte{0x91}, 40), 0xC0)
	if _, _, err := Decode(deep, 0); err == nil {
		t.Fatal("expected depth error for 40-deep nested array")
	}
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

func startFakeNvimServer(
	t *testing.T,
	handler func(req []any, conn net.Conn),
) string {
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
			if err != nil || n == 0 {
				_ = conn.Close()
				continue
			}
			v, _, err := Decode(buf[:n], 0)
			if err == nil {
				req, _ := v.([]any)
				handler(req, conn)
			}
			_ = conn.Close()
		}
	}()
	return sock
}

func TestUnixSocketNotificationBeforeSplitResponse(t *testing.T) {
	// P1-1 regression: notification + split response sharing first Read() chunk.
	sock := startFakeNvimServer(t, func(req []any, conn net.Conn) {
		msgID := byte(1)
		if len(req) >= 2 {
			if id, ok := asInt64(req[1]); ok {
				msgID = byte(id)
			}
		}
		notif := append([]byte{0x93, 0x02}, EncodeStr("redraw")...)
		notif = append(notif, 0x90)
		resp := append([]byte{0x94, 0x01, msgID, 0xC0}, EncodeStr("ok-after-notif")...)

		// Chunk 1 ends mid-way through resp so Decode(resp) returns errIncompleteMsgPack!
		chunk1 := append(notif, resp[:4]...)
		_, _ = conn.Write(chunk1)
		time.Sleep(10 * time.Millisecond)
		_, _ = conn.Write(resp[4:])
	})

	got, ok := RemoteExpr(sock, "1+1", time.Second)
	if !ok || got != "ok-after-notif" {
		t.Fatalf("RemoteExpr = (%q, %v), want (\"ok-after-notif\", true)", got, ok)
	}
}

func TestRPCWorksWithoutNvimInPathAndStructuredLua(t *testing.T) {
	// P1-3 & P2-1 regression: pure RPC must succeed even with empty PATH (no CLI nvim).
	t.Setenv("PATH", t.TempDir())
	t.Setenv("MISE_DATA_DIR", t.TempDir())
	t.Setenv("IDE_STRICT_PATH", "1")
	nvimCacheMu.Lock()
	nvimCache = make(map[string]string)
	nvimCacheMu.Unlock()

	var mu sync.Mutex
	var gotMethod string
	var gotArgs []any
	sock := startFakeNvimServer(t, func(req []any, conn net.Conn) {
		mu.Lock()
		if len(req) >= 4 {
			gotMethod, _ = req[2].(string)
			gotArgs, _ = req[3].([]any)
		}
		mu.Unlock()
		resp := append([]byte{0x94, 0x01, 0x01, 0xC0}, EncodeStr("1")...)
		_, _ = conn.Write(resp)
	})

	trickyDir := "/tmp/dir with 'single' \"double\" and \\backslash"
	out, ok := ExecLuaWithFallback(sock, "return 1", trickyDir, "ex|cmd")
	if !ok || out != "1" {
		t.Fatalf("ExecLuaWithFallback = (%q, %v), want (\"1\", true)", out, ok)
	}
	mu.Lock()
	m, a := gotMethod, gotArgs
	mu.Unlock()
	if m != "nvim_exec_lua" || len(a) != 2 {
		t.Fatalf("unexpected RPC method/args: %q %#v", m, a)
	}
	luaArgs, _ := a[1].([]any)
	if len(luaArgs) != 2 || luaArgs[0] != trickyDir || luaArgs[1] != "ex|cmd" {
		t.Fatalf("structured lua args corrupted: %#v", luaArgs)
	}

	sock2 := startFakeNvimServer(t, func(_ []any, conn net.Conn) {
		resp := []byte{0x94, 0x01, 0x01, 0xC0, 0x03}
		_, _ = conn.Write(resp)
	})
	if cnt := ModifiedBufCount(sock2); cnt != 3 {
		t.Fatalf("ModifiedBufCount = %d, want 3", cnt)
	}

	sock3 := startFakeNvimServer(t, func(_ []any, conn net.Conn) {
		resp := []byte{0x94, 0x01, 0x01, 0xC0, 0xC3}
		_, _ = conn.Write(resp)
	})
	if !SendWithFallback(sock3, "<Esc>") {
		t.Fatal("expected SendWithFallback to succeed over pure RPC without nvim binary")
	}
	if !RemoteSend(sock3, "<Esc>", time.Second) {
		t.Fatal("expected RemoteSend true")
	}
	if FormatEvalResult(true) != "1" || FormatEvalResult(false) != "0" || FormatEvalResult(nil) != "" {
		t.Fatal("FormatEvalResult mismatch")
	}
	if FormatEvalResult([]any{"a", int64(7)}) == "" {
		t.Fatal("FormatEvalResult(slice) mismatch")
	}
}

func TestHeadlessFallbackAndAICmdResolve(t *testing.T) {
	tmp := t.TempDir()
	fakeNvim := filepath.Join(tmp, "nvim")
	logFile := filepath.Join(tmp, "nvim-args.txt")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"" + logFile + "\"\nprintf 'fallback-ok\\n'\n"
	if err := os.WriteFile(fakeNvim, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tmp+":/usr/bin:/bin")
	t.Setenv("MISE_DATA_DIR", tmp)
	t.Setenv("IDE_STRICT_PATH", "0")
	nvimCacheMu.Lock()
	nvimCache = make(map[string]string)
	nvimCacheMu.Unlock()

	deadSock := filepath.Join(shortSockDir(t), "dead.sock")
	deadLn, err := net.Listen("unix", deadSock)
	if err != nil {
		t.Fatal(err)
	}
	deadLn.(*net.UnixListener).SetUnlinkOnClose(false)
	_ = deadLn.Close()
	got, ok := ExecLuaWithFallback(deadSock, "return ... ", `arg'with"quotes\and\slash`)
	if !ok || got != "fallback-ok" {
		t.Fatalf("ExecLuaWithFallback CLI fallback = (%q, %v)", got, ok)
	}
	argsRaw, err := os.ReadFile(logFile)
	if err != nil || !strings.Contains(string(argsRaw), "--remote-expr") {
		t.Fatalf("expected --remote-expr call in %q: %v", string(argsRaw), err)
	}
	tc := &tmux.Client{Runner: &fakeTmuxRunner{}}
	NotifySessionEditorImages(tc, "demo")
}

type fakeTmuxRunner struct {
	calls [][]string
	reply func(args []string) (string, int)
}

func (f *fakeTmuxRunner) Run(args ...string) (string, int) {
	f.calls = append(f.calls, append([]string(nil), args...))
	if f.reply != nil {
		return f.reply(args)
	}
	return "", 0
}

func TestNvimOpsRemoteFileAndSessionSocket(t *testing.T) {
	var mu sync.Mutex
	var methods []string
	sock := startFakeNvimServer(t, func(req []any, conn net.Conn) {
		if len(req) >= 3 {
			m, _ := req[2].(string)
			mu.Lock()
			methods = append(methods, m)
			mu.Unlock()
		}
		resp := append([]byte{0x94, 0x01, 0x01, 0xC0}, EncodeStr("1")...)
		_, _ = conn.Write(resp)
	})
	RemoteFile(sock, "/tmp/demo.md", "42", "/tmp")
	mu.Lock()
	gotMethods := append([]string(nil), methods...)
	mu.Unlock()
	if len(gotMethods) != 1 || gotMethods[0] != "nvim_exec_lua" {
		t.Fatalf("RemoteFile RPC methods = %v", gotMethods)
	}

	sock2 := startFakeNvimServer(t, func(_ []any, conn net.Conn) {
		resp := append([]byte{0x94, 0x01, 0x01, 0xC0}, EncodeStr("1")...)
		_, _ = conn.Write(resp)
	})
	RecoverAndChecktime(sock2, "/tmp/ws", "echo hi")

	sock3 := startFakeNvimServer(t, func(_ []any, conn net.Conn) {
		resp := []byte{0x94, 0x01, 0x01, 0xC0, 0x00}
		_, _ = conn.Write(resp)
	})
	tc := &tmux.Client{Runner: &fakeTmuxRunner{
		reply: func(args []string) (string, int) {
			s := strings.Join(args, " ")
			switch {
			case strings.Contains(s, "has-session"):
				return "", 0
			case strings.Contains(s, "list-sessions"):
				return "ws\n", 0
			case strings.Contains(s, "@ide_socket"):
				return sock3, 0
			}
			return "", 0
		},
	}}
	t.Setenv("IDE_SKIP_CHECKTIME", "0")
	if !RefreshSessionEditorOnAIDone(tc, "ws", "/tmp", sock3) {
		t.Fatal("expected RefreshSessionEditorOnAIDone true")
	}

	sock4 := startFakeNvimServer(t, func(_ []any, conn net.Conn) {
		resp := []byte{0x94, 0x01, 0x01, 0xC0, 0x00}
		_, _ = conn.Write(resp)
	})
	tc4 := &tmux.Client{Runner: &fakeTmuxRunner{
		reply: func(args []string) (string, int) {
			s := strings.Join(args, " ")
			switch {
			case strings.Contains(s, "has-session"):
				return "", 0
			case strings.Contains(s, "list-sessions"):
				return "ws\n", 0
			case strings.Contains(s, "@ide_socket"):
				return sock4, 0
			}
			return "", 0
		},
	}}
	RefreshTargetSessionImages(tc4, "ws")

	if !BindNvimServerSocket(sock4, sock4, "ws") {
		t.Fatal("expected live targetSock to return true")
	}
	if WaitForEditorSocket(tc4, "ws", sock4, time.Second) != sock4 {
		t.Fatal("expected WaitForEditorSocket to return live sock4")
	}
	if HealTargetSessionSocket(tc4, "ws") != 0 {
		t.Fatal("expected HealTargetSessionSocket 0")
	}

	tmp := t.TempDir()
	fakeNvim := filepath.Join(tmp, "nvim")
	_ = os.WriteFile(fakeNvim, []byte("#!/bin/sh\nexit 0\n"), 0o755)
	t.Setenv("PATH", tmp+":/usr/bin:/bin")
	t.Setenv("MISE_DATA_DIR", tmp)
	t.Setenv("IDE_STRICT_PATH", "0")
	nvimCacheMu.Lock()
	nvimCache = make(map[string]string)
	nvimCacheMu.Unlock()

	fr := &fakeTmuxRunner{}
	tc5 := &tmux.Client{Runner: fr}
	newSock := filepath.Join(tmp, "new-ed.sock")
	if !EnsureEditorNvimRunning(tc5, "%1", newSock, "README.md", "zsh", "0", "ws", "99999999") {
		t.Fatal("expected EnsureEditorNvimRunning to relaunch nvim on bare shell")
	}
	var sawSendKeys bool
	for _, c := range fr.calls {
		if len(c) > 0 && c[0] == "send-keys" {
			sawSendKeys = true
		}
	}
	if !sawSendKeys {
		t.Fatalf("expected send-keys launch call, got %v", fr.calls)
	}
}

func TestResolveNvimBinNumericSort(t *testing.T) {
	tmp := t.TempDir()
	shims := filepath.Join(tmp, "mise", "shims")
	v095 := filepath.Join(tmp, "mise", "installs", "neovim", "0.9.5", "bin")
	v011 := filepath.Join(tmp, "mise", "installs", "neovim", "0.11.0", "bin")
	for _, d := range []string{shims, v095, v011} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "nvim"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", shims+":/usr/bin:/bin")
	t.Setenv("MISE_DATA_DIR", filepath.Join(tmp, "mise"))
	t.Setenv("IDE_STRICT_PATH", "0")
	nvimCacheMu.Lock()
	nvimCache = make(map[string]string)
	nvimCacheMu.Unlock()

	got := ResolveNvimBin()
	want := filepath.Join(v011, "nvim")
	if got != want {
		t.Fatalf("ResolveNvimBin() = %q, want %q", got, want)
	}
}

func TestMsgPackOverflowAndSafeRemoteFileLua(t *testing.T) {
	// map32 with count = 0x40000000 must fail safely without 32-bit overflow panic.
	badMap := []byte{0xDF, 0x40, 0x00, 0x00, 0x00, 0x01, 0x02}
	if _, _, err := Decode(badMap, 0); err == nil {
		t.Fatal("expected error for oversized map32 header")
	}
	// ext32 with oversized length must fail safely without overflow.
	badExt := []byte{0xC9, 0x7F, 0xFF, 0xFF, 0xFF, 0x01}
	if _, _, err := Decode(badExt, 0); err == nil {
		t.Fatal("expected error for oversized ext32 header")
	}
	if !strings.Contains(remoteFileLua, `fp:find("[\r\n]")`) {
		t.Fatal("expected remoteFileLua to reject CR/LF in filenames before vim.cmd edit")
	}
}
