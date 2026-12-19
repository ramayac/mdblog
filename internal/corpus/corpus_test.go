package corpus

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseDocumentAndWordCount(t *testing.T) {
	raw := "---\r\ntitle: Hola Mundo\r\ndate: 2026-04-05\r\ntags: Música, Creative Commons, #NokiaTalk\r\ndraft: false\r\n---\r\n\r\nHello [world](https://example.com)!\r\n\r\n![pic](https://example.com/a.png)\r\n\r\n```go\nfmt.Println(\"ignored\")\n```\r\n\r\nVisit https://example.com/test now.\r\n"

	doc := ParseDocument("/tmp/a.md", "writings/a.md", raw)
	if doc.Title != "Hola Mundo" {
		t.Fatalf("Title = %q, want Hola Mundo", doc.Title)
	}
	if doc.Year != "2026" {
		t.Fatalf("Year = %q, want 2026", doc.Year)
	}
	if doc.Category != "writings" {
		t.Fatalf("Category = %q, want writings", doc.Category)
	}
	wantTags := []string{"Música", "Creative Commons", "#NokiaTalk"}
	if !reflect.DeepEqual(doc.Tags, wantTags) {
		t.Fatalf("Tags = %v, want %v", doc.Tags, wantTags)
	}
	// Clean prose words: "hello", "world", "visit", "now" = 4
	if doc.WordCount != 4 {
		t.Fatalf("WordCount = %d, want 4", doc.WordCount)
	}
	if !doc.HasCode || !doc.HasImage || doc.HasVideo {
		t.Fatalf("flags = code:%v img:%v vid:%v, want true/true/false", doc.HasCode, doc.HasImage, doc.HasVideo)
	}
}

func TestParseDocumentYAMLListTags(t *testing.T) {
	raw := "---\ntitle: List\ndate: 2026-01-01\ntags:\n  - go\n  - open-source\n---\nOne two three.\n"
	doc := ParseDocument("/tmp/list.md", "list.md", raw)
	want := []string{"go", "open-source"}
	if !reflect.DeepEqual(doc.Tags, want) {
		t.Fatalf("Tags = %v, want %v", doc.Tags, want)
	}
	if doc.Category != "" {
		t.Fatalf("Category = %q, want empty", doc.Category)
	}
}

func TestNormalizeTag(t *testing.T) {
	cases := map[string]string{
		"Música":                 "musica",
		"diseño":                 "diseno",
		"Creative Commons":       "creative-commons",
		"#NokiaTalk":             "nokiatalk",
		"  web  2.0 ":            "web-2.0",
		".NET":                   ".net",
		"last.fm":                "last.fm",
		"año_nuevo":              "ano-nuevo",
		"Marketing de Productos": "marketing-de-productos",
	}
	for in, want := range cases {
		if got := NormalizeTag(in); got != want {
			t.Errorf("NormalizeTag(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPlanTagCleanupAndApply(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "post1.md")
	p2 := filepath.Join(dir, "post2.md")
	p3 := filepath.Join(dir, "post3.md")

	c1 := "---\ntitle: Post 1\ntags: Programador, interesante, código, Música\n---\nBody line with tags: untouched\n"
	c2 := "---\ntitle: Post 2\ntags: fun, bad\n---\nOnly reaction tags.\n"
	c3 := "---\ntitle: Post 3\ntags:\n---\nNo tags.\n"

	for path, content := range map[string]string{p1: c1, p2: c2, p3: c3} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	docs, err := ScanDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	stats := ComputeStats(docs)
	if stats.TotalDocs != 3 {
		t.Fatalf("TotalDocs = %d, want 3", stats.TotalDocs)
	}
	if len(stats.UntaggedPaths) != 1 || stats.UntaggedPaths[0] != "post3.md" {
		t.Fatalf("UntaggedPaths = %v, want [post3.md]", stats.UntaggedPaths)
	}

	policy := TagPolicy{
		Drop: map[string]bool{
			"interesante": true,
			"fun":         true,
			"bad":         true,
		},
		Aliases: map[string]string{
			"programador": "programacion",
			"codigo":      "programacion",
		},
	}

	plan := PlanTagCleanup(docs, policy)
	if plan.ChangedDocs != 2 {
		t.Fatalf("ChangedDocs = %d, want 2", plan.ChangedDocs)
	}
	if len(plan.BecameEmpty) != 1 || plan.BecameEmpty[0] != "post2.md" {
		t.Fatalf("BecameEmpty = %v, want [post2.md]", plan.BecameEmpty)
	}
	if len(plan.AlreadyUntagged) != 1 || plan.AlreadyUntagged[0] != "post3.md" {
		t.Fatalf("AlreadyUntagged = %v, want [post3.md]", plan.AlreadyUntagged)
	}

	// Verify post1 deduplicates programador + codigo -> programacion
	var ch1 TagChange
	for _, ch := range plan.Changes {
		if ch.RelPath == "post1.md" {
			ch1 = ch
		}
	}
	wantAfter := []string{"programacion", "musica"}
	if !reflect.DeepEqual(ch1.After, wantAfter) {
		t.Fatalf("post1 After = %v, want %v", ch1.After, wantAfter)
	}

	// Apply with allowEmpty=false should update post1 only and skip post2
	updated, err := ApplyTagPlan(plan, false)
	if err != nil {
		t.Fatal(err)
	}
	if updated != 1 {
		t.Fatalf("updated = %d, want 1", updated)
	}

	got1, _ := os.ReadFile(p1)
	if !strings.Contains(string(got1), "tags: programacion, musica\n") {
		t.Fatalf("post1 frontmatter not updated properly:\n%s", string(got1))
	}
	if !strings.Contains(string(got1), "Body line with tags: untouched\n") {
		t.Fatalf("post1 body was unexpectedly modified:\n%s", string(got1))
	}

	got2, _ := os.ReadFile(p2)
	if string(got2) != c2 {
		t.Fatalf("post2 should have been skipped when allowEmpty=false")
	}
}
