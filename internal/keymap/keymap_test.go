package keymap

import (
	"strings"
	"testing"

	"github.com/lock14/home-settings/internal/constants"
)

func TestFooterPackingAndExpectSpecs(t *testing.T) {
	got := SessionsExpectSpec(true)
	if !strings.Contains(got, "alt-n") || !strings.Contains(got, "alt-o") || !strings.Contains(got, "alt-r") {
		t.Fatalf("unexpected 2p expect spec: %q", got)
	}
	for _, w := range []int{20, 40, 56, 80, 120} {
		out := FormatSessionsFooterLabel(w, true, " · ")
		if constants.VisibleWidth(out) > w-2 {
			t.Fatalf("footer width %d exceeded bound %d: %q", constants.VisibleWidth(out), w-2, out)
		}
	}
	if FzfKeyToDisplayChord("alt-o", false) != "Alt+o" ||
		FzfKeyToDisplayChord("ctrl-y", true) != "C-y" ||
		FzfKeyToDisplayChord("f5", false) != "F5" {
		t.Fatal("unexpected chord conversions")
	}
	hints := CreateWorkspaceFooterHints(true, "back to sessions")
	card := FormatCardFooter(hints, 36, " · ")
	if !strings.Contains(card, "Enter: create") || !strings.Contains(card, "Esc: back") {
		t.Fatalf("card footer lost primary/cancel hints: %q", card)
	}
}
