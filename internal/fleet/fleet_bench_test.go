package fleet

import (
	"fmt"
	"strconv"
	"testing"
)

func BenchmarkClassifyFromSnapshot(b *testing.B) {
	now := float64(1700001000)
	states := []string{"approval", "done", "running", "quota", "idle", ""}
	raw := make([]RawSession, 0, 24)
	panes := make([]PaneRow, 0, 24)
	alive := make(map[int]bool, 24)
	for i := 0; i < 24; i++ {
		sess := fmt.Sprintf("ws-%02d", i)
		pid := 1000 + i
		st := states[i%len(states)]
		attn := "0"
		if st == "approval" || st == "done" {
			attn = "1"
		}
		raw = append(raw, RawSession{
			Sess:      sess,
			IdeSess:   "1",
			AICLI:     "agy",
			AIPane:    fmt.Sprintf("%%%d", i+1),
			AIState:   st,
			AIAttn:    attn,
			AIAttnTS:  strconv.Itoa(1700000100 + i*10),
			AIStateTS: strconv.Itoa(1700000100 + i*10),
			Activity:  strconv.Itoa(1700000500 + i*5),
		})
		cmd := "agy"
		if st == "" {
			cmd = "zsh"
		} else {
			alive[pid] = true
		}
		panes = append(panes, PaneRow{
			Sess:    sess,
			PaneID:  fmt.Sprintf("%%%d", i+1),
			PanePID: strconv.Itoa(pid),
			Role:    "ai",
			Cmd:     cmd,
		})
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		entries := ClassifyFromSnapshot(nil, raw, panes, false, "ws-02", now, alive)
		if len(entries) != 24 {
			b.Fatalf("unexpected entry count %d", len(entries))
		}
	}
}

func BenchmarkParseHookEvent(b *testing.B) {
	payload := `{"conversationId":"main-1","terminationReason":"ERROR",` +
		`"error":"RESOURCE_EXHAUSTED: HTTP 429 quota exceeded","fullyIdle":true}`
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ev := ParseHookEvent(payload, nil)
		if !ev.IsQuotaError {
			b.Fatal("expected quota error")
		}
	}
}
