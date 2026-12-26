package server

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ramayac/mdblog/internal/blog"
	"github.com/ramayac/mdblog/internal/buildfeed"
	"github.com/ramayac/mdblog/internal/buildindex"
	"github.com/ramayac/mdblog/internal/config"
)

// testSetup creates a minimal temp dir with posts and returns a ready Handler.
func testSetup(t *testing.T) *Handler {
	t.Helper()

	dir := t.TempDir()

	// Create srbyte category
	srbyteDir := dir + "/srbyte"
	if err := os.MkdirAll(srbyteDir, 0755); err != nil {
		t.Fatal(err)
	}

	for _, folder := range []string{"personal", "projects", "projects/android", "projects/tools"} {
		dirPath := filepath.Join(dir, folder)
		if err := os.MkdirAll(dirPath, 0755); err != nil {
			t.Fatal(err)
		}
		postContent := "---\ntitle: Post\ndate: 2026-01-01\nauthor: Rodrigo Amaya\n---\nPost content."
		if err := os.WriteFile(filepath.Join(dirPath, "post.md"), []byte(postContent), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// Create pages directory with an about page
	pagesDir := dir + "/pages"
	if err := os.MkdirAll(pagesDir, 0755); err != nil {
		t.Fatal(err)
	}
	aboutContent := `---
title: About Me
description: All about me.
---

# About Me

I am a test page.
`
	if err := os.WriteFile(pagesDir+"/about.md", []byte(aboutContent), 0644); err != nil {
		t.Fatal(err)
	}

	// Write a known post
	postContent := `---
title: 12:34:56 7 8 9 y el tiempo
date: 2008-01-01
author: Rodrigo Amaya
tags: tiempo, linux
description: A post about time
---

# 12:34:56 7 8 9 y el tiempo

El tiempo es relativo.
`
	if err := os.WriteFile(srbyteDir+"/srbyte-12-34-56-7-8-9-y-el-tiempo.md", []byte(postContent), 0644); err != nil {
		t.Fatal(err)
	}

	// Write a second post
	post2 := `---
title: Linux Commands
date: 2009-01-01
author: Rodrigo Amaya
tags: linux
description: Useful linux commands
---

# Linux Commands

Many useful commands.
`
	if err := os.WriteFile(srbyteDir+"/linux-commands.md", []byte(post2), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		BlogName:               "Rodrigo A.",
		AuthorName:             "Rodrigo Amaya",
		Lang:                   "en",
		BlogDescription:        "Wholesome Software Development.",
		PostsPerPage:           25,
		ExcerptLength:          200,
		ShowUncategorized:      false,
		PostsDir:               dir,
		PagesDir:               dir + "/pages",
		PostIndexFile:          dir + "/content.index.json",
		DateFormat:             "2006-01-02",
		DefaultMetaDescription: "Test blog.",
		CSSTheme:               "assets/css/default.style.css",
		CSP: config.CSPConfig{
			Enabled: true,
			Header:  "Content-Security-Policy: default-src 'self';",
		},
		Cache: config.CacheConfig{
			Enabled:      true,
			MaxAgePages:  3600,
			MaxAgeAssets: 86400,
		},
		Feed: config.FeedConfig{
			Enabled:    true,
			BaseURL:    "https://example.com",
			MaxItems:   50,
			OutputFile: dir + "/feed.xml",
		},
		MenuLinks: []config.MenuLink{{Label: "Home", URL: "/"}},
		Categories: map[string]config.Category{
			"srbyte":   {BlogName: "Sr. Byte 👨‍💻", Folder: "srbyte", Index: false},
			"personal": {BlogName: "Personal", Folder: "personal", Index: true},
			"projects": {BlogName: "Projects", Folder: "projects", Index: true},
			"android":  {BlogName: "Android", Folder: "projects/android", Index: false},
			"tools":    {BlogName: "Tools", Folder: "projects/tools", Index: false},
		},
		Menu: config.MenuConfig{
			Dropdowns: []config.MenuDropdown{
				{
					Label: "Writings",
					Item: []config.MenuCategoryRef{
						{Category: "srbyte", Order: 1},
						{Category: "personal", Order: 2},
					},
				},
				{
					Label: "Projects",
					Item: []config.MenuCategoryRef{
						{Category: "android", Order: 1},
						{Category: "tools", Order: 2},
					},
				},
			},
		},
		Labels: config.Labels{
			ReadMore:             "Read more →",
			BackToAll:            "← Back to all posts",
			BackToCategory:       "← Back to %s",
			NotFoundTitle:        "404 — Post Not Found",
			NotFoundMessage:      "The post you're looking for doesn't exist.",
			NoPostsInCategory:    "No posts found in this category.",
			PaginationPrev:       "← Newer Posts",
			PaginationNext:       "Older Posts →",
			PageIndicator:        "Page %d of %d",
			AuthorBy:             "By %s",
			SearchTitle:          "Search",
			SearchPlaceholder:    "What are you looking for?",
			SearchButton:         "🔍 Search",
			SearchShowingResults: `Showing results for "%s"`,
			SearchEmptyQuery:     "Enter a keyword above to search through posts.",
			SearchNoResults:      "No posts found matching your query.",
			SearchResultsTitle:   `Search Results for "%s"`,
		},
	}

	// Build the post index
	if err := buildindex.Build(cfg); err != nil {
		t.Fatalf("buildindex: %v", err)
	}

	// Build the RSS feed
	if err := buildfeed.Build(cfg); err != nil {
		t.Fatalf("buildfeed: %v", err)
	}

	b := blog.New(cfg)

	// Point template FS at our real templates directory
	TemplateFS = os.DirFS("../../templates")
	// Verify it's readable
	if _, err := fs.Stat(TemplateFS, "layout.html"); err != nil {
		t.Skipf("templates not found (running outside repo root): %v", err)
	}

	return New(cfg, b)
}

func get(h *Handler, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestHome(t *testing.T) {
	h := testSetup(t)
	w := get(h, "/")
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "Rodrigo A.") {
		t.Error("should contain blog name")
	}
	if !strings.Contains(body, `href="/content/personal/" class="category-card"`) {
		t.Error("should contain category card for Personal")
	}
	if !strings.Contains(body, `href="/content/projects/" class="category-card"`) {
		t.Error("should contain category card for Projects")
	}
	if strings.Contains(body, `href="/content/srbyte/" class="category-card"`) {
		t.Error("should NOT contain category card link for srbyte (index=false)")
	}
	if strings.Contains(body, `href="/content/projects/android/" class="category-card"`) {
		t.Error("should NOT contain category card link for android (index=false)")
	}
	if strings.Contains(body, `href="/content/projects/tools/" class="category-card"`) {
		t.Error("should NOT contain category card link for tools (index=false)")
	}
	if strings.Contains(body, "What are you looking for?") {
		t.Error("should NOT contain search form on home page")
	}
}

func TestSubCategoryRendering(t *testing.T) {
	h := testSetup(t)

	// Verify projects category page renders sub-categories android and tools
	w := get(h, "/content/projects/")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	body := w.Body.String()

	// Should contain the parent category title
	if !strings.Contains(body, "Projects") {
		t.Error("should contain parent category title Projects")
	}

	// Should contain sub-category cards for Android and Tools
	if !strings.Contains(body, `href="/content/projects/android/"`) {
		t.Error("should contain sub-category card link for Android")
	}
	if !strings.Contains(body, `href="/content/projects/tools/"`) {
		t.Error("should contain sub-category card link for Tools")
	}

	// Should NOT contain personal as it's not a subcategory of projects
	if strings.Contains(body, `href="/content/personal/" class="category-card"`) {
		t.Error("should NOT contain category card link for Personal inside Projects page")
	}

	// Verify that Android category page does NOT show sub-categories but shows its posts
	w2 := get(h, "/content/projects/android/")
	if w2.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w2.Code)
	}
	body2 := w2.Body.String()
	if !strings.Contains(body2, "Android") {
		t.Error("should contain category title Android")
	}
	if !strings.Contains(body2, "post-preview") {
		t.Error("should show post-preview for android category posts")
	}
}

