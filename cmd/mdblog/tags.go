package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/ramayac/mdblog/internal/config"
	"github.com/ramayac/mdblog/internal/corpus"
)

// defaultTagPolicy implements the moderate tag cleanup policy for mdblog:
// - Normalizes casing, accents, leading '#', and whitespace to ASCII slugs.
// - Keeps each tag's original language.
// - Drops reaction/filler tags.
// - Merges obvious same-language singular/plural and synonym duplicates.
func defaultTagPolicy() corpus.TagPolicy {
	return corpus.TagPolicy{
		Drop: map[string]bool{
			"interesante": true,
			"fun":         true,
			"fantastico":  true,
			"divertido":   true,
			"bad":         true,
			"recomendado": true,
			"util":        true,
			"curioso":     true,
			"happy":       true,
			"buscar":      true,
			"day":         true,
			"cool":        true,
			"genial":      true,
			"wow":         true,
			"wtf":         true,
			"fail":        true,
			"epic":        true,
		},
		Aliases: map[string]string{
			"programador":            "programacion",
			"programar":              "programacion",
			"codigo":                 "programacion",
			"desarrollo":             "programacion",
			"lenguajes":              "lenguaje",
			"aplicaciones":           "aplicacion",
			"herramientas":           "herramienta",
			"computadora":            "computadoras",
			"juego":                  "juegos",
			"videos":                 "video",
			"eventos":                "evento",
			"noticias":               "noticia",
			"libros":                 "libro",
			"cineastas":              "cine",
			"tutorial":               "guia",
			"tutoriales":             "guia",
			"guias":                  "guia",
			"trucos":                 "tips",
			"subversion":             "svn",
			"complemento":            "complementos",
			"addons":                 "addon",
			"marketing-de-productos": "marketing",
			"bases-de-datos":         "base-de-datos",
			"social":                 "redes-sociales",
			"moviles":                "movil",
			"navegadores":            "navegador",
			"buscadores":             "buscador",
			"imagenes":               "imagen",
			"foto":                   "fotografia",
			"fotos":                  "fotografia",
			"podcasts":               "podcast",
			"blogs":                  "blog",
			"gadgets":                "gadget",
			"wallpapers":             "wallpaper",
			"flicrk":                 "flickr",
		},
	}
}

func runTags(cfg *config.Config, args []string) {
	fs := flag.NewFlagSet("tags", flag.ExitOnError)
	showStats := fs.Bool("stats", false, "Print corpus word-count and tag statistics")
	dryRun := fs.Bool("dry-run", false, "Print moderate tag cleanup dry-run report (default)")
	allChanges := fs.Bool("all-changes", false, "List every file changed in the dry-run plan")
	apply := fs.Bool("apply", false, "Apply planned tag updates to Markdown frontmatter")
	allowEmpty := fs.Bool("allow-empty", false, "When used with --apply, also clear tags on files that become empty")
	asJSON := fs.Bool("json", false, "Output structured JSON")
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}

	if !*showStats && !*dryRun && !*apply {
		*dryRun = true
	}

	docs, err := corpus.ScanDir(cfg.PostsDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tags: scan %s: %v\n", cfg.PostsDir, err)
		os.Exit(1)
	}

	stats := corpus.ComputeStats(docs)
	plan := corpus.PlanTagCleanup(docs, defaultTagPolicy())

	if *apply {
		updated, err := corpus.ApplyTagPlan(plan, *allowEmpty)
		if err != nil {
			fmt.Fprintf(os.Stderr, "tags: apply: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Updated tags in %d files (skipped %d that would become empty).\n", updated, len(plan.BecameEmpty))
		return
	}

	if *asJSON {
		payload := struct {
			Stats corpus.Stats   `json:"stats"`
			Plan  corpus.TagPlan `json:"plan"`
		}{Stats: stats, Plan: plan}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(payload)
		return
	}

	if *showStats {
		printCorpusStats(stats)
	}
	if *dryRun {
		printTagPlan(plan, *allChanges)
	}
}

func printCorpusStats(s corpus.Stats) {
	fmt.Println("Corpus Statistics")
	fmt.Println("=================")
	fmt.Printf("Posts: %d (drafts: %d) | Total words: %d\n", s.TotalDocs, s.Drafts, s.TotalWords)
	fmt.Printf("Words: min=%d p25=%.0f median=%.0f mean=%.1f p75=%.0f p90=%.0f max=%d\n",
		s.MinWords, s.P25Words, s.MedianWords, s.MeanWords, s.P75Words, s.P90Words, s.MaxWords)
	fmt.Printf("Unique tags: %d (one-off: %d) | Untagged posts: %d\n\n", s.UniqueTags, s.OneOffTags, len(s.UntaggedPaths))
}

func printTagPlan(p corpus.TagPlan, showAll bool) {
	fmt.Println("Tag Cleanup Dry-Run Report")
	fmt.Println("==========================")
	fmt.Printf("Posts scanned: %d\n", p.TotalDocs)
	fmt.Printf("Posts to update: %d\n", p.ChangedDocs)
	fmt.Printf("Unique tags: %d -> %d (-%d)\n", p.BeforeUnique, p.AfterUnique, p.BeforeUnique-p.AfterUnique)
	fmt.Printf("One-off tags: %d -> %d\n", p.BeforeOneOff, p.AfterOneOff)
	fmt.Printf("Already untagged: %d | Would become empty (needs review): %d\n\n", len(p.AlreadyUntagged), len(p.BecameEmpty))

	if len(p.DroppedCounts) > 0 {
		fmt.Println("Dropped reaction/filler tags:")
		for _, item := range p.DroppedCounts {
			fmt.Printf("  %-22s %d\n", item.Name, item.Count)
		}
		fmt.Println()
	}

	if len(p.MergedCounts) > 0 {
		fmt.Println("Merged synonym/duplicate tags:")
		for _, item := range p.MergedCounts {
			fmt.Printf("  %-36s %d\n", item.Name, item.Count)
		}
		fmt.Println()
	}

	if len(p.BecameEmpty) > 0 {
		fmt.Println("Posts that would have 0 tags left (skipped on --apply unless reviewed):")
		for _, rel := range p.BecameEmpty {
			fmt.Printf("  - %s\n", rel)
		}
		fmt.Println()
	}

	if len(p.AlreadyUntagged) > 0 {
		fmt.Println("Already untagged posts:")
		for _, rel := range p.AlreadyUntagged {
			fmt.Printf("  - %s\n", rel)
		}
		fmt.Println()
	}

	limit := 15
	if showAll || len(p.Changes) < limit {
		limit = len(p.Changes)
	}
	fmt.Printf("Sample changes (%d of %d):\n", limit, len(p.Changes))
	for i := 0; i < limit; i++ {
		ch := p.Changes[i]
		fmt.Printf("  %s\n    before: %s\n    after:  %s\n",
			ch.RelPath, strings.Join(ch.Before, ", "), strings.Join(ch.After, ", "))
	}

	fmt.Println("\nTop 25 tags after cleanup:")
	topLimit := 25
	if len(p.TopAfterTags) < topLimit {
		topLimit = len(p.TopAfterTags)
	}
	for i := 0; i < topLimit; i++ {
		fmt.Printf("  %-22s %d\n", p.TopAfterTags[i].Name, p.TopAfterTags[i].Count)
	}
}
