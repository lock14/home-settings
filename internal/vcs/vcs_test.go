package vcs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildForgePRURLAllFiveForges(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		pr   string
		hint string
		want string
	}{
		{
			name: "github-ssh",
			raw:  "git@github.com:lock14/home-settings.git",
			pr:   "42",
			want: "https://github.com/lock14/home-settings/pull/42",
		},
		{
			name: "github-https",
			raw:  "https://github.com/lock14/home-settings.git",
			pr:   "7",
			want: "https://github.com/lock14/home-settings/pull/7",
		},
		{
			name: "gitlab-nested",
			raw:  "git@gitlab.example.com:team/sub/repo.git",
			pr:   "19",
			want: "https://gitlab.example.com/team/sub/repo/-/merge_requests/19",
		},
		{
			name: "bitbucket-cloud",
			raw:  "git@bitbucket.org:acct/proj.git",
			pr:   "5",
			want: "https://bitbucket.org/acct/proj/pull-requests/5",
		},
		{
			name: "bitbucket-server-scm",
			raw:  "ssh://git@stash.corp.example:7999/scm/eng/app.git",
			pr:   "11",
			want: "https://stash.corp.example/projects/ENG/repos/app/pull-requests/11",
		},
		{
			name: "bitbucket-server-user",
			raw:  "https://bitbucket.internal.example/scm/~alice/tools.git",
			pr:   "3",
			want: "https://bitbucket.internal.example/users/alice/repos/tools/pull-requests/3",
		},
		{
			name: "codeberg-gitea",
			raw:  "https://codeberg.org/org/demo.git",
			pr:   "88",
			want: "https://codeberg.org/org/demo/pulls/88",
		},
		{
			name: "explicit-hint",
			raw:  "git@git.custom.example:team/service.git",
			pr:   "9",
			hint: "gitlab",
			want: "https://git.custom.example/team/service/-/merge_requests/9",
		},
		{
			name: "invalid-pr",
			raw:  "git@github.com:lock14/home-settings.git",
			pr:   "0",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := BuildForgePRURL(tc.raw, tc.pr, tc.hint); got != tc.want {
				t.Fatalf("BuildForgePRURL(%q, %q, %q) = %q, want %q", tc.raw, tc.pr, tc.hint, got, tc.want)
			}
		})
	}
}

func TestResolveGitPRBadgeConfigIncludeIfAndInsteadOf(t *testing.T) {
	root := t.TempDir()
	wt := filepath.Join(root, "work", "demo")
	gitDir := filepath.Join(wt, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	incCfg := filepath.Join(root, "work.gitconfig")
	incData := []byte("[url \"https://gitlab.corp.example/\"]\n\tinsteadOf = corp:\n")
	if err := os.WriteFile(incCfg, incData, 0o644); err != nil {
		t.Fatal(err)
	}
	globalCfg := filepath.Join(root, "global.gitconfig")
	globalData := []byte("[includeIf \"gitdir:" + filepath.Join(root, "work") + "/\"]\n\tpath = " + incCfg + "\n")
	if err := os.WriteFile(globalCfg, globalData, 0o644); err != nil {
		t.Fatal(err)
	}
	repoCfg := filepath.Join(gitDir, "config")
	if err := os.WriteFile(repoCfg, []byte(`
[remote "origin"]
	url = corp:platform/svc.git
[branch "feat/x"]
	remote = origin
	merge = refs/merge-requests/123/head
`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", globalCfg)
	t.Setenv("GIT_PR_CACHE_DIR", filepath.Join(root, "cache"))

	num, url := ResolveGitPRBadge("feat/x", "origin/feat/x", gitDir, gitDir, wt)
	if num != "123" {
		t.Fatalf("PR num = %q, want 123", num)
	}
	wantURL := "https://gitlab.corp.example/platform/svc/-/merge_requests/123"
	if url != wantURL {
		t.Fatalf("PR URL = %q, want %q", url, wantURL)
	}
}

func TestTier05CacheAndStaleMark(t *testing.T) {
	root := t.TempDir()
	wt := filepath.Join(root, "repo")
	gitDir := filepath.Join(wt, ".git")
	cacheDir := filepath.Join(root, "cache")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	repoCfgData := []byte("[remote \"origin\"]\n\turl = git@github.com:lock14/demo.git\n")
	if err := os.WriteFile(filepath.Join(gitDir, "config"), repoCfgData, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "missing-global"))
	t.Setenv("GIT_PR_CACHE_DIR", cacheDir)

	realGD, _ := filepath.EvalSymlinks(gitDir)
	repoKey := repoKeySafeRe.ReplaceAllString(realGD, "_")
	statePath := filepath.Join(cacheDir, repoKey+".state")
	if err := os.WriteFile(statePath, []byte("feat/cache|77||1700000000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath+".lock", []byte("123"), 0o644); err != nil {
		t.Fatal(err)
	}

	num, url := ResolveGitPRBadge("feat/cache", "", gitDir, gitDir, wt)
	if num != "77" || url != "https://github.com/lock14/demo/pull/77" {
		t.Fatalf("Tier 0.5 got (%q, %q)", num, url)
	}

	if !MarkGitPRCacheStale(wt) {
		t.Fatal("MarkGitPRCacheStale returned false")
	}
	if _, err := os.Stat(statePath + ".lock"); !os.IsNotExist(err) {
		t.Fatal("expected .lock file to be removed")
	}
	updated, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updated), "feat/cache|77||0") {
		t.Fatalf("expected timestamp reset to 0, got: %q", string(updated))
	}
}

func TestParseFileSkipsNonRegularInclude(t *testing.T) {
	tmp := t.TempDir()
	cfgPath := filepath.Join(tmp, "config")
	content := "[include]\n\tpath = /dev/null\n[remote \"origin\"]\n\turl = https://github.com/octocat/demo.git\n"
	if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	acc := &cfgAccumulator{
		branch:       "main",
		remoteURLs:   make(map[string]string),
		remoteForges: make(map[string]string),
		insteadOf:    make(map[string]string),
		seenCfgs:     make(map[string]bool),
	}
	acc.parseFile(cfgPath, true, 0)
	if acc.seenCfgs["/dev/null"] {
		t.Fatal("expected /dev/null include to be skipped as non-regular file")
	}
	if acc.remoteURLs["origin"] != "https://github.com/octocat/demo.git" {
		t.Fatalf("origin url = %q", acc.remoteURLs["origin"])
	}
}