func TestCategory(t *testing.T) {
	h := testSetup(t)
	w := get(h, "/content/srbyte/")
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "post-preview") {
		t.Error("should show post list with post-preview cards")
	}
}

func TestSearchLayout(t *testing.T) {
	h := testSetup(t)
	w := get(h, "/?q=linux")
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "Search Results") {
		t.Errorf("should contain Search Results heading, got excerpt: %s", body[:500])
	}
	if !strings.Contains(body, "What are you looking for?") {
		t.Error("should contain search form")
	}
}

func TestSearchWorking(t *testing.T) {
	h := testSetup(t)
	w := get(h, "/?q=tiempo")
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "post-preview") {
		t.Error("should find matching post")
	}
	if !strings.Contains(body, "12:34:56") {
		t.Errorf("should find the specific post, body excerpt: %s", body[:500])
	}
}

func TestPost(t *testing.T) {
	h := testSetup(t)
	w := get(h, "/content/srbyte/srbyte-12-34-56-7-8-9-y-el-tiempo")
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "12:34:56") {
		t.Error("post title should be displayed")
	}
	if !strings.Contains(body, "Rodrigo Amaya") {
		t.Error("author should be displayed")
	}
}

func Test404(t *testing.T) {
	h := testSetup(t)
	w := get(h, "/content/does-not-exist")
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
	body := w.Body.String()
	if !strings.Contains(body, "404") {
		t.Error("should contain 404 in page")
	}
	if !strings.Contains(body, "Not Found") {
		t.Error("should contain 'Not Found' in page")
	}
	if !strings.Contains(body, "site-footer") {
		t.Error("should render the standard layout footer")
	}
}

