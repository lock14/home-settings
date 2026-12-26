package hooks

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/lock14/home-settings/internal/envpath"
	"github.com/lock14/home-settings/internal/shellutil"
)

// ScandirChildDirs lists immediate subdirectory names of parent once, caching results.
func ScandirChildDirs(parent string, cache map[string]map[string]bool) map[string]bool {
	if cache != nil {
		if existing, ok := cache[parent]; ok {
			return existing
		}
	}
	live := make(map[string]bool)
	entries, err := os.ReadDir(parent)
	if err == nil {
		for _, ent := range entries {
			if ent.IsDir() {
				live[ent.Name()] = true
			} else if ent.Type()&os.ModeSymlink != 0 {
				if st, err := os.Stat(filepath.Join(parent, ent.Name())); err == nil && st.IsDir() {
					live[ent.Name()] = true
				}
			}
		}
	}
	if cache != nil {
		cache[parent] = live
	}
	return live
}

// CollectConfiguredWorkspaceRoots collects live workspace directories from
// ide_workspace_dirs hook and $IDE_WORKSPACE_DIRS.
func CollectConfiguredWorkspaceRoots(
	parentCache map[string]map[string]bool,
	includeHook bool,
) ([]string, map[string]bool, map[string]map[string]bool) {
	if parentCache == nil {
		parentCache = make(map[string]map[string]bool)
	}
	var rawCandidates []string
	if includeHook {
		if hookOut := Call("ide_workspace_dirs", time.Second); hookOut != "" {
			rawCandidates = append(rawCandidates, strings.Split(hookOut, "\n")...)
		}
	}
	if envWS := os.Getenv("IDE_WORKSPACE_DIRS"); envWS != "" {
		rawCandidates = append(rawCandidates, strings.Split(envWS, ":")...)
	}

	var roots []string
	seenRoots := make(map[string]bool)
	managedParents := make(map[string]bool)
	for _, raw := range rawCandidates {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		norm, err := filepath.Abs(envpath.ExpandUser(s))
		if err != nil || seenRoots[norm] {
			continue
		}
		parent := filepath.Dir(norm)
		if parent != "" && parent != "/" {
			managedParents[parent] = true
			if !ScandirChildDirs(parent, parentCache)[filepath.Base(norm)] {
				continue
			}
		} else if st, err := os.Stat(norm); err != nil || !st.IsDir() {
			continue
		}
		seenRoots[norm] = true
		roots = append(roots, norm)
	}
	return roots, managedParents, parentCache
}

// ResolveWorkspaceTarget resolves workspace shorthand or mount roots via
// ide_resolve_workspace hook or configured roots.
func ResolveWorkspaceTarget(rawTarget string) string {
	if rawTarget == "" || rawTarget == "." || rawTarget == ".." ||
		strings.HasPrefix(rawTarget, "./") || strings.HasPrefix(rawTarget, "../") {
		return ""
	}
	if hookOut := Call("ide_resolve_workspace", time.Second, rawTarget); hookOut != "" {
		for _, ln := range strings.Split(hookOut, "\n") {
			if first := strings.TrimSpace(ln); first != "" {
				exp := envpath.ExpandUser(first)
				if st, err := os.Stat(exp); err == nil && st.IsDir() {
					if abs, err := filepath.Abs(exp); err == nil {
						return abs
					}
					return exp
				}
				break
			}
		}
	}

	if strings.HasPrefix(rawTarget, "/") || strings.HasPrefix(rawTarget, "~") {
		return ""
	}
	cleanRel := strings.TrimRight(rawTarget, "/")
	if cleanRel == "" {
		return ""
	}
	head, tail, hasSep := strings.Cut(cleanRel, "/")
	if head == "" || head == "." || head == ".." {
		return ""
	}
	for _, seg := range strings.Split(tail, "/") {
		if seg == ".." {
			return ""
		}
	}
	roots, _, _ := CollectConfiguredWorkspaceRoots(nil, true)
	for _, wsRoot := range roots {
		if filepath.Base(wsRoot) == head {
			if !hasSep || tail == "" {
				if mountOut := Call("ide_resolve_workspace", time.Second, wsRoot); mountOut != "" {
					for _, ln := range strings.Split(mountOut, "\n") {
						if first := strings.TrimSpace(ln); first != "" {
							exp := envpath.ExpandUser(first)
							if st, err := os.Stat(exp); err == nil && st.IsDir() {
								if abs, err := filepath.Abs(exp); err == nil {
									return abs
								}
							}
							break
						}
					}
				}
				return wsRoot
			}
			joined := filepath.Join(wsRoot, tail)
			if st, err := os.Stat(joined); err == nil && st.IsDir() {
				if abs, err := filepath.Abs(joined); err == nil {
					return abs
				}
				return joined
			}
			return ""
		}
	}
	return ""
}

