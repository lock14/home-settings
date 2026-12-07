package fleet

import (
	"testing"
)

func TestFiveTierUrgencyOrderingAndSummary(t *testing.T) {
	now := float64(1700001000)
	raw := []RawSession{
		{Sess: "shell-ws", IdeSess: "1", AICLI: "agy", AIPane: "%1", Activity: "1700000900"},
		{
			Sess: "idle-ws", IdeSess: "1", AICLI: "claude", AIPane: "%2",
			AIState: "idle", AIStateTS: "1700000950", Activity: "1700000950",
		},
		{
			Sess: "work-ws", IdeSess: "1", AICLI: "agy", AIPane: "%3",
			AIState: "running", AIStateTS: "1700000990", Activity: "1700000990",
		},
		{
			Sess: "done-ws", IdeSess: "1", AICLI: "codex", AIPane: "%4",
			AIState: "done", AIAttn: "1", AIAttnTS: "1700000800",
			AIStateTS: "1700000800", Activity: "1700000800",
		},
		{
			Sess: "attn-new", IdeSess: "1", AICLI: "agy", AIPane: "%5",
			AIState: "approval", AIAttn: "1", AIAttnTS: "1700000700",
			AIStateTS: "1700000700", Activity: "1700000700",
		},
		{
			Sess: "attn-old", IdeSess: "1", AICLI: "agy", AIPane: "%6",
			AIState: "approval", AIAttn: "1", AIAttnTS: "1700000600",
			AIStateTS: "1700000600", Activity: "1700000600",
		},
	}
	panes := []PaneRow{
		{Sess: "shell-ws", PaneID: "%1", PanePID: "101", Role: "ai", Cmd: "zsh"},
		{Sess: "idle-ws", PaneID: "%2", PanePID: "102", Role: "ai", Cmd: "claude"},
		{Sess: "work-ws", PaneID: "%3", PanePID: "103", Role: "ai", Cmd: "agy"},
		{Sess: "done-ws", PaneID: "%4", PanePID: "104", Role: "ai", Cmd: "codex"},
		{Sess: "attn-new", PaneID: "%5", PanePID: "105", Role: "ai", Cmd: "agy"},
		{Sess: "attn-old", PaneID: "%6", PanePID: "106", Role: "ai", Cmd: "agy"},
	}
	alive := map[int]bool{102: true, 103: true, 104: true, 105: true, 106: true}

	entries := ClassifyFromSnapshot(nil, raw, panes, false, "work-ws", now, alive)
	wantOrder := []string{"attn-old", "attn-new", "done-ws", "work-ws", "idle-ws", "shell-ws"}
	if len(entries) != len(wantOrder) {
		t.Fatalf("got %d entries, want %d", len(entries), len(wantOrder))
	}
	for i, want := range wantOrder {
		if entries[i].Sess != want {
			t.Fatalf("pos %d: got %q (%s), want %q", i, entries[i].Sess, entries[i].State, want)
		}
	}
	if got := FormatAttnSummary(entries); got != "attn-old +2" {
		t.Fatalf("FormatAttnSummary = %q, want \"attn-old +2\"", got)
	}
}
