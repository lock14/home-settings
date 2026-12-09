// Package hooks discovers and executes untracked user shell hooks from links.sh
// with identifier validation, stat-based declaration caching, bounded timeouts,
// and opt-in IDE_DEBUG_HOOKS diagnostics.
package hooks

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

var (
	fnNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	fnDefRe  = regexp.MustCompile(
		`(?m)^[ \t]*(?:function[ \t]+([A-Za-z_][A-Za-z0-9_]*)(?:[ \t]*\(\s*\))?[ \t{(]|` +
			`([A-Za-z_][A-Za-z0-9_]*)[ \t]*\(\s*\))`,
	)
)

type rulesCacheEntry struct {
	mtime int64
	size  int64
	fns   map[string]bool
}

var (
	cacheMu    sync.RWMutex
	rulesCache = map[string]rulesCacheEntry{}
)

// RulesPath returns the configured untracked links.sh hook file path.
func RulesPath() string {
	if p := os.Getenv("IDE_LINK_RULES"); p != "" {
		return p
	}
	xdgCfg := os.Getenv("XDG_CONFIG_HOME")
	if xdgCfg == "" {
		home, _ := os.UserHomeDir()
		xdgCfg = filepath.Join(home, ".config")
	}
	return filepath.Join(xdgCfg, "ide", "links.sh")
}

func debugEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("IDE_DEBUG_HOOKS"))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func logDebug(msg string) {
	if !debugEnabled() {
		return
	}
	line := "[ide-hook] " + msg + "\n"
	if logPath := strings.TrimSpace(os.Getenv("IDE_HOOK_DEBUG_LOG")); logPath != "" {
		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = f.WriteString(line)
			_ = f.Close()
			return
		}
	}
	_, _ = os.Stderr.WriteString(line)
}

func declaredFunctions(rules string) map[string]bool {
	st, err := os.Stat(rules)
	if err != nil {
		return nil
	}
	mtime := st.ModTime().UnixNano()
	size := st.Size()

	cacheMu.RLock()
	if ent, ok := rulesCache[rules]; ok && ent.mtime == mtime && ent.size == size {
		cacheMu.RUnlock()
		return ent.fns
	}
	cacheMu.RUnlock()

	raw, err := os.ReadFile(rules)
	if err != nil {
		return nil
	}
	fns := make(map[string]bool)
	for _, m := range fnDefRe.FindAllStringSubmatch(string(raw), -1) {
		if m[1] != "" {
			fns[m[1]] = true
		} else if m[2] != "" {
			fns[m[2]] = true
		}
	}

	cacheMu.Lock()
	rulesCache[rules] = rulesCacheEntry{mtime: mtime, size: size, fns: fns}
	cacheMu.Unlock()
	return fns
}

// RulesWithFn returns the rules file path if readable and declaring fnName.
func RulesWithFn(fnName string) string {
	if !fnNameRe.MatchString(fnName) {
		return ""
	}
	rules := RulesPath()
	fns := declaredFunctions(rules)
	if fns[fnName] {
		return rules
	}
	return ""
}

// Call invokes shell function fnName in links.sh with a bounded timeout.
func Call(fnName string, timeout time.Duration, args ...string) string {
	return CallWithEnv(fnName, timeout, nil, args...)
}

// CallWithEnv invokes shell function fnName in links.sh with optional extra environment entries.
func CallWithEnv(fnName string, timeout time.Duration, extraEnv []string, args ...string) string {
	if !fnNameRe.MatchString(fnName) {
		return ""
	}
	rules := RulesWithFn(fnName)
	if rules == "" {
		return ""
	}
	if timeout <= 0 {
		timeout = time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmdArgs := make([]string, 0, 4+len(args))
	script := fmt.Sprintf(`. "$1" && declare -F %s >/dev/null && %s "${@:2}"`, fnName, fnName)
	cmdArgs = append(cmdArgs, "-c", script, "ide", rules)
	cmdArgs = append(cmdArgs, args...)

	cmd := exec.CommandContext(ctx, "bash", cmdArgs...)
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
	cmd.WaitDelay = 100 * time.Millisecond
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	debug := debugEnabled()
	if debug {
		cmd.Stderr = &stderr
	}

	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		logDebug(fmt.Sprintf("%s timed out after %v (%s)", fnName, timeout, rules))
		return ""
	}
	if err != nil {
		detail := ""
		if debug {
			lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
			if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
				detail = ": " + last
			}
		}
		logDebug(fmt.Sprintf("%s failed (%s)%s", fnName, rules, detail))
		return ""
	}
	return strings.TrimSpace(stdout.String())
}

// CallMany executes fnName concurrently across unique keys (up to maxWorkers goroutines).
func CallMany(fnName string, timeout time.Duration, keys []string, maxWorkers int) map[string]string {
	out := make(map[string]string, len(keys))
	if len(keys) == 0 || RulesWithFn(fnName) == "" {
		return out
	}
	if maxWorkers <= 0 {
		maxWorkers = 8
	}
	if len(keys) < maxWorkers {
		maxWorkers = len(keys)
	}
	sem := make(chan struct{}, maxWorkers)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, k := range keys {
		wg.Add(1)
		go func(arg string) {
			defer wg.Done()
			sem <- struct{}{}
			res := Call(fnName, timeout, arg)
			<-sem
			mu.Lock()
			out[arg] = res
			mu.Unlock()
		}(k)
	}
	wg.Wait()
	return out
}
