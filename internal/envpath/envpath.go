// Package envpath provides filesystem, PATH calibration, Mise tool resolution,
// and Unix domain socket helpers for the ide workspace CLI.
package envpath

import (
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var verNumRe = regexp.MustCompile(`[0-9]+`)

var systemBinDirs = map[string]bool{
	"/opt/homebrew/bin":  true,
	"/opt/homebrew/sbin": true,
	"/usr/local/sbin":    true,
	"/usr/local/bin":     true,
	"/usr/sbin":          true,
	"/usr/bin":           true,
	"/sbin":              true,
	"/bin":               true,
}

// IsSocketPath returns true when path exists on disk as a Unix domain socket.
func IsSocketPath(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	if err != nil {
		return false
	}
	return st.Mode()&os.ModeSocket != 0
}

// CurrentUID returns the current process numeric UID narrowed safely to uint32.
func CurrentUID() (uint32, bool) {
	uid := os.Getuid()
	if uid < 0 || uint64(uid) > math.MaxUint32 {
		return 0, false
	}
	return uint32(uid), true
}

// IsOwnedSocketPath returns true when path exists as a Unix socket owned by the current UID (no symlink).
func IsOwnedSocketPath(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Lstat(path)
	if err != nil || st.Mode()&os.ModeSocket == 0 {
		return false
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		uid, okUID := CurrentUID()
		return okUID && sys.Uid == uid
	}
	return true
}

// PrivateRuntimeDir returns XDG_RUNTIME_DIR when valid and owned by the current UID,
// otherwise creates or verifies a 0700 per-user directory under /tmp.
func PrivateRuntimeDir() string {
	uid, okUID := CurrentUID()
	if rt := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR")); rt != "" {
		if st, err := os.Lstat(rt); err == nil && st.IsDir() {
			if sys, ok := st.Sys().(*syscall.Stat_t); !ok || (okUID && sys.Uid == uid) {
				return rt
			}
		}
	}
	if !okUID {
		return "/tmp"
	}
	cand := filepath.Join("/tmp", "ide-runtime-"+strconv.FormatUint(uint64(uid), 10))
	if err := os.MkdirAll(cand, 0o700); err == nil {
		if st, lerr := os.Lstat(cand); lerr == nil && st.IsDir() && st.Mode()&os.ModeSymlink == 0 {
			if sys, ok := st.Sys().(*syscall.Stat_t); !ok || sys.Uid == uid {
				_ = os.Chmod(cand, 0o700)
				return cand
			}
		}
	}
	return "/tmp"
}

// DefaultSessionSocketPath returns the private Neovim RPC socket path for sess.
func DefaultSessionSocketPath(sess string) string {
	return filepath.Join(PrivateRuntimeDir(), "nvim-ide-"+sess+".sock")
}

// IsLiveSocket returns true when path is an owned Unix socket with an active listener.
func IsLiveSocket(path string) bool {
	if !IsOwnedSocketPath(path) {
		return false
	}
	conn, err := net.DialTimeout("unix", path, 200*time.Millisecond)
	if err == nil {
		_ = conn.Close()
		return true
	}
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		return true
	}
	return false
}

// SafeGetwd returns a live working directory path, healing stale descriptors.
func SafeGetwd() string {
	pwd := os.Getenv("PWD")
	if cwd, err := os.Getwd(); err == nil {
		if stDot, errDot := os.Stat("."); errDot == nil {
			if strings.HasPrefix(pwd, "/") {
				if stPwd, errPwd := os.Stat(pwd); errPwd == nil && stPwd.IsDir() {
					if !os.SameFile(stDot, stPwd) {
						_ = os.Chdir(pwd)
						return pwd
					}
				}
			}
			if sys, ok := stDot.Sys().(*syscall.Stat_t); !ok || sys.Nlink > 0 {
				return cwd
			}
		}
	}
	home, _ := os.UserHomeDir()
	for _, cand := range []string{pwd, os.Getenv("IDE_WORKDIR"), os.Getenv("IDE_INITIAL_ROOT"), home, "/"} {
		if strings.HasPrefix(cand, "/") {
			if st, err := os.Stat(cand); err == nil && st.IsDir() {
				_ = os.Chdir(cand)
				return cand
			}
		}
	}
	return "/"
}

