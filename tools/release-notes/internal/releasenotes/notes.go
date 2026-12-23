package releasenotes

import (
	"context"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	breaking     = "Breaking Changes"
	features     = "Features"
	changes      = "Changes"
	fixes        = "Fixes"
	performance  = "Performance"
	refactoring  = "Refactoring"
	tests        = "Tests"
	cicd         = "CI/CD"
	build        = "Build"
	dependencies = "Dependencies"
)

//nolint:gochecknoglobals // Read-only list of release note sections.
var sections = [...]string{
	breaking,
	features,
	changes,
	fixes,
	performance,
	refactoring,
	tests,
	cicd,
	build,
	dependencies,
}

type releaseNotes map[string][]string

type change struct {
	sha     string
	subject string
	prLink  string
	entries releaseNotes
}

func collectChanges(ctx context.Context, repo string, commits []commit) ([]change, error) {
	included := make(map[string]bool, len(commits))

	for _, commit := range commits {
		included[commit.sha] = true
	}

	seen := make(map[int]bool)
	result := make([]change, 0, len(commits))

	for _, commit := range commits {
		pr, err := pullForCommit(ctx, repo, commit.sha, included)
		if err != nil {
			return nil, err
		}

		item := change{
			sha:     commit.sha,
			subject: commit.subject,
			entries: make(releaseNotes),
		}

		if pr.Number == 0 {
			item.entries.addDirectCommit(commit)
		} else {
			if seen[pr.Number] {
				continue
			}

			seen[pr.Number] = true

			item.sha = pr.MergeSHA
			item.subject = pr.Title
			item.prLink = fmt.Sprintf("[#%d](%s)", pr.Number, pr.URL)
			item.entries.addPR(pr, item.prLink)
		}

		if len(item.entries) > 0 {
			result = append(result, item)
		}
	}

	return result, nil
}

func (notes releaseNotes) addDirectCommit(commit commit) {
	if commit.merge || commit.subject == "" || strings.HasPrefix(commit.subject, "build(go):") {
		return
	}

	section, text := classify(commit.subject)
	notes[section] = append(notes[section], formatEntry(text))
}

func (notes releaseNotes) addPR(pr pullRequest, link string) {
	if pr.User.Login == "dependabot[bot]" {
		return
	}

	fallback, title := classify(pr.Title)
	suffix := fmt.Sprintf(" (%s)", link)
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

func (notes releaseNotes) merge(entries releaseNotes) {
	for section, items := range entries {
		notes[section] = append(notes[section], items...)
	}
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
		section = build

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

func commitScope(subject string) string {
	prefix, _, ok := strings.Cut(subject, ": ")
	if !ok {
		return ""
	}

	prefix = strings.TrimSuffix(prefix, "!")

	_, scope, ok := strings.Cut(prefix, "(")
	if !ok || !strings.HasSuffix(scope, ")") {
		return ""
	}

	return strings.TrimSuffix(scope, ")")
}
