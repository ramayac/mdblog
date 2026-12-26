package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Config holds all runtime configuration for the blog.
type Config struct {
	BlogName               string              `toml:"blog_name"`
	AuthorName             string              `toml:"author_name"`
	Lang                   string              `toml:"lang"`
	BlogDescription        string              `toml:"blog_description"`
	FooterContent          string              `toml:"footer_content"`
	PostsPerPage           int                 `toml:"posts_per_page"`
	ExcerptLength          int                 `toml:"excerpt_length"`
	ShowUncategorized      bool                `toml:"show_uncategorized"`
	UncategorizedLabel     string              `toml:"uncategorized_label"`
	ShowRenderTime         bool                `toml:"show_render_time"`
	PostsDir               string              `toml:"posts_dir"`
	PagesDir               string              `toml:"pages_dir"`
	PostIndexFile          string              `toml:"post_index_file"`
	DateFormat             string              `toml:"date_format"`
	DisplayDateFormat      string              `toml:"display_date_format"`
	DefaultMetaDescription string              `toml:"default_meta_description"`
	CSSTheme               string              `toml:"css_theme"`
	MetaTags               []MetaTag           `toml:"meta_tags"`
	CSP                    CSPConfig           `toml:"csp"`
	Cache                  CacheConfig         `toml:"cache"`
	Feed                   FeedConfig          `toml:"feed"`
	Sitemap                SitemapConfig       `toml:"sitemap"`
	Stats                  StatsConfig         `toml:"stats"`
	Menu                   MenuConfig          `toml:"menu"`
	MenuLinks              []MenuLink          `toml:"menu_links"`
	Categories             map[string]Category `toml:"categories"`
	Labels                 Labels              `toml:"labels"`
}

// FeedConfig holds RSS feed generation settings.
type FeedConfig struct {
	Enabled    bool   `toml:"enabled"`
	BaseURL    string `toml:"base_url"`
	MaxItems   int    `toml:"max_items"`
	OutputFile string `toml:"output_file"`
}

// SitemapConfig holds sitemap and robots.txt generation settings.
type SitemapConfig struct {
	Enabled            bool   `toml:"enabled"`
	OutputFile         string `toml:"output_file"`
	RobotsFile         string `toml:"robots_file"`
	ChangeFreqHome     string `toml:"changefreq_home"`
	ChangeFreqCategory string `toml:"changefreq_category"`
	ChangeFreqPost     string `toml:"changefreq_post"`
	PriorityHome       string `toml:"priority_home"`
	PriorityCategory   string `toml:"priority_category"`
	PriorityPost       string `toml:"priority_post"`
}

// StatsConfig holds build-time public stats JSON generation settings.
type StatsConfig struct {
	Enabled    bool   `toml:"enabled"`
	OutputFile string `toml:"output_file"`
}

// CSPConfig holds Content-Security-Policy settings.
type CSPConfig struct {
	Enabled bool   `toml:"enabled"`
	Header  string `toml:"header"`
}

// CacheConfig holds HTTP cache-control settings.
type CacheConfig struct {
	Enabled      bool `toml:"enabled"`
	MaxAgePages  int  `toml:"max_age_pages"`  // seconds
	MaxAgeAssets int  `toml:"max_age_assets"` // seconds
}

// MetaTag represents a custom <meta name="..." content="..."> tag in <head>.
type MetaTag struct {
	Name    string `toml:"name"`
	Content string `toml:"content"`
}

// MenuLink is a static navigation link.
type MenuLink struct {
	Label string `toml:"label"`
	URL   string `toml:"url"`
}

// MenuConfig holds all navigation placement configuration.
type MenuConfig struct {
	Pinned    []MenuCategoryRef `toml:"pinned"`    // direct inline nav links
	Dropdowns []MenuDropdown    `toml:"dropdowns"` // dropdown sections
}

// MenuDropdown describes the dropdown section of the nav.
type MenuDropdown struct {
	Label string            `toml:"label"` // dropdown button text, e.g. "Writings"
	Item  []MenuCategoryRef `toml:"item"`
}

