package proc

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/lock14/home-settings/internal/envpath"
	"github.com/lock14/home-settings/internal/shellutil"
)

// ResolveAICmd resolves a shell-quoted AI CLI command with agy/claude/codex fallback.
func ResolveAICmd(cli string) string {
	switch cli {
	case "claude":
		if p := envpath.WhichExecutable("claude"); p != "" {
			return shellutil.ShellQuote(p)
		}
	case "codex", "openai":
		if p := envpath.WhichExecutable("codex"); p != "" {
			return shellutil.ShellQuote(p)
		}
	case "agy":
		if p := envpath.WhichExecutable("agy"); p != "" {
			return shellutil.ShellQuote(p)
		}
	default:
		if cli != "" {
			found := envpath.WhichExecutable(cli)
			if found != "" && !strings.ContainsRune(cli, '/') {
				return shellutil.ShellQuote(found)
			}
			if st, err := os.Stat(cli); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
				if abs, err := filepath.Abs(cli); err == nil {
					return shellutil.ShellQuote(abs)
				}
				return shellutil.ShellQuote(cli)
			}
			if found != "" {
				return shellutil.ShellQuote(found)
			}
		}
	}
	for _, fb := range []string{"agy", "claude", "codex"} {
		if p := envpath.WhichExecutable(fb); p != "" {
			return shellutil.ShellQuote(p)
		}
	}
	return ""
}
