HOST      ?= localhost
PORT      ?= 8080
TAG       ?= latest
REGISTRY  ?= ghcr.io/ramayac/mdblog
WIKI_Q    ?=
# Version info injected into binaries via -ldflags
COMMIT  := $(shell git log -1 --format="%h" 2>/dev/null || echo unknown)
DATE    := $(shell git log -1 --format="%ad" --date=short 2>/dev/null || echo unknown)
_TAG    := $(shell git describe --tags --abbrev=0 2>/dev/null || true)
VERSION := $(if $(_TAG),$(_TAG),$(COMMIT))
LDFLAGS := -s -w -funcalign 1 -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)
GOBUILDFLAGS := -trimpath -buildvcs=false

.DEFAULT_GOAL := help

.PHONY: help serve build build-embed build-index build-feed build-sitemap build-stats lint lint-config lint-links lint-styles lint-layout vuln content-count tags-report test new-post render request \
	wiki-list wiki-headings wiki-log-tail wiki-search wiki-changed wiki-candidates wiki-lint wiki-refresh \
        docker-build docker-build-debug docker-run docker-run-release \
        docker-stop docker-push docker-pull clean clean-urls benchmark

help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

# ── Development ───────────────────────────────────────────────────────────────

serve: ## Start local HTTP server (HOST=localhost PORT=8080)
	@echo "Starting dev server at http://$(HOST):$(PORT)"
	PORT=$(PORT) go run -ldflags "$(LDFLAGS)" $(GOBUILDFLAGS) ./cmd/mdblog serve

build: ## Compile production binaries to bin/
	@mkdir -p bin
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" $(GOBUILDFLAGS) -o bin/mdblog   ./cmd/mdblog
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" $(GOBUILDFLAGS) -o bin/lambda   ./cmd/lambda
	@echo "Built: bin/mdblog  bin/lambda"

build-embed: ## Compile embed-variant Lambda binary to bin/lambda-embed
	@mkdir -p bin
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" $(GOBUILDFLAGS) -o bin/lambda-embed ./cmd/lambda-embed
	@echo "Built: bin/lambda-embed (templates + assets embedded)"

build-index: ## Generate post metadata index (writes content/content.index.json)
	@echo "Building post metadata index..."
	go run ./cmd/mdblog build-index

build-feed: ## Generate RSS feed (writes feed.xml — requires build-index first)
	@echo "Building RSS feed..."
	go run ./cmd/mdblog build-feed

build-sitemap: ## Generate sitemap.xml and robots.txt (requires build-index first)
	@echo "Building sitemap and robots.txt..."
	go run ./cmd/mdblog build-sitemap

build-stats: ## Generate stats.json (requires build-index first)
	@echo "Building stats.json..."
	go run -ldflags "$(LDFLAGS)" ./cmd/mdblog build-stats

clean: ## Remove compiled binaries and generated build artifacts safely
	@rm -rf bin/
	@rm -f content/content.index.json feed.xml robots.txt sitemap.xml stats.json
	@echo "Cleaned build artifacts."

lint: lint-config lint-links lint-styles ## Run all code, style, and post link validation linters
	go vet ./...

lint-config: ## Validate config.toml by parsing it (panics on TOML errors)
	@go run ./cmd/mdblog version > /dev/null && echo "config.toml OK"

lint-links: build-index ## Run internal markdown links validation linter
	go run ./cmd/mdblog lint-links

lint-styles: ## Run static CSS hygiene, WCAG AA contrast, and template CSP/XSS checks
	go test -v ./internal/server -run 'TestCSS|TestTemplateCSP'

lint-layout: ## Run headless Chromium computed-geometry layout checks (requires Playwright)
	@bash scripts/lint-layout.sh

vuln: ## Run govulncheck for reachable Go stdlib and dependency vulnerabilities
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

content-count: ## Show a treeview directory listing of markdown file counts
	go run ./cmd/mdblog content-count

tags-report: ## Show corpus stats and moderate tag cleanup dry-run report
	go run ./cmd/mdblog tags --stats --dry-run

clean-urls: ## Replace absolute srbyte.com URLs with relative root paths in markdown files
	@python3 bin/clean-srbyte-urls

test: build-index build-feed build-sitemap build-stats ## Run the Go test suite
	go test ./...

benchmark: ## Run the HTTP performance benchmark using ApacheBench
	@bash scripts/benchmark.sh