// ResolveCustomSessionName calls ide_session_name hook if declared.
func ResolveCustomSessionName(targetDir string) string {
	return Call("ide_session_name", time.Second, targetDir)
}

// SanitizeSessionName derives a clean tmux session name from ide_session_name or basename.
func SanitizeSessionName(raw string) string {
	if custom := ResolveCustomSessionName(raw); custom != "" {
		return shellutil.SanitizeNameToken(custom)
	}
	trimmed := strings.TrimRight(raw, "/")
	base := filepath.Base(raw)
	if trimmed != "" {
		base = filepath.Base(trimmed)
	}
	return shellutil.SanitizeNameToken(base)
}

// DefaultWorkspaceParent returns $IDE_WORKSPACE_PARENT or $HOME.
func DefaultWorkspaceParent() string {
	if raw := strings.TrimSpace(os.Getenv("IDE_WORKSPACE_PARENT")); raw != "" {
		if abs, err := filepath.Abs(envpath.ExpandUser(raw)); err == nil {
			return abs
		}
	}
	home, _ := os.UserHomeDir()
	if abs, err := filepath.Abs(home); err == nil {
		return abs
	}
	return home
}

// HasCreateWorkspaceHook returns true when links.sh declares ide_create_workspace.
func HasCreateWorkspaceHook() bool {
	return RulesWithFn("ide_create_workspace") != ""
}

func resolveCreateTimeout(timeout time.Duration) time.Duration {
	if rawEnv := strings.TrimSpace(os.Getenv("IDE_CREATE_TIMEOUT")); rawEnv != "" {
		if f, err := strconv.ParseFloat(rawEnv, 64); err == nil && f > 0 {
			return time.Duration(f * float64(time.Second))
		}
	}
	if timeout > 0 {
		return timeout
	}
	return 120 * time.Second
}

