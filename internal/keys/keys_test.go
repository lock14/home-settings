package keys

import (
	"bytes"
	"strings"
	"testing"

	"github.com/lock14/home-settings/internal/constants"
)

func TestRenderCompactAndWideFitBounds(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	t.Setenv("IDE_NERD_FONTS", "0")
	t.Setenv("IDE_KEYS_STYLE", "compact")

	var buf bytes.Buffer
	Render(&buf, 80, 24)
	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	if len(lines) > 24 {
		t.Fatalf("compact cheatsheet exceeded 24 rows: got %d", len(lines))
	}
	for i, ln := range lines {
		if w := constants.VisibleWidth(ln); w > 80 {
			t.Fatalf("compact line %d exceeded 80 cols (%d): %q", i+1, w, ln)
		}
	}

	buf.Reset()
	t.Setenv("IDE_KEYS_STYLE", "wide")
	Render(&buf, 110, 34)
	out := buf.String()
	for _, want := range []string{"Alt+w / Prefix+w", "Space ff / fb", "Space a / A (Vis)", "Alt+? / Prefix+?"} {
		if !strings.Contains(out, want) {
			t.Fatalf("wide cheatsheet missing %q", want)
		}
	}
}
