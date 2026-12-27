package proc

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeMockProcEntry(
	t *testing.T,
	procRoot string,
	pid, ppid int,
	state, comm string,
	children []int,
	cmdline, env []byte,
) {
	t.Helper()
	pdir := filepath.Join(procRoot, fmt.Sprintf("%d", pid))
	tdir := filepath.Join(pdir, "task", fmt.Sprintf("%d", pid))
	if err := os.MkdirAll(tdir, 0o755); err != nil {
		t.Fatal(err)
	}
	statLine := fmt.Sprintf("%d (%s) %s %d 1 1 0 -1 0 0 0 0 0 0 0 20 0 1 0 1 1 1\n", pid, comm, state, ppid)
	if err := os.WriteFile(filepath.Join(pdir, "stat"), []byte(statLine), 0o600); err != nil {
		t.Fatal(err)
	}
	var ch strings.Builder
	for i, c := range children {
		if i > 0 {
			ch.WriteByte(' ')
		}
		fmt.Fprintf(&ch, "%d", c)
	}
	if err := os.WriteFile(filepath.Join(tdir, "children"), []byte(ch.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if cmdline != nil {
		if err := os.WriteFile(filepath.Join(pdir, "cmdline"), cmdline, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if env != nil {
		if err := os.WriteFile(filepath.Join(pdir, "environ"), env, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestIsBareShellCmdAndChildDetection(t *testing.T) {
	for _, sh := range []string{"zsh", "-bash", "/bin/sh", "fish", ""} {
		if !IsBareShellCmd(sh) {
			t.Fatalf("expected %q to be bare shell", sh)
		}
	}
	for _, bin := range []string{"agy", "claude", "nvim", "/usr/bin/python3"} {
		if IsBareShellCmd(bin) {
			t.Fatalf("expected %q NOT to be bare shell", bin)
		}
	}

	cmd := exec.Command("sleep", "5")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}()

	myPID := os.Getpid()
	res := PIDsWithChildren(map[int]bool{myPID: true})
	if !res[myPID] {
		t.Fatalf("expected PID %d to report active child %d", myPID, cmd.Process.Pid)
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

func TestMockProcChildrenAndDiscoverPaneNvimSockets(t *testing.T) {
	tmp := t.TempDir()
	sockDir := shortSockDir(t)
	procRoot := filepath.Join(tmp, "proc")
	sockHint := filepath.Join(sockDir, "nvim-ide-ws.sock")
	sockCmd := filepath.Join(sockDir, "nvim-cmd.sock")
	sockEnv := filepath.Join(sockDir, "nvim-from-env.sock")
	sockNested := filepath.Join(sockDir, "nvim-nested.sock")
	sockDead := filepath.Join(sockDir, "nvim-dead.sock")

	for _, sp := range []string{sockHint, sockCmd, sockEnv, sockNested} {
		ln, err := net.Listen("unix", sp)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = ln.Close() }()
	}

	// Process tree:
	//   100 (zsh, S) -> 200 (nvim --listen sockCmd), 300 (sh -> 301 nvim sockEnv), 400 (nvim stopped T)
	//   200 (nvim) -> 202 (sh) -> 203 (nested nvim --listen sockNested, must be ignored)
	writeMockProcEntry(t, procRoot, 100, 1, "S", "zsh", []int{200, 300, 400}, []byte("zsh\x00"), nil)
	writeMockProcEntry(t, procRoot, 200, 100, "S", "nvim", []int{202},
		[]byte("nvim\x00--listen\x00"+sockCmd+"\x00"), nil)
	writeMockProcEntry(t, procRoot, 202, 200, "S", "sh", []int{203}, []byte("sh\x00"), nil)
	writeMockProcEntry(t, procRoot, 203, 202, "S", "nvim", nil,
		[]byte("nvim\x00--listen\x00"+sockNested+"\x00"), nil)
	writeMockProcEntry(t, procRoot, 300, 100, "S", "sh", []int{301}, []byte("sh\x00"), nil)
	writeMockProcEntry(t, procRoot, 301, 300, "S", "nvim", nil,
		[]byte("nvim\x00main.go\x00"), []byte("FOO=1\x00NVIM_LISTEN_ADDRESS="+sockEnv+"\x00"))
	writeMockProcEntry(t, procRoot, 400, 100, "T", "nvim", nil,
		[]byte("nvim\x00--listen\x00"+sockDead+"\x00"), nil)
	// Pane 500 has child 501, pane 600 has empty children
	writeMockProcEntry(t, procRoot, 500, 1, "S", "zsh", []int{501}, []byte("zsh\x00"), nil)
	writeMockProcEntry(t, procRoot, 501, 500, "T", "sleep", nil, nil, nil)
	writeMockProcEntry(t, procRoot, 600, 1, "S", "zsh", nil, []byte("zsh\x00"), nil)

	netUnix := filepath.Join(tmp, "net_unix")
	netUnixBody := "Num       RefCount Protocol Flags    Type St Inode Path\n" +
		"00000000: 00000002 00000000 00010000 0001 01 123 " + sockEnv + "\n"
	if err := os.WriteFile(netUnix, []byte(netUnixBody), 0o600); err != nil {
		t.Fatal(err)
	}

	alive := pidsWithChildrenIn(procRoot, map[int]bool{100: true, 600: true, 999: true})
	if !alive[100] || alive[600] || alive[999] {
		t.Fatalf("pidsWithChildrenIn unexpected: %+v", alive)
	}
	// Exercise /proc/stat fallback branch when task/<tid>/children is absent
	statProc := filepath.Join(tmp, "proc_stat")
	if err := os.MkdirAll(filepath.Join(statProc, "700"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(statProc, "701"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(statProc, "stat"), []byte("cpu  1 2 3\n"), 0o600)
	_ = os.WriteFile(filepath.Join(statProc, "700", "stat"), []byte("700 (zsh) S 1 1 1\n"), 0o600)
	_ = os.WriteFile(filepath.Join(statProc, "701", "stat"), []byte("701 (sleep) S 700 1 1\n"), 0o600)
	statAlive := pidsWithChildrenIn(statProc, map[int]bool{700: true, 888: true})
	if !statAlive[700] || statAlive[888] {
		t.Fatalf("stat fallback unexpected: %+v", statAlive)
	}

	socks := discoverPaneNvimSocketsIn(procRoot, netUnix, "100", sockHint)
	joined := strings.Join(socks, ",")
	if !strings.Contains(joined, sockCmd) || !strings.Contains(joined, sockEnv) {
		t.Fatalf("expected %q and %q in %v", sockCmd, sockEnv, socks)
	}
	if strings.Contains(joined, sockNested) ||
		strings.Contains(joined, sockDead) ||
		strings.Contains(joined, sockHint) {
		t.Fatalf("excluded/nested/stopped socket leaked into %v", socks)
	}
	if PaneHasChildProcs("", "zsh") {
		t.Fatal("expected empty PID PaneHasChildProcs false")
	}
	if !PaneHasChildProcs("123", "nvim") {
		t.Fatal("expected non-bare cmd PaneHasChildProcs true")
	}
	aiTmp := t.TempDir()
	fakeAI := filepath.Join(aiTmp, "agy")
	if err := os.WriteFile(fakeAI, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", aiTmp)
	if cmd := ResolveAICmd("agy"); !strings.Contains(cmd, "agy") {
		t.Fatalf("ResolveAICmd(agy) = %q", cmd)
	}
	if cmd := ResolveAICmd("nonexistent-ai-tool-xyz"); !strings.Contains(cmd, "agy") {
		t.Fatalf("expected fallback to agy, got %q", cmd)
	}
}
