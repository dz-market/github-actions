package releasenotes

import (
	"context"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	features     = "Features"
	changes      = "Changes"
	fixes        = "Fixes"
	breaking     = "Breaking Changes"
	performance  = "Performance"
	refactoring  = "Refactoring"
	tests        = "Tests"
	cicd         = "CI/CD"
	dependencies = "Dependencies"
)

//nolint:gochecknoglobals // Read-only list of release note sections.
var sections = [...]string{
	features,
	changes,
	fixes,
	breaking,
	performance,
	refactoring,
	tests,
	cicd,
	dependencies,
}

type releaseNotes map[string][]string

func collectNotes(ctx context.Context, git gitRepo, repo string, revisions releaseRange) (releaseNotes, error) {
	commits, err := git.history(ctx, revisions.base, revisions.target)
	if err != nil {
		return nil, err
	}

	notes := make(releaseNotes)

	if revisions.base != "" {
		before, err := git.readMod(ctx, revisions.base)
		if err != nil {
			return nil, err
		}

		after, err := git.readMod(ctx, revisions.target)
		if err != nil {
			return nil, err
		}

		notes[dependencies] = dependencyChanges(before, after)
	}

	if err := notes.addCommits(ctx, repo, commits); err != nil {
		return nil, err
	}

	return notes, nil
}

func (notes releaseNotes) addCommits(ctx context.Context, repo string, commits []commit) error {
	included := make(map[string]bool, len(commits))
	for _, commit := range commits {
		included[commit.sha] = true
	}

	seen := make(map[int]bool)

	for _, commit := range commits {
		pr, err := pullForCommit(ctx, repo, commit.sha, included)
		if err != nil {
			return err
		}

		if pr.Number == 0 {
			notes.addDirectCommit(commit)

			continue
		}

		if !seen[pr.Number] {
			seen[pr.Number] = true
			notes.addPR(pr)
		}
	}

	return nil
}

func (notes releaseNotes) addDirectCommit(commit commit) {
	if commit.merge || commit.subject == "" || strings.HasPrefix(commit.subject, "build(go):") {
		return
	}

	section, text := classify(commit.subject)
	notes[section] = append(notes[section], formatEntry(text))
}

func (notes releaseNotes) addPR(pr pullRequest) {
	if pr.User.Login == "dependabot[bot]" {
		return
	}

	fallback, title := classify(pr.Title)
	suffix := fmt.Sprintf(" ([#%d](%s))", pr.Number, pr.URL)
	section, added := fallback, false

	for line := range strings.SplitSeq(pr.Body, "\n") {
		line = strings.TrimRight(line, " \t\r")

		if heading, ok := strings.CutPrefix(line, "## "); ok {
			section = prHeading(strings.TrimSpace(heading))

			continue
		}

		text, ok := strings.CutPrefix(line, "- ")
		if ok && section != "" {
			notes[section] = append(notes[section], formatEntry(text)+suffix)
			added = true
		}
	}

	if !added {
		notes[fallback] = append(notes[fallback], formatEntry(title)+suffix)
	}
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

func prHeading(heading string) string {
	for _, section := range sections {
		if section != dependencies && strings.EqualFold(heading, section) {
			return section
		}
	}

	return ""
}

func classify(subject string) (section, text string) {
	prefix, text, ok := strings.Cut(subject, ": ")
	if !ok {
		return changes, subject
	}

	prefix, incompatible := strings.CutSuffix(prefix, "!")
	kind, scope, _ := strings.Cut(strings.ToLower(prefix), "(")
	scope = strings.TrimSuffix(scope, ")")

	section = changes

	switch kind {
	case "feat":
		section = features
	case "fix":
		section = fixes
	case "perf":
		section = performance
	case "refactor":
		section = refactoring
	case "test":
		section = tests
	case "ci":
		section = cicd
	case "build":
		if scope == "deps" || scope == "go" {
			section = dependencies
		}
	case "chore", "docs", "revert", "style":
	default:
		return changes, subject
	}

	if incompatible {
		section = breaking
	}

	return section, text
}

func formatEntry(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}

	first, size := utf8.DecodeRuneInString(text)
	if unicode.IsLower(first) {
		text = string(unicode.ToUpper(first)) + text[size:]
	}

	if !strings.HasSuffix(text, ".") {
		text += "."
	}

	return text
}