func TestAssetPathTraversal(t *testing.T) {
	h := testSetup(t)
	for _, path := range []string{
		"/assets/../config.toml",
		"/assets/%2e%2e/config.toml",
	} {
		w := get(h, path)
		if w.Code == http.StatusOK {
			t.Errorf("path %q should be rejected, got 200", path)
		}
	}
}

func TestCSPHeader(t *testing.T) {
	h := testSetup(t)
	w := get(h, "/")
	if csp := w.Header().Get("Content-Security-Policy"); csp == "" {
		t.Error("CSP header should be set")
	}
}

func TestFeedXML(t *testing.T) {
	h := testSetup(t)
	w := get(h, "/feed.xml")
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
	ct := w.Header().Get("Content-Type")
	if !strings.Contains(ct, "application/rss+xml") {
		t.Errorf("Content-Type = %q, want application/rss+xml", ct)
	}
	body := w.Body.String()
	if !strings.Contains(body, "<?xml") {
		t.Error("feed.xml should contain XML declaration")
	}
	if !strings.Contains(body, "<rss") {
		t.Error("feed.xml should contain <rss> element")
	}
	if !strings.Contains(body, "Rodrigo A.") {
		t.Error("feed.xml should contain the blog title")
	}
}

func TestFeedPage(t *testing.T) {
	h := testSetup(t)
	w := get(h, "/feed")
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "feed-table") {
		t.Error("feed page should contain feed-table")
	}
	if !strings.Contains(body, "/feed.xml") {
		t.Error("feed page should link to /feed.xml")
	}
	if !strings.Contains(body, "Linux Commands") {
		t.Error("feed page should list posts")
	}
}

func TestCacheControl_PostPage_Enabled(t *testing.T) {
	h := testSetup(t)
	w := get(h, "/content/srbyte/srbyte-12-34-56-7-8-9-y-el-tiempo")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	cc := w.Header().Get("Cache-Control")
	if cc != "public, max-age=3600" {
		t.Errorf("Cache-Control = %q, want %q", cc, "public, max-age=3600")
	}
}

