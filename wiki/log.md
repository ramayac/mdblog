# Wiki Log

## [2026-12-29] lint | sync ci.yml v2.0.0 and make clean drift; delete test/navmenu

- Updated `wiki/repo-map.md` to reflect `.github/workflows/ci.yml` using `ramayac/workflows` `v2.0.0` (`go-version: '1.27.x'`, no `runs-on` override in `ci.yml`) and the `clean` Make target (PR #59).
- Deleted superseded local branch `test/navmenu` (`7399d0d`).

## [2026-12-26] ingest | unified HTML UI blocks, CSS token refactor, and multi-theme guardrails

- Extracted reusable Go `html/template` UI partials (`_page_header.html`, `_category_card.html`, `_pagination.html`, `_empty_state.html` alongside `_post_preview.html`), moved `<main class="main-content">` once into `templates/layout.html`, ensured every route renders one `<h1 class="page-title">`, removed hardcoded ` | ` nav text nodes, re-enabled the `/feed` page header, linked post tags to `/?q=<tag>`, fixed uncategorized post date rendering, and added `display_date_format`, `[[meta_tags]]`, and missing `[labels]` keys.
- Refactored `assets/css/base.style.css` around semantic palette, typography (`--heading-font`), alignment (`--chrome-align`), radius, and button (`--btn-*`, `--color-on-primary`) tokens plus full Goldmark GFM prose styles (`table`, `hr`, `.footnotes`, task lists, `:focus-visible`), cutting `simple.style.css` by 61.5% and `anthropic.style.css` by 41.0% while fixing dark-mode button and muted-heading WCAG AA contrast.
- Upgraded `cssVersion()` to hash `css/base.style.css`, the active `css_theme`, and `js/site.js` contents, added `aria-current="page"` active nav state and `aria-pressed` theme toggle state, expanded `TestCSSWCAGContrast` to 13 pairs, updated `scripts/lint-layout.sh` to check all `assets/css/*.style.css` themes via `MDBLOG_CSS_THEME`, and refreshed `prompts/new-theme.md`, `README.md`, and wiki pages.
- Fixed `Dockerfile` and `Dockerfile.debug` to pass `-ldflags "${LDFLAGS}"` when compiling `/out/mdblog` so `/api/stats` (`stats.json`) records the build version and commit hash instead of `"dev"`/`"unknown"`, and fixed `serveFallback` in `internal/server/handler.go` to return `404` on unmatched root paths instead of `200 OK` homepage HTML.

## [2026-12-23] ingest | override mdblog CI runner to ubuntu-latest

- Updated `.github/workflows/ci.yml` to pass `runs-on: 'ubuntu-latest'` to `ramayac/workflows` (`v1.2.1`).
- On `ubuntu-slim` (1 vCPU, 15m hard cap), the post-merge `ci / verify` run timed out at 15m0s during `go test -race ./...`; `ubuntu-latest` is free for public repos and completes `ci / verify` in ~56s.
- Documented the CI pipeline and runner override in `wiki/repo-map.md`.

## [2026-12-11] ingest | immutable ECR digest deploy and Lambda waiter IAM requirement

- Updated `.github/workflows/aws-deploy.yml` (PR #36) to deploy by immutable ECR digest (`ramayac/mdblog@sha256:...`) instead of mutable `:latest`, add `workflow_dispatch`, and run `aws lambda wait function-updated-v2` + `LastUpdateStatus` verification.
- Verified `0.7.4` (`6ced0bf`) rolled out live to `ramayac.com` with the digest-pinned update (`Projects` card count fixed from `2` to `1` after PR #35).
- Documented in `wiki/repo-map.md` that the deploy IAM user (`github-actions-publisher`) requires `lambda:GetFunction` and `lambda:GetFunctionConfiguration` on `mdblog-function` in addition to `lambda:UpdateFunctionCode` for the waiter/verification steps to pass.

## [2026-11-22] lint | validated README.md and recorded audit/theme lessons learned

- Fixed 6 minor drift items in `README.md`: removed nonexistent `[feed].title`/`description` and top-level `header_content`, updated `[categories]` example (`index` = homepage cards, nav via `[[menu.*]]`), noted standalone pages in `/sitemap.xml`, updated `assets/js/` description (`site.js`), and noted warm Lambda in-memory caching.
- Recorded durable lessons learned in `wiki/agents.md` covering strict CSP/XSS guardrails, `light-dark()` theme layering, template heading alignment, and Lambda cold vs. warm performance realities.

## [2026-11-22] ingest | added deterministic CSS, WCAG contrast, and headless layout checkers

- Added Layer 1 pure-Go static style/template linter in `internal/server/style_lint_test.go` (`make lint-styles`, included in `make lint` and `make test`): checks CSS hygiene (no `@import`, no `!important`, no duplicate/orphan selectors), WCAG AA (`>= 4.5:1`) contrast in both light and dark modes for all themes, and template CSP/XSS hygiene.
- Upgraded light-mode contrast tokens in `assets/css/base.style.css` and `assets/css/anthropic.style.css` so every theme passes WCAG AA (`>= 4.5:1`).
- Added Layer 2 headless Chromium computed-geometry checker in `scripts/lint-layout.mjs` + `scripts/lint-layout.sh` (`make lint-layout`) and wired it as a dedicated `layout-lint` job in `.github/workflows/ci.yml`.
- Documented both layers in `wiki/style-checking.md` and updated `wiki/index.md`, `wiki/agents.md`, `wiki/repo-map.md`, `AGENTS.md`, and `README.md`.
- Added AWS Lambda cold vs. warm invocation and frontend first-paint analysis to `wiki/performance.md`.

## [2026-11-22] ingest | added simple.style.css editorial theme

- Created `assets/css/simple.style.css` inspired by `klauria.tech` (warm off-white paper `#fafaf8`, deep charcoal ink `#1c1c1a`, cobalt links `#1d4ed8`, hairline rules, flat geometry with zero drop shadows, 72ch serif reading measure, and harmonious warm dark mode via `light-dark()`).
- Activated `assets/css/simple.style.css` as `css_theme` in `config.toml` and registered it in `wiki/repo-map.md`.

## [2026-11-21] ingest | codebase audit, optimization, and structural simplification

- **Bug fixes & correctness**:
  - Guarded `Blog.categoriesCache` initialization with `sync.Once` to eliminate a startup data race.
  - Fixed `mdblog render` to request canonical `/content/<folder>/<slug>` URLs instead of legacy `/post?slug=` (which 301-redirected).
  - Fixed `cssVersion` and per-post JS checks to stat against `AssetsFS` (with build-commit fallback for embedded builds) and fixed `<script src="/assets/js/...">` root-relative path in `templates/layout.html`.
  - Fixed 404 gzip header ordering in `internal/server/handler.go` by writing headers before status code in `renderPageStatus`.
  - Removed shadowed `not` and `urlquery` template functions so Go's stdlib built-ins work across all types (fixing `not .SubCategories` in `category.html`).
  - Updated JSON-LD category breadcrumbs in `internal/server/seo.go` and the About link in `config.toml` to canonical clean URLs; guarded `titleFromFilename` against empty stems; cleaned `go.mod` direct/indirect markers.
- **Performance optimizations**:
  - Cached `content.index.json` and a `slug → IndexPost` map in memory in `Blog.loadPostIndex()` (thread-safe via `sync.RWMutex` with `ModTime`/`Size` invalidation). Realistic traffic simulation improved from **1.27ms → 0.35ms (3.6x)** and `ResolveOldURL` from **4.02ms → 0.81ms (5.0x)**.
  - Precomputed static chrome (`menu`, `footerHTML`, `cssVersion`, `versionInfo`, `indexBlurb`) once at server startup; removed unreachable `servPost` and `serveStaticPage` handlers.
  - Hoisted `regexp.MustCompile` calls out of hot functions in `internal/blog` and `internal/buildindex`, and switched ISO date sorting to direct string comparison.
- **Structural simplification**:
  - Centralized `CategoryFolder`, `CategorySlugByFolder`, `CategoryPath`, and `PostPath` on `*config.Config`, eliminating duplicated URL/folder resolution across 6 packages.
  - Shared `blog.IndexPost`, `blog.SlugFromFilename`, `blog.TitleFromFilename`, and `blog.AtomicWrite` across `buildindex`, `buildfeed`, and `buildsitemap`; collapsed `GetNavPinned`/`GetDropdownCategories` into `resolveCategoryRefs`.
  - Modernized `internal/server` to use `http.ServeMux`, `http.FileServerFS`, and injected `server.Options` (`TemplateFS`/`AssetsFS`) in `cmd/lambda-embed`.
  - Added unified `mdblog build` subcommand and updated `Dockerfile` and `Dockerfile.debug` to use it.
- **Theme, CSS, JS, & Security Cleanup**:
  - Fixed reflected XSS in `templates/search.html` by removing `| safeHTML` on `.Query` (covered by `TestSearchXSSAutoEscaped`).
  - Simplified CSS from ~1,888 lines to ~760 lines: adopted native `color-scheme: light dark` + `light-dark()` tokens (removing duplicated dark-mode blocks), eliminated the `@import` waterfall by loading `base.style.css` and the active theme in parallel `<link>` tags, turned `default.style.css` into a thin override on `base.style.css`, merged duplicated card/heading/button rules, and removed all inline `style=` attributes and all 16 `!important` overrides.
  - Replaced 58 lines of inline dropdown JS in `templates/layout.html` with native `<details class="nav-dropdown" name="nav-dropdown">` elements and extracted theme-toggle + dropdown dismissal into `assets/js/site.js`.
  - Tightened `[csp]` in `config.toml` to remove `'unsafe-inline'` from both `script-src` and `style-src`.
- **Documentation**:
  - Updated `wiki/agents.md`, `wiki/repo-map.md`, `wiki/performance.md`, `README.md`, and refreshed `AGENTS.md`.

## [2026-09-26] decision | documented typography design decision

- Added a "Typography Design Decision" section to `wiki/repo-map.md`.
- Recorded the two-mode typography rule: `--ui-font` (sans-serif) for UI surfaces and listing cards, `--body-font` (Georgia serif) for long-form reading prose inside `.post-content`.
- Noted that `.post-excerpt` changed to `--ui-font` (commit `9da248f`) so listing card text matches `.category-card p`.

## [2026-08-13] lint | full wiki + prompts drift repair after audit

- Repaired 54 stale `posts/` references across wiki pages and prompts (the rename to `content/` shipped in June 2026).
- Rewrote `prompts/new-page.md` to use the native `pages/` system instead of the obsolete "no pages system" assumption.
- Fixed 34 broken `../../` links in `prompts/*.md` (the prompts folder moved from `.github/prompts/` to `prompts/`); pointed `AGENTS.md`, `wiki/index.md`, and `wiki/agents.md` at `prompts/`.
- Documented the previously unlogged `[cache]`, `blog_description`, and `default_meta_description` config keys in `wiki/agents.md` and `wiki/repo-map.md`.
- Corrected the legacy-URL section in `wiki/repo-map.md`: legacy paths now 301-redirect to clean `/content/...` routes instead of being served inline with 200.
- Created `wiki/slugs.md` as the implementation record for clean slugs; marked `clean-slugs-plan.md` shipped, `posts-to-content-dryrun.md` completed, `embedded-path-plan.md` partially superseded, and `navigation.md` historical.
- Converted machine-specific `file://` links in `performance.md` and `posts-to-content-dryrun.md` to relative links.
- Fixed `make clean-urls` (now runs `bin/clean-srbyte-urls`) and updated the script's hardcoded path to `content/writings/srbyte`; documented the `bin/` maintenance helpers.
- Updated the `phases.md` status board (Phase 9 helper description; Phase 11 completed via `go-wiki-engine`).

## [2026-07-18] decision | investigated binary size reduction and rejected TinyGo

- Evaluated Go compiler/linker flags (`-s -w`, `-funcalign 1`, `-trimpath`, `-buildvcs=false`) achieving 2.1% reduction (9.6→9.4 MB) for `mdblog`.
- Evaluated TinyGo 0.41.1 as an alternative: produces 1.6 MB binary (83% smaller) but `html/template`, `encoding/json`, and `compress/gzip` are missing from its stdlib, blocking the server, build tools, and compression.
- Decision: reject TinyGo; adopt gc flags only. Full analysis in `wiki/binary-size-investigation.md`.

## [2026-06-06] ingest | updated publication flow to Write → Commit → Publish and documented Go 1.26 benchmarks

- Updated the core repository publishing tagline to "Write → Commit → Publish" across `README.md`, `wiki/agents.md`, and `wiki/repo-map.md`.
- Cleared remaining legacy directory references (changing `posts/` to `content/` inside `wiki/repo-map.md` and `wiki/agents.md`).
- Executed the ApacheBench performance suite under Go 1.26, yielding ~10.4K requests/sec on the Home Page and ~5.4K requests/sec on Post Pages.
- Documented these load test results in `wiki/performance.md`.

## [2026-06-06] ingest | upgraded project Go runtime dependency to Go 1.26

- Upgraded Go compiler version in `go.mod` to Go 1.26.
- Swapped Go builder images in `Dockerfile` and `Dockerfile.debug` to use `golang:1.26` as the build stage base.
- Updated Go version requirements and descriptions in `README.md`, `wiki/agents.md`, and `wiki/repo-map.md`.

## [2026-06-06] ingest | added scripts/benchmark.sh and Makefile benchmark target

- Created `scripts/benchmark.sh` containing automation to compile `bin/mdblog`, start it on a custom port, run ApacheBench `ab` against the home and a post page, and terminate the server.
- Added `benchmark` target to the `Makefile` and registered it in `.PHONY`.
- Documented `make benchmark` in `README.md`, `wiki/agents.md`, and `wiki/repo-map.md`.

## [2026-06-06] ingest | switched production deployment to embedded image and renamed debug dockerfile

- Switched production deployment container to the embedded templates/assets variant.
- Renamed `Dockerfile.embed` to `Dockerfile` to make it the default production deployment image built by CI/CD pipelines.
- Renamed the standard Dockerfile (with templates and assets on disk) to `Dockerfile.debug`.
- Configured local development `docker-compose.yml` to build from `Dockerfile.debug` to preserve the on-disk asset behavior locally.
- Updated `Makefile` targets to replace `docker-build-embed` with `docker-build-debug` using `Dockerfile.debug`, and updated target descriptions.
- Updated `.dockerignore` to ignore `Dockerfile.debug` instead of `Dockerfile.embed`.
- Documented these changes in `README.md`, `wiki/agents.md`, and `wiki/repo-map.md`.

## [2026-06-06] ingest | added clean-urls script and Makefile target

- Created `scripts/clean-urls.py` containing domain cleaning logic to replace absolute `srbyte.com` URLs with relative root paths.
- Added `clean-urls` target to the `Makefile` and registered it in `.PHONY` and documented it in `README.md` and `wiki/agents.md`.

## [2026-06-06] ingest | implemented content-count subcommand and Makefile target

- Created `internal/blog/contentcount.go` containing logic to recursively scan content and page directories and format a text-based treeview of subdirectory file counts.
- Wired `content-count` into the `mdblog` CLI in `cmd/mdblog/main.go` and defined the `content-count` target in the `Makefile`.
- Verified execution of `make content-count` returning correct directory tree details and counts.

## [2026-06-06] ingest | added standalone pages to sitemap generation

- Updated `internal/buildsitemap/buildsitemap.go` to scan the pages directory and include standalone page routes (e.g. `/pages/about`, `/pages/privacy`, `/pages/support`) in the sitemap output.
- Re-run sitemap generation and verified that sitemap counts correctly increased from 665 to 668 URLs, matching both posts and standalone pages.

## [2026-06-06] ingest | created performance insights wiki page

- Created `wiki/performance.md` documenting key optimization strategies (redundancy elimination, index bypassing via clean slugs, embedded memory vs disk reads) and raw benchmark/simulation test results.
- Added legacy URL redirect resolution (`ResolveOldURL`) benchmark results, yielding an average latency of **4.02ms** using a shuffled dataset of 50+ dynamically loaded posts and failed paths.
- Linked the performance page in `wiki/index.md`.

## [2026-06-06] ingest | created default embedded templates and assets plan

- Created `wiki/embedded-path-plan.md` outlining the technical strategy to enable in-memory assets and templates by default in both local and production environments, while preserving dynamic disk-reloading during development.
- Linked the plan in `wiki/index.md`.

## [2026-06-06] ingest | renamed posts.index.json to content.index.json and verified parsing performance

- Renamed `posts.index.json` to `content.index.json` to reflect that it lives in the `content/` folder and indexes clean content slugs.
- Updated default path configurations in `config.toml`, `internal/config/config.go`, `Makefile`, and updated references across all Go unit tests.
- Created a parsing speed performance test and a randomized traffic simulation in `internal/blog/performance_test.go` running 500 iterations.
- Verified that parsing the ~400 KB `content.index.json` containing 659 posts averages 2.86ms.
- Verified that a realistic user traffic simulation (69% post reads, 18.4% category list views, 12.6% searches) averages **1.27ms** per request, proving that direct path lookups successfully bypass the index and minimize latency.

## [2026-06-06] ingest | merged description and excerpt in post index

- Removed the redundant `description` field from `posts.index.json` schema (`IndexPost` struct in `buildindex.go`, `indexPost` struct in `blog.go`, and `indexPost` struct in `buildfeed.go`).
- Updated `indexPostToPost` in `internal/blog/blog.go` to fallback/hydrate `FrontMatter.Description` from the post `Excerpt` when building post list responses.
- Cleaned up mocked post index JSON strings in unit tests (`internal/blog/blog_test.go` and `internal/buildindex/buildindex_test.go`) to conform to the new structure without the `description` key.
- Verified that all unit and integration tests pass successfully and regenerated `content/posts.index.json` without the `description` key.

## [2026-06-06] ingest | created clean category and page slugs technical plan

- Created `wiki/clean-slugs-plan.md` outlining the technical strategy to rename the `posts/` folder to `content/` and route clean URL slugs (e.g. `/content/category/post` and `/pages/about`) while preserving backward compatibility.
- Created git branch `feat/new-slugs-2` for the implementation phase.
- Registered the clean slugs plan in the wiki index.

## [2026-06-05] ingest | implemented URL mapping, link linter, CSS theme normalization, and root favicon serving

- **Legacy URL Native Resolution**:
  - Added `ResolveOldURL` method to `internal/blog/blog.go` that parses year/month/slug patterns (supporting both optional `.html` extension and extensionless formats) and resolves them to active posts.
  - Implemented prefix-limited Levenshtein matching, letter collapsing, and Spanish character normalization (`cleanSlug`) to handle Blogger date discrepancies, accents, and slug truncations.
  - Refactored post rendering in `internal/server/handler.go` to extract a reusable `renderSinglePost` helper, and updated `ServeHTTP` to serve alternative post URLs inline (returning `200 OK`).
- **Internal Link Linter**:
  - Created `internal/blog/linter.go` to scan all posts and pages, validating internal links (routes, relative files, and assets).
  - Wired `lint-links` subcommand into `cmd/mdblog/main.go`, `Makefile` (`lint` and `lint-links`), and `.github/workflows/ci.yml` to prevent future broken links in CI.
  - Ignored protocol-relative external links (`//...`) and bypassed/redirected legacy Blogger label paths (`/search/label/...` redirecting to `/?q=...`).
  - Swapped absolute `srbyte.com` links for clean, portable, and relative root paths in 121 markdown files and cleaned up remaining dead links.
- **Asset Rendering Fix**:
  - Normalized `css_theme` path inside config loading (`internal/config/config.go`) and server constructor (`internal/server/handler.go`) to guarantee a leading slash `/` if relative. This prevents browsers from requesting stylesheets relative to nested directories (like `/2010/05/assets/...`) on deep legacy paths, restoring correct page rendering.
- **Root Favicon serving**:
  - Added a specific route handler for `/favicon.ico` at the domain root, serving `/assets/favicon.ico` directly. This avoids returning the HTML homepage catch-all for automatic browser queries, fixing the browser-reported "corrupt/broken" favicon error.
- **Unit and Integration Testing**:
  - Added comprehensive unit tests in `internal/blog/blog_test.go`, `internal/config/config_test.go`, and `internal/server/handler_test.go` verifying legacy URL parsing, linter behavior, CSS path normalization, and the root favicon endpoint.

## [2026-06-03] ingest | created posts-to-content directory renaming dry run plan

- Created `wiki/posts-to-content-dryrun.md` detailing the step-by-step changes required to rename the primary post directory to `content/` across configurations, Makefiles, Dockerfiles, and CI/CD pipelines.
- Linked the dry run plan in the main `wiki/index.md` list.

## [2026-06-03] ingest | implemented parent and sub-category navigation structure

- Updated `internal/blog/blog.go` to filter `GetCategoriesSorted` by the `Index` configuration flag, so sub-categories are hidden from the homepage cards by default.
- Added `GetSubCategories` in `internal/blog/blog.go` to dynamically identify nested categories under a parent category by folder prefix (e.g. `projects/android` under parent `projects`).
- Added `SubCategories` field to `templateData` in `internal/server/handler.go` and populated it for category request rendering.
- Modified `templates/category.html` to render sub-category cards styled identically to homepage category cards.
- Configured sub-categories (`android`, `opensource`, `sketches`) to have `index = false` in `config.toml` so they are hidden from the landing page.
- Added unit tests covering sorted category filtering and sub-category retrieval in `internal/blog/blog_test.go` and `internal/server/handler_test.go`.
- Documented parent/sub-category navigation feature in `wiki/agents.md`.

## [2026-06-03] ingest | documented multiple navigation dropdowns support

- Updated `internal/config` and `internal/blog` to support a list of `[[menu.dropdowns]]` in `config.toml` instead of the old single `[menu.categories]`.
- Configured "Writings" and "Projects" dropdowns in `config.toml`, and registered `android`, `opensource`, and `sketches` categories.
- Updated all unit tests in `internal/blog` and `internal/server` to match the new configuration schema.
- Added sample/placeholder posts for the new categories (`android`, `opensource`, `sketches`).
- Updated `wiki/agents.md` documentation to describe the multiple dropdowns configuration schema.

## [2026-06-03] ingest | documented custom slugs and added CLI request subcommand

- Added `request` subcommand to simulate GET requests to relative URLs without starting the server, and wired it to `make request URL="/..."`.
- Added unit tests in `internal/render/request_test.go` to validate status headers and body responses.
- Documented slug extraction logic and the `request` command in `README.md`, `wiki/agents.md`, and `wiki/repo-map.md`.
- Registered the `projects` category mapping in `config.toml`.

## [2026-04-22] ingest | migrated AGENTS.md to wiki and linked prompts

- Moved root `AGENTS.md` to `wiki/agents.md` to consolidate agent instructions into the persistent knowledge layer.
- Created a shim `AGENTS.md` at the root that redirects agents to the wiki.
- Updated `wiki/index.md` to include `agents.md` and added a link to the `.github/prompts/` directory.
- Updated `wiki/repo-map.md` and self-references in `agents.md` to reflect the new location.
- Verified that `AGENTS.md` remains a primary instruction surface, now versioned and maintained as part of the wiki.

## [2026-04-16] ingest | migrated wiki maintenance from scripts to wiki-engine CLI

- Deleted all 8 `scripts/wiki-*.sh` helpers; wiki maintenance now runs through the global `wiki-engine` binary (`github.com/ramayac/go-wiki-engine`).
- Added `.wikirc` at the repo root to configure wiki dir, diff base (`master...HEAD`), log line count, and ignore patterns for `wiki-engine`.
- Makefile wiki targets unchanged externally but now delegate to `wiki-engine` subcommands; `wiki-ingest-candidates` renamed to `wiki-candidates`.
- Added `wiki/` and `scripts/` to `.dockerignore` so neither the wiki nor the now-deleted scripts directory affects Docker image builds.
- Updated prompts, operation pages, and all docs to reference `wiki-engine <subcommand>` instead of `make wiki-*` and `scripts/`.
- Removed `theme-preview.html` (standalone dev preview file, no longer needed).

## [2026-04-13] bootstrap | established repo-local wiki scaffold

- Added a dedicated `wiki/` directory with a stable index, log, schema, operations, and rollout plan.
- Defined MDBlog-specific exclusions so routine wiki maintenance ignores `posts/` unless explicitly requested.
- Added repo instructions so the agent reads the wiki before broad analysis and files durable findings back into it.

## [2026-04-13] ingest | added shell-first wiki helper targets

- Added `wiki-*` Make targets for listing, searching, diff-driven ingest, linting, and a combined refresh snapshot.
- Added plain `sh` helper scripts under `scripts/` so the workflow remains unix-friendly and portable.
- Documented the new manual entrypoints in the repo docs and wiki operations pages.

## [2026-04-13] ingest | added wiki slash prompts

- Added workspace prompt files for `wiki-refresh`, `wiki-ingest`, and `wiki-query` under `.github/prompts/`.
- Matched the prompt workflows to the shell-first wiki commands instead of introducing a second maintenance path.
- Documented the new on-demand prompt entrypoints in the repo docs and wiki overview.

## [2026-04-13] ingest | gated wiki refresh on actual branch changes

- Updated `make wiki-refresh` to exit early when `make wiki-ingest-candidates` finds no ingestable changes for the current diff range.
- Added the same short-circuit rule to the `wiki-refresh` prompt so chat-driven refreshes do not run a no-op maintenance cycle.

## [2026-04-13] query | documented template rendering architecture

- Expanded `wiki/repo-map.md` with the server-side template lifecycle used by MDBlog.
- Captured the split between route-specific inner templates, the shared `layout.html` wrapper, and the reusable `_post_preview.html` partial.
- Recorded that embed builds can swap template and asset loading from disk to embedded filesystems.

## [2026-04-13] query | documented embed.go purpose and wiring

- Expanded `wiki/repo-map.md` with the `embed.go` mechanism used by the Lambda embed variant.
- Recorded why `embed.go` lives at the repo root, how it exposes subtree-scoped filesystems, and where those filesystems are injected into the server.
- Noted that the embed build removes runtime `templates/` and `assets/` dependencies, but still keeps posts, pages, config, and generated SEO/feed files on disk.

## [2026-04-13] query | documented AWS runtime and no-database model

- Expanded `wiki/repo-map.md` with the AWS Lambda container runtime path and the role of API Gateway plus `algnhsa`.
- Recorded which content and generated artifacts are copied into the production image and how the embed variant differs.
- Documented why MDBlog does not need a database: Markdown files and the pre-built JSON index are the runtime data layer.

## [2026-04-13] query | documented testing model

- Expanded `wiki/repo-map.md` with the repo's Go testing approach and the `make test` workflow.
- Recorded that tests live under `internal/` and cover config, parsing, domain logic, build artifacts, handler behavior, and SEO behavior.
- Noted that the test flow regenerates derived artifacts before running `go test ./...`.

## [2026-04-13] query | documented Makefile target inventory

- Expanded `wiki/repo-map.md` with the repo's Makefile target groups for development, wiki maintenance, and Docker workflows.
- Recorded that `help` is the default goal and that `render` plus `new-post` are variable-driven command entrypoints.

## [2026-04-13] query | documented CSS theme system

- Expanded `wiki/repo-map.md` with how CSS theme selection works through `config.toml`, the layout template, and asset serving.
- Recorded the distinction between the shared `base.style.css` layer, the standalone default theme, and the anthropic theme that imports the base layer.
- Noted that light and dark mode switching is handled inside the selected stylesheet via CSS variables plus the `data-theme` attribute set by `layout.html`.

## [2026-04-13] query | documented compression and security model

- Expanded `wiki/repo-map.md` with the runtime compression path and the Lambda-specific handoff to API Gateway or CloudFront.
- Recorded the main in-repo security controls: CSP headers, safe Markdown rendering, `html/template` escaping, and path-traversal guards for posts, pages, and assets.
- Noted the deployment hardening angle of the minimal container image and baked-in content artifacts.

## [2026-04-13] query | documented feed, sitemap, and robots lifecycle

- Expanded `wiki/repo-map.md` with how `feed.xml`, `sitemap.xml`, and `robots.txt` are generated from the prebuilt post index.
- Recorded the difference between the machine-readable feed endpoint and the human-readable feed page, plus the lack of a dynamic fallback for `feed.xml`.
- Noted that sitemap and robots have dynamic dev fallbacks while production prefers the prebuilt files on disk.

## [2026-04-13] query | documented post structure

- Expanded `wiki/repo-map.md` with the Markdown post file format, filename convention, and recognized front matter keys.
- Recorded which fields are optional in practice because the runtime has title and date fallback behavior.
- Noted that per-post JavaScript comes from the `js` front matter key and `assets/js/`.

## [2026-04-13] query | documented exact Docker image contents

- Expanded `wiki/repo-map.md` with the exact files produced during the Docker build stage and copied into the standard and embed final images.
- Recorded the distinction between generated artifacts such as `feed.xml` and `sitemap.xml` versus copied runtime content such as `posts/` and `pages/`.

## [2026-04-13] query | documented search flow

- Expanded `wiki/repo-map.md` with the request flow for standalone search, including the `q` and `search=1` query parameters.
- Recorded that search is a case-insensitive substring match over indexed title, excerpt, and tags fields from `posts/posts.index.json`.
- Noted that search depends on the built index and does not fall back to a live filesystem scan when the index is missing.

## [2026-04-13] query | documented footer flow

- Expanded `wiki/repo-map.md` with how the shared footer is assembled from `footer_content`, build version metadata, and optional render timing.
- Recorded that footer content is Markdown-rendered from config and only appears on HTML pages that pass through `layout.html`.

## [2026-04-13] query | documented Markdown publication flow

- Expanded `wiki/repo-map.md` with the GitHub Actions publication path from `posts/**/*.md` changes to GHCR, ECR, and the Lambda function update.
- Recorded that the automatic push trigger is specific to `posts/**/*.md`, which is narrower than all Markdown files in the repository.

## [2026-04-13] query | documented docker compose local preview flow

- Expanded `wiki/repo-map.md` with how `docker-compose.yml` is used for local preview rather than the production Lambda entry path.
- Recorded that the compose service builds from the standard `Dockerfile`, runs `/mdblog serve`, exposes port `8080`, and carries local runtime hardening settings.
- Noted that `make docker-run` rebuilds through Compose while `make docker-run-release` reuses the same compose file without rebuilding.
