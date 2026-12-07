package nvimrpc

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

	deep := append(bytes.Repeat([]byte{0x91}, 40), 0xC0)
	if _, _, err := Decode(deep, 0); err == nil {
		t.Fatal("expected depth error for 40-deep nested array")
	}
}

func TestUnixSocketRoundTrip(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "nvim.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()

	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		buf := make([]byte, 256)
		n, err := conn.Read(buf)
		if err != nil || n == 0 {
			return
		}
		// Send response [1 (response), 1 (msgid), nil (err), "pong"] split across 2 writes
		resp := append([]byte{0x94, 0x01, 0x01, 0xC0}, EncodeStr("pong")...)
		_, _ = conn.Write(resp[:3])
		time.Sleep(5 * time.Millisecond)
		_, _ = conn.Write(resp[3:])
	}()

	got, ok := RemoteExpr(sock, "1+1", time.Second)
	<-done
	if !ok || got != "pong" {
		t.Fatalf("RemoteExpr = (%q, %v), want (\"pong\", true)", got, ok)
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
