package keymap

import "testing"

func BenchmarkFormatSessionsFooterLabel(b *testing.B) {
	widths := []int{60, 88, 120, 160}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := widths[i%len(widths)]
		if out := FormatSessionsFooterLabel(w, i%2 == 0, " · "); out == "" {
			b.Fatalf("empty footer for width %d", w)
		}
	}
}
