package preview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lock14/home-settings/internal/constants"
	"github.com/lock14/home-settings/internal/fleet"
	"github.com/lock14/home-settings/internal/tmux"
)

func TestExpandedAndWrappedPreviewRows(t *testing.T) {
	if got := AnsiVisibleWidth("\x1b[32mhello\x1b[0m", 8); got != 5 {
		t.Fatalf("AnsiVisibleWidth = %d, want 5", got)
	}
	if got := AnsiVisibleWidth("a\tb", 8); got != 9 {
		t.Fatalf("tab width = %d, want 9", got)
	}
	// 12 chars in 10 cols with 2-col wrap sign -> row 1: 10 chars, row 2: 2 (sign) + 2 = 4 -> 2 rows
	if got := WrappedPreviewRows("123456789012", 10, 2, 8); got != 2 {
		t.Fatalf("WrappedPreviewRows = %d, want 2", got)
	}
	// 20 chars in 10 cols with 2-col wrap sign -> row 1: 10, row 2: 2+8=10, row 3: 2+2 -> 3 rows
	if got := WrappedPreviewRows("12345678901234567890", 10, 2, 8); got != 3 {
		t.Fatalf("WrappedPreviewRows(20) = %d, want 3", got)
	}
}

func TestCarrySGRPrefix(t *testing.T) {
	lines := []string{
		"\x1b[1;38;2;38;139;210mblue bold",
		"still active",
	}
	got := CarrySGRPrefix(lines)
	if got != "\x1b[1;38;2;38;139;210m" {
		t.Fatalf("CarrySGRPrefix = %q, want bold+truecolor blue", got)
	}
	resetLines := append(lines, "done\x1b[0m")
	if got := CarrySGRPrefix(resetLines); got != "" {
		t.Fatalf("CarrySGRPrefix after reset = %q, want empty", got)
	}
}

func TestSelectPreviewTailCarriesColorAndDropsTrailingBlanks(t *testing.T) {
	raw := []string{
		"\x1b[36mcyan header",
		"line 2",
		"line 3",
		"line 4",
		"   \x1b[0m  ",
	}
	tail := SelectPreviewTail(raw, []string{"hdr1", "hdr2"}, 4, 40, 0)
	if len(tail) != 2 {
		t.Fatalf("len(tail) = %d, want 2 (%v)", len(tail), tail)
	}
	if !strings.HasPrefix(tail[0], "\x1b[36m") {
		t.Fatalf("expected carried cyan SGR prefix on %q", tail[0])
	}
	if tail[1] != "line 4" {
		t.Fatalf("tail[1] = %q, want line 4", tail[1])
	}
}

func TestResolveFzfWrapConfig(t *testing.T) {
	t.Setenv("FZF_DEFAULT_OPTS_FILE", "")
	t.Setenv("FZF_DEFAULT_OPTS", "--wrap-sign='>> ' --tabstop=4")
	sw, ts := ResolveFzfWrapConfig()
	if sw != 3 || ts != 4 {
		t.Fatalf("ResolveFzfWrapConfig = (%d, %d), want (3, 4)", sw, ts)
	}
}

func TestPipeHangupWatcherDetectsClosedReader(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	watcher := NewPipeHangupWatcher(int(w.Fd()), true)
	defer watcher.Close()
	if watcher.IsClosed() {
		t.Fatal("pipe should not be closed while reader is open")
	}
	_ = r.Close()
	if !watcher.WaitClosed(200 * time.Millisecond) {
		t.Fatal("expected WaitClosed to detect closed reader")
	}
}

func TestFormatFleetSessionsLines(t *testing.T) {
	t.Setenv("IDE_NERD_FONTS", "0")
	esc := map[string]string{
		"BLUE": "", "CYAN": "", "GREEN": "", "ORANGE": "", "YELLOW": "",
		"BASE0": "", "BASE01": "", "BASE1": "", "RESET": "",
	}
	entries := []fleet.Entry{
		{
			Sess: "proj-a", AICLI: "agy", State: "ATTN", StateLabel: "ATTN 2m",
			NeedsAttn: true, ShortPath: "~/proj-a", GitBranch: "main", GitDirty: true,
			WorktreePeers: []string{"proj-b"}, QuitErr: "Unsaved",
		},
	}
	rows := FormatFleetSessionsLines(entries, esc, 100)
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	if !strings.HasPrefix(rows[0], "proj-a\t! proj-a") ||
		!strings.Contains(rows[0], "[unsaved]") ||
		!strings.Contains(rows[0], "main*") {
		t.Fatalf("unexpected row format: %q", rows[0])
	}
}

