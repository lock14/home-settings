package launcher

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lock14/home-settings/internal/ansi"
	"github.com/lock14/home-settings/internal/tmux"
)

func TestDecodeCSIUOrModOther(t *testing.T) {
	cases := []struct {
		in   string
		kind string
		text string
		ok   bool
	}{
		{"27u", "esc", "", true},
		{"13u", "enter", "", true},
		{"9;2u", "shift-tab", "", true},
		{"111;3u", "alt-o", "", true},
		{"98;3u", "word-left", "", true},
		{"27;3;119~", "alt-w", "", true},
		{"27;2;9~", "shift-tab", "", true},
		{"bogus", "", "", false},
	}
	for _, tc := range cases {
		k, txt, ok := DecodeCSIUOrModOther(tc.in)
		if ok != tc.ok || k != tc.kind || txt != tc.text {
			t.Errorf(
				"DecodeCSIUOrModOther(%q) = (%q,%q,%v), want (%q,%q,%v)",
				tc.in, k, txt, ok, tc.kind, tc.text, tc.ok,
			)
		}
	}
}

func TestReadTTYKeyFromPipe(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	defer func() { _ = w.Close() }()

	_, _ = w.Write([]byte("\x1b[200~hello\nworld\x1b[201~\x1b[1;5D\x1boé"))
	fd := int(r.Fd())

	k, txt := ReadTTYKey(fd)
	if k != "text" || txt != "helloworld" {
		t.Fatalf("bracketed paste = (%q,%q), want (text,helloworld)", k, txt)
	}
	k, _ = ReadTTYKey(fd)
	if k != "word-left" {
		t.Fatalf("ctrl-left = %q, want word-left", k)
	}
	k, _ = ReadTTYKey(fd)
	if k != "alt-o" {
		t.Fatalf("alt-o = %q, want alt-o", k)
	}
	k, txt = ReadTTYKey(fd)
	if k != "text" || txt != "é" {
		t.Fatalf("utf8 rune = (%q,%q), want (text,é)", k, txt)
	}
}

func TestFitANSICardCellAndDeletePrevWord(t *testing.T) {
	got := FitANSICardCell("\x1b[36mabcdefghij\x1b[0m", 6, "\x1b[0m", "…")
	if ansi.VisibleWidth(got) != 6 {
		t.Fatalf("visible width = %d, want 6 (%q)", ansi.VisibleWidth(got), got)
	}
	if !strings.Contains(got, "abcde…") {
		t.Fatalf("unexpected truncated cell: %q", got)
	}
	chars, cur := DeletePrevWord([]rune("foo/bar_baz"), 11)
	if string(chars) != "foo/bar_" || cur != 8 {
		t.Fatalf("DeletePrevWord = (%q, %d), want (foo/bar_, 8)", string(chars), cur)
	}
}

func TestPreviewCreateTarget(t *testing.T) {
	tmp := t.TempDir()
	sub := filepath.Join(tmp, "existing")
	_ = os.Mkdir(sub, 0o755)
	msg, exists := PreviewCreateTarget("existing", false, tmp)
	if !exists || !strings.Contains(msg, "(exists)") {
		t.Fatalf("existing target = (%q, %v)", msg, exists)
	}
	bad, _ := PreviewCreateTarget("../escape", false, tmp)
	if !strings.Contains(bad, "invalid") {
		t.Fatalf("expected invalid '..' warning, got %q", bad)
	}

	t.Setenv("IDE_WORKSPACE_PARENT", "")
	jjRoot := filepath.Join(tmp, "repo")
	jjMsg, jjExists := PreviewCreateTargetWithJJ("worker-2", false, tmp, jjRoot)
	if jjExists || !strings.Contains(jjMsg, "(jj workspace)") {
		t.Fatalf("jj workspace target = (%q, %v)", jjMsg, jjExists)
	}
	nestedMsg, _ := PreviewCreateTargetWithJJ(filepath.Join(jjRoot, "nested"), false, tmp, jjRoot)
	if !strings.Contains(nestedMsg, "cannot nest") {
		t.Fatalf("expected nested jj warning, got %q", nestedMsg)
	}
}

type noopRunner struct{}

func (noopRunner) Run(_ ...string) (string, int) { return "", 1 }

func TestRenderDirectoryPreview(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	t.Setenv("IDE_NERD_FONTS", "0")
	t.Setenv("IDE_ASCII", "1")
	tmp := t.TempDir()
	_ = os.Mkdir(filepath.Join(tmp, "alpha"), 0o755)
	_ = os.WriteFile(filepath.Join(tmp, "README.md"), []byte("hi"), 0o644)

	var buf bytes.Buffer
	tc := &tmux.Client{Runner: noopRunner{}}
	if rc := RenderDirectoryPreview(tc, tmp, "", &buf); rc != 0 {
		t.Fatalf("rc = %d, want 0", rc)
	}
	out := buf.String()
	if !strings.Contains(out, "Path     :") || !strings.Contains(out, "alpha/") || !strings.Contains(out, "README.md") {
		t.Fatalf("unexpected directory preview:\n%s", out)
	}
}