// MenuCategoryRef references a category by slug with an ordering hint.
type MenuCategoryRef struct {
	Category string `toml:"category"` // must match a key in [categories.*]
	Order    int    `toml:"order"`    // lower = earlier in list
}

// Category defines configuration for a post category folder.
type Category struct {
	BlogName      string `toml:"blog_name"`
	HeaderContent string `toml:"header_content"`
	Folder        string `toml:"folder"`
	Index         bool   `toml:"index"`
	Menu          bool   `toml:"menu"`
}

// Labels holds all user-visible UI strings.
type Labels struct {
	ReadMore             string `toml:"read_more"`
	PostsLabel           string `toml:"posts_label"`
	BackToAll            string `toml:"back_to_all"`
	BackToCategory       string `toml:"back_to_category"`
	NotFoundTitle        string `toml:"not_found_title"`
	NotFoundMessage      string `toml:"not_found_message"`
	NoPostsInCategory    string `toml:"no_posts_in_category"`
	PaginationPrev       string `toml:"pagination_prev"`
	PaginationNext       string `toml:"pagination_next"`
	PageIndicator        string `toml:"page_indicator"`
	AuthorBy             string `toml:"author_by"`
	PostedOn             string `toml:"posted_on"`
	PostedIn             string `toml:"posted_in"`
	TagsLabel            string `toml:"tags_label"`
	ThemeToggle          string `toml:"theme_toggle"`
	SearchTitle          string `toml:"search_title"`
	SearchDescription    string `toml:"search_description"`
	SearchPlaceholder    string `toml:"search_placeholder"`
	SearchButton         string `toml:"search_button"`
	SearchShowingResults string `toml:"search_showing_results"`
	SearchEmptyQuery     string `toml:"search_empty_query"`
	SearchNoResults      string `toml:"search_no_results"`
	SearchResultsTitle   string `toml:"search_results_title"`
	FeedTitle            string `toml:"feed_title"`
	FeedSubtitle         string `toml:"feed_subtitle"`
	FeedSubscribeHeading string `toml:"feed_subscribe_heading"`
	FeedSubscribeDesc    string `toml:"feed_subscribe_desc"`
	FeedSubscribeLink    string `toml:"feed_subscribe_link"`
	FeedNoPosts          string `toml:"feed_no_posts"`
	FeedCapNote          string `toml:"feed_cap_note"`
	FeedColDate          string `toml:"feed_col_date"`
	FeedColCategory      string `toml:"feed_col_category"`
	FeedColTitle         string `toml:"feed_col_title"`
}

