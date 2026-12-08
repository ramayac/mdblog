package buildstats

import (
	"encoding/json"
	"fmt"

	"github.com/ramayac/mdblog/internal/blog"
	"github.com/ramayac/mdblog/internal/config"
)

// Build reads content.index.json and writes the public stats JSON file atomically.
func Build(cfg *config.Config) error {
	if !cfg.Stats.Enabled {
		fmt.Println("buildstats: stats disabled, skipping")
		return nil
	}

	posts, err := blog.LoadIndex(cfg.PostIndexFile)
	if err != nil {
		return fmt.Errorf("buildstats: load index %s: %w", cfg.PostIndexFile, err)
	}

	stats := blog.ComputeStats(posts)
	data, err := json.MarshalIndent(stats, "", "  ")
	if err != nil {
		return fmt.Errorf("buildstats: marshal json: %w", err)
	}
	data = append(data, '\n')

	outPath := cfg.Stats.OutputFile
	if err := blog.AtomicWrite(outPath, data); err != nil {
		return fmt.Errorf("buildstats: write %s: %w", outPath, err)
	}

	fmt.Printf("buildstats: wrote stats (posts=%d, tags=%d, drafts=%d) to %s\n", stats.Posts, stats.Tags, stats.Drafts, outPath)
	return nil
}
