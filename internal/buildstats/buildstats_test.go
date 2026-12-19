package buildstats

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ramayac/mdblog/internal/blog"
	"github.com/ramayac/mdblog/internal/buildindex"
	"github.com/ramayac/mdblog/internal/config"
)

func makeTestConfig(t *testing.T) *config.Config {
	t.Helper()
	dir := t.TempDir()
	return &config.Config{
		BlogName:      "Test Blog",
		PostsDir:      dir,
		PostIndexFile: filepath.Join(dir, "content.index.json"),
		DateFormat:    "2006-01-02",
		Categories: map[string]config.Category{
			"tech": {BlogName: "Tech", Folder: "tech", Index: true},
		},
		Stats: config.StatsConfig{
			Enabled:    true,
			OutputFile: filepath.Join(dir, "stats.json"),
		},
	}
}

func writePost(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestBuild_WritesExpectedJSON(t *testing.T) {
	cfg := makeTestConfig(t)
	techDir := filepath.Join(cfg.PostsDir, "tech")
	writePost(t, techDir, "2026-01-01-first.md",
		"---\ntitle: First\ndate: 2026-01-01\ntags: go, lambda\n---\nBody.")
	writePost(t, techDir, "2026-01-02-second.md",
		"---\ntitle: Second\ndate: 2026-01-02\ntags: Go, docker\ndraft: false\n---\nBody.")
	writePost(t, techDir, "2026-01-03-wip.md",
		"---\ntitle: WIP\ndate: 2026-01-03\ntags: private-tag\ndraft: true\n---\nDraft.")

	if err := buildindex.Build(cfg); err != nil {
		t.Fatalf("buildindex.Build: %v", err)
	}
	if err := Build(cfg); err != nil {
		t.Fatalf("buildstats.Build: %v", err)
	}

	raw, err := os.ReadFile(cfg.Stats.OutputFile)
	if err != nil {
		t.Fatalf("read stats.json: %v", err)
	}

	var got blog.Stats
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal stats.json: %v", err)
	}
	want := blog.Stats{
		Status:  "ok",
		Posts:   2,
		Tags:    3,
		Drafts:  1,
		Version: blog.BuildVersion,
		Commit:  blog.BuildCommit,
	}
	if got != want {
		t.Errorf("stats = %+v, want %+v", got, want)
	}

	// Ensure only the 6 expected public keys exist in the JSON object.
	var rawMap map[string]any
	if err := json.Unmarshal(raw, &rawMap); err != nil {
		t.Fatalf("unmarshal raw map: %v", err)
	}
	if len(rawMap) != 6 {
		t.Errorf("expected 6 JSON keys, got %d: %v", len(rawMap), rawMap)
	}
}

func TestBuild_DisabledSkipsOutput(t *testing.T) {
	cfg := makeTestConfig(t)
	cfg.Stats.Enabled = false

	if err := Build(cfg); err != nil {
		t.Fatalf("Build returned error when disabled: %v", err)
	}
	if _, err := os.Stat(cfg.Stats.OutputFile); !os.IsNotExist(err) {
		t.Errorf("expected no stats file when disabled, got err=%v", err)
	}
}

func TestBuild_MissingIndexReturnsError(t *testing.T) {
	cfg := makeTestConfig(t)
	if err := Build(cfg); err == nil {
		t.Error("expected error when post index file is missing")
	}
}
