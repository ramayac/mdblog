# Ramayac's Markdown Blog Engine (`mdblog`) — Repo Map

## Purpose

Ramayac's Markdown Blog Engine (`mdblog`) is a personal, flat-file blog engine written in Go 1.26, powering [ramayac.com](https://ramayac.com). It is a personal project where engine code, themes, config, pages, and posts live in one repository. It serves Markdown posts and standalone pages, generates build-time artifacts (`content.index.json`, `feed.xml`, `sitemap.xml`, `robots.txt`, `stats.json`), and runs locally or as a non-root `FROM scratch` AWS Lambda container image.

## High-Signal Areas

- `cmd/mdblog/` holds the CLI entry point.
- `cmd/lambda/` and `cmd/lambda-embed/` hold Lambda entry points.
- `internal/blog/` holds post, page, category, menu, and search domain logic.
- `internal/server/` holds HTTP routing, templates, gzip, CSP, and SEO serving.
- `internal/buildindex/`, `internal/buildfeed/`, `internal/buildsitemap/`, and `internal/buildstats/` generate derived artifacts.
- `templates/` and `assets/` define the UI surface.
- `config.toml` is the runtime configuration source of truth.

## Generated Artifacts

- `content/content.index.json` is the build-time metadata index.
- `feed.xml` is the build-time RSS feed.
- `sitemap.xml` and `robots.txt` are build-time SEO outputs.
- `stats.json` is the build-time public stats JSON served by `GET /api/stats`.

## Feed and SEO Artifacts

- `internal/buildfeed/` builds `feed.xml` from `content/content.index.json`, not by re-rendering Markdown posts.
- The RSS feed is enabled through `[feed]` config, uses `feed.base_url` for absolute links, caps output to `feed.max_items`, and writes item descriptions from the prebuilt post excerpts.
- Runtime feed serving has two paths: `/feed.xml` serves the prebuilt XML file directly, while `/feed` renders a human-readable feed page from `blog.GetFeedPosts()`.
- Unlike sitemap and robots, `/feed.xml` does not have a dynamic fallback when the built file is missing; it returns a not-found style error instead.
- `internal/buildsitemap/` builds both `sitemap.xml` and `robots.txt` from the same prebuilt post index.
- The sitemap includes the home page, one URL per discovered category slug, one URL per indexed post, and standalone pages from `pages/`. Category, post, and page URLs use clean routes (`/content/<folder>/`, `/content/<folder>/<slug>`, `/pages/<slug>`), and post/page entries include `lastmod` when available.
- Sitemap `changefreq` and `priority` values come from the `[sitemap]` config block.
- The generated `robots.txt` is intentionally simple: it allows all crawlers and advertises the sitemap URL.
- In production, `server/seo.go` serves the prebuilt `sitemap.xml` and `robots.txt` files from disk. For local development, if those files are absent, the handler can generate fallback responses dynamically so `make serve` still works without running the build step first.

## Template Rendering

