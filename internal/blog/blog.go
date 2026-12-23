package blog

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ramayac/mdblog/internal/config"
	"github.com/ramayac/mdblog/internal/markdown"
)

// Version info injected at build time via -ldflags. Populated by cmd packages.
var (
	BuildVersion = ""
	BuildCommit  = ""
	BuildDate    = ""
)

// Post represents a single blog post with all its metadata and rendered content.
type Post struct {
	Filename     string
	Slug         string
	Title        string
	Date         string
	Content      string // rendered HTML, populated by getPostBySlug only
	Excerpt      string
	FrontMatter  markdown.FrontMatter
	CategorySlug string
	Category     *CategoryInfo // resolved category, may be nil
}

// CategoryInfo is the displayable info for a category, used in templates.
type CategoryInfo struct {
	BlogName      string
	HeaderContent string
	Folder        string
	Slug          string
	Count         int
	MenuOrder     int
}

// Pagination holds data for building prev/next page links in templates.
type Pagination struct {
	Current int
	Total   int
	HasNext bool
	HasPrev bool
	Next    int
	Prev    int
}

// PostList is returned by GetPosts and SearchPosts.
type PostList struct {
	Posts        []Post
	Pagination   Pagination
	TotalMatches int // populated by SearchPosts
}

// Page represents a standalone page (e.g. About) read from PagesDir.
type Page struct {
	Slug        string
	Title       string
	Content     string // rendered HTML
	FrontMatter markdown.FrontMatter
}

// MenuLink is a navigation link item.
// When SubItems is non-empty the item renders as a dropdown; URL is unused.
type MenuLink struct {
	Label    string
	URL      string
	SubItems []MenuLink
}

// VersionInfo holds build version metadata.
type VersionInfo struct {
	Version string
	Commit  string
	Date    string
}

// Stats holds non-sensitive, public blog metadata served by /api/stats.
type Stats struct {
	Status  string `json:"status"`
	Posts   int    `json:"posts"`
	Tags    int    `json:"tags"`
	Drafts  int    `json:"drafts"`
	Version string `json:"version"`
	Commit  string `json:"commit"`
}

// IndexPost represents a post metadata entry stored in content.index.json.
type IndexPost struct {
	Slug         string `json:"slug"`
	Title        string `json:"title"`
	Date         string `json:"date"`
	Author       string `json:"author"`
	Tags         string `json:"tags"`
	Excerpt      string `json:"excerpt"`
	CategorySlug string `json:"category_slug"`
	SourcePath   string `json:"source_path"`
	Filename     string `json:"filename"`
	Draft        bool   `json:"draft,omitempty"`
}

type indexPost = IndexPost

