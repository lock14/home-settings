package constants

import "testing"

func BenchmarkVisibleWidthANSI(b *testing.B) {
	const line = "\x1b[38;2;38;139;210m●\x1b[0m \x1b[1mhome-settings\x1b[0m  " +
		"\x1b[38;2;42;161;152mWORKING\x1b[0m  feat/go-rigor  日本語チェック"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if w := VisibleWidth(line); w == 0 {
			b.Fatal("unexpected zero visible width")
		}
	}
}

func BenchmarkTruncVisible(b *testing.B) {
	const line = "workspace/feature-branch-with-long-descriptive-name-日本語-end"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if out := TruncVisible(line, 32, "…"); out == "" {
			b.Fatal("unexpected empty truncated string")
		}
	}
}
