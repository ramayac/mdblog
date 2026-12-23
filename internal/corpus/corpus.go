// Package corpus provides domain-agnostic Markdown corpus scanning, word-count
// statistics, and tag normalization/cleanup planning.
//
// It intentionally depends only on the Go standard library so it can be
// extracted into a standalone library (for example, go-markdown-kit) without
// refactoring callers.
package corpus

import (
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Document holds extracted metadata and text metrics for one Markdown file.
type Document struct {
	Path      string   `json:"path"`
	RelPath   string   `json:"rel_path"`
	Category  string   `json:"category"`
	Title     string   `json:"title"`
	Date      string   `json:"date"`
	Year      string   `json:"year"`
	Draft     bool     `json:"draft"`
	Tags      []string `json:"tags"`
	WordCount int      `json:"word_count"`
	RawWords  int      `json:"raw_words"`
	HasCode   bool     `json:"has_code"`
	HasImage  bool     `json:"has_image"`
	HasVideo  bool     `json:"has_video"`
}

// Bucket counts documents within an inclusive word-count range.
type Bucket struct {
	Label string `json:"label"`
	Min   int    `json:"min"`
	Max   int    `json:"max"`
	Count int    `json:"count"`
}

// CountItem is a sorted key/count pair used in reports.
type CountItem struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// Stats holds aggregate word and tag statistics for a corpus.
type Stats struct {
	TotalDocs     int            `json:"total_docs"`
	Drafts        int            `json:"drafts"`
	TotalWords    int            `json:"total_words"`
	MinWords      int            `json:"min_words"`
	MaxWords      int            `json:"max_words"`
	MeanWords     float64        `json:"mean_words"`
	MedianWords   float64        `json:"median_words"`
	P10Words      float64        `json:"p10_words"`
	P25Words      float64        `json:"p25_words"`
	P75Words      float64        `json:"p75_words"`
	P90Words      float64        `json:"p90_words"`
	P95Words      float64        `json:"p95_words"`
	WithCode      int            `json:"with_code"`
	WithImage     int            `json:"with_image"`
	WithVideo     int            `json:"with_video"`
	Histogram     []Bucket       `json:"histogram"`
	ByCategory    []CountItem    `json:"by_category"`
	ByYear        []CountItem    `json:"by_year"`
	UniqueTags    int            `json:"unique_tags"`
	OneOffTags    int            `json:"one_off_tags"`
	UntaggedPaths []string       `json:"untagged_paths"`
	TopTags       []CountItem    `json:"top_tags"`
	TagFreq       map[string]int `json:"-"`
}

var (
	reFrontmatter = regexp.MustCompile(`(?s)\A---\r?\n(.*?)\r?\n---\r?\n?(.*)\z`)
	reCodeBlock   = regexp.MustCompile("(?s)```.*?```")
	reImage       = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	reLink        = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	reURL         = regexp.MustCompile(`https?://\S+`)
	reHTMLTag     = regexp.MustCompile(`<[^>]+>`)
	reNonWord     = regexp.MustCompile(`[^\p{L}\p{N}]+`)
)

// ScanDir walks root and parses every Markdown (.md) file into a Document.
func ScanDir(root string) ([]Document, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}

	rootFS, err := os.OpenRoot(absRoot)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rootFS.Close() }()

	var docs []Document
	err = filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
			return nil
		}

		rel, err := filepath.Rel(absRoot, path)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)

		raw, err := rootFS.ReadFile(relSlash)
		if err != nil {
			return err
		}

		doc := ParseDocument(path, relSlash, string(raw))
		docs = append(docs, doc)
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(docs, func(i, j int) bool { return docs[i].RelPath < docs[j].RelPath })
	return docs, nil
}

// ParseDocument extracts frontmatter fields and clean prose word metrics from raw Markdown.
func ParseDocument(path, relPath, content string) Document {
	meta, body := splitFrontmatter(content)
	words, rawCount, hasCode, hasImg, hasVid := analyzeBody(body)

	date := meta["date"]
	year := "unknown"
	if len(date) >= 4 {
		year = date[:4]
	}

	cat := filepath.ToSlash(filepath.Dir(relPath))
	if cat == "." {
		cat = ""
	}

	return Document{
		Path:      path,
		RelPath:   relPath,
		Category:  cat,
		Title:     meta["title"],
		Date:      date,
		Year:      year,
		Draft:     strings.EqualFold(meta["draft"], "true"),
		Tags:      parseTagList(meta["tags"]),
		WordCount: len(words),
		RawWords:  rawCount,
		HasCode:   hasCode,
		HasImage:  hasImg,
		HasVideo:  hasVid,
	}
}