func TestCacheControl_PostPage_Disabled(t *testing.T) {
	h := testSetup(t)
	h.cfg.Cache.Enabled = false
	w := get(h, "/content/srbyte/srbyte-12-34-56-7-8-9-y-el-tiempo")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	cc := w.Header().Get("Cache-Control")
	if cc != "no-store" {
		t.Errorf("Cache-Control = %q, want %q", cc, "no-store")
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// /page route tests
// ─────────────────────────────────────────────────────────────────────────────

func TestStaticPage_Found(t *testing.T) {
	h := testSetup(t)
	w := get(h, "/pages/about")
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "About Me") {
		t.Error("page should contain the title")
	}
	if !strings.Contains(body, "I am a test page") {
		t.Error("page should contain the rendered body")
	}
}

func TestStaticPage_NotFound(t *testing.T) {
	h := testSetup(t)
	w := get(h, "/pages/does-not-exist")
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
	if !strings.Contains(w.Body.String(), "site-footer") {
		t.Error("should render the standard layout footer")
	}
}

func TestStaticPage_EmptySlugRedirects(t *testing.T) {
	h := testSetup(t)
	w := get(h, "/pages/")
	if w.Code != http.StatusFound {
		t.Errorf("status = %d, want 302 redirect", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "/" {
		t.Errorf("Location = %q, want /", loc)
	}
}

func TestStaticPage_PathTraversalSlug(t *testing.T) {
	h := testSetup(t)
	for _, slug := range []string{"../etc/passwd", "foo/bar"} {
		w := get(h, "/pages/"+slug)
		if w.Code == http.StatusOK {
			t.Errorf("slug %q should not return 200", slug)
		}
	}
}

func TestStaticPage_NoMetadata(t *testing.T) {
	h := testSetup(t)
	w := get(h, "/pages/about")
	body := w.Body.String()
	// Pages should not show post metadata like dates or category breadcrumbs
	if strings.Contains(body, "post-meta") {
		t.Error("static page should not contain post-meta section")
	}
	if strings.Contains(body, "post-tags") {
		t.Error("static page should not contain post-tags section")
	}
}

func TestStaticPage_NavDropdownRendered(t *testing.T) {
	h := testSetup(t)
	w := get(h, "/pages/about")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "nav-dropdown") {
		t.Error("nav dropdown should be rendered on static page")
	}
	if !strings.Contains(body, "Writings") {
		t.Error("dropdown label 'Writings' should appear in nav")
	}
}

func TestLegacyAlternativeResolution(t *testing.T) {
	h := testSetup(t)

	// Test with .html suffix redirects to clean URL
	w1 := get(h, "/2008/01/12-34-56-7-8-9-y-el-tiempo.html")
	if w1.Code != http.StatusMovedPermanently {
		t.Fatalf("status = %d, want 301", w1.Code)
	}
	loc1 := w1.Header().Get("Location")
	if loc1 != "/content/srbyte/srbyte-12-34-56-7-8-9-y-el-tiempo" {
		t.Errorf("Location = %q, want clean URL", loc1)
	}

	// Test without .html suffix redirects to clean URL
	w2 := get(h, "/2008/01/12-34-56-7-8-9-y-el-tiempo")
	if w2.Code != http.StatusMovedPermanently {
		t.Fatalf("status = %d, want 301", w2.Code)
	}
	loc2 := w2.Header().Get("Location")
	if loc2 != "/content/srbyte/srbyte-12-34-56-7-8-9-y-el-tiempo" {
		t.Errorf("Location = %q, want clean URL", loc2)
	}
}

func TestFaviconRoute(t *testing.T) {
	oldAssets := AssetsFS
	defer func() { AssetsFS = oldAssets }()

	AssetsFS = fstest.MapFS{
		"favicon.ico": &fstest.MapFile{
			Data:    []byte("fake icon data"),
			Mode:    0644,
			ModTime: time.Now(),
		},
	}

	h := testSetup(t)

	w := get(h, "/favicon.ico")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	contentType := w.Header().Get("Content-Type")
	if contentType != "image/x-icon" {
		t.Errorf("Content-Type = %q, want 'image/x-icon'", contentType)
	}
}

func Test404GzipHeaderOrder(t *testing.T) {
	t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "")
	h := testSetup(t)
	req := httptest.NewRequest(http.MethodGet, "/content/does-not-exist", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
	if ce := w.Header().Get("Content-Encoding"); ce != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", ce)
	}
	gr, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatalf("gzip.NewReader failed: %v", err)
	}
	defer gr.Close()
	raw, err := io.ReadAll(gr)
	if err != nil {
		t.Fatalf("read gunzipped body: %v", err)
	}
	if !strings.Contains(string(raw), "404") {
		t.Errorf("expected 404 page in gunzipped body")
	}
}