- MDBlog uses Go `html/template` for all page rendering.
- `internal/server/handler.go` loads every `templates/*.html` file at startup from `TemplateFS`, which defaults to the on-disk `templates/` directory.
- The embed build can override `TemplateFS` and `AssetsFS` so templates and assets come from the repository-root `go:embed` bundle in `embed.go`.
- `embed.go` lives at the repository root because `go:embed` cannot reach sibling directories through `..`; placing it there lets one package embed both `templates/` and `assets/` directly.
- `embed.go` exposes `EmbeddedTemplates()` and `EmbeddedAssets()`, each returning an `fs.FS` rooted to the corresponding subtree via `fs.Sub`.
- `cmd/lambda-embed/main.go` passes `mdblog.EmbeddedTemplates()` and `mdblog.EmbeddedAssets()` via `server.NewWithOptions`, so the rest of the server code uses injected `fs.FS` instances without mutating package-level globals.
- Static chrome (`menu`, `footerHTML`, `cssVersion`, `versionInfo`, `indexBlurb`) is precomputed once in `server.NewWithOptions()` instead of on every HTTP request.
- `internal/server/handler.go` uses Go's `http.ServeMux` for declarative routing and `http.FileServerFS` for `/assets/*`.
- The purpose of the embed variant is deployment simplicity: the compiled Lambda binary already contains the UI templates and static assets, so the embed Docker image does not need `templates/` or `assets/` copied alongside it at runtime.
- Posts, pages, config, and generated feed and sitemap files still stay on disk in the embed image; `embed.go` is only for templates and assets.
- Each route prepares a shared `templateData` struct that carries global page state such as `Config`, menu links, footer HTML, version info, canonical URL, JSON-LD, and page-specific fields like `Post`, `Posts`, `Page`, `Categories`, and pagination.
- Route-specific templates such as `home.html`, `category.html`, `search.html`, `post.html`, `page.html`, `feed.html`, and `404.html` render the inner body first.
- The handler then stores that inner HTML in `templateData.Content` and executes `layout.html` as the outer shell, so navigation, metadata, footer, theme toggles, and optional per-post JS are centralized in one layout.
- Shared template helpers are registered in the server, including `safeHTML`, `formatDate`, `defaultStr`, and `postPreviewData`.
- `_post_preview.html` is a reusable partial defined as the `post_preview` template and is invoked by listing pages like category and search.
- Post and page bodies are already rendered to HTML by the blog/markdown layer before templates receive them, so templates mostly assemble page chrome, metadata, and links around trusted rendered content.

## Footer

- The footer is rendered once in `templates/layout.html`, so every HTML page shares the same footer shell.
- Each route prepares `FooterHTML` by rendering `footer_content` from `config.toml` through `blog.ParseMarkdown()`, which means the footer text supports Markdown formatting.
- The footer template prints that rendered Markdown first when `FooterHTML` is non-empty.
- The footer can also show build metadata from `blog.GetVersionInfo()`: version, commit, and build date.
- When `show_render_time = true`, the handler measures request render time and appends the value in milliseconds to the footer's version line.
- If render timing is enabled but no build commit is available, the footer still shows the render time by itself.
- Non-HTML artifact endpoints such as `/feed.xml` do not use the footer because they do not render through `layout.html`.

## CSS Themes & Client JS

- Theme selection is global and configuration-driven through `css_theme` in `config.toml`.
- To prevent relative path resolution issues on deep nested request paths, `css_theme` is normalized at configuration load time and server initialization to guarantee a root-relative leading slash `/` if the path is relative.
- `layout.html` loads `/assets/css/base.style.css` and the active theme stylesheet in parallel via separate `<link>` tags (avoiding CSS `@import` waterfalls), both cache-busted with `?v={{ .CSSVersion }}`.
- Static assets are served through `/assets/*` via `http.FileServerFS(assetsFS)` (on-disk `assets/` in default builds, embedded via `go:embed` in `cmd/lambda-embed`).
- `assets/css/base.style.css` is the single shared structural layer and default light/dark token set. `assets/css/simple.style.css` (active default, paper-and-ink editorial theme inspired by `klauria.tech`), `assets/css/anthropic.style.css`, and `assets/css/default.style.css` layer on top of it as clean overrides with zero `!important` rules.
- Light/dark mode uses native CSS `color-scheme: light dark` and `light-dark(...)` tokens in a single `:root` block per theme, with `:root[data-theme="light"]` / `:root[data-theme="dark"]` switching `color-scheme` cleanly without duplicating dark palettes.
- Client-side behavior lives in one tiny file, `assets/js/site.js` (loaded in `<head>` with `?v=`), which applies any saved `localStorage` `theme-mode` before first paint, binds the `.theme-toggle` button, and closes open `<details class="nav-dropdown">` menus on outside click or `Escape`.
- Navigation dropdowns use native `<details class="nav-dropdown" name="nav-dropdown">` / `<summary>` elements (keyboard-accessible, zero-JS toggling, plus CSS hover on fine-pointer desktop).
- Because templates contain zero inline `<script>`, `onclick`, or `style=` attributes, `[csp]` in `config.toml` enforces strict `script-src 'self'; style-src 'self';` with no `'unsafe-inline'`.

