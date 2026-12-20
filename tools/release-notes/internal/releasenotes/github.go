package releasenotes

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"
)

type pullRequest struct {
	Number   int    `json:"number"`
	Title    string `json:"title"`
	Body     string `json:"body"`
	URL      string `json:"html_url"`
	MergeSHA string `json:"merge_commit_sha"`
	MergedAt string `json:"merged_at"`
	User     struct {
		Login string `json:"login"`
	} `json:"user"`
	Labels []label `json:"labels"`
}

type label struct {
	Name string `json:"name"`
}

type release struct {
	Tag string `json:"tag_name"`
	URL string `json:"html_url"`
}

func apiPages[T any](ctx context.Context, endpoint string) ([]T, error) {
	const maxAttempts = 3

	for attempt := 1; ; attempt++ {
		//nolint:gosec // G204: The executable is fixed and the API endpoint is passed as a separate argument without shell execution.
		cmd := exec.CommandContext(ctx, "gh", "api", "--paginate", "--slurp", endpoint+"?per_page=100")

		output, err := commandOutput(cmd)
		if err == nil {
			var pages [][]T
			if err := json.Unmarshal(output, &pages); err != nil {
				return nil, fmt.Errorf("decode %s: %w", endpoint, err)
			}

			return slices.Concat(pages...), nil
		}

		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		if attempt == maxAttempts {
			return nil, fmt.Errorf("request %s after %d attempts: %w", endpoint, attempt, err)
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(retryBackoff(attempt)):
		}
	}
}

func pullForCommit(ctx context.Context, repo, sha string, included map[string]bool) (pullRequest, error) {
	endpoint := fmt.Sprintf("repos/%s/commits/%s/pulls", repo, sha)

	pulls, err := apiPages[pullRequest](ctx, endpoint)
	if err != nil {
		return pullRequest{}, fmt.Errorf("read PRs for %s: %w", sha, err)
	}

	var associated pullRequest

	for _, pr := range pulls {
		if pr.MergedAt == "" || !included[pr.MergeSHA] {
			continue
		}

		if pr.MergeSHA == sha {
			return pr, nil
		}

		associated = pr
	}

	return associated, nil
}

func ensureDraft(ctx context.Context, repo, tag, title, body string) (string, error) {
	releases, err := apiPages[release](ctx, "repos/"+repo+"/releases")
	if err != nil {
		return "", fmt.Errorf("list releases: %w", err)
	}

	for _, release := range releases {
		if release.Tag == tag {
			return "Release already exists: " + release.URL, nil
		}
	}

	cmd := exec.CommandContext(
		ctx, "gh", "release", "create",
		"--repo", repo, "--draft", "--verify-tag", "--title", title,
		"--notes-file", "-", "--", tag,
	)
	cmd.Stdin = strings.NewReader(body)

	output, err := commandOutput(cmd)
	if err != nil {
		return "", fmt.Errorf("create draft for %s: %w", tag, err)
	}

	return strings.TrimSpace(string(output)), nil
}

func retryBackoff(attempt int) time.Duration {
	return time.Second << (attempt - 1)
}