func TestCSSVersionAndPerPostJSFromAssetsFS(t *testing.T) {
	oldAssets := AssetsFS
	defer func() { AssetsFS = oldAssets }()

	AssetsFS = fstest.MapFS{
		"css/base.style.css": &fstest.MapFile{
			Data: []byte(":root{color-scheme:light dark}"),
			Mode: 0644,
		},
		"css/default.style.css": &fstest.MapFile{
			Data: []byte("body{}"),
			Mode: 0644,
		},
		"js/site.js": &fstest.MapFile{
			Data: []byte("(function(){})();"),
			Mode: 0644,
		},
		"js/demo.js": &fstest.MapFile{
			Data: []byte("console.log('ok');"),
			Mode: 0644,
		},
	}

	v1 := cssVersion(AssetsFS, "/assets/css/default.style.css", "abc123")
	if v1 == "" || v1 == "abc123" || v1 == "0" {
		t.Errorf("cssVersion should return content hash, got %q", v1)
	}

	// Modifying base.style.css (even without touching default.style.css or ModTime) must change cssVersion
	updatedFS := fstest.MapFS{
		"css/base.style.css": &fstest.MapFile{
			Data: []byte(":root{color-scheme:light dark; --x:1}"),
			Mode: 0644,
		},
		"css/default.style.css": &fstest.MapFile{
			Data: []byte("body{}"),
			Mode: 0644,
		},
		"js/site.js": &fstest.MapFile{
			Data: []byte("(function(){})();"),
			Mode: 0644,
		},
	}
	v2 := cssVersion(updatedFS, "/assets/css/default.style.css", "abc123")
	if v2 == v1 {
		t.Errorf("cssVersion must change when base.style.css content changes (%q == %q)", v1, v2)
	}

	// Empty AssetsFS falls back to buildCommit
	emptyFS := fstest.MapFS{}
	if got := cssVersion(emptyFS, "/assets/css/missing.css", "abc123"); got != "abc123" {
		t.Errorf("cssVersion fallback commit = %q, want abc123", got)
	}
	if !assetExists(AssetsFS, "js/demo.js") {
		t.Error("expected assetExists(js/demo.js) to be true")
	}
	if assetExists(AssetsFS, "../secret.js") {
		t.Error("expected traversal path to be rejected")
	}
}

func TestLegacyRedirects(t *testing.T) {
	h := testSetup(t)
	cases := []struct {
		path     string
		wantCode int
		wantLoc  string
	}{
		{"/?category=srbyte", http.StatusMovedPermanently, "/content/srbyte/"},
		{"/?category=srbyte&page=2", http.StatusMovedPermanently, "/content/srbyte/?page=2"},
		{"/page?slug=about", http.StatusMovedPermanently, "/pages/about"},
		{"/page", http.StatusFound, "/"},
		{"/post?slug=linux-commands&category=srbyte", http.StatusMovedPermanently, "/content/srbyte/linux-commands"},
		{"/post?slug=linux-commands", http.StatusMovedPermanently, "/content/srbyte/linux-commands"},
		{"/post", http.StatusFound, "/"},
		{"/search/label/linux", http.StatusMovedPermanently, "/?q=linux&search=true"},
	}
	for _, tc := range cases {
		w := get(h, tc.path)
		if w.Code != tc.wantCode {
			t.Errorf("GET %s: status = %d, want %d", tc.path, w.Code, tc.wantCode)
		}
		if loc := w.Header().Get("Location"); loc != tc.wantLoc {
			t.Errorf("GET %s: Location = %q, want %q", tc.path, loc, tc.wantLoc)
		}
	}
}

