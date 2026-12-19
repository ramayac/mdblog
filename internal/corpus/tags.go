package corpus

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
)

// TagPolicy defines how raw tags are normalized, dropped, and merged.
type TagPolicy struct {
	// Drop lists normalized tag slugs to remove completely (for example, reaction tags).
	Drop map[string]bool
	// Aliases maps a normalized source tag slug to its canonical target slug.
	Aliases map[string]string
	// Normalize transforms a raw tag before Drop/Aliases lookup.
	// When nil, NormalizeTag is used.
	Normalize func(string) string
}

// TagChange records the planned tag update for a single document.
type TagChange struct {
	Path    string            `json:"path"`
	RelPath string            `json:"rel_path"`
	Before  []string          `json:"before"`
	After   []string          `json:"after"`
	Removed []string          `json:"removed,omitempty"`
	Mapped  map[string]string `json:"mapped,omitempty"`
}

// TagPlan summarizes the result of evaluating a TagPolicy across a corpus.
type TagPlan struct {
	TotalDocs       int            `json:"total_docs"`
	ChangedDocs     int            `json:"changed_docs"`
	BeforeUnique    int            `json:"before_unique"`
	AfterUnique     int            `json:"after_unique"`
	BeforeOneOff    int            `json:"before_one_off"`
	AfterOneOff     int            `json:"after_one_off"`
	DroppedCounts   []CountItem    `json:"dropped_counts"`
	MergedCounts    []CountItem    `json:"merged_counts"`
	TopAfterTags    []CountItem    `json:"top_after_tags"`
	BecameEmpty     []string       `json:"became_empty,omitempty"`
	AlreadyUntagged []string       `json:"already_untagged,omitempty"`
	Changes         []TagChange    `json:"changes"`
	AfterFreq       map[string]int `json:"-"`
}

var (
	latinReplacer = strings.NewReplacer(
		"á", "a", "à", "a", "ä", "a", "â", "a", "ã", "a",
		"é", "e", "è", "e", "ë", "e", "ê", "e",
		"í", "i", "ì", "i", "ï", "i", "î", "i",
		"ó", "o", "ò", "o", "ö", "o", "ô", "o", "õ", "o",
		"ú", "u", "ù", "u", "ü", "u", "û", "u",
		"ñ", "n", "ç", "c",
	)
	reSpacesOrUnderscores = regexp.MustCompile(`[\s_]+`)
	reMultiHyphen         = regexp.MustCompile(`-+`)
	reTagsLine            = regexp.MustCompile(`(?m)^tags:[ \t]*.*$`)
)

// NormalizeTag converts a raw tag into a lowercase ASCII slug while keeping
// meaningful dots (such as .net, last.fm, web-2.0) and existing hyphens.
func NormalizeTag(raw string) string {
	s := strings.TrimSpace(strings.ToLower(raw))
	s = strings.TrimLeft(s, "#")
	s = latinReplacer.Replace(s)
	s = reSpacesOrUnderscores.ReplaceAllString(s, "-")
	s = reMultiHyphen.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	return s
}

// PlanTagCleanup computes a deterministic dry-run plan without modifying files.
func PlanTagCleanup(docs []Document, policy TagPolicy) TagPlan {
	norm := policy.Normalize
	if norm == nil {
		norm = NormalizeTag
	}

	beforeFreq := make(map[string]int)
	afterFreq := make(map[string]int)
	droppedCounts := make(map[string]int)
	mergedCounts := make(map[string]int)

	plan := TagPlan{
		TotalDocs: len(docs),
		AfterFreq: afterFreq,
	}

	for _, doc := range docs {
		if len(doc.Tags) == 0 {
			plan.AlreadyUntagged = append(plan.AlreadyUntagged, doc.RelPath)
			continue
		}

		for _, t := range doc.Tags {
			beforeFreq[strings.ToLower(t)]++
		}

		seen := make(map[string]bool)
		after := make([]string, 0, len(doc.Tags))
		var removed []string
		mapped := make(map[string]string)

		for _, raw := range doc.Tags {
			n := norm(raw)
			if n == "" {
				removed = append(removed, raw)
				continue
			}
			if policy.Drop[n] {
				removed = append(removed, raw)
				droppedCounts[n]++
				continue
			}
			target := n
			if alias, ok := policy.Aliases[n]; ok && alias != "" {
				target = alias
				if target != n {
					mergedCounts[n+" -> "+target]++
				}
			}
			if target != raw {
				mapped[raw] = target
			}
			if !seen[target] {
				seen[target] = true
				after = append(after, target)
				afterFreq[target]++
			}
		}

		if len(after) == 0 {
			plan.BecameEmpty = append(plan.BecameEmpty, doc.RelPath)
		}

		if !equalStringSlices(doc.Tags, after) {
			if len(mapped) == 0 {
				mapped = nil
			}
			plan.Changes = append(plan.Changes, TagChange{
				Path:    doc.Path,
				RelPath: doc.RelPath,
				Before:  doc.Tags,
				After:   after,
				Removed: removed,
				Mapped:  mapped,
			})
		}
	}

	plan.ChangedDocs = len(plan.Changes)
	plan.BeforeUnique = len(beforeFreq)
	plan.AfterUnique = len(afterFreq)
	for _, c := range beforeFreq {
		if c == 1 {
			plan.BeforeOneOff++
		}
	}
	for _, c := range afterFreq {
		if c == 1 {
			plan.AfterOneOff++
		}
	}

	plan.DroppedCounts = mapToSortedItems(droppedCounts, false)
	plan.MergedCounts = mapToSortedItems(mergedCounts, false)
	plan.TopAfterTags = mapToSortedItems(afterFreq, false)
	if len(plan.TopAfterTags) > 40 {
		plan.TopAfterTags = plan.TopAfterTags[:40]
	}
	sort.Strings(plan.BecameEmpty)
	sort.Strings(plan.AlreadyUntagged)
	return plan
}

// ApplyTagPlan rewrites only the frontmatter tags line for each planned change.
// Files whose tags would become empty are skipped unless allowEmpty is true.
func ApplyTagPlan(plan TagPlan, allowEmpty bool) (int, error) {
	updated := 0
	for _, ch := range plan.Changes {
		if len(ch.After) == 0 && !allowEmpty {
			continue
		}
		raw, err := os.ReadFile(ch.Path)
		if err != nil {
			return updated, fmt.Errorf("read %s: %w", ch.RelPath, err)
		}
		next, ok := rewriteFrontmatterTags(string(raw), ch.After)
		if !ok {
			return updated, fmt.Errorf("frontmatter tags line not found in %s", ch.RelPath)
		}
		if next == string(raw) {
			continue
		}
		if err := os.WriteFile(ch.Path, []byte(next), 0o644); err != nil {
			return updated, fmt.Errorf("write %s: %w", ch.RelPath, err)
		}
		updated++
	}
	return updated, nil
}

func rewriteFrontmatterTags(content string, tags []string) (string, bool) {
	loc := reFrontmatter.FindStringSubmatchIndex(content)
	if loc == nil {
		return content, false
	}
	fmStart, fmEnd := loc[2], loc[3]
	fm := content[fmStart:fmEnd]
	if !reTagsLine.MatchString(fm) {
		return content, false
	}
	replacement := "tags: " + strings.Join(tags, ", ")
	if len(tags) == 0 {
		replacement = "tags:"
	}
	newFM := reTagsLine.ReplaceAllString(fm, replacement)
	return content[:fmStart] + newFM + content[fmEnd:], true
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