## Typography Design Decision

- The site uses two typography modes by design.
- UI surfaces use `--ui-font` (system sans-serif): menu, footer, page and card titles, headings, meta lines, tags, and listing card text.
- Long-form reading prose uses `--body-font` (Georgia serif): paragraphs, lists, and blockquotes inside `.post-content`.
- `body` sets `font-family: var(--body-font)`, so every element inherits serif unless a rule overrides it.
- `.post-content` deliberately declares no `font-family`, so post prose stays serif (the "editorial" reading mode).
- Headings inside posts (`.post-content h1` to `h4`) use `--ui-font`, so headings are sans even inside serif prose.
- Listing card text is sans-serif: both `.category-card p` and `.post-excerpt` use `--ui-font`. The `.post-excerpt` rule changed on 2026-09-26 to match category card text (commit `9da248f`).
- Code and code blocks use `--mono-font`.
- Rationale: sans for UI and scanning, serif for long reading. Keep the two modes consistent when adding new components.

## Compression and Security

- HTML and feed responses can be gzip-compressed when the request advertises `Accept-Encoding: gzip`, but the server intentionally skips that step on AWS Lambda because API Gateway or CloudFront is expected to handle compression there.
- Static assets are served through a narrow `/assets/*` route that rejects `..` path traversal sequences and null bytes before opening files from `AssetsFS`.
- Root requests for `/favicon.ico` are explicitly handled by the server to serve `assets/favicon.ico` directly, preventing browsers from receiving the HTML catch-all response (index page) and reporting a corrupted file.
- A configurable Content Security Policy is injected per request from the `[csp]` section of `config.toml`.
- HTTP `Cache-Control` headers are driven by the `[cache]` config block (`max_age_pages` for HTML pages, `max_age_assets` for static CSS/JS/images).
- Markdown rendering is kept in safe mode: the Goldmark configuration does not enable `html.WithUnsafe()`, so raw HTML passthrough is not enabled in post or page content.
- Page templating uses Go `html/template`, so ordinary template values are auto-escaped by default; explicit raw HTML output is limited to trusted server-side content paths such as already-rendered Markdown and JSON-LD blocks.
- Post and standalone page loading both include path-traversal guards before reading from `content/` or `pages/`.
- The production runtime is also hardened by the deployment model: the app ships as a minimal `FROM scratch` container image with no database, no mutable application state, and prebuilt content artifacts baked into the image.

## Build and Run Path

- Local dev uses `make serve`.
- Local container preview uses `make docker-run`, which delegates to `docker compose up --build` and reads `docker-compose.yml` from the repo root.
- `docker-compose.yml` defines a single `blog` service that builds from `Dockerfile.debug`, tags the resulting image as `mdblog:latest`, and then overrides the container command to `/mdblog serve` so local Docker runs the plain HTTP server instead of the Lambda entry point.
- The compose service sets `PORT=8080`, publishes host `8080` to container `8080`, and uses `restart: unless-stopped` for local restarts.
- The compose file also applies the same local hardening intent as production by setting `read_only: true`, `security_opt: [no-new-privileges:true]`, and `cap_drop: [ALL]`, and it declares a `64M` memory limit under `deploy.resources.limits`.
- Tests use `make test` and depend on building index, feed, and sitemap first.
- Docker builds compile Go binaries and regenerate the index inside the image build.
- `make docker-run-release` reuses that same compose file but calls `docker compose up --no-build`, which is intended for a previously pulled `mdblog:latest` image instead of rebuilding from local sources.
- Production runs as an AWS Lambda container image.