func TestPostETagAnd304(t *testing.T) {
	h := testSetup(t)
	path := "/content/srbyte/linux-commands"

	w1 := get(h, path)
	if w1.Code != http.StatusOK {
		t.Fatalf("first GET status = %d, want 200", w1.Code)
	}
	etag := w1.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected ETag header on post response")
	}

	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("If-None-Match", etag)
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, req)
	if w2.Code != http.StatusNotModified {
		t.Errorf("conditional GET status = %d, want 304", w2.Code)
	}
}

func TestNewWithOptionsInjectedFS(t *testing.T) {
	h := testSetup(t)
	injected := NewWithOptions(h.cfg, h.b, Options{
		TemplateFS: os.DirFS("../../templates"),
		AssetsFS: fstest.MapFS{
			"css/default.style.css": &fstest.MapFile{
				Data:    []byte("body{color:red}"),
				Mode:    0644,
				ModTime: time.Unix(1700000000, 0),
			},
		},
	})
	w := get(injected, "/assets/css/default.style.css")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if !strings.Contains(w.Body.String(), "color:red") {
		t.Errorf("expected injected asset body, got %q", w.Body.String())
	}
}

func TestSearchXSSAutoEscaped(t *testing.T) {
	h := testSetup(t)
	w := get(h, "/?q=%3Cscript%3Ealert(1)%3C/script%3E")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	body := w.Body.String()
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Error("raw <script> tag from query must be HTML-escaped")
	}
	if !strings.Contains(body, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Error("expected escaped query string in search results summary")
	}
}

func TestStatsEndpoint_PrebuiltFile(t *testing.T) {
	h := testSetup(t)
	statsFile := filepath.Join(t.TempDir(), "stats.json")
	payload := "{\n  \"status\": \"ok\",\n  \"posts\": 42,\n  \"tags\": 15,\n  \"drafts\": 3,\n  \"version\": \"v1.2.3\",\n  \"commit\": \"abc1234\"\n}\n"
	if err := os.WriteFile(statsFile, []byte(payload), 0644); err != nil {
		t.Fatal(err)
	}
	h.cfg.Stats = config.StatsConfig{Enabled: true, OutputFile: statsFile}

	w := get(h, "/api/stats")
	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/stats status = %d, want 200", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	var got blog.Stats
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}
	want := blog.Stats{Status: "ok", Posts: 42, Tags: 15, Drafts: 3, Version: "v1.2.3", Commit: "abc1234"}
	if got != want {
		t.Errorf("stats = %+v, want %+v", got, want)
	}
}

func TestStatsEndpoint_DynamicFallback(t *testing.T) {
	h := testSetup(t)
	h.cfg.Stats = config.StatsConfig{
		Enabled:    true,
		OutputFile: filepath.Join(t.TempDir(), "missing-stats.json"),
	}

	w := get(h, "/api/stats")
	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/stats fallback status = %d, want 200", w.Code)
	}
	var got blog.Stats
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}
	if got.Status != "ok" || got.Posts == 0 || got.Tags != 2 || got.Drafts != 0 {
		t.Errorf("unexpected fallback stats: %+v", got)
	}
}

func TestStatsEndpoint_DisabledReturns404(t *testing.T) {
	h := testSetup(t)
	h.cfg.Stats = config.StatsConfig{Enabled: false}

	w := get(h, "/api/stats")
	if w.Code != http.StatusNotFound {
		t.Errorf("GET /api/stats when disabled = %d, want 404", w.Code)
	}
}

func TestStatsEndpoint_ReadOnlyAndHead(t *testing.T) {
	h := testSetup(t)
	h.cfg.Stats = config.StatsConfig{Enabled: true}

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		req := httptest.NewRequest(method, "/api/stats", nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s /api/stats status = %d, want 405", method, w.Code)
		}
		if allow := w.Header().Get("Allow"); allow != "GET, HEAD" {
			t.Errorf("%s /api/stats Allow = %q, want %q", method, allow, "GET, HEAD")
		}
	}

	req := httptest.NewRequest(http.MethodHead, "/api/stats", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("HEAD /api/stats status = %d, want 200", w.Code)
	}
	if w.Body.Len() != 0 {
		t.Errorf("HEAD /api/stats expected empty body, got %q", w.Body.String())
	}
}

