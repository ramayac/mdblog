package blog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ramayac/mdblog/internal/config"
)

func TestGenerateSlug(t *testing.T) {
	cases := []struct{ in, want string }{
		{"2024-01-15-hello-world.md", "2024-01-15-hello-world"},
		{"srbyte-12-34-56-7-8-9-y-el-tiempo.md", "srbyte-12-34-56-7-8-9-y-el-tiempo"},
		{"My_Post File.md", "my-post-file"},
	}
	for _, c := range cases {
		got := generateSlug(c.in)
		if got != c.want {
			t.Errorf("generateSlug(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTitleFromFilename(t *testing.T) {
	cases := []struct{ in, want string }{
		{"2024-01-15-hello-world.md", "Hello world"},
		{"my-post.md", "My post"},
	}
	for _, c := range cases {
		got := titleFromFilename(c.in)
		if got != c.want {
			t.Errorf("titleFromFilename(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestGenerateExcerpt(t *testing.T) {
	html := "<p>Hello <strong>world</strong>, this is a test of the excerpt generator function.</p>"
	got := generateExcerpt(html, 20)
	if len(got) > 23 { // 20 chars + "..."
		t.Errorf("excerpt too long: %q", got)
	}
	if got == "" {
		t.Error("excerpt should not be empty")
	}
}

func makeTestConfig(postsDir string) *config.Config {
	return &config.Config{
		BlogName:          "Test",
		PostsDir:          postsDir,
		PostIndexFile:     filepath.Join(postsDir, "content.index.json"),
		PostsPerPage:      10,
		ExcerptLength:     200,
		DateFormat:        "2006-01-02",
		ShowUncategorized: true,
		Categories: map[string]config.Category{
			"tech": {BlogName: "Tech", Folder: "tech", Index: true},
		},
		Menu: config.MenuConfig{
			Dropdowns: []config.MenuDropdown{
				{
					Label: "Writings",
					Item: []config.MenuCategoryRef{
						{Category: "tech", Order: 1},
					},
				},
			},
		},
	}
}

func writePost(t *testing.T, dir, filename, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, filename), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestGetPostBySlug(t *testing.T) {
	dir := t.TempDir()
	writePost(t, dir, "2024-01-01-test-post.md", "---\ntitle: Test Post\ndate: 2024-01-01\nauthor: Alice\n---\n\nHello world.")

	cfg := makeTestConfig(dir)
	b := New(cfg)

	post := b.GetPostBySlug("2024-01-01-test-post", "")
	if post == nil {
		t.Fatal("expected post, got nil")
	}
	if post.Title != "Test Post" {
		t.Errorf("Title = %q, want %q", post.Title, "Test Post")
	}
	if post.Content == "" {
		t.Error("Content should not be empty")
	}
}

func TestGetPostBySlug_PathTraversal(t *testing.T) {
	cfg := makeTestConfig(t.TempDir())
	b := New(cfg)

	for _, slug := range []string{"../etc/passwd", "foo/bar", `foo\bar`} {
		if b.GetPostBySlug(slug, "") != nil {
			t.Errorf("slug %q should be rejected for path traversal", slug)
		}
	}
}

func TestGetPosts_Scan(t *testing.T) {
	dir := t.TempDir()
	writePost(t, dir, "2024-01-01-alpha.md", "---\ntitle: Alpha\ndate: 2024-01-01\n---\n\nAlpha content.")
	writePost(t, dir, "2024-01-02-beta.md", "---\ntitle: Beta\ndate: 2024-01-02\n---\n\nBeta content.")

	cfg := makeTestConfig(dir)
	cfg.PostIndexFile = filepath.Join(dir, "nonexistent.json") // force filesystem scan
	b := New(cfg)

	list := b.GetPosts(1, "")
	if len(list.Posts) != 2 {
		t.Errorf("expected 2 posts, got %d", len(list.Posts))
	}
	// Newest first
	if list.Posts[0].Date != "2024-01-02" {
		t.Errorf("first post date = %q, want newest 2024-01-02", list.Posts[0].Date)
	}
}

func TestSearchPosts_NoIndex(t *testing.T) {
	cfg := makeTestConfig(t.TempDir())
	cfg.PostIndexFile = filepath.Join(t.TempDir(), "nonexistent.json")
	b := New(cfg)

	list := b.SearchPosts("anything", 1)
	if len(list.Posts) != 0 {
		t.Error("expected no results without index")
	}
}

func TestGetMenu_CategoryLinks(t *testing.T) {
	cfg := makeTestConfig(t.TempDir())
	cfg.MenuLinks = []config.MenuLink{{Label: "Home", URL: "/"}}
	cfg.Menu.Dropdowns[0].Label = "Writings"
	b := New(cfg)

	menu := b.GetMenu()

	// categories are now grouped into a single dropdown item
	var dropdown *MenuLink
	for i := range menu {
		if menu[i].Label == "Writings" {
			dropdown = &menu[i]
			break
		}
	}
	if dropdown == nil {
		t.Fatal("expected a 'Writings' dropdown item in menu")
	}
	if len(dropdown.SubItems) == 0 {
		t.Fatal("expected SubItems in Writings dropdown")
	}
	var techURL string
	for _, sub := range dropdown.SubItems {
		if sub.Label == "Tech" {
			techURL = sub.URL
		}
	}
	if techURL != "/content/tech/" {
		t.Errorf("Tech URL = %q, want /content/tech/", techURL)
	}
}

func TestGetCategories_WithPosts(t *testing.T) {
	dir := t.TempDir()
	techDir := filepath.Join(dir, "tech")
	writePost(t, techDir, "my-post.md", "---\ntitle: A\n---\nContent.")

	cfg := makeTestConfig(dir)
	b := New(cfg)

	cats := b.GetCategories()
	if _, ok := cats["tech"]; !ok {
		t.Fatal("expected 'tech' in categories")
	}
	if cats["tech"].Count != 1 {
		t.Errorf("Count = %d, want 1", cats["tech"].Count)
	}
}

func TestGetCategories_EmptyDir(t *testing.T) {
	dir := t.TempDir()
	// tech folder exists but has no .md files
	if err := os.MkdirAll(filepath.Join(dir, "tech"), 0755); err != nil {
		t.Fatal(err)
	}
	cfg := makeTestConfig(dir)
	b := New(cfg)

	cats := b.GetCategories()
	if _, ok := cats["tech"]; ok {
		t.Error("expected empty category to be excluded")
	}
}

func TestGetCategories_CachingIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	writePost(t, filepath.Join(dir, "tech"), "p.md", "---\ntitle: T\n---\nBody.")
	cfg := makeTestConfig(dir)
	b := New(cfg)

	c1 := b.GetCategories()
	c2 := b.GetCategories()
	if len(c1) != len(c2) {
		t.Error("GetCategories should return same result on second call")
	}
}

func TestGetCategoryBySlug_Found(t *testing.T) {
	dir := t.TempDir()
	writePost(t, filepath.Join(dir, "tech"), "p.md", "---\ntitle: T\n---\nBody.")
	cfg := makeTestConfig(dir)
	b := New(cfg)

	cat := b.GetCategoryBySlug("tech")
	if cat == nil {
		t.Fatal("expected category, got nil")
	}
	if cat.Slug != "tech" {
		t.Errorf("Slug = %q, want 'tech'", cat.Slug)
	}
}

func TestGetCategoriesSorted_FilterIndex(t *testing.T) {
	dir := t.TempDir()
	writePost(t, filepath.Join(dir, "personal"), "p1.md", "---\ntitle: P1\n---\nBody.")
	writePost(t, filepath.Join(dir, "projects"), "pr1.md", "---\ntitle: Pr1\n---\nBody.")
	writePost(t, filepath.Join(dir, "projects/android"), "a1.md", "---\ntitle: A1\n---\nBody.")

	cfg := &config.Config{
		BlogName:      "Test",
		PostsDir:      dir,
		PostIndexFile: filepath.Join(dir, "content.index.json"),
		PostsPerPage:  10,
		Categories: map[string]config.Category{
			"personal": {BlogName: "Personal", Folder: "personal", Index: true},
			"projects": {BlogName: "Projects", Folder: "projects", Index: true},
			"android":  {BlogName: "Android", Folder: "projects/android", Index: false},
		},
	}
	b := New(cfg)

	cats := b.GetCategoriesSorted()
	if len(cats) != 2 {
		t.Fatalf("expected 2 sorted categories, got %d: %v", len(cats), cats)
	}

	foundAndroid := false
	for _, c := range cats {
		if c.Slug == "android" {
			foundAndroid = true
		}
	}
	if foundAndroid {
		t.Error("expected android sub-category to be filtered out of sorted category index list")
	}
}

func TestGetSubCategories(t *testing.T) {
	dir := t.TempDir()
	writePost(t, filepath.Join(dir, "projects"), "pr1.md", "---\ntitle: Pr1\n---\nBody.")
	writePost(t, filepath.Join(dir, "projects/android"), "a1.md", "---\ntitle: A1\n---\nBody.")
	writePost(t, filepath.Join(dir, "projects/tools"), "s1.md", "---\ntitle: S1\n---\nBody.")
	writePost(t, filepath.Join(dir, "personal"), "p1.md", "---\ntitle: P1\n---\nBody.")

	cfg := &config.Config{
		BlogName:      "Test",
		PostsDir:      dir,
		PostIndexFile: filepath.Join(dir, "content.index.json"),
		PostsPerPage:  10,
		Categories: map[string]config.Category{
			"projects": {BlogName: "Projects", Folder: "projects", Index: true},
			"android":  {BlogName: "Android", Folder: "projects/android", Index: false},
			"tools":    {BlogName: "Tools", Folder: "projects/tools", Index: false},
			"personal": {BlogName: "Personal", Folder: "personal", Index: true},
		},
	}
	b := New(cfg)

	subs := b.GetSubCategories("projects")
	if len(subs) != 2 {
		t.Fatalf("expected 2 subcategories, got %d", len(subs))
	}

	// Verify slugs
	if subs[0].Slug != "android" && subs[1].Slug != "android" {
		t.Error("expected 'android' subcategory to be returned")
	}
	if subs[0].Slug != "tools" && subs[1].Slug != "tools" {
		t.Error("expected 'tools' subcategory to be returned")
	}

	// Verify that personal is not a subcategory of projects
	for _, sub := range subs {
		if sub.Slug == "personal" {
			t.Error("personal should not be a subcategory of projects")
		}
	}
}

func TestGetCategories_IgnoresUnconfiguredSubfolders(t *testing.T) {
	dir := t.TempDir()
	writePost(t, filepath.Join(dir, "projects/tools"), "tool1.md", "---\ntitle: Tool 1\n---\nBody.")
	writePost(t, filepath.Join(dir, "projects/android"), "orphan.md", "---\ntitle: Orphan\n---\nBody.")

	cfg := &config.Config{
		BlogName:      "Test",
		PostsDir:      dir,
		PostIndexFile: filepath.Join(dir, "content.index.json"),
		PostsPerPage:  10,
		Categories: map[string]config.Category{
			"projects": {BlogName: "Projects", Folder: "projects", Index: true},
			"tools":    {BlogName: "Tools", Folder: "projects/tools", Index: false},
		},
	}
	b := New(cfg)

	cats := b.GetCategories()
	proj, ok := cats["projects"]
	if !ok {
		t.Fatal("expected 'projects' category to be present")
	}
	if proj.Count != 1 {
		t.Errorf("projects Count = %d, want 1 (unconfigured subfolder projects/android must not be counted)", proj.Count)
	}
	if tools, ok := cats["tools"]; !ok || tools.Count != 1 {
		t.Errorf("tools = %+v, want Count 1", tools)
	}
}

func TestGetCategoryBySlug_NotFound(t *testing.T) {
	cfg := makeTestConfig(t.TempDir())
	b := New(cfg)

	if b.GetCategoryBySlug("nonexistent") != nil {
		t.Error("expected nil for unknown slug")
	}
}

func TestParseMarkdown(t *testing.T) {
	cfg := makeTestConfig(t.TempDir())
	b := New(cfg)
	html := b.ParseMarkdown("**bold** text")
	if html == "" {
		t.Error("expected non-empty HTML")
	}
	if !strings.Contains(html, "<strong>bold</strong>") {
		t.Errorf("expected <strong>, got: %s", html)
	}
}

func TestGetVersionInfo(t *testing.T) {
	BuildVersion = "v1.2.3"
	BuildCommit = "abc123"
	BuildDate = "2024-01-01"
	t.Cleanup(func() { BuildVersion = ""; BuildCommit = ""; BuildDate = "" })

	cfg := makeTestConfig(t.TempDir())
	b := New(cfg)
	vi := b.GetVersionInfo()

	if vi.Version != "v1.2.3" {
		t.Errorf("Version = %q, want v1.2.3", vi.Version)
	}
	if vi.Commit != "abc123" {
		t.Errorf("Commit = %q, want abc123", vi.Commit)
	}
}

func TestGetConfig(t *testing.T) {
	cfg := makeTestConfig(t.TempDir())
	b := New(cfg)
	if b.GetConfig() != cfg {
		t.Error("GetConfig should return the same pointer")
	}
}

func TestBuildPagination(t *testing.T) {
	cfg := makeTestConfig(t.TempDir())
	b := New(cfg)

	p := b.buildPagination(2, 5)
	if p.Current != 2 || p.Total != 5 {
		t.Errorf("Current/Total = %d/%d, want 2/5", p.Current, p.Total)
	}
	if !p.HasNext || !p.HasPrev {
		t.Error("page 2 of 5 should have both prev and next")
	}
	if p.Next != 3 || p.Prev != 1 {
		t.Errorf("Next/Prev = %d/%d, want 3/1", p.Next, p.Prev)
	}

	p1 := b.buildPagination(1, 1)
	if p1.HasNext || p1.HasPrev {
		t.Error("single page should have no next/prev")
	}
}

func TestGetPosts_WithIndex(t *testing.T) {
	dir := t.TempDir()
	techDir := filepath.Join(dir, "tech")
	writePost(t, techDir, "2024-01-01-first.md", "---\ntitle: First\ndate: 2024-01-01\nauthor: A\ntags: go\ndescription: desc\n---\nText.")
	writePost(t, techDir, "2024-06-01-second.md", "---\ntitle: Second\ndate: 2024-06-01\nauthor: A\ntags: go\ndescription: desc2\n---\nText2.")

	cfg := makeTestConfig(dir)

	// Build the index so GetPosts can use it
	import_buildindex := func() {
		// Write a minimal hand-crafted index to avoid importing buildindex (cycle risk)
		idx := `[
			{"slug":"2024-06-01-second","title":"Second","date":"2024-06-01","author":"A","tags":"go","excerpt":"Text2.","category_slug":"tech","source_path":"tech/2024-06-01-second.md","filename":"2024-06-01-second.md"},
			{"slug":"2024-01-01-first","title":"First","date":"2024-01-01","author":"A","tags":"go","excerpt":"Text.","category_slug":"tech","source_path":"tech/2024-01-01-first.md","filename":"2024-01-01-first.md"}
		]`
		_ = os.WriteFile(cfg.PostIndexFile, []byte(idx), 0644)
	}
	import_buildindex()

	b := New(cfg)
	list := b.GetPosts(1, "tech")

	if len(list.Posts) != 2 {
		t.Fatalf("expected 2 posts, got %d", len(list.Posts))
	}
	if list.Posts[0].Date != "2024-06-01" {
		t.Errorf("first post date = %q, want newest first", list.Posts[0].Date)
	}
}

func TestGetPosts_Pagination(t *testing.T) {
	dir := t.TempDir()
	cfg := makeTestConfig(dir)
	cfg.PostsPerPage = 1
	cfg.PostIndexFile = filepath.Join(dir, "nonexistent.json") // force scan

	techDir := filepath.Join(dir, "tech")
	for i := 0; i < 3; i++ {
		name := fmt.Sprintf("2024-01-%02d-post-%d.md", i+1, i)
		content := fmt.Sprintf("---\ntitle: Post %d\ndate: 2024-01-%02d\n---\nContent.", i, i+1)
		writePost(t, techDir, name, content)
	}

	b := New(cfg)
	page1 := b.GetPosts(1, "tech")
	if len(page1.Posts) != 1 {
		t.Errorf("page 1: expected 1 post, got %d", len(page1.Posts))
	}
	if !page1.Pagination.HasNext {
		t.Error("page 1 should have next page")
	}
	if page1.Pagination.HasPrev {
		t.Error("page 1 should not have prev page")
	}
}

func TestSearchPosts_Matches(t *testing.T) {
	dir := t.TempDir()
	cfg := makeTestConfig(dir)
	idx := `[
		{"slug":"a","title":"Go Programming","date":"2024-01-01","tags":"go","excerpt":"Learn Go today.","category_slug":"tech","filename":"a.md","source_path":"tech/a.md"},
		{"slug":"b","title":"Python Basics","date":"2024-01-02","tags":"python","excerpt":"Learn Python.","category_slug":"tech","filename":"b.md","source_path":"tech/b.md"}
	]`
	_ = os.WriteFile(cfg.PostIndexFile, []byte(idx), 0644)

	b := New(cfg)
	list := b.SearchPosts("go", 1)

	if len(list.Posts) != 1 {
		t.Fatalf("expected 1 result for 'go', got %d", len(list.Posts))
	}
	if list.Posts[0].Title != "Go Programming" {
		t.Errorf("unexpected match: %q", list.Posts[0].Title)
	}
	if list.TotalMatches != 1 {
		t.Errorf("TotalMatches = %d, want 1", list.TotalMatches)
	}
}

func TestSearchPosts_EmptyQuery(t *testing.T) {
	dir := t.TempDir()
	cfg := makeTestConfig(dir)
	_ = os.WriteFile(cfg.PostIndexFile, []byte(`[{"slug":"a","title":"A","date":"2024-01-01","filename":"a.md"}]`), 0644)
	b := New(cfg)

	list := b.SearchPosts("", 1)
	if len(list.Posts) != 0 {
		t.Error("empty query should return no results")
	}
}

func TestSearchPosts_CaseInsensitive(t *testing.T) {
	dir := t.TempDir()
	cfg := makeTestConfig(dir)
	idx := `[{"slug":"a","title":"Golang Rocks","date":"2024-01-01","tags":"","excerpt":"","category_slug":"tech","filename":"a.md","source_path":"tech/a.md"}]`
	_ = os.WriteFile(cfg.PostIndexFile, []byte(idx), 0644)
	b := New(cfg)

	list := b.SearchPosts("GOLANG", 1)
	if len(list.Posts) != 1 {
		t.Errorf("case-insensitive search for 'GOLANG' should match, got %d results", len(list.Posts))
	}
}

func TestGetPostBySlug_WithCategory(t *testing.T) {
	dir := t.TempDir()
	techDir := filepath.Join(dir, "tech")
	writePost(t, techDir, "my-article.md", "---\ntitle: My Article\ndate: 2024-03-01\nauthor: Bob\n---\n\nContent here.")

	cfg := makeTestConfig(dir)
	b := New(cfg)

	post := b.GetPostBySlug("my-article", "tech")
	if post == nil {
		t.Fatal("expected post, got nil")
	}
	if post.Title != "My Article" {
		t.Errorf("Title = %q, want 'My Article'", post.Title)
	}
	if post.CategorySlug != "tech" {
		t.Errorf("CategorySlug = %q, want 'tech'", post.CategorySlug)
	}
	if post.Category == nil {
		t.Error("Category should be populated")
	}
}

func TestGetPostBySlug_UnknownCategory(t *testing.T) {
	cfg := makeTestConfig(t.TempDir())
	b := New(cfg)

	if post := b.GetPostBySlug("anything", "unknown-cat"); post != nil {
		t.Error("expected nil for unknown category")
	}
}

func TestGetPostBySlug_NotFound(t *testing.T) {
	cfg := makeTestConfig(t.TempDir())
	b := New(cfg)

	if post := b.GetPostBySlug("does-not-exist", ""); post != nil {
		t.Error("expected nil for missing post")
	}
}

func TestGetPostBySlug_DateFallback(t *testing.T) {
	// Post with no date in front matter — should fall back to file mtime
	dir := t.TempDir()
	writePost(t, dir, "no-date.md", "---\ntitle: No Date\n---\n\nContent.")

	cfg := makeTestConfig(dir)
	b := New(cfg)

	post := b.GetPostBySlug("no-date", "")
	if post == nil {
		t.Fatal("expected post")
	}
	if post.Date == "" {
		t.Error("Date should be populated from mtime when not in front matter")
	}
}

func TestGetPostBySlug_ResolveViaIndex(t *testing.T) {
	dir := t.TempDir()
	techDir := filepath.Join(dir, "tech")
	writePost(t, techDir, "indexed-post.md", "---\ntitle: Indexed\ndate: 2024-01-01\n---\nBody.")

	cfg := makeTestConfig(dir)
	// Write an index pointing to the post
	idx := `[{"slug":"indexed-post","title":"Indexed","date":"2024-01-01","author":"","tags":"","excerpt":"Body.","category_slug":"tech","source_path":"tech/indexed-post.md","filename":"indexed-post.md"}]`
	_ = os.WriteFile(cfg.PostIndexFile, []byte(idx), 0644)

	b := New(cfg)
	// Request without a category slug — should resolve via index
	post := b.GetPostBySlug("indexed-post", "")
	if post == nil {
		t.Fatal("expected post resolved via index, got nil")
	}
	if post.Title != "Indexed" {
		t.Errorf("Title = %q, want 'Indexed'", post.Title)
	}
}

func TestSortPostsByDate(t *testing.T) {
	posts := []Post{
		{Date: "2023-01-01"},
		{Date: "2025-06-15"},
		{Date: "2024-03-20"},
	}
	sortPostsByDate(posts)
	if posts[0].Date != "2025-06-15" {
		t.Errorf("expected newest first, got %q", posts[0].Date)
	}
	if posts[2].Date != "2023-01-01" {
		t.Errorf("expected oldest last, got %q", posts[2].Date)
	}
}

func TestGenerateExcerpt_Short(t *testing.T) {
	html := "<p>Short.</p>"
	got := generateExcerpt(html, 200)
	if got != "Short." {
		t.Errorf("short text should be returned as-is, got %q", got)
	}
}

func TestGenerateExcerpt_WordBoundary(t *testing.T) {
	html := "<p>word1 word2 word3 word4 word5</p>"
	got := generateExcerpt(html, 12)
	// 12 chars: "word1 word2 " — truncation should happen at word boundary
	if strings.HasSuffix(got, " ...") {
		t.Errorf("trailing space before ellipsis: %q", got)
	}
	if !strings.HasSuffix(got, "...") {
		t.Errorf("expected trailing ellipsis, got %q", got)
	}
}

func TestMax1(t *testing.T) {
	if max1(0) != 1 {
		t.Error("max1(0) should return 1")
	}
	if max1(-5) != 1 {
		t.Error("max1(-5) should return 1")
	}
	if max1(3) != 3 {
		t.Error("max1(3) should return 3")
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// GetPage tests
// ─────────────────────────────────────────────────────────────────────────────

func makeTestConfigWithPages(postsDir, pagesDir string) *config.Config {
	cfg := makeTestConfig(postsDir)
	cfg.PagesDir = pagesDir
	return cfg
}

func writePage(t *testing.T, dir, filename, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, filename), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestGetPage_Found(t *testing.T) {
	postsDir := t.TempDir()
	pagesDir := t.TempDir()
	writePage(t, pagesDir, "about.md", "---\ntitle: About Me\ndescription: Learn about me.\n---\n\nHello, I'm a person.")

	cfg := makeTestConfigWithPages(postsDir, pagesDir)
	b := New(cfg)

	page := b.GetPage("about")
	if page == nil {
		t.Fatal("expected page, got nil")
	}
	if page.Title != "About Me" {
		t.Errorf("Title = %q, want 'About Me'", page.Title)
	}
	if page.Slug != "about" {
		t.Errorf("Slug = %q, want 'about'", page.Slug)
	}
	if page.Content == "" {
		t.Error("Content should not be empty")
	}
	if !strings.Contains(page.Content, "Hello") {
		t.Errorf("Content should contain rendered body, got: %s", page.Content)
	}
}

func TestGetPage_FrontMatterDescription(t *testing.T) {
	pagesDir := t.TempDir()
	writePage(t, pagesDir, "contact.md", "---\ntitle: Contact\ndescription: Get in touch.\n---\nBody.")

	cfg := makeTestConfigWithPages(t.TempDir(), pagesDir)
	b := New(cfg)

	page := b.GetPage("contact")
	if page == nil {
		t.Fatal("expected page, got nil")
	}
	if page.FrontMatter.Description != "Get in touch." {
		t.Errorf("Description = %q, want 'Get in touch.'", page.FrontMatter.Description)
	}
}

func TestGetPage_TitleFallsBackToSlug(t *testing.T) {
	pagesDir := t.TempDir()
	// No title in front matter
	writePage(t, pagesDir, "mypage.md", "---\n---\n\nContent here.")

	cfg := makeTestConfigWithPages(t.TempDir(), pagesDir)
	b := New(cfg)

	page := b.GetPage("mypage")
	if page == nil {
		t.Fatal("expected page, got nil")
	}
	if page.Title != "mypage" {
		t.Errorf("Title = %q, want slug fallback 'mypage'", page.Title)
	}
}

func TestGetPage_NotFound(t *testing.T) {
	cfg := makeTestConfigWithPages(t.TempDir(), t.TempDir())
	b := New(cfg)

	if b.GetPage("does-not-exist") != nil {
		t.Error("expected nil for missing page")
	}
}

func TestGetPage_PathTraversal(t *testing.T) {
	cfg := makeTestConfigWithPages(t.TempDir(), t.TempDir())
	b := New(cfg)

	for _, slug := range []string{"../etc/passwd", "foo/bar", `foo\bar`, "../../secret"} {
		if b.GetPage(slug) != nil {
			t.Errorf("slug %q should be rejected for path traversal", slug)
		}
	}
}

func TestGetPage_RendersMarkdown(t *testing.T) {
	pagesDir := t.TempDir()
	writePage(t, pagesDir, "projects.md", "---\ntitle: Projects\n---\n\n**Bold text** and a [link](https://example.com).")

	cfg := makeTestConfigWithPages(t.TempDir(), pagesDir)
	b := New(cfg)

	page := b.GetPage("projects")
	if page == nil {
		t.Fatal("expected page, got nil")
	}
	if !strings.Contains(page.Content, "<strong>Bold text</strong>") {
		t.Errorf("expected rendered bold, got: %s", page.Content)
	}
	if !strings.Contains(page.Content, "<a ") {
		t.Errorf("expected rendered link, got: %s", page.Content)
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// GetMenu dropdown tests
// ─────────────────────────────────────────────────────────────────────────────

func TestGetMenu_PinnedLinksAreInline(t *testing.T) {
	cfg := makeTestConfig(t.TempDir())
	cfg.Menu.Pinned = []config.MenuCategoryRef{
		{Category: "tech", Order: 1},
	}
	b := New(cfg)

	menu := b.GetMenu()
	// Pinned items must appear as top-level links (no SubItems)
	for _, item := range menu {
		if item.Label == "Tech" {
			if len(item.SubItems) != 0 {
				t.Error("pinned item should not have SubItems")
			}
			if item.URL != "/content/tech/" {
				t.Errorf("pinned URL = %q, want /content/tech/", item.URL)
			}
			return
		}
	}
	t.Error("expected 'Tech' pinned item in top-level menu")
}

func TestGetMenu_NoCategoriesNoDropdown(t *testing.T) {
	cfg := makeTestConfig(t.TempDir())
	cfg.Menu.Dropdowns[0].Item = nil // no dropdown categories
	b := New(cfg)

	menu := b.GetMenu()
	for _, item := range menu {
		if len(item.SubItems) > 0 {
			t.Errorf("expected no dropdown when categories are empty, found item %q with SubItems", item.Label)
		}
	}
}

func TestGetMenu_DropdownLabelFallback(t *testing.T) {
	cfg := makeTestConfig(t.TempDir())
	cfg.Menu.Dropdowns[0].Label = "" // empty — should fall back to "More"
	b := New(cfg)

	menu := b.GetMenu()
	for _, item := range menu {
		if len(item.SubItems) > 0 {
			if item.Label != "More" {
				t.Errorf("dropdown label = %q, want 'More' fallback", item.Label)
			}
			return
		}
	}
	t.Error("expected a dropdown item in menu")
}

func TestGetMenu_StaticLinksOrderedFirst(t *testing.T) {
	cfg := makeTestConfig(t.TempDir())
	cfg.MenuLinks = []config.MenuLink{
		{Label: "Home", URL: "/"},
		{Label: "About", URL: "/page?slug=about"},
	}
	b := New(cfg)

	menu := b.GetMenu()
	if len(menu) < 2 {
		t.Fatal("expected at least 2 menu items")
	}
	if menu[0].Label != "Home" {
		t.Errorf("first item = %q, want 'Home'", menu[0].Label)
	}
	if menu[1].Label != "About" {
		t.Errorf("second item = %q, want 'About'", menu[1].Label)
	}
}

func TestGetMenu_DropdownSubItemsOrdered(t *testing.T) {
	cfg := &config.Config{
		PostsDir:      t.TempDir(),
		PostsPerPage:  10,
		ExcerptLength: 200,
		DateFormat:    "2006-01-02",
		Categories: map[string]config.Category{
			"aaa": {BlogName: "AAA", Folder: "aaa"},
			"bbb": {BlogName: "BBB", Folder: "bbb"},
			"ccc": {BlogName: "CCC", Folder: "ccc"},
		},
		Menu: config.MenuConfig{
			Dropdowns: []config.MenuDropdown{
				{
					Label: "Writings",
					Item: []config.MenuCategoryRef{
						{Category: "ccc", Order: 3},
						{Category: "aaa", Order: 1},
						{Category: "bbb", Order: 2},
					},
				},
			},
		},
	}
	b := New(cfg)

	menu := b.GetMenu()
	var dropdown *MenuLink
	for i := range menu {
		if menu[i].Label == "Writings" {
			dropdown = &menu[i]
			break
		}
	}
	if dropdown == nil {
		t.Fatal("expected 'Writings' dropdown")
	}
	if len(dropdown.SubItems) != 3 {
		t.Fatalf("expected 3 sub-items, got %d", len(dropdown.SubItems))
	}
	want := []string{"AAA", "BBB", "CCC"}
	for i, w := range want {
		if dropdown.SubItems[i].Label != w {
			t.Errorf("SubItems[%d].Label = %q, want %q", i, dropdown.SubItems[i].Label, w)
		}
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// Filename validation tests
// ─────────────────────────────────────────────────────────────────────────────

// TestGenerateSlug_SpaceInFilename documents the slug/path mismatch that occurs
// when a post filename contains a space: the generated slug replaces the space
// with a hyphen, so slug+".md" no longer matches the actual file on disk.
func TestGenerateSlug_SpaceInFilename(t *testing.T) {
	filename := "start-something-part-ii copy.md"
	slug := generateSlug(filename)

	// The slug collapses the space to a hyphen.
	if slug != "start-something-part-ii-copy" {
		t.Fatalf("slug = %q, want %q", slug, "start-something-part-ii-copy")
	}

	// Critically, slug+".md" does NOT equal the original filename —
	// this is the root cause of ERR_INVALID_RESPONSE when serving the post.
	reconstructed := slug + ".md"
	if reconstructed == filename {
		t.Errorf("slug round-trip unexpectedly matched filename %q; the test premise is wrong", filename)
	}
}

// TestPostFilenames_NoSpaces walks the real posts/ directory and fails if any
// .md file contains a space in its name. Spaces in filenames cause slug
// mismatches that prevent posts from being served (see TestGenerateSlug_SpaceInFilename).
func TestPostFilenames_NoSpaces(t *testing.T) {
	postsDir := filepath.Join("..", "..", "content")
	var violations []string

	err := filepath.WalkDir(postsDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !strings.EqualFold(filepath.Ext(d.Name()), ".md") {
			return nil
		}
		if strings.Contains(d.Name(), " ") {
			rel, _ := filepath.Rel(postsDir, path)
			violations = append(violations, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking posts dir %q: %v", postsDir, err)
	}
	if len(violations) > 0 {
		t.Errorf("post filenames must not contain spaces — found %d violation(s):\n  %s",
			len(violations), strings.Join(violations, "\n  "))
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// Slug/filename mismatch tests — cover the same class of bug as
// TestGenerateSlug_SpaceInFilename but for other characters that collapse.
// ─────────────────────────────────────────────────────────────────────────────

// TestGenerateSlug_DoubleDashCollapse documents that consecutive hyphens in a
// filename (e.g. from em-dash removal in the new-post Makefile target) collapse
// to a single hyphen in the generated slug. This causes slug+".md" to miss the
// actual file on disk.
func TestGenerateSlug_DoubleDashCollapse(t *testing.T) {
	cases := []struct {
		filename string
		wantSlug string
	}{
		{
			filename: "2026-05-19-desiderata--on-my-41st-birthday.md",
			wantSlug: "2026-05-19-desiderata-on-my-41st-birthday",
		},
		{
			filename: "my--double--dash.md",
			wantSlug: "my-double-dash",
		},
		{
			filename: "leading--hyphens.md",
			wantSlug: "leading-hyphens",
		},
		{
			filename: "trailing--.md",
			wantSlug: "trailing",
		},
	}
	for _, c := range cases {
		got := generateSlug(c.filename)
		if got != c.wantSlug {
			t.Errorf("generateSlug(%q) = %q, want %q", c.filename, got, c.wantSlug)
		}
		// Slug+".md" does NOT equal the original filename — this mismatch is
		// the root cause of 404s when GetPostBySlug does direct file lookup.
		reconstructed := got + ".md"
		if reconstructed == c.filename {
			t.Errorf("slug round-trip matched %q; test premise invalid", c.filename)
		}
	}
}

// TestGetPostBySlug_SlugMismatchWithCategoryViaIndex tests the exact bug:
// a post filename has -- (double dash) but the slug collapses it to -.
// When the URL includes category=tech, GetPostBySlug must fall back to the
// index to map the collapsed slug to the actual filename.
func TestGetPostBySlug_SlugMismatchWithCategoryViaIndex(t *testing.T) {
	dir := t.TempDir()
	techDir := filepath.Join(dir, "tech")
	// Filename has double-dash; generateSlug collapses it to single
	writePost(t, techDir, "2026-05-19-desiderata--on-my-birthday.md",
		"---\ntitle: Desiderata\ndate: 2026-05-19\nauthor: R\n---\n\nPoem.")

	cfg := makeTestConfig(dir)
	cfg.PostIndexFile = filepath.Join(dir, "content.index.json")

	// Index stores the canonical slug (single hyphen) mapped to the real filename
	idx := `[{"slug":"2026-05-19-desiderata-on-my-birthday","title":"Desiderata","date":"2026-05-19","author":"R","tags":"","excerpt":"Poem.","category_slug":"tech","source_path":"tech/2026-05-19-desiderata--on-my-birthday.md","filename":"2026-05-19-desiderata--on-my-birthday.md"}]`
	_ = os.WriteFile(cfg.PostIndexFile, []byte(idx), 0644)

	b := New(cfg)

	// Request with category=tech and the collapsed slug.
	// Before the fix this returned nil (404) because the index fallback
	// was gated behind categorySlug=="".
	post := b.GetPostBySlug("2026-05-19-desiderata-on-my-birthday", "tech")
	if post == nil {
		t.Fatal("expected post resolved via index fallback with category, got nil")
	}
	if post.Title != "Desiderata" {
		t.Errorf("Title = %q, want 'Desiderata'", post.Title)
	}
	if post.CategorySlug != "tech" {
		t.Errorf("CategorySlug = %q, want 'tech'", post.CategorySlug)
	}
}

// TestGetPostBySlug_SlugMismatchNoCategoryViaIndex tests the same scenario but
// with categorySlug="" — the index fallback already works in this path.
func TestGetPostBySlug_SlugMismatchNoCategoryViaIndex(t *testing.T) {
	dir := t.TempDir()
	techDir := filepath.Join(dir, "tech")
	writePost(t, techDir, "my--double-post.md",
		"---\ntitle: Double\ndate: 2026-01-01\n---\n\nContent.")

	cfg := makeTestConfig(dir)
	cfg.PostIndexFile = filepath.Join(dir, "content.index.json")

	idx := `[{"slug":"my-double-post","title":"Double","date":"2026-01-01","author":"","tags":"","excerpt":"Content.","category_slug":"tech","source_path":"tech/my--double-post.md","filename":"my--double-post.md"}]`
	_ = os.WriteFile(cfg.PostIndexFile, []byte(idx), 0644)

	b := New(cfg)

	post := b.GetPostBySlug("my-double-post", "")
	if post == nil {
		t.Fatal("expected post resolved via index without category, got nil")
	}
	if post.Title != "Double" {
		t.Errorf("Title = %q, want 'Double'", post.Title)
	}
	// CategorySlug should be extracted from the resolved path
	if post.CategorySlug != "tech" {
		t.Errorf("CategorySlug = %q, want 'tech'", post.CategorySlug)
	}
}

// TestResolveSlugViaIndex_UsesFilename verifies that resolveSlugViaIndex
// uses the index entry's Filename field (not slug+".md") to locate the
// actual file on disk. This is critical when the slug and filename differ.
func TestResolveSlugViaIndex_UsesFilename(t *testing.T) {
	dir := t.TempDir()
	techDir := filepath.Join(dir, "tech")

	// The real filename has double-dash
	writePost(t, techDir, "slug--differs-from-filename.md",
		"---\ntitle: Mismatch\ndate: 2026-01-01\n---\n\nBody.")

	cfg := makeTestConfig(dir)
	cfg.PostIndexFile = filepath.Join(dir, "content.index.json")

	// Index slug has single dash; Filename field has double dash
	idx := `[{"slug":"slug-differs-from-filename","title":"Mismatch","date":"2026-01-01","author":"","tags":"","excerpt":"Body.","category_slug":"tech","source_path":"tech/slug--differs-from-filename.md","filename":"slug--differs-from-filename.md"}]`
	_ = os.WriteFile(cfg.PostIndexFile, []byte(idx), 0644)

	b := New(cfg)

	// slug+".md" would be "slug-differs-from-filename.md" — which doesn't exist.
	// The function must use ip.Filename ("slug--differs-from-filename.md") instead.
	resolved, _ := b.ResolveSlugViaIndex("slug-differs-from-filename")
	if resolved == "" {
		t.Fatal("ResolveSlugViaIndex returned empty; it likely used slug+\".md\" instead of ip.Filename")
	}

	expected := filepath.Join(dir, "tech", "slug--differs-from-filename.md")
	if resolved != expected {
		t.Errorf("resolved path = %q, want %q", resolved, expected)
	}
}

// TestGetPostBySlug_IndexHasPostButFileMissing verifies that when the index
// references a post that doesn't exist on disk, GetPostBySlug returns nil.
func TestGetPostBySlug_IndexHasPostButFileMissing(t *testing.T) {
	dir := t.TempDir()
	cfg := makeTestConfig(dir)
	cfg.PostIndexFile = filepath.Join(dir, "content.index.json")

	idx := `[{"slug":"ghost-post","title":"Ghost","date":"2026-01-01","author":"","tags":"","excerpt":"","category_slug":"tech","source_path":"tech/ghost-post.md","filename":"ghost-post.md"}]`
	_ = os.WriteFile(cfg.PostIndexFile, []byte(idx), 0644)

	b := New(cfg)

	// Without a category: index fallback runs but file doesn't exist
	if post := b.GetPostBySlug("ghost-post", ""); post != nil {
		t.Error("expected nil when index entry exists but file does not")
	}

	// With a category: direct lookup fails, index fallback finds entry,
	// but file still doesn't exist
	if post := b.GetPostBySlug("ghost-post", "tech"); post != nil {
		t.Error("expected nil when index entry exists but file does not (with category)")
	}
}

// TestGetPostBySlug_IndexMissingCategorySlug verifies that index entries
// without a category_slug are skipped gracefully.
func TestGetPostBySlug_IndexMissingCategorySlug(t *testing.T) {
	dir := t.TempDir()
	cfg := makeTestConfig(dir)
	cfg.PostIndexFile = filepath.Join(dir, "content.index.json")

	// Entry with no category_slug — resolveSlugViaIndex should skip it
	idx := `[{"slug":"orphan","title":"Orphan","date":"2026-01-01","author":"","tags":"","excerpt":"","filename":"orphan.md"}]`
	_ = os.WriteFile(cfg.PostIndexFile, []byte(idx), 0644)

	b := New(cfg)

	if post := b.GetPostBySlug("orphan", ""); post != nil {
		t.Error("expected nil when index entry has no category_slug and no file on disk")
	}
}

// TestGetPostBySlug_CategoryButNoIndex tests that a post with a matching
// filename in the correct category folder is found directly, without the index.
func TestGetPostBySlug_CategoryButNoIndex(t *testing.T) {
	dir := t.TempDir()
	techDir := filepath.Join(dir, "tech")
	// Filename matches slug exactly (no double-dash, no spaces)
	writePost(t, techDir, "simple-post.md",
		"---\ntitle: Simple\ndate: 2026-01-01\n---\n\nContent.")

	cfg := makeTestConfig(dir)
	// No index file — should still work via direct lookup
	cfg.PostIndexFile = filepath.Join(dir, "nonexistent.json")

	b := New(cfg)

	post := b.GetPostBySlug("simple-post", "tech")
	if post == nil {
		t.Fatal("expected post via direct lookup, got nil")
	}
	if post.Title != "Simple" {
		t.Errorf("Title = %q, want 'Simple'", post.Title)
	}
}

func TestResolveOldURL(t *testing.T) {
	dir := t.TempDir()
	srbyteDir := filepath.Join(dir, "writings", "srbyte")
	writePost(t, srbyteDir, "srbyte-musica-legalmente-gratuita.md", "---\ntitle: Musica Legalmente Gratuita\ndate: 2008-07-25\n---\nBody.")
	writePost(t, dir, "2026-05-19-desiderata-on-my-41st-birthday.md", "---\ntitle: Desiderata\ndate: 2026-05-19\n---\nBody.")

	cfg := makeTestConfig(dir)
	cfg.Categories["srbyte"] = config.Category{BlogName: "SrByte", Folder: "writings/srbyte", Index: false}

	// Write an index pointing to the posts
	idx := `[
		{"slug":"srbyte-musica-legalmente-gratuita","title":"Musica Legalmente Gratuita","date":"2008-07-25","author":"","tags":"","excerpt":"Body.","category_slug":"srbyte","source_path":"writings/srbyte/srbyte-musica-legalmente-gratuita.md","filename":"srbyte-musica-legalmente-gratuita.md"},
		{"slug":"2026-05-19-desiderata-on-my-41st-birthday","title":"Desiderata","date":"2026-05-19","author":"","tags":"","excerpt":"Body.","category_slug":"","source_path":"2026-05-19-desiderata-on-my-41st-birthday.md","filename":"2026-05-19-desiderata-on-my-41st-birthday.md"}
	]`
	_ = os.WriteFile(cfg.PostIndexFile, []byte(idx), 0644)

	b := New(cfg)

	tests := []struct {
		path         string
		expectedSlug string
		expectFound  bool
	}{
		{
			path:         "/2008/07/musica-legalmente-gratuita.html",
			expectedSlug: "srbyte-musica-legalmente-gratuita",
			expectFound:  true,
		},
		{
			path:         "/2008/07/musica-legalmente-gratuita",
			expectedSlug: "srbyte-musica-legalmente-gratuita",
			expectFound:  true,
		},
		{
			path:         "/2026/05/desiderata-on-my-41st-birthday.html",
			expectedSlug: "2026-05-19-desiderata-on-my-41st-birthday",
			expectFound:  true,
		},
		{
			path:         "/2026/05/desiderata-on-my-41st-birthday",
			expectedSlug: "2026-05-19-desiderata-on-my-41st-birthday",
			expectFound:  true,
		},
		{
			path:        "/2008/07/nonexistent-post.html",
			expectFound: false,
		},
		{
			path:        "/2008/07/nonexistent-post",
			expectFound: false,
		},
		{
			path:        "/invalid/format/path.html",
			expectFound: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			post, found := b.ResolveOldURL(tc.path)
			if tc.expectFound {
				if !found {
					t.Fatalf("expected to resolve path %q, but failed", tc.path)
				}
				if post.Slug != tc.expectedSlug {
					t.Errorf("got slug %q, want %q", post.Slug, tc.expectedSlug)
				}
			} else {
				if found {
					t.Fatalf("expected path %q to not be resolved, but got post %q", tc.path, post.Slug)
				}
			}
		})
	}
}

func TestTitleFromFilename_EmptyStem(t *testing.T) {
	if got := TitleFromFilename("2026-01-01-.md"); got != "" {
		t.Errorf("TitleFromFilename('2026-01-01-.md') = %q, want empty", got)
	}
}

func TestAtomicWriteAndLoadIndex(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "content.index.json")
	payload := `[{"slug":"hello","title":"Hello","date":"2026-01-15","category_slug":"tech","filename":"hello.md"}]`

	if err := AtomicWrite(path, []byte(payload)); err != nil {
		t.Fatalf("AtomicWrite failed: %v", err)
	}
	posts, err := LoadIndex(path)
	if err != nil {
		t.Fatalf("LoadIndex failed: %v", err)
	}
	if len(posts) != 1 || posts[0].Slug != "hello" {
		t.Fatalf("unexpected posts: %+v", posts)
	}
}

func TestGetFeedPosts_AndIndexCacheInvalidation(t *testing.T) {
	dir := t.TempDir()
	cfg := makeTestConfig(dir)
	writePost(t, filepath.Join(dir, "tech"), "p1.md", "---\ntitle: P1\ndate: 2026-01-01\n---\nBody")

	idx1 := `[{"slug":"p1","title":"P1","date":"2026-01-01","category_slug":"tech","filename":"p1.md"}]`
	if err := AtomicWrite(cfg.PostIndexFile, []byte(idx1)); err != nil {
		t.Fatal(err)
	}

	b := New(cfg)
	feed := b.GetFeedPosts(10)
	if len(feed) != 1 || feed[0].Slug != "p1" || feed[0].Category == nil {
		t.Fatalf("unexpected feed: %+v", feed)
	}

	// Update the index on disk (different size & mtime) and verify cache invalidates
	idx2 := `[{"slug":"p2","title":"P2","date":"2026-02-01","category_slug":"tech","filename":"p2.md"},{"slug":"p1","title":"P1","date":"2026-01-01","category_slug":"tech","filename":"p1.md"}]`
	if err := AtomicWrite(cfg.PostIndexFile, []byte(idx2)); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(cfg.PostIndexFile, future, future)

	feed2 := b.GetFeedPosts(1)
	if len(feed2) != 1 || feed2[0].Slug != "p2" {
		t.Fatalf("expected cache reload with p2 capped to 1, got: %+v", feed2)
	}
}

func TestConcurrentGetCategoriesAndIndex(t *testing.T) {
	dir := t.TempDir()
	cfg := makeTestConfig(dir)
	writePost(t, filepath.Join(dir, "tech"), "p1.md", "---\ntitle: P1\ndate: 2026-01-01\n---\nBody")
	idx := `[{"slug":"p1","title":"P1","date":"2026-01-01","category_slug":"tech","filename":"p1.md"}]`
	if err := AtomicWrite(cfg.PostIndexFile, []byte(idx)); err != nil {
		t.Fatal(err)
	}

	b := New(cfg)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = b.GetCategories()
			_ = b.GetPosts(1, "tech")
			_, _ = b.ResolveSlugViaIndex("p1")
		}()
	}
	wg.Wait()
}

func TestContentCountTree(t *testing.T) {
	dir := t.TempDir()
	cfg := makeTestConfig(filepath.Join(dir, "content"))
	cfg.PagesDir = filepath.Join(dir, "pages")
	writePost(t, filepath.Join(cfg.PostsDir, "tech"), "a.md", "# A")
	writePost(t, filepath.Join(cfg.PostsDir, "tech"), "b.md", "# B")
	writePost(t, cfg.PagesDir, "about.md", "# About")

	b := New(cfg)
	tree, err := b.buildDirTree(cfg.PostsDir)
	if err != nil {
		t.Fatalf("buildDirTree failed: %v", err)
	}
	if tree.FileCount != 2 {
		t.Errorf("FileCount = %d, want 2", tree.FileCount)
	}
	// Smoke test PrintContentCount (ensures formatting doesn't panic)
	b.PrintContentCount()
}

func TestComputeStats_AndGetStats(t *testing.T) {
	posts := []IndexPost{
		{Slug: "p1", Tags: "Go, Lambda, blog"},
		{Slug: "p2", Tags: "go, testing, "},
		{Slug: "p3", Tags: ""},
		{Slug: "d1", Tags: "secret-draft-tag", Draft: true},
		{Slug: "d2", Draft: true},
	}

	got := ComputeStats(posts)
	if got.Status != "ok" {
		t.Errorf("Status = %q, want %q", got.Status, "ok")
	}
	if got.Posts != 3 {
		t.Errorf("Posts = %d, want 3", got.Posts)
	}
	if got.Tags != 4 {
		t.Errorf("Tags = %d, want 4 (go, lambda, blog, testing)", got.Tags)
	}
	if got.Drafts != 2 {
		t.Errorf("Drafts = %d, want 2", got.Drafts)
	}

	// Verify GetStats reads from the index file.
	dir := t.TempDir()
	cfg := makeTestConfig(dir)
	idx := `[{"slug":"p1","tags":"go, web"},{"slug":"d1","tags":"hidden","draft":true}]`
	if err := AtomicWrite(cfg.PostIndexFile, []byte(idx)); err != nil {
		t.Fatal(err)
	}
	b := New(cfg)
	live := b.GetStats()
	if live.Status != "ok" || live.Posts != 1 || live.Tags != 2 || live.Drafts != 1 {
		t.Errorf("GetStats() = %+v, want {Status:ok Posts:1 Tags:2 Drafts:1}", live)
	}
}