## Make Targets

- Core development targets: `help`, `serve`, `build`, `build-embed`, `build-index`, `build-feed`, `build-sitemap`, `build-stats`, `lint`, `lint-config`, `lint-links`, `lint-styles`, `lint-layout`, `content-count`, `test`, `benchmark`, `render`, `request`, `new-post`, and `clean-urls`.
- Wiki maintenance targets: `wiki-list`, `wiki-headings`, `wiki-log-tail`, `wiki-search`, `wiki-changed`, `wiki-candidates`, `wiki-lint`, and `wiki-refresh`. All targets delegate to the global `wiki-engine` CLI (`github.com/ramayac/go-wiki-engine`). Per-repo configuration lives in `.wikirc`. `wiki/` and `scripts/` are excluded from the Docker build via `.dockerignore`.
- Operational helpers live in `bin/`: `clean-srbyte-urls`, `delete-drafts`, `find-thin-md`, and `fix-broken-links`. They are also excluded from Docker builds via `.dockerignore`.
- Docker targets: `docker-build`, `docker-build-debug`, `docker-run`, `docker-run-release`, `docker-stop`, `docker-push`, and `docker-pull`.
- `help` is the default goal and prints the annotated target list from the Makefile.
- `render` is argument-driven and supports forms like `make render random`, `make render [category] random`, and `make render filename.md`.
- `request` is variable-driven and simulates a GET request (e.g. `make request URL="/pages/about"`).
- `new-post` scaffolds a Markdown post using `TITLE` and optional `CATEGORY` and `TAGS` variables.

## Testing Model

- MDBlog uses Go test files under `internal/` for package-level automated testing.
- The repo currently includes tests for config loading, Markdown parsing, blog domain logic, index generation, feed generation, sitemap generation, handler behavior, and SEO behavior.
- The main test entrypoint is `make test`, which first regenerates the build-time index, feed, and sitemap artifacts, then runs `go test ./...`.
- The tests are package-local white-box style tests rather than a separate external integration test suite.

## AWS Runtime Model

- MDBlog is deployed as a Docker container image to AWS Lambda behind API Gateway.
- The production Lambda entry point is `cmd/lambda-embed` (renamed to `/lambda` in the image), which compiles templates and assets into the binary. The debug entry point is `cmd/lambda` (in `Dockerfile.debug`).
- The production image is built via `Dockerfile` and is a multi-stage `FROM scratch` build that copies in the `lambda-embed` binary plus CA certificates, `config.toml`, and the content/pages and generated files: `content/`, `pages/`, `feed.xml`, `sitemap.xml`, and `robots.txt`. Templates and assets are fully embedded in the binary.
- The debug image variant is built via `Dockerfile.debug` and keeps the templates/assets on disk so they can be read dynamically in local development environments.
- The image is intended to run read-only, with no mutable application state and no runtime build step.
- In the production `Dockerfile`, the build stage produces `/out/lambda-embed` and `/out/mdblog`, then runs `/out/mdblog build` to generate `content/content.index.json`, `feed.xml`, `sitemap.xml`, and `robots.txt` before copying only CA certificates, `/out/lambda-embed` (as `/lambda`), config, content, pages, and generated XML/txt files into the final scratch image.
- In `Dockerfile.debug`, the build stage produces `/out/lambda` and `/out/mdblog`, runs `/out/mdblog build`, and copies all binaries, content, pages, templates, assets, config, and generated XML/txt files into the final image.

## Write → Commit → Publish Flow