func TestUnifiedUIBlocksAndTemplateFixes(t *testing.T) {
	h := testSetup(t)
	h.cfg.MetaTags = []config.MetaTag{{Name: "msvalidate.01", Content: "TEST_TOKEN"}}
	h.cfg.Labels.FeedTitle = "Feed Archive"
	h.cfg.Labels.FeedSubtitle = "Subscribe in your reader"
	h.cfg.Labels.TagsLabel = "Topics:"
	h.cfg.Labels.ThemeToggle = "Change Theme"
	// Rebuild handler so templates & precomputed fields use updated config
	h = New(h.cfg, h.b)

	routes := []struct {
		path       string
		wantStatus int
	}{
		{"/", http.StatusOK},
		{"/content/projects/", http.StatusOK},
		{"/content/srbyte/", http.StatusOK},
		{"/content/does-not-exist", http.StatusNotFound},
		{"/content/srbyte/linux-commands", http.StatusOK},
		{"/pages/about", http.StatusOK},
		{"/?search=1", http.StatusOK},
		{"/?q=linux", http.StatusOK},
		{"/feed", http.StatusOK},
	}

	for _, r := range routes {
		w := get(h, r.path)
		if w.Code != r.wantStatus {
			t.Fatalf("GET %s: status = %d, want %d", r.path, w.Code, r.wantStatus)
		}
		body := w.Body.String()
		if got := strings.Count(body, `<main class="main-content">`); got != 1 {
			t.Errorf("GET %s: <main class=\"main-content\"> count = %d, want 1", r.path, got)
		}
		if got := strings.Count(body, `<header class="page-header">`); got != 1 {
			t.Errorf("GET %s: <header class=\"page-header\"> count = %d, want 1", r.path, got)
		}
		if got := strings.Count(body, `<h1 class="page-title">`); got != 1 {
			t.Errorf("GET %s: <h1 class=\"page-title\"> count = %d, want 1", r.path, got)
		}
		if strings.Contains(body, "</a> | <") || strings.Contains(body, "</details> | <") {
			t.Errorf("GET %s: menu should not contain hardcoded ' | ' pipe text nodes", r.path)
		}
		if !strings.Contains(body, `<meta name="msvalidate.01" content="TEST_TOKEN">`) {
			t.Errorf("GET %s: missing configured meta_tags entry", r.path)
		}
		if !strings.Contains(body, `aria-label="Change Theme"`) {
			t.Errorf("GET %s: missing localized theme toggle aria-label", r.path)
		}
	}

	// Verify /feed re-enabled header
	feedBody := get(h, "/feed").Body.String()
	if !strings.Contains(feedBody, "Feed Archive") || !strings.Contains(feedBody, "Subscribe in your reader") {
		t.Errorf("/feed should render FeedTitle and FeedSubtitle in page_header")
	}

	// Verify clickable post tags and custom TagsLabel
	postBody := get(h, "/content/srbyte/srbyte-12-34-56-7-8-9-y-el-tiempo").Body.String()
	if !strings.Contains(postBody, `<strong>Topics:</strong>`) {
		t.Errorf("post should render configured TagsLabel")
	}
	if !strings.Contains(postBody, `<a href="/?q=linux" class="tag">linux</a>`) {
		t.Errorf("post tags should link to search query /?q=linux, got:\n%s", postBody)
	}
	if !strings.Contains(postBody, `January 1, 2008`) {
		t.Errorf("post should format date with human-readable default January 2, 2006")
	}
}

