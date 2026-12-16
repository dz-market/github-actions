package releasenotes

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
)

type Options struct {
	Root        string
	Repository  string
	ServerURL   string
	SummaryPath string
	Tag         string
	PreviousTag string
}

func Run(ctx context.Context, opts Options) error {
	if opts.Repository == "" || opts.ServerURL == "" {
		return errors.New("GITHUB_REPOSITORY and GITHUB_SERVER_URL are required")
	}

	git := gitRepo{root: opts.Root}

	revisions, err := git.releaseRange(ctx, opts.PreviousTag, opts.Tag)
	if err != nil {
		return err
	}

	notes, err := collectNotes(ctx, git, opts.Repository, revisions)
	if err != nil {
		return err
	}

	compare := fmt.Sprintf(
		"%s/%s/commits/%s",
		opts.ServerURL, opts.Repository, url.PathEscape(opts.Tag),
	)

	if revisions.previousTag != "" {
		compare = fmt.Sprintf(
			"%s/%s/compare/%s...%s",
			opts.ServerURL, opts.Repository, url.PathEscape(revisions.previousTag), url.PathEscape(opts.Tag),
		)
	}

	body := notes.markdown(compare)
	if err := writeSummary(opts.SummaryPath, body); err != nil {
		return err
	}

	message, err := ensureDraft(ctx, opts.Repository, opts.Tag, body)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintln(os.Stdout, message)

	return err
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