- The production publish path is GitHub Actions based rather than a runtime CMS upload flow. It follows the core philosophy of **Write → Commit → Publish**.
- A push to `master` that changes `content/**/*.md` triggers `.github/workflows/ghcr-release.yml`.
- That workflow builds the Docker image, computes version metadata from git, and pushes the resulting image to GHCR with tags including `latest`.
- The Docker build itself regenerates `content/content.index.json`, `feed.xml`, `sitemap.xml`, and `robots.txt`, so Markdown post changes become part of the published image through that build stage.
- A second workflow, `.github/workflows/aws-deploy.yml` (also runnable manually via `workflow_dispatch`), listens for successful completion of the GHCR workflow, pulls the `latest` image from GHCR, retags and pushes it to Amazon ECR, extracts the immutable `sha256:...` digest, and runs `aws lambda update-function-code` with `ramayac/mdblog@sha256:...` (using an immutable digest guarantees Lambda pulls the new image instead of keeping a stale `:latest` digest).
- The deploy IAM user (`github-actions-publisher`) is scoped to `lambda:UpdateFunctionCode` only (no `lambda:GetFunction`), so the workflow does not run `aws lambda wait function-updated-v2`.
- This means post Markdown files are published by being committed and pushed to `master`, not by being uploaded directly to the running server.
- The automatic push trigger is scoped to `content/**/*.md`; other Markdown locations such as `pages/` are not covered by that push-path filter and therefore do not use the same automatic publish trigger unless deployment is initiated through another path such as a release.

## CI Pipeline

- `.github/workflows/ci.yml` calls the central reusable workflow `ramayac/go-ci/.github/workflows/go-ci.yml` (`v1.2.1`), which runs `ci / verify`, `ci / govulncheck`, and `ci / security`, alongside the local `layout-lint` job.
- `ci.yml` explicitly sets `runs-on: 'ubuntu-latest'` instead of `go-ci`'s default `ubuntu-slim`. On `ubuntu-slim` (1 vCPU, 15-minute job cap), `go build ./...` plus `CGO_ENABLED=1 go test -race ./...` can exceed 15 minutes under runner load; `ubuntu-latest` is free on public repos and finishes `ci / verify` in under 1 minute.

## Content and Persistence Model

- MDBlog has no database because its source of truth is the repository content itself: posts are Markdown files under `content/`, standalone pages are Markdown files under `pages/`, and runtime settings live in `config.toml`.
- Listing and search do not query a database; they read the pre-built `content/content.index.json` metadata file generated during the image build. `Blog.loadPostIndex()` caches the parsed index and a `slug → IndexPost` map in memory (guarded by `sync.RWMutex` and auto-reloaded on `ModTime`/`Size` change for local dev).
- Single post and page requests still read the corresponding Markdown file from disk inside the container and render it on demand.
- RSS and SEO files are also pre-generated during the image build, then served as static runtime artifacts.
- If the post index is missing or invalid, the blog can fall back to scanning Markdown files directly, which preserves correctness without introducing a database dependency.
- This works well on Lambda because content changes only when a new image is built and deployed, so the application does not need runtime writes or external persistence.

## Search Flow

- Search is handled on the main `/` route using the `q` query parameter or the presence of `search=1`.
- `search=1` opens the standalone search page with an empty query; `q=<term>` executes the search and renders results with `templates/search.html`.
- Runtime search uses `blog.SearchPosts()`, which depends on the prebuilt `content/content.index.json` metadata file.
- Search is a simple case-insensitive substring match against the concatenation of each indexed post's `title`, `excerpt`, and `tags` fields.
- Results are sorted newest-first, paginated with `posts_per_page`, and rendered through the same `post_preview` partial used by other listing pages.
- Search does not render full Markdown bodies or scan the filesystem for body text at request time.
- Unlike listing pages, search has no live filesystem fallback when the index is missing; it returns an empty result set with pagination scaffolding instead.
- The excerpts searched at runtime come from the build-index step: the index builder prefers the post `description` field, and otherwise derives an excerpt from the raw Markdown body.

## URL Resolution and Legacy Mapping

