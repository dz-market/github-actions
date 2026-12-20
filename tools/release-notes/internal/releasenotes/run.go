package releasenotes

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
)

const (
	ModeSingle = "single"
	ModeMulti  = "multi"
)

type Options struct {
	Root        string
	Repository  string
	ServerURL   string
	SummaryPath string
	Tag         string
	PreviousTag string
	Mode        string
}

func (opts Options) validate() error {
	if opts.Repository == "" || opts.ServerURL == "" {
		return errors.New("GITHUB_REPOSITORY and GITHUB_SERVER_URL are required")
	}

	if opts.Tag == "" {
		return errors.New("release tag is required")
	}

	switch opts.Mode {
	case ModeSingle:
		return nil
	case ModeMulti:
		if !strings.HasPrefix(opts.Tag, "release-") || opts.Tag == "release-" {
			return fmt.Errorf("invalid multi-module release tag %q", opts.Tag)
		}

		return nil
	default:
		return fmt.Errorf("unsupported release notes mode %q", opts.Mode)
	}
}

func (opts Options) title() string {
	if opts.Mode == ModeMulti {
		return fmt.Sprintf("Release (%s)", strings.TrimPrefix(opts.Tag, "release-"))
	}

	return opts.Tag
}

func (opts Options) compareURL(previousTag string) string {
	if previousTag == "" {
		return fmt.Sprintf(
			"%s/%s/commits/%s",
			opts.ServerURL, opts.Repository, url.PathEscape(opts.Tag),
		)
	}

	return fmt.Sprintf(
		"%s/%s/compare/%s...%s",
		opts.ServerURL, opts.Repository, url.PathEscape(previousTag), url.PathEscape(opts.Tag),
	)
}

func Run(ctx context.Context, opts Options) error {
	if err := opts.validate(); err != nil {
		return err
	}

	git := gitRepo{root: opts.Root}

	revisions, err := git.releaseRange(ctx, opts.PreviousTag, opts.Tag, opts.Mode)
	if err != nil {
		return err
	}

	commits, err := git.history(ctx, revisions.base, revisions.target)
	if err != nil {
		return err
	}

	body, err := generateNotes(ctx, git, opts, revisions, commits)
	if err != nil {
		return err
	}

	if err := writeSummary(opts.SummaryPath, body); err != nil {
		return err
	}

	message, err := ensureDraft(ctx, opts.Repository, opts.Tag, opts.title(), body)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintln(os.Stdout, message)

	return err
}

func generateNotes(ctx context.Context, git gitRepo, opts Options, revisions releaseRange, commits []commit) (string, error) {
	compare := opts.compareURL(revisions.previousTag)

	if opts.Mode == ModeMulti {
		notes, err := collectMultiNotes(ctx, git, opts.Repository, revisions, commits)
		if err != nil {
			return "", err
		}

		return notes.markdown(opts.ServerURL, opts.Repository, compare), nil
	}

	notes, err := collectSingleNotes(ctx, git, opts.Repository, revisions, commits)
	if err != nil {
		return "", err
	}

	return notes.markdown(compare), nil
}

func writeSummary(path, body string) error {
	if path == "" {
		return nil
	}

	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		return fmt.Errorf("write job summary: %w", err)
	}

	return nil
}
