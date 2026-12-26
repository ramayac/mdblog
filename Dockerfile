# Dockerfile — embedded production single-binary variant
#
# Builds cmd/lambda-embed, which has templates/ and assets/ baked into the
# binary via go:embed. The resulting image only needs the binary, content/, and
# config.toml — no templates/ or assets/ directories on disk.
#
# Usage:
#   make docker-build
#   docker run --rm -p 9000:8080 mdblog:latest

# ── Stage 1: Build Go binary with embedded static files ──────────────────────
FROM golang:1.27 AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG VERSION=dev
ARG COMMIT=unknown
ARG DATE=unknown
ARG LDFLAGS="-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.date=${DATE}"

# Build the embed-variant Lambda binary (templates + assets baked in)
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags "${LDFLAGS}" -o /out/lambda-embed ./cmd/lambda-embed

# Build CLI to run build-index, build-feed, build-sitemap, and build-stats (with version ldflags)
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags "${LDFLAGS}" -o /out/mdblog ./cmd/mdblog

# Generate post metadata index, RSS feed, sitemap, robots.txt, and stats.json
RUN cd /src && /out/mdblog build

# ── Stage 2: Truly minimal image — binary + posts + config only ───────────────
FROM scratch

COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/

COPY --from=build /out/lambda-embed /lambda
COPY --from=build /src/content/     /content/
COPY --from=build /src/pages/       /pages/
COPY --from=build /src/config.toml  /config.toml
COPY --from=build /src/feed.xml     /feed.xml
COPY --from=build /src/sitemap.xml  /sitemap.xml
COPY --from=build /src/robots.txt   /robots.txt
COPY --from=build /src/stats.json   /stats.json

USER 65532:65532

ENTRYPOINT ["/lambda"]