type fakeRunner struct {
	calls [][]string
	fn    func(args ...string) (string, int)
}

func (f *fakeRunner) Run(args ...string) (string, int) {
	f.calls = append(f.calls, append([]string(nil), args...))
	if f.fn != nil {
		return f.fn(args...)
	}
	return "", 0
}

func TestWriteSlotTTYViewportAndPreviewFrame(t *testing.T) {
	tmp := t.TempDir()
	ttyFile := filepath.Join(tmp, "slot.tty")
	_ = os.WriteFile(ttyFile, nil, 0o600)

	fr := &fakeRunner{}
	sFields := make([]string, len(fleet.SessionFmtFields))
	sFields[0] = "proj-a"
	sFields[4] = "1"
	sFields[7] = "%1"
	sFields[9] = "agy"
	sFields[12] = "approval"
	sFields[13] = "1"
	pFields := make([]string, len(fleet.PaneFmtFields))
	pFields[0] = "proj-a"
	pFields[1] = "@1"
	pFields[2] = "ide"
	pFields[3] = "%1"
	pFields[4] = "1"
	pFields[5] = "1"
	pFields[6] = "1"
	pFields[8] = "ai"
	pFields[10] = "agy"

	fr.fn = func(args ...string) (string, int) {
		joined := strings.Join(args, " ")
		switch args[0] {
		case "capture-pane":
			return "line 1\nline 2\nline 3\n", 0
		case "list-sessions":
			if strings.Contains(joined, "SESS"+constants.TmuxSep) {
				return "SESS" + constants.TmuxSep + strings.Join(sFields, constants.TmuxSep) + "\n" +
					"PANE" + constants.TmuxSep + strings.Join(pFields, constants.TmuxSep) + "\n", 0
			}
			return "proj-a\n", 0
		case "has-session":
			return "", 0
		}
		return "", 0
	}
	tc := &tmux.Client{Runner: fr}
	esc := map[string]string{
		"BLUE": "", "CYAN": "", "GREEN": "", "ORANGE": "", "YELLOW": "",
		"BASE0": "", "BASE01": "", "BASE1": "", "RESET": "",
	}

	got := WriteSlotTTYViewport(tc, ttyFile, 60, 10, "%1", esc, "")
	if !strings.Contains(got, "line 1") {
		t.Fatalf("WriteSlotTTYViewport = %q, want line 1", got)
	}
	// Deduplicated payload returns cached value without re-writing
	if got2 := WriteSlotTTYViewport(tc, ttyFile, 60, 10, "%1", esc, got); got2 != got {
		t.Fatalf("expected deduplicated return, got %q", got2)
	}
	raw, err := os.ReadFile(ttyFile)
	if err != nil || !strings.Contains(string(raw), "line 3") {
		t.Fatalf("slot tty file = (%q, %v)", string(raw), err)
	}

	// Build preview frame + header + interval
	hdr := FormatSessionPreviewHeader(
		fleet.Entry{Sess: "proj-a", AICLI: "agy", State: "ATTN", NeedsAttn: true, ActiveRole: "ai"},
		esc, "main", true, "+1", "Unsaved buffers", []string{"proj-b"},
	)
	if !strings.Contains(strings.Join(hdr, "\n"), "proj-a") {
		t.Fatalf("FormatSessionPreviewHeader = %v", hdr)
	}
	if ResolvePreviewInterval(0.5) <= 0 {
		t.Fatal("expected positive ResolvePreviewInterval")
	}
	frame, dead := buildSessionPreviewFrame(tc, "proj-a", newPreviewCache(), time.Second, false)
	if dead || !strings.Contains(frame, "proj-a") || !strings.Contains(frame, "line 2") {
		t.Fatalf("buildSessionPreviewFrame(dead=%v) unexpected: %q", dead, frame)
	}
}