var (
	slugCleanupRegex = regexp.MustCompile(`[^a-z0-9]+`)
	datePrefixRegex  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-`)
	whitespaceRegex  = regexp.MustCompile(`\s+`)
	htmlTagRegex     = regexp.MustCompile(`<[^>]+>`)
)

// Blog is the core service for reading and serving blog posts.
type Blog struct {
	cfg             *config.Config
	categoriesOnce  sync.Once
	categoriesCache map[string]*CategoryInfo

	indexMu      sync.RWMutex
	indexModTime time.Time
	indexSize    int64
	indexPosts   []indexPost
	indexBySlug  map[string]indexPost
}

// New creates a Blog backed by the given config.
func New(cfg *config.Config) *Blog {
	return &Blog{cfg: cfg}
}

// ─────────────────────────────────────────────────────────────────────────────
// Public API
// ─────────────────────────────────────────────────────────────────────────────

// GetPosts returns a page of posts, optionally filtered to a category.
func (b *Blog) GetPosts(page int, categorySlug string) PostList {
	if page < 1 {
		page = 1
	}
	index := b.loadPostIndex()
	if index != nil {
		return b.getPostsFromIndex(index, page, categorySlug)
	}
	// Fallback: filesystem scan
	return b.scanAndPaginate(page, categorySlug)
}

// SearchPosts searches the post index for posts matching query.
func (b *Blog) SearchPosts(query string, page int) PostList {
	if page < 1 {
		page = 1
	}
	index := b.loadPostIndex()
	if index == nil {
		return PostList{Pagination: b.buildPagination(1, 1)}
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return PostList{Pagination: b.buildPagination(1, 1)}
	}
	var results []Post
	for _, ip := range index {
		haystack := strings.ToLower(ip.Title + " " + ip.Excerpt + " " + ip.Tags)
		if strings.Contains(haystack, q) {
			results = append(results, indexPostToPost(ip))
		}
	}
	sortPostsByDate(results)
	offset, end, pag := paginateBounds(len(results), page, b.cfg.PostsPerPage)
	posts := results[offset:end]
	b.attachCategories(posts)
	return PostList{
		Posts:        posts,
		Pagination:   pag,
		TotalMatches: len(results),
	}
}

// GetPostBySlug returns a fully-rendered post by its slug, optionally scoped
// to a category. Returns nil when not found.
func (b *Blog) GetPostBySlug(slug, categorySlug string) *Post {
	// Path traversal guard validation
	if strings.Contains(slug, "..") || strings.Contains(slug, "/") || strings.Contains(slug, `\`) {
		return nil
	}

	postsDir := b.cfg.PostsDir
	if categorySlug != "" {
		cat := b.GetCategoryBySlug(categorySlug)
		if cat == nil {
			return nil
		}
		postsDir = filepath.Join(b.cfg.PostsDir, cat.Folder)
	}

	fullPath := filepath.Join(postsDir, slug+".md")
	if !fileExists(fullPath) {
		// Index fallback: slug-to-filename mapping (handles slugs that
		// differ from the raw filename, e.g. double-dash collapse).
		if resolved, resolvedCat := b.ResolveSlugViaIndex(slug); resolved != "" {
			fullPath = resolved
			categorySlug = resolvedCat
		}
		if !fileExists(fullPath) {
			return nil
		}
	}

	post, err := b.parsePost(fullPath)
	if err != nil {
		log.Printf("blog: parsePost %s: %v", fullPath, err)
		return nil
	}
	post.CategorySlug = categorySlug
	if categorySlug != "" {
		post.Category = b.GetCategoryBySlug(categorySlug)
	}
	return post
}

// GetPage reads and renders a standalone page by slug from PagesDir.
// Returns nil if the page does not exist or cannot be parsed.
func (b *Blog) GetPage(slug string) *Page {
	// Path traversal guard
	if strings.Contains(slug, "..") || strings.Contains(slug, "/") || strings.Contains(slug, `\`) {
		return nil
	}
	pagesDir := b.cfg.PagesDir
	fullPath := filepath.Join(pagesDir, slug+".md")

	// Security: ensure resolved path stays within PagesDir
	absPages, err := filepath.Abs(pagesDir)
	if err != nil {
		return nil
	}
	absPath, err := filepath.Abs(fullPath)
	if err != nil || !strings.HasPrefix(absPath, absPages+string(filepath.Separator)) {
		return nil
	}

	raw, err := os.ReadFile(absPath)
	if err != nil {
		return nil
	}
	doc := markdown.Parse(string(raw))
	title := doc.FrontMatter.Title
	if title == "" {
		title = slug
	}
	return &Page{
		Slug:        slug,
		Title:       title,
		Content:     doc.HTML,
		FrontMatter: doc.FrontMatter,
	}
}

// GetMenu returns the ordered list of navigation links.
// Static [[menu_links]] come first (in config order), followed by pinned
// category links (sorted by Order). menu.categories items are grouped into
// a single dropdown MenuLink (SubItems populated, URL empty).
func (b *Blog) GetMenu() []MenuLink {
	var links []MenuLink
	for _, ml := range b.cfg.MenuLinks {
		links = append(links, MenuLink{Label: ml.Label, URL: ml.URL})
	}
	links = append(links, b.GetNavPinned()...)
	for _, dropdown := range b.cfg.Menu.Dropdowns {
		if catLinks := b.GetDropdownCategories(dropdown); len(catLinks) > 0 {
			label := dropdown.Label
			if label == "" {
				label = "More"
			}
			links = append(links, MenuLink{Label: label, SubItems: catLinks})
		}
	}
	return links
}

// GetNavPinned returns navigation links for menu.pinned entries, sorted by Order.
func (b *Blog) GetNavPinned() []MenuLink {
	return b.resolveCategoryRefs(b.cfg.Menu.Pinned)
}

// GetDropdownCategories returns navigation links for a dropdown's item entries,
// sorted by Order.
func (b *Blog) GetDropdownCategories(dropdown config.MenuDropdown) []MenuLink {
	return b.resolveCategoryRefs(dropdown.Item)
}

func (b *Blog) resolveCategoryRefs(refs []config.MenuCategoryRef) []MenuLink {
	sorted := make([]config.MenuCategoryRef, len(refs))
	copy(sorted, refs)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Order != sorted[j].Order {
			return sorted[i].Order < sorted[j].Order
		}
		return sorted[i].Category < sorted[j].Category
	})
	var links []MenuLink
	for _, ref := range sorted {
		cat, ok := b.cfg.Categories[ref.Category]
		if !ok {
			continue
		}
		links = append(links, MenuLink{
			Label: cat.BlogName,
			URL:   b.cfg.CategoryPath(ref.Category),
		})
	}
	return links
}

// menuOrderForSlug returns the Order value for a category slug from either
// menu.pinned or any menu.dropdowns item. Returns 9999 if not referenced.
func (b *Blog) menuOrderForSlug(slug string) int {
	for _, ref := range b.cfg.Menu.Pinned {
		if ref.Category == slug {
			return ref.Order
		}
	}
	for _, dropdown := range b.cfg.Menu.Dropdowns {
		for _, ref := range dropdown.Item {
			if ref.Category == slug {
				return ref.Order
			}
		}
	}
	return 9999
}

// countDirectMarkdownFiles counts .md files directly inside dir (non-recursive).
func countDirectMarkdownFiles(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	count := 0
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".md") {
			count++
		}
	}
	return count
}

// GetCategories returns all categories that have at least one post,
// ordered by MenuOrder (ascending), then slug for ties.
// Parent categories include post counts from their configured sub-categories,
// ignoring unconfigured subfolders on disk.
func (b *Blog) GetCategories() map[string]*CategoryInfo {
	b.categoriesOnce.Do(func() {
		directCounts := make(map[string]int, len(b.cfg.Categories))
		for slug := range b.cfg.Categories {
			dir := filepath.Join(b.cfg.PostsDir, b.cfg.CategoryFolder(slug))
			directCounts[slug] = countDirectMarkdownFiles(dir)
		}

		cats := make(map[string]*CategoryInfo)
		for slug, cat := range b.cfg.Categories {
			folder := b.cfg.CategoryFolder(slug)
			prefix := folder + "/"
			count := directCounts[slug]
			for otherSlug := range b.cfg.Categories {
				if otherSlug == slug {
					continue
				}
				if strings.HasPrefix(b.cfg.CategoryFolder(otherSlug), prefix) {
					count += directCounts[otherSlug]
				}
			}
			if count > 0 {
				cats[slug] = &CategoryInfo{
					BlogName:      cat.BlogName,
					HeaderContent: cat.HeaderContent,
					Folder:        cat.Folder,
					Slug:          slug,
					Count:         count,
					MenuOrder:     b.menuOrderForSlug(slug),
				}
			}
		}
		b.categoriesCache = cats
	})
	return b.categoriesCache
}

// GetCategoriesSorted returns categories sorted by MenuOrder (ascending), then slug,
// filtering out categories where the configuration has index = false.
func (b *Blog) GetCategoriesSorted() []CategoryInfo {
	m := b.GetCategories()
	out := make([]CategoryInfo, 0, len(m))
	for _, c := range m {
		catConfig, ok := b.cfg.Categories[c.Slug]
		if ok && !catConfig.Index {
			continue
		}
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].MenuOrder != out[j].MenuOrder {
			return out[i].MenuOrder < out[j].MenuOrder
		}
		return out[i].Slug < out[j].Slug
	})
	return out
}

// GetCategoryBySlug returns category info by slug, or nil if not found.
func (b *Blog) GetCategoryBySlug(slug string) *CategoryInfo {
	return b.GetCategories()[slug]
}

// GetSubCategories returns all sub-categories that belong to the given parent category slug.
// A category is considered a sub-category if its configured folder path starts with
// the parent's folder path followed by a slash (e.g. "projects/android" is a sub-category of "projects").
func (b *Blog) GetSubCategories(parentSlug string) []CategoryInfo {
	parent := b.GetCategoryBySlug(parentSlug)
	if parent == nil {
		return nil
	}
	parentFolder := parent.Folder
	if parentFolder == "" {
		parentFolder = parentSlug
	}
	prefix := parentFolder + "/"

	var out []CategoryInfo
	m := b.GetCategories()
	for _, c := range m {
		if c.Slug == parentSlug {
			continue
		}
		folder := c.Folder
		if folder == "" {
			folder = c.Slug
		}
		if strings.HasPrefix(folder, prefix) {
			out = append(out, *c)
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].MenuOrder != out[j].MenuOrder {
			return out[i].MenuOrder < out[j].MenuOrder
		}
		return out[i].Slug < out[j].Slug
	})
	return out
}

// GetFeedPosts returns up to maxItems posts (newest first) for feed/RSS use.
// Posts are loaded from the JSON index without pagination.
func (b *Blog) GetFeedPosts(maxItems int) []Post {
	index := b.loadPostIndex()
	if index == nil {
		return nil
	}
	if maxItems > 0 && len(index) > maxItems {
		index = index[:maxItems]
	}
	posts := make([]Post, 0, len(index))
	for _, ip := range index {
		posts = append(posts, indexPostToPost(ip))
	}
	b.attachCategories(posts)
	return posts
}

// ParseMarkdown renders a Markdown string to HTML.
func (b *Blog) ParseMarkdown(content string) string {
	return markdown.Parse(content).HTML
}

// GetVersionInfo returns build version metadata.
func (b *Blog) GetVersionInfo() VersionInfo {
	return VersionInfo{
		Version: BuildVersion,
		Commit:  BuildCommit,
		Date:    BuildDate,
	}
}

// ComputeStats aggregates public post, unique tag, and draft counts from indexed posts.
func ComputeStats(posts []IndexPost) Stats {
	uniqueTags := make(map[string]struct{})
	published := 0
	drafts := 0
	for _, p := range posts {
		if p.Draft {
			drafts++
			continue
		}
		published++
		if p.Tags != "" {
			for _, raw := range strings.Split(p.Tags, ",") {
				if tag := strings.ToLower(strings.TrimSpace(raw)); tag != "" {
					uniqueTags[tag] = struct{}{}
				}
			}
		}
	}
	return Stats{
		Status:  "ok",
		Posts:   published,
		Tags:    len(uniqueTags),
		Drafts:  drafts,
		Version: BuildVersion,
		Commit:  BuildCommit,
	}
}

// GetStats computes live blog stats from the cached post index.
func (b *Blog) GetStats() Stats {
	return ComputeStats(b.loadPostIndex())
}

// GetConfig returns the underlying config, useful for templates.
func (b *Blog) GetConfig() *config.Config {
	return b.cfg
}

// ─────────────────────────────────────────────────────────────────────────────
// Index loading
// ─────────────────────────────────────────────────────────────────────────────

// LoadIndex reads and parses a content.index.json file from disk.
func LoadIndex(path string) ([]IndexPost, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var posts []IndexPost
	if err := json.Unmarshal(data, &posts); err != nil {
		return nil, err
	}
	return posts, nil
}

func (b *Blog) loadPostIndex() []indexPost {
	path := b.cfg.PostIndexFile
	if path == "" {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}

	b.indexMu.RLock()
	if b.indexPosts != nil && b.indexModTime.Equal(info.ModTime()) && b.indexSize == info.Size() {
		posts := b.indexPosts
		b.indexMu.RUnlock()
		return posts
	}
	b.indexMu.RUnlock()

	b.indexMu.Lock()
	defer b.indexMu.Unlock()

	// Double-check after acquiring write lock.
	if b.indexPosts != nil && b.indexModTime.Equal(info.ModTime()) && b.indexSize == info.Size() {
		return b.indexPosts
	}

	posts, err := LoadIndex(path)
	if err != nil {
		log.Printf("blog: loadPostIndex error: %v — falling back to filesystem scan", err)
		return nil
	}

	bySlug := make(map[string]indexPost, len(posts))
	for _, ip := range posts {
		if _, exists := bySlug[ip.Slug]; !exists {
			bySlug[ip.Slug] = ip
		}
	}

	b.indexPosts = posts
	b.indexBySlug = bySlug
	b.indexModTime = info.ModTime()
	b.indexSize = info.Size()
	return posts
}

func (b *Blog) getPostsFromIndex(index []indexPost, page int, categorySlug string) PostList {
	var filtered []indexPost
	if categorySlug != "" {
		for _, ip := range index {
			if ip.CategorySlug == categorySlug {
				filtered = append(filtered, ip)
			}
		}
	} else {
		// Aggregated: uncategorized + categories with index=true
		indexedCats := b.indexedCategorySlugs()
		for _, ip := range index {
			if ip.CategorySlug == "" {
				if b.cfg.ShowUncategorized {
					filtered = append(filtered, ip)
				}
			} else if indexedCats[ip.CategorySlug] {
				filtered = append(filtered, ip)
			}
		}
	}

	offset, end, pag := paginateBounds(len(filtered), page, b.cfg.PostsPerPage)

	posts := make([]Post, 0, end-offset)
	for _, ip := range filtered[offset:end] {
		posts = append(posts, indexPostToPost(ip))
	}
	b.attachCategories(posts)
	return PostList{
		Posts:      posts,
		Pagination: pag,
	}
}

func (b *Blog) indexedCategorySlugs() map[string]bool {
	m := make(map[string]bool)
	for slug, cat := range b.cfg.Categories {
		if cat.Index {
			m[slug] = true
		}
	}
	return m
}

// ─────────────────────────────────────────────────────────────────────────────
// Filesystem fallback scan
// ─────────────────────────────────────────────────────────────────────────────

func (b *Blog) scanAndPaginate(page int, categorySlug string) PostList {
	var posts []Post
	if categorySlug != "" {
		cat := b.GetCategoryBySlug(categorySlug)
		if cat == nil {
			return PostList{Pagination: b.buildPagination(1, 1)}
		}
		posts = b.scanFolder(filepath.Join(b.cfg.PostsDir, cat.Folder), categorySlug)
	} else {
		if b.cfg.ShowUncategorized {
			posts = append(posts, b.scanFolder(b.cfg.PostsDir, "")...)
		}
		for slug, cat := range b.cfg.Categories {
			if cat.Index {
				dir := filepath.Join(b.cfg.PostsDir, cat.Folder)
				posts = append(posts, b.scanFolder(dir, slug)...)
			}
		}
	}
	sortPostsByDate(posts)
	offset, end, pag := paginateBounds(len(posts), page, b.cfg.PostsPerPage)
	return PostList{
		Posts:      posts[offset:end],
		Pagination: pag,
	}
}

func (b *Blog) scanFolder(dir, categorySlug string) []Post {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var posts []Post
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".md") {
			continue
		}
		post, err := b.parsePost(filepath.Join(dir, e.Name()))
		if err != nil {
			log.Printf("blog: scanFolder skip %s: %v", e.Name(), err)
			continue
		}
		post.CategorySlug = categorySlug
		if categorySlug != "" {
			post.Category = b.GetCategoryBySlug(categorySlug)
		}
		posts = append(posts, *post)
	}
	return posts
}

// ─────────────────────────────────────────────────────────────────────────────
// Post parsing
// ─────────────────────────────────────────────────────────────────────────────

func (b *Blog) parsePost(fullPath string) (*Post, error) {
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", fullPath, err)
	}
	doc := markdown.Parse(string(data))
	filename := filepath.Base(fullPath)
	slug := generateSlug(filename)

	title := doc.FrontMatter.Title
	if title == "" {
		title = titleFromFilename(filename)
	}

	date := doc.FrontMatter.Date
	if date == "" {
		info, err := os.Stat(fullPath)
		if err == nil {
			date = info.ModTime().Format(b.cfg.DateFormat)
		} else {
			date = time.Now().Format(b.cfg.DateFormat)
		}
	}

	return &Post{
		Filename:    filename,
		Slug:        slug,
		Title:       title,
		Date:        date,
		Content:     doc.HTML,
		Excerpt:     generateExcerpt(doc.HTML, b.cfg.ExcerptLength),
		FrontMatter: doc.FrontMatter,
	}, nil
}

// ResolveSlugViaIndex searches the post index for a slug and returns the full
// filesystem path and category slug when found, or empty strings when not found.
func (b *Blog) ResolveSlugViaIndex(slug string) (string, string) {
	if b.loadPostIndex() == nil {
		return "", ""
	}
	b.indexMu.RLock()
	ip, ok := b.indexBySlug[slug]
	b.indexMu.RUnlock()
	if !ok {
		return "", ""
	}
	catSlug := ip.CategorySlug
	if catSlug == "" {
		candidate := filepath.Join(b.cfg.PostsDir, ip.Filename)
		if fileExists(candidate) {
			return candidate, ""
		}
		return "", ""
	}
	cat, ok := b.cfg.Categories[catSlug]
	if !ok {
		return "", ""
	}
	candidate := filepath.Join(b.cfg.PostsDir, cat.Folder, ip.Filename)
	if fileExists(candidate) {
		return candidate, catSlug
	}
	return "", ""
}

// ─────────────────────────────────────────────────────────────────────────────
// Helpers
// ─────────────────────────────────────────────────────────────────────────────

func indexPostToPost(ip indexPost) Post {
	return Post{
		Filename:     ip.Filename,
		Slug:         ip.Slug,
		Title:        ip.Title,
		Date:         ip.Date,
		Excerpt:      ip.Excerpt,
		CategorySlug: ip.CategorySlug,
		FrontMatter: markdown.FrontMatter{
			Title:       ip.Title,
			Date:        ip.Date,
			Author:      ip.Author,
			Tags:        ip.Tags,
			Description: ip.Excerpt,
		},
	}
}

func (b *Blog) attachCategories(posts []Post) {
	for i := range posts {
		if posts[i].Category == nil && posts[i].CategorySlug != "" {
			posts[i].Category = b.GetCategoryBySlug(posts[i].CategorySlug)
		}
	}
}

func sortPostsByDate(posts []Post) {
	sort.Slice(posts, func(i, j int) bool {
		return posts[i].Date > posts[j].Date
	})
}

func paginateBounds(total, page, perPage int) (int, int, Pagination) {
	totalPages := max1(int(math.Ceil(float64(total) / float64(perPage))))
	offset := (page - 1) * perPage
	if offset > total {
		offset = total
	}
	end := offset + perPage
	if end > total {
		end = total
	}
	return offset, end, Pagination{
		Current: page,
		Total:   totalPages,
		HasNext: page < totalPages,
		HasPrev: page > 1,
		Next:    page + 1,
		Prev:    page - 1,
	}
}

func (b *Blog) buildPagination(current, total int) Pagination {
	return Pagination{
		Current: current,
		Total:   total,
		HasNext: current < total,
		HasPrev: current > 1,
		Next:    current + 1,
		Prev:    current - 1,
	}
}

// SlugFromFilename derives a URL-safe slug from a post filename.
func SlugFromFilename(filename string) string {
	name := strings.TrimSuffix(filename, filepath.Ext(filename))
	slug := strings.ToLower(name)
	slug = slugCleanupRegex.ReplaceAllString(slug, "-")
	return strings.Trim(slug, "-")
}

// TitleFromFilename derives a fallback post title from a filename.
func TitleFromFilename(filename string) string {
	name := strings.TrimSuffix(filename, filepath.Ext(filename))
	name = datePrefixRegex.ReplaceAllString(name, "")
	name = strings.ReplaceAll(name, "-", " ")
	name = strings.ReplaceAll(name, "_", " ")
	if name == "" {
		return ""
	}
	r, size := utf8.DecodeRuneInString(name)
	return string(unicode.ToTitle(r)) + name[size:]
}

// AtomicWrite writes data to path via a temporary file and rename.
func AtomicWrite(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil { // #nosec G301 -- generated artifacts must be world-readable for AWS Lambda's unprivileged runtime user
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil { // #nosec G306 -- generated artifacts must be world-readable for AWS Lambda's unprivileged runtime user
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func generateSlug(filename string) string {
	return SlugFromFilename(filename)
}

func titleFromFilename(filename string) string {
	return TitleFromFilename(filename)
}

func generateExcerpt(htmlContent string, length int) string {
	// Strip all HTML tags
	text := htmlTagRegex.ReplaceAllString(htmlContent, "")
	text = whitespaceRegex.ReplaceAllString(text, " ")
	text = strings.TrimSpace(text)
	if len(text) <= length {
		return text
	}
	text = text[:length]
	if idx := strings.LastIndex(text, " "); idx > 0 {
		text = text[:idx]
	}
	return text + "..."
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func max1(n int) int {
	if n < 1 {
		return 1
	}
	return n
}

var oldURLRegex = regexp.MustCompile(`^/(\d{4})/(\d{2})/([^/]+)$`)

// ResolveOldURL maps legacy URL paths like "/2008/07/musica-legalmente-gratuita.html" (or without .html)
// to a modern Post. Returns the post and true if resolved, or nil and false otherwise.
func (b *Blog) ResolveOldURL(path string) (*Post, bool) {
	// Strip optional .html suffix
	path = strings.TrimSuffix(path, ".html")

	matches := oldURLRegex.FindStringSubmatch(path)
	if matches == nil {
		return nil, false
	}
	year := matches[1]
	month := matches[2]
	oldSlug := matches[3]

	index := b.loadPostIndex()
	if index == nil {
		return nil, false
	}

	cleanOld := cleanSlug(oldSlug)

	// 1. Try match with year/month constraint
	for _, ip := range index {
		if len(ip.Date) >= 7 && ip.Date[0:4] == year && ip.Date[5:7] == month {
			cleanPost := cleanSlug(b.normalizeSlugForMatch(ip.Slug))
			if slugMatchesPrefixOrExact(cleanPost, cleanOld) || slugMatchesFuzzy(cleanPost, cleanOld, false) {
				if post := b.GetPostBySlug(ip.Slug, ip.CategorySlug); post != nil {
					return post, true
				}
			}
		}
	}

	// 2. Fallback: Search entire index without year/month constraint (handles publish vs draft date discrepancies)
	// Pass 2a: Try exact, prefix, suffix match first
	for _, ip := range index {
		cleanPost := cleanSlug(b.normalizeSlugForMatch(ip.Slug))
		if slugMatchesPrefixOrExact(cleanPost, cleanOld) {
			if post := b.GetPostBySlug(ip.Slug, ip.CategorySlug); post != nil {
				return post, true
			}
		}
	}

	// Pass 2b: Try Levenshtein match next
	for _, ip := range index {
		cleanPost := cleanSlug(b.normalizeSlugForMatch(ip.Slug))
		if slugMatchesFuzzy(cleanPost, cleanOld, true) {
			if post := b.GetPostBySlug(ip.Slug, ip.CategorySlug); post != nil {
				return post, true
			}
		}
	}

	return nil, false
}

// slugMatchesPrefixOrExact checks exact equality, prefix/suffix containment,
// or prefix-restricted Levenshtein distance <= 2 for truncated slugs.
func slugMatchesPrefixOrExact(cleanPost, cleanOld string) bool {
	if cleanPost == cleanOld ||
		strings.HasPrefix(cleanPost, cleanOld) ||
		strings.HasPrefix(cleanOld, cleanPost) ||
		strings.HasSuffix(cleanPost, cleanOld) ||
		strings.HasSuffix(cleanOld, cleanPost) {
		return true
	}
	minLen := min(len(cleanPost), len(cleanOld))
	return minLen >= 10 && levenshtein(cleanPost[:minLen], cleanOld[:minLen]) <= 2
}

// slugMatchesFuzzy checks Levenshtein distance <= 2 or <= 20% of cleanOld length.
func slugMatchesFuzzy(cleanPost, cleanOld string, requireMinLenForRatio bool) bool {
	dist := levenshtein(cleanPost, cleanOld)
	if dist <= 2 {
		return true
	}
	if requireMinLenForRatio && len(cleanOld) < 10 {
		return false
	}
	return dist <= len(cleanOld)/5
}

func levenshtein(s, t string) int {
	if len(s) < len(t) {
		s, t = t, s
	}
	if len(t) == 0 {
		return len(s)
	}
	r1 := make([]int, len(t)+1)
	r2 := make([]int, len(t)+1)
	for j := range r1 {
		r1[j] = j
	}
	for i := 1; i <= len(s); i++ {
		r2[0] = i
		for j := 1; j <= len(t); j++ {
			cost := 1
			if s[i-1] == t[j-1] {
				cost = 0
			}
			r2[j] = r2[j-1] + 1
			if r1[j]+1 < r2[j] {
				r2[j] = r1[j] + 1
			}
			if r1[j-1]+cost < r2[j] {
				r2[j] = r1[j-1] + cost
			}
		}
		copy(r1, r2)
	}
	return r1[len(t)]
}

func cleanSlug(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, "á", "a")
	s = strings.ReplaceAll(s, "é", "e")
	s = strings.ReplaceAll(s, "í", "i")
	s = strings.ReplaceAll(s, "ó", "o")
	s = strings.ReplaceAll(s, "ú", "u")
	s = strings.ReplaceAll(s, "ñ", "n")
	s = strings.ReplaceAll(s, "ü", "u")
	s = strings.ReplaceAll(s, "que", "qu")

	var sb strings.Builder
	var last rune
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if r == last {
				continue
			}
			sb.WriteRune(r)
			last = r
		}
	}
	return sb.String()
}

// normalizeSlugForMatch strips date prefixes and category prefixes from a slug
func (b *Blog) normalizeSlugForMatch(slug string) string {
	// Remove date prefix (e.g. 2026-05-19-)
	slug = datePrefixRegex.ReplaceAllString(slug, "")

	// Remove any known category prefix (e.g. "srbyte-")
	for catSlug := range b.cfg.Categories {
		if strings.HasPrefix(slug, catSlug+"-") {
			slug = strings.TrimPrefix(slug, catSlug+"-")
			break
		}
	}
	return slug
}
