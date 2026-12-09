// Package proc inspects process trees via /proc (Linux) or ps (macOS/BSD)
// to classify whether tmux AI and Editor panes host live foreground processes.
package proc

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var bareShellCmdRe = regexp.MustCompile(`(?i)^-?(?:(?:ba|z|da|k|mk|a|tc|c|fi)?sh|nu|elvish|xonsh|pwsh)$`)

// IsBareShellCmd returns true if cmd names an interactive shell rather than a foreground binary.
func IsBareShellCmd(cmd string) bool {
	s := filepath.Base(strings.TrimSpace(cmd))
	return s == "" || s == "." || bareShellCmdRe.MatchString(s)
}

// PIDsWithChildren returns the subset of pids that currently own at least one live child process.
func PIDsWithChildren(pids map[int]bool) map[int]bool {
	return pidsWithChildrenIn("/proc", pids)
}

func pidsWithChildrenIn(procRoot string, pids map[int]bool) map[int]bool {
	found := make(map[int]bool)
	if len(pids) == 0 {
		return found
	}

	myPID := strconv.Itoa(os.Getpid())
	hasTaskChildren := false
	if _, err := os.Stat(filepath.Join(procRoot, myPID, "task", myPID, "children")); err == nil {
		hasTaskChildren = true
	} else if procRoot != "/proc" {
		// Mock /proc trees may populate <pid>/task/<tid>/children without our own PID.
		for pid := range pids {
			taskPath := filepath.Join(procRoot, strconv.Itoa(pid), "task")
			if ents, err := os.ReadDir(taskPath); err == nil && len(ents) > 0 {
				hasTaskChildren = true
				break
			}
		}
	}
	if hasTaskChildren {
		for pid := range pids {
			taskDir := filepath.Join(procRoot, strconv.Itoa(pid), "task")
			entries, err := os.ReadDir(taskDir)
			if err != nil {
				continue
			}
			for _, ent := range entries {
				raw, err := os.ReadFile(filepath.Join(taskDir, ent.Name(), "children"))
				if err == nil && strings.TrimSpace(string(raw)) != "" {
					found[pid] = true
					break
				}
			}
		}
		return found
	}

	if _, err := os.Stat(filepath.Join(procRoot, "stat")); err == nil {
		if entries, err := os.ReadDir(procRoot); err == nil {
			for _, ent := range entries {
				if !isDigits(ent.Name()) {
					continue
				}
				raw, err := os.ReadFile(filepath.Join(procRoot, ent.Name(), "stat"))
				if err != nil {
					continue
				}
				txt := string(raw)
				rparen := strings.LastIndexByte(txt, ')')
				if rparen < 0 || rparen+2 >= len(txt) {
					continue
				}
				fields := strings.Fields(txt[rparen+2:])
				if len(fields) >= 2 {
					if ppid, err := strconv.Atoi(fields[1]); err == nil && pids[ppid] {
						found[ppid] = true
						if len(found) == len(pids) {
							break
						}
					}
				}
			}
			return found
		}
	}

	psBin, err := exec.LookPath("ps")
	if err != nil {
		psBin = "/bin/ps"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, psBin, "-eo", "ppid=")
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if cmd.Run() == nil {
		for _, tok := range strings.Fields(stdout.String()) {
			if ppid, err := strconv.Atoi(tok); err == nil && pids[ppid] {
				found[ppid] = true
			}
		}
	}
	return found
}

// PaneHasChildProcs returns true if panePID is running a foreground binary or owns a child.
func PaneHasChildProcs(panePID, paneCmd string) bool {
	p := strings.TrimSpace(panePID)
	pid, err := strconv.Atoi(p)
	if err != nil || pid <= 0 {
		return false
	}
	if strings.TrimSpace(paneCmd) != "" && !IsBareShellCmd(paneCmd) {
		return true
	}
	res := PIDsWithChildren(map[int]bool{pid: true})
	return res[pid]
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
