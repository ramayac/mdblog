# Ramayac's Markdown Blog Engine

Personal Markdown blog engine (`mdblog`) written in **Go** and deployed as a minimal Docker container on AWS Lambda, powering [ramayac.com](https://ramayac.com).

This is a **personal project**, not a general-purpose blog framework. The engine, themes, configuration, standalone pages, and blog posts all live together in this repository around one workflow: **Write → Commit → Publish**.

Author: [@ramayac](https://x.com/ramayac).

## Features

- Write posts in Markdown with YAML-style front matter
- **Standalone pages** (`pages/` directory, `/pages/<slug>`) — About, Privacy, Support, or any single page without dates or categories
- Built-in pagination powered by a **build-time metadata index** (handles 300+ posts without Lambda timeouts)
- Standalone search page using the pre-built metadata index
- **RSS 2.0 feed** (`/feed.xml`) generated at build time; human-readable feed page at `/feed`
- **Public JSON stats endpoint** (`GET /api/stats`) served from a pre-built `stats.json` file generated at build time
- Fallback post routing for clean URLs (resolves posts missing a category path)
- GitHub Flavoured Markdown + footnotes via [Goldmark](https://github.com/yuin/goldmark)
- Custom JavaScript support per post
- Responsive design with Dark/Light theme based on OS preference
- Gzip compression (when supported by the client)
- Dynamic navigation menu driven by `config.toml`, with category **dropdown** grouping
- Landing page with category cards (no full post scan on homepage)
- Statically linked Go binary — no runtime dependencies
- Minimal `FROM scratch` Docker image, read-only filesystem, all capabilities dropped
- AWS Lambda ready via [algnhsa](https://github.com/akrylysov/algnhsa)

## Workflow

The site runs as a container image on AWS Lambda behind API Gateway and Cloudflare.

1. Add or edit a Markdown post under `content/<category>/`.
2. Preview locally with `make serve` (and run `make test` / `make lint`).
3. Commit and push to `master` (or publish a GitHub release).
4. GitHub Actions builds the `FROM scratch` Docker image, scans it with Trivy, pushes it to GHCR, mirrors it to Amazon ECR, and updates the Lambda function.

For local commands, see [Running Locally](#running-locally) below.

## Running Locally

Requires **Go 1.26+** and `make`. No other runtime dependencies.

```bash
make build-index     # Generate post metadata index (content/content.index.json)
make build-feed      # Generate RSS feed (feed.xml — requires build-index first)
make build-sitemap   # Generate sitemap.xml and robots.txt (requires build-index first)
make build-stats     # Generate stats.json (requires build-index first)
make serve           # Start HTTP dev server at http://localhost:8080
make lint            # Run config check, link linter, style/WCAG linter, and go vet
make lint-styles     # Run static CSS hygiene, WCAG AA contrast, and template CSP/XSS checks
make lint-layout     # Run headless Chromium layout geometry checks (requires Playwright)
make vuln            # Run govulncheck for Go dependency and stdlib vulnerabilities
make test            # Build index + feed + sitemap + stats, then run the Go test suite
make benchmark       # Run the HTTP performance benchmark using ApacheBench
make render random   # Render a random post to a standalone HTML file
make request URL="/" # Simulate a GET request to "/" and print to stdout
make clean-urls      # Replace absolute srbyte.com URLs with relative root paths
```

> **Tip:** Run `make build-index`, `make build-feed`, `make build-sitemap`, and `make build-stats` (or `go run ./cmd/mdblog build`) whenever you add or edit posts
> locally so listings, RSS, sitemap, and `/api/stats` reflect your changes immediately.

## Repository Wiki

This repo maintains a persistent `wiki/` directory powered by [go-wiki-engine](https://github.com/ramayac/go-wiki-engine).

## Deployment (AWS Lambda)

The production image uses a **multi-stage Docker build**: a `golang:1.26` stage compiles the Go binary (embedding templates and assets) and generates the post index; the final stage copies only the binary, content, config and generated feeds/sitemaps into a minimal `FROM scratch` image.

```bash
make docker-build                        # Build production image (FROM scratch, Lambda-ready)
make docker-push REGISTRY=ghcr.io/...   # Tag and push to a container registry
make docker-pull TAG=1.2.3              # Pull a release image and tag as latest
```

After pushing the image, update the Lambda function to use the new image URI.

### Debug Variant (with on-disk assets)

The default `Dockerfile` is now the embedded production variant (where `templates/` and `assets/` are baked into the binary via `go:embed`). For local Docker development and debugging with templates and assets on disk, `Dockerfile.debug` is used.

```bash
make docker-build-debug   # Build the debug-variant image
```

### Continuous Deployment (CI/CD)

GitHub Actions automates validation and deployment:
- **CI** (`ci.yml`): runs `go mod verify`, `go vet`, link/style/layout linters, `CGO_ENABLED=0 go test ./...` on push/PR (`go test -race ./...` on biweekly schedule), `govulncheck`, `gosec`, and `gitleaks` secret scanning.
- **Release & Deploy** (`ghcr-release.yml` → `aws-deploy.yml`): pushing a `.md` file under `content/` to `master` or publishing a GitHub release builds the Docker image, scans it with Trivy (`HIGH,CRITICAL`), pushes to GHCR, mirrors to Amazon ECR, and updates the Lambda function.

### Caching on Lambda

There is no file-based cache. The container filesystem is read-only; the pre-built JSON index and artifacts are baked into the image, and both the parsed index and static page chrome (nav menu, footer, CSS version, index blurb) are cached in memory across warm Lambda invocations. HTTP `Cache-Control` headers are controlled via `[cache]` in `config.toml`.

## Creating a New Post

```bash
make new-post TITLE="My Post Title" CATEGORY=my-category TAGS="tag1, tag2"
```

Creates a pre-filled `.md` file at `content/<category>/YYYY-MM-DD-my-post-title.md`.
Author is read automatically from `config.toml`. `CATEGORY` and `TAGS` are optional.

## Writing Posts

Create a `.md` file in a category subfolder under `content/` with front matter:

```yaml
---
title: My Post
date: 2026-01-15
author: Rodrigo Amaya
tags: tag1, tag2
description: Optional meta description
js: optional-script.js   # loaded from assets/js/
---

Markdown content here.
```

## Navigation Menu

The nav bar is driven entirely by `config.toml` and renders in three layers:

1. **`[[menu_links]]`** — static links, always shown first (e.g. Home, About).
2. **`[[menu.pinned]]`** — category links shown directly in the bar (no dropdown).
3. **`[[menu.dropdowns]]`** — one or more dropdown menus, each with a `label` and `item` list.

```toml
# Static links
[[menu_links]]
label = "Home"
url   = "/"

[[menu_links]]
label = "About"
url   = "/pages/about"

# Pinned categories — shown inline in the nav bar
[[menu.pinned]]
category = "guides"
order    = 2

# Dropdown sections
[[menu.dropdowns]]
label = "Writings"
item = [
    { category = "personal", order = 1 },
    { category = "srbyte", order = 2 }
]
```

Result: `HOME | ABOUT | GUIDES | WRITINGS ▾ | 🔍 | 🌓`
Hovering **WRITINGS ▾** opens the dropdown with all configured category links.

## Standalone Pages

Pages are Markdown files that live in `pages/` (configurable via `pages_dir`). Unlike posts they have no date, category, author, or tags — just a title and rendered content.

```bash
# Create a page
echo '---\ntitle: About\n---\n# About Me\n...' > pages/about.md
```

Add a nav link in `config.toml`:

```toml
[[menu_links]]
label = "About"
url   = "/pages/about"
```

Routes: `/pages/<slug>` renders `pages/<slug>.md` using `templates/page.html` (legacy `/page?slug=<slug>` 301-redirects here).

## Landing Page and Search

The home page (`/` with no query params) shows a static landing page with category cards.
To add an optional intro blurb above the cards, create `content/index.md`.

Browsing posts: `/content/<folder>/`
Searching posts: `/?q=keyword` (requires the post metadata index)

## RSS Feed

MDBlog generates a valid RSS 2.0 feed at build time — no XML is generated on every request.

- **`/feed.xml`** — Machine-readable RSS 2.0 feed served on request from the pre-built file
- **`/feed`** — Human-readable feed page listing all recent posts (date, category, title)

Configure the feed in `config.toml`:

```toml
[feed]
enabled     = true
base_url    = "https://ramayac.com"   # required — used for absolute URLs in the XML
max_items   = 50
output_file = "feed.xml"
```

Channel title and description come from top-level `blog_name` and `blog_description`. `base_url` is **required** when `feed.enabled = true`. `make build-index` must run before `make build-feed`.

To add a "Feed" link to the nav bar, add to `config.toml`:

```toml
[[menu_links]]
label = "Feed"
url   = "/feed"
```

### Generating the feed

```bash
make build-index   # must run first
make build-feed    # writes feed.xml
```

`make docker-build` runs both steps automatically inside the build stage.

## SEO — Sitemap and robots.txt

MDBlog generates `sitemap.xml` and `robots.txt` at build time. In production, these pre-built files are served directly from disk; during local development (`make serve`), the server generates them on-the-fly so no extra build step is required.

- **`/sitemap.xml`** — Valid XML sitemap listing the homepage, all category pages, all individual posts, and standalone pages (`/pages/*`)
- **`/robots.txt`** — Allows all crawlers and points to the sitemap

Configure in `config.toml`:

```toml
[sitemap]
enabled              = true
output_file          = "sitemap.xml"    # path to write
robots_file          = "robots.txt"     # path to write
changefreq_home      = "weekly"         # valid: always, hourly, daily, weekly, monthly, yearly, never
changefreq_category  = "weekly"
changefreq_post      = "monthly"
priority_home        = "1.0"            # 0.0–1.0
priority_category    = "0.8"
priority_post        = "0.6"
```

`sitemap.enabled = true` requires `feed.base_url` to be set (used for absolute URLs).

### Generating sitemap and robots.txt

```bash
make build-index    # must run first
make build-sitemap  # writes sitemap.xml and robots.txt
```

`make docker-build` runs `mdblog build` (`build-index`, `build-feed`, `build-sitemap`, `build-stats`) automatically inside the Docker build stage.

## Categories

Register categories in `config.toml`:

```toml
[categories.my-category]
blog_name      = "Display Name"
header_content = "Subtitle."
folder         = "my-category"   # subfolder under content/
index          = true            # show as a card on the homepage
```

Add the category to `[[menu.pinned]]` or `[[menu.dropdowns]]` to display it in the nav bar, then add `.md` files to `content/my-category/`.

## Post Metadata Index

Listing and pagination pages are powered by a **pre-built metadata index** (`content/content.index.json`) that avoids scanning and parsing all Markdown files on every request.

### How it works

1. `make build-index` (`internal/buildindex.Build()`) scans all posts, extracts front-matter metadata, and writes `content/content.index.json`. **Goldmark is never called** — full post bodies are not rendered during this step.
2. `make docker-build` runs `make build-index` automatically inside the Docker build stage, so the index is baked into the image.
3. At request time, `blog.GetPosts()` reads the index for filtering and pagination, and `blog.SearchPosts()` uses it for full-text search — no `.md` files are opened.
4. Individual post pages still parse the full Markdown body, but only for the single requested post. The index is also used as a fallback to resolve a post's parent category when it is missing from the URL.

### Fallback

If `content/content.index.json` is absent, the blog falls back to a live filesystem scan with a performance warning logged. Search and slug-only URL resolution will not work without the index.

### Keeping the index fresh

```bash
make build-index   # regenerate content/content.index.json
```

## Configuration

Edit `config.toml` to customize all settings. Key fields:

| Key | Purpose |
|-----|---------|
| `blog_name` | Site title |
| `author_name` | Default author for new posts |
| `blog_description` | Landing page subtitle and RSS/meta description |
| `footer_content` | Footer text (Markdown supported) |
| `posts_per_page` | Pagination size |
| `excerpt_length` | Max characters in post excerpt |
| `show_uncategorized` | Show root-level posts in listings |
| `post_index_file` | Path to pre-built metadata index |
| `pages_dir` | Standalone pages directory (default `"pages"`) |
| `date_format` | ISO date layout for indexing and sitemaps (default `"2006-01-02"`) |
| `display_date_format` | Human-readable UI date layout (default `"January 2, 2006"`) |
| `css_theme` | Active CSS theme path (overridable via `MDBLOG_CSS_THEME`) |
| `[[meta_tags]]` | Custom `<meta name="..." content="...">` head tags |
| `[[menu_links]]` | Static nav links |
| `[categories.<slug>]` | Category definitions |
| `[csp]` | Content Security Policy (`enabled`, `header`) |
| `[cache]` | HTTP `Cache-Control` max-age settings |
| `[feed]` | RSS 2.0 feed settings (`enabled`, `base_url`, `max_items`, `output_file`) |
| `[sitemap]` | Sitemap and `robots.txt` generation settings |
| `[stats]` | Public JSON stats endpoint (`enabled`, `output_file`) |
| `[labels]` | All user-visible UI strings |

## Architecture

```
cmd/
  mdblog/           # CLI: serve | build | build-index | build-feed | build-sitemap | build-stats | render | request | lint-links | content-count | version
  lambda/           # AWS Lambda entry point (disk-based templates/assets)
  lambda-embed/     # AWS Lambda entry point (templates+assets in binary)
internal/
  blog/             # Core domain: posts, pages, pagination, menu, search, stats, cached index
  buildfeed/        # Build-time RSS 2.0 feed generator
  buildindex/       # Build-time metadata index generator
  buildsitemap/     # Build-time sitemap.xml and robots.txt generator
  buildstats/       # Build-time public stats.json generator
  config/           # TOML config loader + canonical URL helpers
  markdown/         # Front matter parser + Goldmark renderer
  render/           # CLI render and request subcommands
  server/           # net/http ServeMux handler: routing, FileServerFS, templates, gzip, CSP, SEO, /api/stats
templates/          # Go html/template files (*.html)
assets/css/         # CSS themes (base, simple, anthropic, default)
assets/js/          # site.js (theme toggle + dropdown dismiss) and optional per-post JS
content/            # All blog post content (organized in category subfolders)
pages/              # Standalone pages (about.md, etc.) — no category, no date
embed.go            # go:embed declarations
config.toml         # Runtime configuration
Dockerfile          # Production Lambda image (embedded templates+assets, FROM scratch, non-root USER 65532:65532)
Dockerfile.debug    # Debug variant (binary + content + pages + templates + assets + config)
```

## Requirements

**Production (Lambda):**
- Docker (to build the image)
- AWS account with Lambda + API Gateway (+ optionally CloudFront)
- Container registry (e.g. ghcr.io or ECR)

**Local development:**
- Go 1.26+
- `make`

No database. All data is read from the `content/` directory and the pre-built JSON index.

## License

MIT License
