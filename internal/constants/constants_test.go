package constants

import (
	"strings"
	"testing"
)

func TestConstantsAndUsage(t *testing.T) {
	if !IsSwitcherSessionName("ai-sw-foo") || IsSwitcherSessionName("work") {
		t.Fatal("IsSwitcherSessionName mismatch")
	}
	if len(DefaultThemeHex) != 16 {
		t.Fatalf("len(DefaultThemeHex) = %d, want 16", len(DefaultThemeHex))
	}
	if !strings.Contains(UsageText, "Usage:") {
		t.Fatal("UsageText missing Usage: header")
	}
	if len(SubcommandUsage) == 0 {
		t.Fatal("SubcommandUsage is empty")
	}
}
