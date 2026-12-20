package releasenotes

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

func collectSingleNotes(ctx context.Context, git gitRepo, repo string, revisions releaseRange, commits []commit) (releaseNotes, error) {
	notes := make(releaseNotes)

	if revisions.base != "" {
		before, err := git.readMod(ctx, revisions.base, ".")
		if err != nil {
			return nil, err
		}

		after, err := git.readMod(ctx, revisions.target, ".")
		if err != nil {
			return nil, err
		}

		notes[dependencies] = dependencyChanges(before, after)

		if update := goVersionChange(before, after); update != "" {
			notes[dependencies] = slices.Insert(notes[dependencies], 0, update)
		}
	}

	items, err := collectChanges(ctx, repo, commits)
	if err != nil {
		return nil, err
	}

	for _, item := range items {
		if revisions.base != "" {
			delete(item.entries, dependencies)
		}

		notes.merge(item.entries)
	}

	return notes, nil
}

func (notes releaseNotes) markdown(compare string) string {
	var markdown strings.Builder

	for _, section := range sections {
		if entries := notes[section]; len(entries) > 0 {
			fmt.Fprintf(&markdown, "## %s\n\n", section)

			for _, entry := range entries {
				fmt.Fprintf(&markdown, "- %s\n", entry)
			}

			markdown.WriteString("\n")
		}
	}

	fmt.Fprintf(&markdown, "**Full Changelog**: %s\n", compare)

	return markdown.String()
}