// CreateWorkspaceDirectory creates a workspace via ide_create_workspace hook or mkdir.
func CreateWorkspaceDirectory(rawName string, timeout time.Duration, interactiveTTY bool) (string, string) {
	clean := strings.TrimSpace(rawName)
	if clean == "" || clean == "." || clean == ".." || clean == "/" || clean == "~" {
		return "", "Invalid workspace name."
	}
	for _, r := range clean {
		if r < 32 || r == 127 {
			return "", "Workspace name cannot contain control characters."
		}
	}
	for _, seg := range strings.Split(strings.ReplaceAll(clean, "\\", "/"), "/") {
		if seg == ".." {
			return "", "Workspace name cannot contain '..' traversal segments."
		}
	}

	parentDir := DefaultWorkspaceParent()
	if rules := RulesWithFn("ide_create_workspace"); rules != "" {
		effTimeout := resolveCreateTimeout(timeout)
		ctx, cancel := context.WithTimeout(context.Background(), effTimeout)
		defer cancel()

		script := `. "$1" || exit 1; ` +
			`if ! declare -F ide_create_workspace >/dev/null 2>&1; then exit 126; fi; ` +
			`ide_create_workspace "$2"`
		cmd := exec.CommandContext(ctx, "bash", "-c", script, "ide", rules, clean)
		cmd.Env = append(os.Environ(), "IDE_WORKSPACE_PARENT="+parentDir)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.WaitDelay = 100 * time.Millisecond
		if interactiveTTY {
			cmd.Stdin = os.Stdin
			cmd.Stderr = io.MultiWriter(os.Stderr, &stderr)
		} else {
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			cmd.Cancel = func() error {
				if cmd.Process != nil {
					return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
				}
				return nil
			}
			cmd.Stderr = &stderr
		}

		err := cmd.Run()
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", fmt.Sprintf("ide_create_workspace timed out after %gs.", effTimeout.Seconds())
		}
		rc := 0
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				rc = ee.ExitCode()
			} else {
				return "", fmt.Sprintf("Failed to execute ide_create_workspace: %v", err)
			}
		}
		if rc != 126 {
			if rc != 0 {
				var errLines []string
				for _, ln := range strings.Split(stderr.String(), "\n") {
					if t := strings.TrimSpace(ln); t != "" {
						errLines = append(errLines, t)
					}
				}
				if len(errLines) > 0 {
					return "", errLines[len(errLines)-1]
				}
				return "", fmt.Sprintf("ide_create_workspace exited with status %d.", rc)
			}
			var outLines []string
			for _, ln := range strings.Split(stdout.String(), "\n") {
				if t := strings.TrimSpace(ln); t != "" {
					outLines = append(outLines, t)
				}
			}
			for i := len(outLines) - 1; i >= 0; i-- {
				exp, err := filepath.Abs(envpath.ExpandUser(outLines[i]))
				if err == nil {
					if st, err := os.Stat(exp); err == nil && st.IsDir() {
						return exp, ""
					}
				}
			}
			if resolvedWS := ResolveWorkspaceTarget(clean); resolvedWS != "" {
				if st, err := os.Stat(resolvedWS); err == nil && st.IsDir() {
					if abs, err := filepath.Abs(resolvedWS); err == nil {
						return abs, ""
					}
				}
			}
			if len(outLines) == 0 {
				candDef, _ := filepath.Abs(filepath.Join(parentDir, clean))
				if st, err := os.Stat(candDef); err == nil && st.IsDir() {
					return candDef, ""
				}
				return "", "ide_create_workspace exited 0 without printing or creating a workspace directory."
			}
			last := outLines[len(outLines)-1]
			return "", fmt.Sprintf("ide_create_workspace returned non-existent directory '%s'.", last)
		}
	}

	var targetDir string
	if strings.HasPrefix(clean, "/") || strings.HasPrefix(clean, "~/") || strings.HasPrefix(clean, "./") {
		abs, err := filepath.Abs(envpath.ExpandUser(clean))
		if err != nil {
			return "", fmt.Sprintf("Failed to resolve directory '%s': %v", clean, err)
		}
		targetDir = abs
	} else {
		var segs []string
		for _, seg := range strings.Split(strings.ReplaceAll(clean, "\\", "/"), "/") {
			if seg != "" {
				if seg == "." || seg == ".." {
					return "", "Workspace name cannot contain '.' or '..' path segments."
				}
				segs = append(segs, seg)
			}
		}
		if len(segs) == 0 {
			return "", "Workspace name cannot contain '.' or '..' path segments."
		}
		joined := append([]string{parentDir}, segs...)
		abs, err := filepath.Abs(filepath.Join(joined...))
		if err != nil {
			return "", fmt.Sprintf("Workspace '%s' resolves outside '%s'.", clean, parentDir)
		}
		rel, err := filepath.Rel(parentDir, abs)
		if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
			return "", fmt.Sprintf("Workspace '%s' resolves outside '%s'.", clean, parentDir)
		}
		targetDir = abs
	}

	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", fmt.Sprintf("Failed to create directory '%s': %v", targetDir, err)
	}
	return targetDir, ""
}