func TestUncategorizedPostShowsDateAndCustomDisplayDateFormat(t *testing.T) {
	h := testSetup(t)
	h.cfg.ShowUncategorized = true
	h.cfg.DisplayDateFormat = "Jan 2, 2006"

	rootPost := "---\ntitle: Root Note\ndate: 2026-05-04\nauthor: Rodrigo Amaya\n---\nHello root."
	if err := os.WriteFile(filepath.Join(h.cfg.PostsDir, "root-note.md"), []byte(rootPost), 0644); err != nil {
		t.Fatal(err)
	}
	if err := buildindex.Build(h.cfg); err != nil {
		t.Fatal(err)
	}
	b := blog.New(h.cfg)
	h = New(h.cfg, b)

	w := get(h, "/content/root-note")
	if w.Code != http.StatusOK {
		t.Fatalf("GET /content/root-note: status = %d, want 200", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `<time class="post-date" datetime="2026-05-04">May 4, 2026</time>`) {
		t.Errorf("uncategorized post must render formatted date with DisplayDateFormat, got:\n%s", body)
	}
	if strings.Contains(body, `post-category`) {
		t.Errorf("uncategorized post should not render post-category link")
	}
}

func TestActiveNavAriaCurrent(t *testing.T) {
	h := testSetup(t)
	h.cfg.MenuLinks = []config.MenuLink{
		{Label: "Home", URL: "/"},
		{Label: "About", URL: "/pages/about"},
	}
	h = New(h.cfg, h.b)

	// Home marks only Home link with aria-current="page"
	homeBody := get(h, "/").Body.String()
	if !strings.Contains(homeBody, `<a href="/" aria-current="page">Home</a>`) {
		t.Errorf("Home route should set aria-current=\"page\" on Home link")
	}
	if strings.Contains(homeBody, `class="search-btn" aria-current="page"`) {
		t.Errorf("Home route should not mark search button active")
	}

	// Search marks only search button with aria-current="page"
	searchBody := get(h, "/?q=linux").Body.String()
	if strings.Contains(searchBody, `<a href="/" aria-current="page">Home</a>`) {
		t.Errorf("Search route should not mark Home link active")
	}
	if !strings.Contains(searchBody, `class="search-btn" aria-current="page"`) {
		t.Errorf("Search route should mark search button active")
	}

	// Post inside dropdown category marks dropdown data-active="true" and category link aria-current="page"
	postBody := get(h, "/content/srbyte/linux-commands").Body.String()
	if !strings.Contains(postBody, `<details class="nav-dropdown" name="nav-dropdown" data-active="true">`) {
		t.Errorf("Post route inside dropdown category should mark parent dropdown data-active=\"true\"")
	}
	if !strings.Contains(postBody, `<a href="/content/srbyte/" aria-current="page">`) {
		t.Errorf("Post route should mark parent category link aria-current=\"page\"")
	}
}

func TestUnmatchedRootPathsReturn404AndDockerfilePassesLDFlags(t *testing.T) {
	h := testSetup(t)
	h.cfg.Stats = config.StatsConfig{
		Enabled:    true,
		OutputFile: filepath.Join(t.TempDir(), "missing-stats.json"),
	}

	// Positive: / and /api/stats return 200
	if w := get(h, "/"); w.Code != http.StatusOK {
		t.Errorf("GET / status = %d, want 200", w.Code)
	}
	if w := get(h, "/api/stats"); w.Code != http.StatusOK {
		t.Errorf("GET /api/stats status = %d, want 200", w.Code)
	}

	// Negative: unmatched root paths (like /stats or /2008/01/unknown-post.html) must return 404, not 200 homepage
	for _, unknown := range []string{"/stats", "/unknown-route", "/2008/01/does-not-exist-anywhere.html"} {
		w := get(h, unknown)
		if w.Code != http.StatusNotFound {
			t.Errorf("GET %s: status = %d, want 404", unknown, w.Code)
		}
	}

	// Guardrail: both Dockerfiles must pass -ldflags "${LDFLAGS}" when compiling /out/mdblog for build-stats
	for _, df := range []string{"../../Dockerfile", "../../Dockerfile.debug"} {
		raw, err := os.ReadFile(df)
		if err != nil {
			t.Skipf("%s not readable: %v", df, err)
		}
		if !strings.Contains(string(raw), `go build -ldflags "${LDFLAGS}" -o /out/mdblog ./cmd/mdblog`) {
			t.Errorf("%s must compile /out/mdblog with -ldflags \"${LDFLAGS}\" so stats.json records version and commit", filepath.Base(df))
		}
	}
}