// ShortenHome replaces a leading $HOME prefix with "~" for display.
func ShortenHome(path string) string {
	if path == "" {
		return "-"
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	home = strings.TrimRight(home, "/")
	if home != "" && (path == home || strings.HasPrefix(path, home+"/")) {
		return "~" + path[len(home):]
	}
	return path
}

// ExpandUser expands a leading "~" or "~/" path prefix against $HOME.
func ExpandUser(p string) string {
	if p == "" || p[0] != '~' {
		return p
	}
	if len(p) > 1 && p[1] != '/' {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == "~" {
		return home
	}
	return filepath.Join(home, p[2:])
}

// WhichExecutable locates an executable on PATH (or explicit path) and returns empty if absent.
func WhichExecutable(name string) string {
	if name == "" {
		return ""
	}
	if strings.ContainsRune(name, '/') {
		if st, err := os.Stat(name); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return name
		}
		return ""
	}
	p, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	return p
}

func stripTrailingSlashes(p string) string {
	if p == "" || p == "/" {
		return p
	}
	s := strings.TrimRight(p, "/")
	if s == "" {
		return "/"
	}
	return s
}

func appendUniquePath(dst []string, seen map[string]bool, raw string) []string {
	cp := stripTrailingSlashes(raw)
	if cp == "" || seen[cp] {
		return dst
	}
	seen[cp] = true
	return append(dst, raw)
}

// CalibratePath keeps activated mise/installs ahead of mise/shims and mise/shims ahead of /usr/bin.
func CalibratePath() {
	if os.Getenv("IDE_STRICT_PATH") == "1" {
		return
	}
	home, _ := os.UserHomeDir()
	home = stripTrailingSlashes(home)
	localBin := ""
	if home != "" {
		localBin = home + "/.local/bin"
	}
	miseDir := stripTrailingSlashes(os.Getenv("MISE_DATA_DIR"))
	if miseDir == "" {
		xdgData := stripTrailingSlashes(os.Getenv("XDG_DATA_HOME"))
		if xdgData != "" {
			miseDir = xdgData + "/mise"
		} else if home != "" {
			miseDir = home + "/.local/share/mise"
		}
	}
	shims, instPfx := "", ""
	if miseDir != "" {
		shims = miseDir + "/shims"
		instPfx = miseDir + "/installs/"
	}
	rawPath := os.Getenv("PATH")
	framed := ":" + rawPath + ":"
	if strings.Contains(framed, "/mise/installs/") || (instPfx != "" && strings.Contains(framed, instPfx)) {
		type entry struct{ raw, clean string }
		var filtered []entry
		lastMise := 0
		for _, r := range strings.Split(rawPath, ":") {
			cp := stripTrailingSlashes(r)
			if cp == "" || (shims != "" && cp == shims) {
				continue
			}
			filtered = append(filtered, entry{raw: r, clean: cp})
			cpSlash := cp + "/"
			if strings.Contains(cpSlash, "/mise/installs/") || (instPfx != "" && strings.HasPrefix(cpSlash, instPfx)) {
				lastMise = len(filtered)
			}
		}
		var newParts []string
		shimsAdded := false
		for i, e := range filtered {
			idx := i + 1
			if !shimsAdded && shims != "" && idx > lastMise && systemBinDirs[e.clean] {
				newParts = append(newParts, shims)
				shimsAdded = true
			}
			newParts = append(newParts, e.raw)
		}
		if !shimsAdded && shims != "" {
			newParts = append(newParts, shims)
		}
		seen := make(map[string]bool)
		var parts []string
		if localBin != "" {
			parts = appendUniquePath(parts, seen, localBin)
		}
		for _, p := range newParts {
			parts = appendUniquePath(parts, seen, p)
		}
		for _, sysDir := range []string{"/usr/local/bin", "/usr/bin", "/bin"} {
			parts = appendUniquePath(parts, seen, sysDir)
		}
		_ = os.Setenv("PATH", strings.Join(parts, ":"))
		return
	}
	seen := make(map[string]bool)
	var parts []string
	if shims != "" {
		parts = appendUniquePath(parts, seen, shims)
	}
	if localBin != "" {
		parts = appendUniquePath(parts, seen, localBin)
	}
	for _, r := range strings.Split(rawPath, ":") {
		parts = appendUniquePath(parts, seen, r)
	}
	for _, sysDir := range []string{"/usr/local/bin", "/usr/bin", "/bin"} {
		parts = appendUniquePath(parts, seen, sysDir)
	}
	_ = os.Setenv("PATH", strings.Join(parts, ":"))
}

// ResolveMiseToolBin locates toolName bypassing mise/shims overhead when installed under mise/installs.
func ResolveMiseToolBin(toolName, installDirName, envOverride string) string {
	if envOverride != "" {
		if ovr := strings.TrimSpace(os.Getenv(envOverride)); ovr != "" {
			if st, err := os.Stat(ovr); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
				return ovr
			}
			if p, err := exec.LookPath(ovr); err == nil {
				return p
			}
			return ""
		}
	}
	if p, err := exec.LookPath(toolName); err == nil {
		if !strings.Contains(filepath.ToSlash(p), "/mise/shims/") {
			return p
		}
	}
	miseDir := stripTrailingSlashes(os.Getenv("MISE_DATA_DIR"))
	if miseDir == "" {
		xdgData := stripTrailingSlashes(os.Getenv("XDG_DATA_HOME"))
		if xdgData != "" {
			miseDir = xdgData + "/mise"
		} else if home, err := os.UserHomeDir(); err == nil {
			miseDir = stripTrailingSlashes(home) + "/.local/share/mise"
		}
	}
	pkg := installDirName
	if pkg == "" {
		pkg = toolName
	}
	if found := findMiseInstalledBin(miseDir, pkg, toolName); found != "" {
		return found
	}
	if p, err := exec.LookPath(toolName); err == nil {
		return p
	}
	return ""
}