// Load reads and parses the TOML config file at the given path.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: cannot read %s: %w", path, err)
	}
	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("config: cannot parse %s: %w", path, err)
	}

	// Apply defaults
	if cfg.Lang == "" {
		cfg.Lang = "en"
	}
	if cfg.PostsDir == "" {
		cfg.PostsDir = "content"
	}
	if cfg.PagesDir == "" {
		cfg.PagesDir = "pages"
	}
	if cfg.PostIndexFile == "" {
		cfg.PostIndexFile = "content/content.index.json"
	}
	if cfg.DateFormat == "" {
		cfg.DateFormat = "2006-01-02"
	}
	if cfg.DisplayDateFormat == "" {
		cfg.DisplayDateFormat = "January 2, 2006"
	}
	if cfg.PostsPerPage == 0 {
		cfg.PostsPerPage = 10
	}
	if cfg.ExcerptLength == 0 {
		cfg.ExcerptLength = 200
	}

	for i := range cfg.Menu.Dropdowns {
		if cfg.Menu.Dropdowns[i].Label == "" {
			cfg.Menu.Dropdowns[i].Label = "More"
		}
	}

	// Cache defaults — only apply when nothing was explicitly configured
	if !cfg.Cache.Enabled && cfg.Cache.MaxAgePages == 0 && cfg.Cache.MaxAgeAssets == 0 {
		cfg.Cache.Enabled = true
	}
	if cfg.Cache.MaxAgePages == 0 {
		cfg.Cache.MaxAgePages = 3600
	}
	if cfg.Cache.MaxAgeAssets == 0 {
		cfg.Cache.MaxAgeAssets = 86400
	}

	// Feed defaults
	if cfg.Feed.MaxItems == 0 {
		cfg.Feed.MaxItems = 50
	}
	if cfg.Feed.OutputFile == "" {
		cfg.Feed.OutputFile = "feed.xml"
	}
	if cfg.Feed.Enabled && cfg.Feed.BaseURL == "" {
		return nil, fmt.Errorf("config: feed.enabled is true but feed.base_url is not set")
	}

	// Sitemap defaults
	if cfg.Sitemap.OutputFile == "" {
		cfg.Sitemap.OutputFile = "sitemap.xml"
	}
	if cfg.Sitemap.RobotsFile == "" {
		cfg.Sitemap.RobotsFile = "robots.txt"
	}
	if cfg.Sitemap.ChangeFreqHome == "" {
		cfg.Sitemap.ChangeFreqHome = "weekly"
	}
	if cfg.Sitemap.ChangeFreqCategory == "" {
		cfg.Sitemap.ChangeFreqCategory = "weekly"
	}
	if cfg.Sitemap.ChangeFreqPost == "" {
		cfg.Sitemap.ChangeFreqPost = "monthly"
	}
	if cfg.Sitemap.PriorityHome == "" {
		cfg.Sitemap.PriorityHome = "1.0"
	}
	if cfg.Sitemap.PriorityCategory == "" {
		cfg.Sitemap.PriorityCategory = "0.8"
	}
	if cfg.Sitemap.PriorityPost == "" {
		cfg.Sitemap.PriorityPost = "0.6"
	}
	if cfg.Sitemap.Enabled && cfg.Feed.BaseURL == "" {
		return nil, fmt.Errorf("config: sitemap.enabled is true but feed.base_url is not set")
	}

	// Stats defaults
	if cfg.Stats.OutputFile == "" {
		cfg.Stats.OutputFile = "stats.json"
	}

	// Backfill folder key from map key when not set explicitly
	for slug, cat := range cfg.Categories {
		if cat.Folder == "" {
			cat.Folder = slug
			cfg.Categories[slug] = cat
		}
	}

	// Allow environment override for multi-theme CI testing and local preview
	if envTheme := strings.TrimSpace(os.Getenv("MDBLOG_CSS_THEME")); envTheme != "" {
		cfg.CSSTheme = envTheme
	}

	// Ensure css_theme has a leading slash if relative to root
	if cfg.CSSTheme != "" && !strings.HasPrefix(cfg.CSSTheme, "/") && !strings.HasPrefix(cfg.CSSTheme, "http://") && !strings.HasPrefix(cfg.CSSTheme, "https://") {
		cfg.CSSTheme = "/" + cfg.CSSTheme
	}

	return &cfg, nil
}

// MustLoad is like Load but panics on error. Suitable for program startup.
func MustLoad(path string) *Config {
	cfg, err := Load(path)
	if err != nil {
		panic(err)
	}
	return cfg
}

// CategoryFolder returns the configured folder for a category slug,
// falling back to the slug itself when unset.
func (c *Config) CategoryFolder(slug string) string {
	if cat, ok := c.Categories[slug]; ok && cat.Folder != "" {
		return cat.Folder
	}
	return slug
}

// CategorySlugByFolder resolves a category folder path (e.g. "writings/personal")
// back to its configured category slug.
func (c *Config) CategorySlugByFolder(folder string) (string, bool) {
	for slug := range c.Categories {
		if c.CategoryFolder(slug) == folder {
			return slug, true
		}
	}
	return "", false
}

// CategoryPath returns the canonical root-relative URL path for a category.
func (c *Config) CategoryPath(slug string) string {
	return "/content/" + c.CategoryFolder(slug) + "/"
}

// PostPath returns the canonical root-relative URL path for a post.
func (c *Config) PostPath(categorySlug, postSlug string) string {
	if categorySlug == "" {
		return "/content/" + postSlug
	}
	return "/content/" + c.CategoryFolder(categorySlug) + "/" + postSlug
}
