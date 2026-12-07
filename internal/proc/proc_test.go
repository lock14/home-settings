package proc

import (
	"os"
	"os/exec"
	"testing"
)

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
