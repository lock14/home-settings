package layout

import "testing"

func TestClampDimAndPaneForRole(t *testing.T) {
	if got := ClampDim("50", 100, 30); got != 50 {
		t.Fatalf("ClampDim(50,100) = %d, want 50", got)
	}
	if got := ClampDim("1", 100, 30); got != 10 {
		t.Fatalf("ClampDim(1,100) = %d, want 10", got)
	}
	if got := ClampDim("99", 100, 30); got != 90 {
		t.Fatalf("ClampDim(99,100) = %d, want 90", got)
	}
	if got := ClampDim("bad", 100, 30); got != 30 {
		t.Fatalf("ClampDim(bad,100,30) = %d, want 30", got)
	}
	if PaneForRole("ai", "%1", "%2", "%3") != "%1" ||
		PaneForRole("editor", "%1", "%2", "%3") != "%2" ||
		PaneForRole("term", "%1", "%2", "%3") != "%3" {
		t.Fatal("PaneForRole mapping mismatch")
	}
}
