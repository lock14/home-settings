package envpath

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCalibratePathAndMiseResolve(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	localBin := filepath.Join(home, ".local", "bin")
	miseShims := filepath.Join(tmp, "mise", "shims")
	v1 := filepath.Join(tmp, "mise", "installs", "fzf", "0.55.0", "bin")
	v2 := filepath.Join(tmp, "mise", "installs", "fzf", "0.60.2", "bin")
	for _, d := range []string{localBin, miseShims, v1, v2} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{miseShims, v1, v2} {
		if err := os.WriteFile(filepath.Join(d, "fzf"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("HOME", home)
	t.Setenv("MISE_DATA_DIR", filepath.Join(tmp, "mise"))
	t.Setenv("PATH", localBin+":"+localBin+"/:"+miseShims)
	t.Setenv("IDE_STRICT_PATH", "0")
	t.Setenv("IDE_FZF_BIN", "")

	CalibratePath()
	parts := strings.Split(os.Getenv("PATH"), string(os.PathListSeparator))
	seen := make(map[string]int)
	for _, p := range parts {
		seen[p]++
		if seen[p] > 1 {
			t.Fatalf("CalibratePath produced duplicate PATH entry %q in %v", p, parts)
		}
	}

	gotFzf := ResolveMiseToolBin("fzf", "", "IDE_FZF_BIN")
	if gotFzf != filepath.Join(v2, "fzf") {
		t.Fatalf("ResolveMiseToolBin(fzf) = %q, want %q", gotFzf, filepath.Join(v2, "fzf"))
	}

	override := filepath.Join(tmp, "custom-fzf")
	if err := os.WriteFile(override, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("IDE_FZF_BIN", override)
	if got := ResolveMiseToolBin("fzf", "", "IDE_FZF_BIN"); got != override {
		t.Fatalf("ResolveMiseToolBin override = %q, want %q", got, override)
	}

	t.Setenv("HOME", "")
	t.Setenv("PATH", "/usr/bin:/bin:/usr/bin")
	CalibratePath()
	for _, p := range strings.Split(os.Getenv("PATH"), string(os.PathListSeparator)) {
		if p == "/.local/bin" || strings.HasPrefix(p, "/.") {
			t.Fatalf("CalibratePath with empty HOME emitted bogus %q", p)
		}
	}
}

func TestCurrentUID(t *testing.T) {
	uid, ok := CurrentUID()
	if !ok {
		t.Fatal("expected CurrentUID to succeed on this platform")
	}
	if int(uid) != os.Getuid() {
		t.Fatalf("CurrentUID() = %d, want %d", uid, os.Getuid())
	}
}

func TestPathsAndSockets(t *testing.T) {
	tmp := t.TempDir()
	f := filepath.Join(tmp, "exec.sh")
	if err := os.WriteFile(f, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !IsDir(tmp) || IsDir(f) || !IsFile(f) || IsFile(tmp) || !IsExecFile(f) {
		t.Fatal("IsDir/IsFile/IsExecFile assertion failed")
	}
	t.Setenv("HOME", tmp)
	if got := ExpandUser("~/sub"); got != filepath.Join(tmp, "sub") {
		t.Fatalf("ExpandUser = %q", got)
	}
	if got := ShortenHome(filepath.Join(tmp, "sub")); got != "~/sub" {
		t.Fatalf("ShortenHome = %q", got)
	}
	if SafeGetwd() == "" {
		t.Fatal("SafeGetwd returned empty")
	}
	t.Setenv("XDG_RUNTIME_DIR", "")
	rt := PrivateRuntimeDir()
	if rt == "" || !IsDir(rt) {
		t.Fatalf("PrivateRuntimeDir() = %q, expected existing dir", rt)
	}
	sock := DefaultSessionSocketPath("test-sess")
	if !strings.HasPrefix(sock, rt) {
		t.Fatalf("DefaultSessionSocketPath = %q, expected prefix %q", sock, rt)
	}
	if IsOwnedSocketPath(filepath.Join(t.TempDir(), "missing.sock")) {
		t.Fatal("expected missing socket to return false")
	}
	sockBase := "/tmp"
	if resolved, err := filepath.EvalSymlinks(sockBase); err == nil && len(resolved) < 32 {
		sockBase = resolved
	}
	sockDir, err := os.MkdirTemp(sockBase, "hs-")
	if err != nil {
		sockDir = tmp
	} else {
		defer func() { _ = os.RemoveAll(sockDir) }()
	}
	sockPath := filepath.Join(sockDir, "s.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	if !IsSocketPath(sockPath) || !IsLiveSocket(sockPath) {
		t.Fatal("expected IsSocketPath and IsLiveSocket to report true")
	}
	_ = ln.Close()
	if IsLiveSocket(sockPath) {
		t.Fatal("expected closed socket to fail IsLiveSocket")
	}
}