# Allow extra arguments to `make render`
ifeq (render,$(firstword $(MAKECMDGOALS)))
  RENDER_ARGS := $(wordlist 2,$(words $(MAKECMDGOALS)),$(MAKECMDGOALS))
  $(eval $(RENDER_ARGS):;@:)
endif

render: ## Render a post to HTML: make render random | make render [category] random | make render filename.md
	go run ./cmd/mdblog render $(RENDER_ARGS)

request: ## Simulate a GET request: make request URL="/pages/about"
	@if [ -z "$(URL)" ]; then \
		echo "Usage: make request URL=\"/pages/about\""; exit 1; \
	fi
	go run ./cmd/mdblog request "$(URL)"

new-post: ## Scaffold a new post: make new-post TITLE="title" [CATEGORY=slug] [TAGS="tag1, tag2"]
	$(eval DATE    := $(shell date +%Y-%m-%d))
	$(eval SLUG    := $(shell echo "$(TITLE)" | tr '[:upper:]' '[:lower:]' | tr ' ' '-' | tr -cd '[:alnum:]-'))
	$(eval DIR     := $(if $(CATEGORY),content/$(CATEGORY),content))
	$(eval FILE    := $(DIR)/$(DATE)-$(SLUG).md)
	$(eval AUTHOR  := $(shell grep -oP 'author_name\s*=\s*"\K[^"]+' config.toml 2>/dev/null || echo "Author"))
	@if [ -z "$(TITLE)" ]; then \
		echo "Usage: make new-post TITLE=\"my post title\" [CATEGORY=slug] [TAGS=\"tag1, tag2\"]"; exit 1; \
	fi
	@if [ -n "$(CATEGORY)" ] && [ ! -d "content/$(CATEGORY)" ]; then \
		echo "Category folder not found: content/$(CATEGORY)"; exit 1; \
	fi
	@if [ -f "$(FILE)" ]; then \
		echo "File already exists: $(FILE)"; exit 1; \
	fi
	@printf -- '---\ntitle: $(TITLE)\ndate: $(DATE)\nauthor: $(AUTHOR)\ntags: $(TAGS)\ndescription: \n---\n\n' > "$(FILE)"
	@echo "Created: $(FILE)"

# ── Wiki (powered by wiki-engine) ───────────────────────────────────────────

wiki-list: ## List wiki files
	@wiki-engine list

wiki-headings: ## List wiki headings with file paths
	@wiki-engine headings

wiki-log-tail: ## Show recent wiki log headings
	@wiki-engine log-tail

wiki-search: ## Search wiki content for a fixed string (WIKI_Q=term)
	@wiki-engine search "$(WIKI_Q)"

wiki-changed: ## List changed files outside wiki/ for the default diff range
	@wiki-engine changed

wiki-candidates: ## Filter changed files to high-signal wiki ingest inputs
	@wiki-engine candidates

wiki-lint: ## Check wiki links, log headings, and marker hygiene
	@wiki-engine lint

wiki-refresh: ## Run the wiki maintenance snapshot
	@wiki-engine refresh

# ── Docker ────────────────────────────────────────────────────────────────────

docker-build: ## Build the production Docker image (embedded templates+assets, Lambda-ready)
	docker build \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(COMMIT) \
		--build-arg DATE=$(DATE) \
		-t mdblog:latest .

docker-build-debug: ## Build the debug-variant Docker image (with templates+assets on disk)
	docker build \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(COMMIT) \
		--build-arg DATE=$(DATE) \
		-f Dockerfile.debug \
		-t mdblog-debug:latest .

docker-run: ## Build and start blog via Docker Compose at http://localhost:8080
	docker compose up --build

docker-stop: ## Stop and remove Docker Compose containers
	docker compose down

docker-push: ## Push image to registry (REGISTRY=ghcr.io/ramayac/mdblog TAG=latest)
	docker tag mdblog:latest $(REGISTRY):$(TAG)
	docker push $(REGISTRY):$(TAG)

docker-pull: ## Pull a release image from registry: make docker-pull [TAG=1.2.3]
	docker pull $(REGISTRY):$(TAG)
	docker tag $(REGISTRY):$(TAG) mdblog:latest
	@echo "Pulled $(REGISTRY):$(TAG) → mdblog:latest — run with: make docker-run-release"

docker-run-release: ## Run the pulled release image without rebuilding (use after docker-pull)
	docker compose up --no-build
