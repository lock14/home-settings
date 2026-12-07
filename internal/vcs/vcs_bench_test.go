package vcs

import (
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkBuildForgePRURL(b *testing.B) {
	cases := [][3]string{
		{"git@github.com:example-org/home-settings.git", "42", ""},
		{"https://gitlab.example.com/group/sub/project.git", "108", ""},
		{"ssh://git@stash.example.com:7999/proj/repo.git", "7", "bitbucket-server"},
		{"git@bitbucket.org:team/service.git", "19", ""},
		{"https://codeberg.org/dev/tool.git", "3", ""},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c := cases[i%len(cases)]
		if got := BuildForgePRURL(c[0], c[1], c[2]); got == "" {
			b.Fatalf("empty PR URL for %v", c)
		}
	}
}

func BenchmarkParseGitConfig(b *testing.B) {
	dir := b.TempDir()
	cfgPath := filepath.Join(dir, "config")
	sample := `[core]
	repositoryformatversion = 0
	filemode = true
	bare = false
[remote "origin"]
	url = git@github.com:example-org/home-settings.git
	fetch = +refs/heads/*:refs/remotes/origin/*
[remote "upstream"]
	url = https://gitlab.example.com/team/service.git
[branch "feat/go-rigor"]
	remote = origin
	merge = refs/heads/feat/go-rigor
	github-pr-owner-number = example-org#42
[url "ssh://git@github.com/"]
	insteadOf = https://github.com/
`
	if err := os.WriteFile(cfgPath, []byte(sample), 0o600); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		acc := &cfgAccumulator{
			branch:       "feat/go-rigor",
			gitDirCands:  []string{dir},
			remoteURLs:   make(map[string]string),
			remoteForges: make(map[string]string),
			insteadOf:    make(map[string]string),
			seenCfgs:     make(map[string]bool),
		}
		acc.parseFile(cfgPath, true, 0)
		if acc.remoteURLs["origin"] == "" {
			b.Fatal("expected parsed origin remote")
		}
	}
}