// ComputeStats calculates aggregate word and tag statistics for docs.
func ComputeStats(docs []Document) Stats {
	s := Stats{
		TotalDocs: len(docs),
		TagFreq:   make(map[string]int),
	}
	if len(docs) == 0 {
		return s
	}

	wordCounts := make([]int, len(docs))
	catCounts := make(map[string]int)
	yearCounts := make(map[string]int)

	for i, d := range docs {
		wordCounts[i] = d.WordCount
		s.TotalWords += d.WordCount
		if d.Draft {
			s.Drafts++
		}
		if d.HasCode {
			s.WithCode++
		}
		if d.HasImage {
			s.WithImage++
		}
		if d.HasVideo {
			s.WithVideo++
		}
		catCounts[d.Category]++
		yearCounts[d.Year]++

		if len(d.Tags) == 0 {
			s.UntaggedPaths = append(s.UntaggedPaths, d.RelPath)
		}
		for _, t := range d.Tags {
			s.TagFreq[strings.ToLower(t)]++
		}
	}

	sort.Ints(wordCounts)
	s.MinWords = wordCounts[0]
	s.MaxWords = wordCounts[len(wordCounts)-1]
	s.MeanWords = float64(s.TotalWords) / float64(len(docs))
	s.P10Words = percentile(wordCounts, 10)
	s.P25Words = percentile(wordCounts, 25)
	s.MedianWords = percentile(wordCounts, 50)
	s.P75Words = percentile(wordCounts, 75)
	s.P90Words = percentile(wordCounts, 90)
	s.P95Words = percentile(wordCounts, 95)

	s.Histogram = []Bucket{
		{Label: "0-49", Min: 0, Max: 49},
		{Label: "50-99", Min: 50, Max: 99},
		{Label: "100-199", Min: 100, Max: 199},
		{Label: "200-299", Min: 200, Max: 299},
		{Label: "300-499", Min: 300, Max: 499},
		{Label: "500-799", Min: 500, Max: 799},
		{Label: "800-1199", Min: 800, Max: 1199},
		{Label: "1200-1999", Min: 1200, Max: 1999},
		{Label: "2000+", Min: 2000, Max: math.MaxInt},
	}
	for _, wc := range wordCounts {
		for i := range s.Histogram {
			if wc >= s.Histogram[i].Min && wc <= s.Histogram[i].Max {
				s.Histogram[i].Count++
				break
			}
		}
	}

	s.ByCategory = mapToSortedItems(catCounts, false)
	s.ByYear = mapToSortedItems(yearCounts, true)
	s.UniqueTags = len(s.TagFreq)
	for _, c := range s.TagFreq {
		if c == 1 {
			s.OneOffTags++
		}
	}
	s.TopTags = mapToSortedItems(s.TagFreq, false)
	if len(s.TopTags) > 30 {
		s.TopTags = s.TopTags[:30]
	}

	sort.Strings(s.UntaggedPaths)
	return s
}

func splitFrontmatter(content string) (map[string]string, string) {
	m := reFrontmatter.FindStringSubmatch(content)
	if m == nil {
		return map[string]string{}, content
	}

	meta := make(map[string]string)
	lines := strings.Split(strings.ReplaceAll(m[1], "\r\n", "\n"), "\n")
	var currentListKey string
	var listItems []string

	flushList := func() {
		if currentListKey != "" && len(listItems) > 0 {
			meta[currentListKey] = strings.Join(listItems, ", ")
		}
		currentListKey = ""
		listItems = nil
	}

	for _, rawLine := range lines {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if currentListKey != "" && strings.HasPrefix(trimmed, "- ") {
			item := strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")), `"'`)
			if item != "" {
				listItems = append(listItems, item)
			}
			continue
		}
		flushList()

		idx := strings.IndexByte(trimmed, ':')
		if idx <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(trimmed[:idx]))
		val := strings.TrimSpace(trimmed[idx+1:])
		if val == "" {
			currentListKey = key
			meta[key] = ""
			continue
		}
		meta[key] = strings.Trim(val, `"'`)
	}
	flushList()

	return meta, m[2]
}

func parseTagList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	raw = strings.TrimPrefix(raw, "[")
	raw = strings.TrimSuffix(raw, "]")

	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		t := strings.Trim(strings.TrimSpace(p), `"'`)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func analyzeBody(body string) (words []string, rawCount int, hasCode, hasImg, hasVid bool) {
	lower := strings.ToLower(body)
	hasCode = strings.Contains(body, "```")
	hasImg = reImage.MatchString(body)
	hasVid = strings.Contains(lower, "youtube.com") ||
		strings.Contains(lower, "vimeo.com") ||
		strings.Contains(lower, "<iframe")

	rawCount = len(strings.Fields(body))

	s := reCodeBlock.ReplaceAllString(body, " ")
	s = reImage.ReplaceAllString(s, " ")
	s = reLink.ReplaceAllString(s, "$1")
	s = reURL.ReplaceAllString(s, " ")
	s = reHTMLTag.ReplaceAllString(s, " ")
	s = reNonWord.ReplaceAllString(s, " ")

	for _, w := range strings.Fields(s) {
		lw := strings.ToLower(w)
		if lw != "" {
			words = append(words, lw)
		}
	}
	return words, rawCount, hasCode, hasImg, hasVid
}

func percentile(sorted []int, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := p / 100.0 * float64(len(sorted)-1)
	lo := int(math.Floor(idx))
	hi := int(math.Ceil(idx))
	if lo == hi {
		return float64(sorted[lo])
	}
	return float64(sorted[lo])*(float64(hi)-idx) + float64(sorted[hi])*(idx-float64(lo))
}

func mapToSortedItems(m map[string]int, sortByKey bool) []CountItem {
	items := make([]CountItem, 0, len(m))
	for k, v := range m {
		items = append(items, CountItem{Name: k, Count: v})
	}
	sort.Slice(items, func(i, j int) bool {
		if sortByKey {
			return items[i].Name < items[j].Name
		}
		if items[i].Count != items[j].Count {
			return items[i].Count > items[j].Count
		}
		return items[i].Name < items[j].Name
	})
	return items
}
