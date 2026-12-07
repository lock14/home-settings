package theme

import (
	"testing"

	"github.com/lock14/home-settings/internal/constants"
)

func BenchmarkBuildFzfEnv(b *testing.B) {
	b.Setenv("XDG_CONFIG_HOME", b.TempDir())
	b.Setenv("COLORTERM", "truecolor")
	b.Setenv("NO_COLOR", "")
	b.Setenv("TMUX", "")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		env := BuildFzfEnv(constants.DefaultThemeHex, nil)
		if env["FZF_DEFAULT_OPTS"] == "" {
			b.Fatal("missing FZF_DEFAULT_OPTS")
		}
	}
}