- Canonical routes are clean paths: `/content/<folder>/<slug>` for categorized posts, `/content/<slug>` for uncategorized posts, `/content/<folder>/` for category listings, and `/pages/<slug>` for standalone pages.
- Legacy query-string routes (`/post?slug=...`, `/page?slug=...`, `/?category=...`) and legacy Blogger URL paths (`/<year>/<month>/<slug>` with an optional `.html` extension) are still accepted and are 301-redirected to their clean equivalents.
- Legacy URL requests are resolved in `internal/blog/blog.go` using a fuzzy matching algorithm against the prebuilt `content/content.index.json` post index.
- The fuzzy resolution applies a prefix-limited Levenshtein distance check (with a minimum string length of 10 characters and a max distance of 2) and Spanish diacritics/letter collapsing (`cleanSlug`). This matches:
  - Blogger's draft creation date vs publish date discrepancies.
  - Alphanumeric accents and spelling variations (e.g. `ó` mapping to a dash `-` and cleaning to `opinin` vs `opinion`).
  - Blogger-specific slug truncations (e.g. `ciencia-ficcion-despertando-la` matching `ciencia-ficci-n-despertando-la-imaginaci-n`).
- Legacy routes resolve in the server handler and are issued a `301 Moved Permanently` redirect to their clean `/content/...` equivalent (rather than being served inline with `200 OK`).
- Legacy search tag label requests (e.g. `/search/label/<tag>`) are intercepted by the server and redirected permanently to the native search page (e.g. `/?q=<tag>&search=true`).

## Link Validation Linter

- MDBlog includes a self-contained internal markdown link linter in `internal/blog/linter.go`.
- The linter scans all Markdown files in `content/` and `pages/` to validate that all root-relative paths, query-string post/page links, asset paths, and legacy URL patterns resolve correctly to active resources.
- The linter is integrated as a validation target in the `Makefile` (`make lint-links` or `make lint`) and runs as part of the GitHub Actions CI pipeline (`.github/workflows/ci.yml`) on every pull request and push to `master`.
- The linter ignores external URLs, protocol-relative links (starting with `//`), and allows legacy search label paths (`/search/label/...`).

## Post Structure

- A post is a Markdown file stored under `content/`, usually inside a category subfolder such as `content/writings/personal/slug.md`.
- The typical filename convention is `YYYY-MM-DD-slug-with-hyphens.md`, but names without the date prefix (e.g. `mdblog.md`) are supported for generating clean URL slugs, provided the `date` front-matter field is set explicitly.
- Post files may begin with a simple YAML-style front matter block delimited by `---` lines, followed by the Markdown body.
- The parser recognizes these front matter keys: `title`, `date`, `author`, `tags`, `description`, and `js`. Unknown keys are preserved in an `Extra` map but are not part of the main rendering contract.
- `js` refers to an optional JavaScript file loaded from `assets/js/` for that post.
- The Markdown body is rendered with Goldmark using GFM features, footnotes, auto heading IDs, and safe-mode HTML handling.
- In practice, `title` and `date` are optional because runtime parsing falls back to the filename-derived title and the file modification time when those fields are missing.
- `tags` is stored as a raw comma-separated string in front matter and split later for template rendering.
- `description` is used for metadata and excerpts when present.
- A typical post shape is:

```yaml
---
title: My Post Title
date: 2024-01-15
author: Your Name
tags: tag1, tag2
description: Optional meta description
js: optional-script.js
---

Markdown body here.
```

## Repo-Specific Exclusions

- Ignore `content/` during routine wiki ingestion and linting.
- Reason: it is a large body of user-authored content, not the primary architecture surface.
- Exception: read `content/` only when the user explicitly asks about post content, post rendering behavior, or content-driven bugs.

## Wiki-Relevant Facts

- The `wiki/agents.md` file is a primary instruction surface for the agent.
- The repo now uses `wiki/` as the persistent knowledge layer for architecture and process notes.
- The wiki should summarize code and workflows, not duplicate or rewrite user-authored posts.