func findMiseInstalledBin(miseRoot, pkgName, toolName string) string {
	pkgDir := filepath.Join(miseRoot, "installs", pkgName)
	entries, err := os.ReadDir(pkgDir)
	if err != nil {
		return ""
	}
	type verDir struct {
		key  []int
		path string
	}
	var dirs []verDir
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") || !e.IsDir() {
			continue
		}
		dirs = append(dirs, verDir{key: miseVerKey(e.Name()), path: filepath.Join(pkgDir, e.Name())})
	}
	sort.Slice(dirs, func(i, j int) bool {
		a, b := dirs[i].key, dirs[j].key
		for k := 0; k < len(a) && k < len(b); k++ {
			if a[k] != b[k] {
				return a[k] > b[k]
			}
		}
		return len(a) > len(b)
	})
	for _, d := range dirs {
		for _, sub := range []string{filepath.Join(d.path, "bin", toolName), filepath.Join(d.path, toolName)} {
			if st, err := os.Stat(sub); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
				return sub
			}
		}
	}
	return ""
}

func miseVerKey(name string) []int {
	if name == "latest" {
		return []int{999999}
	}
	matches := verNumRe.FindAllString(name, -1)
	if len(matches) == 0 {
		return []int{0}
	}
	nums := make([]int, len(matches))
	for i, m := range matches {
		nums[i], _ = strconv.Atoi(m)
	}
	return nums
}

// IsDir reports whether p exists on disk and is a directory.
func IsDir(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// IsFile reports whether p exists on disk and is a regular (non-directory) file.
func IsFile(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// IsExecFile reports whether p exists on disk as an executable non-directory file.
func IsExecFile(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir() && st.Mode()&0o111 != 0
}
