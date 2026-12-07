package sessions

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCollectLauncherDirsIncludesWorkspaceParentAndHome(t *testing.T) {
	tmp := t.TempDir()
	wsParent := filepath.Join(tmp, "ws")
	home := filepath.Join(tmp, "home")
	_ = os.MkdirAll(filepath.Join(wsParent, "proj-alpha"), 0o755)
	_ = os.MkdirAll(filepath.Join(wsParent, ".hidden"), 0o755)
	_ = os.MkdirAll(filepath.Join(home, "notes"), 0o755)

	t.Setenv("HOME", home)
	t.Setenv("IDE_WORKSPACE_PARENT", wsParent)
	t.Setenv("IDE_WORKSPACE_DIRS", "")
	t.Setenv("IDE_LINK_RULES", filepath.Join(tmp, "missing-links.sh"))
	t.Setenv("IDE_ZOXIDE_BIN", "/nonexistent/zoxide")

	dirs := CollectLauncherDirs()
	foundAlpha, foundNotes, foundHidden := false, false, false
	for _, d := range dirs {
		switch filepath.Base(d) {
		case "proj-alpha":
			foundAlpha = true
		case "notes":
			foundNotes = true
		case ".hidden":
			foundHidden = true
		}
	}
	if !foundAlpha || !foundNotes || foundHidden {
		t.Fatalf("unexpected launcher dirs: %v", dirs)
	}
}

func TestUIHintSepForEnv(t *testing.T) {
	if got := uiHintSepForEnv(map[string]string{"TERM": "xterm-256color"}); got != " · " {
		t.Fatalf("got %q, want ' · '", got)
	}
	if got := uiHintSepForEnv(map[string]string{"TERM": "dumb"}); got != " | " {
		t.Fatalf("got %q, want ' | '", got)
	}
	if got := uiHintSepForEnv(map[string]string{"IDE_ASCII": "1"}); got != " | " {
		t.Fatalf("got %q, want ' | '", got)
	}
}

func TestCollectLauncherDirsFrecencyAndFallback(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	extParent := filepath.Join(tmp, "ext")
	envParent := filepath.Join(tmp, "env")
	homeTop := filepath.Join(home, "local-top")
	homeLow := filepath.Join(home, "local-low")
	homeUnvis := filepath.Join(home, "local-unvis")
	homeHidden := filepath.Join(home, ".hidden-dir")
	wsFrec := filepath.Join(extParent, "ws-frecency")
	wsUnvis := filepath.Join(extParent, "ws-unvisited")
	wsDeleted := filepath.Join(extParent, "ws-deleted")
	wsEnvOnly := filepath.Join(envParent, "ws-env-only")

	for _, d := range []string{
		homeTop, homeLow, homeUnvis, homeHidden,
		filepath.Join(wsFrec, "src_tree", "deep", "pkg"),
		filepath.Join(wsUnvis, "src_tree"),
		wsEnvOnly,
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	rulesPath := filepath.Join(tmp, "links.sh")
	rulesBody := "ide_workspace_dirs() {\n  printf '%s\\n' '" + wsFrec + "' '" + wsUnvis + "' '" + wsDeleted + "'\n}\n"
	if err := os.WriteFile(rulesPath, []byte(rulesBody), 0o644); err != nil {
		t.Fatal(err)
	}

	zoxAll := filepath.Join(tmp, "zox-all.sh")
	zoxAllBody := "#!/bin/sh\nif [ \"$1\" = \"query\" ] && [ \"$2\" = \"-l\" ] && [ \"${3:-}\" = \"--all\" ]; then\n" +
		"  printf '%s\\n' '" + homeTop + "' '" + filepath.Join(wsDeleted, "src_tree") + "' '" +
		filepath.Join(wsFrec, "src_tree", "deep", "pkg") + "' '" + homeLow + "'\n  exit 0\nfi\nexit 1\n"
	if err := os.WriteFile(zoxAll, []byte(zoxAllBody), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", home)
	t.Setenv("IDE_WORKSPACE_PARENT", "")
	t.Setenv("IDE_LINK_RULES", rulesPath)
	t.Setenv("IDE_WORKSPACE_DIRS", wsEnvOnly+":"+filepath.Join(envParent, "missing-env-ws"))
	t.Setenv("IDE_ZOXIDE_BIN", zoxAll)

	got := CollectLauncherDirs()
	if len(got) < 3 || got[0] != homeTop || got[1] != wsFrec || got[2] != homeLow {
		t.Fatalf("unexpected frecency top-3: %v", got)
	}
	indexOf := func(s string) int {
		for i, v := range got {
			if v == s {
				return i
			}
		}
		return -1
	}
	if indexOf(wsUnvis) < 0 || indexOf(wsEnvOnly) < 0 || indexOf(homeUnvis) < 0 {
		t.Fatalf("missing expected unvisited/env roots: %v", got)
	}
	if indexOf(wsDeleted) >= 0 || indexOf(homeHidden) >= 0 {
		t.Fatalf("dead or hidden dir leaked: %v", got)
	}
	if !(indexOf(homeLow) < indexOf(wsUnvis) && indexOf(wsUnvis) < indexOf(homeUnvis)) {
		t.Fatalf("unexpected tail ordering: %v", got)
	}

	// Fallback to `zoxide query -l` when `--all` exits non-zero.
	zoxNoAll := filepath.Join(tmp, "zox-noall.sh")
	zoxNoAllBody := "#!/bin/sh\n" +
		"if [ \"$1\" = \"query\" ] && [ \"$2\" = \"-l\" ] && [ \"${3:-}\" = \"--all\" ]; then exit 2; fi\n" +
		"if [ \"$1\" = \"query\" ] && [ \"$2\" = \"-l\" ]; then printf '%s\\n' '" + homeLow + "'; exit 0; fi\n" +
		"exit 1\n"
	if err := os.WriteFile(zoxNoAll, []byte(zoxNoAllBody), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("IDE_ZOXIDE_BIN", zoxNoAll)
	t.Setenv("IDE_WORKSPACE_DIRS", "")
	gotFB := CollectLauncherDirs()
	if len(gotFB) == 0 || gotFB[0] != homeLow {
		t.Fatalf("zoxide --all fallback failed: %v", gotFB)
	}
}
