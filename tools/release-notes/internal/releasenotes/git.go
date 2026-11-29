package releasenotes

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

type gitRepo struct {
	root string
}

type releaseRange struct {
	previousTag string
	base        string
	target      string
}

type commit struct {
	sha     string
	subject string
	merge   bool
}

func commandOutput(cmd *exec.Cmd) ([]byte, error) {
	output, err := cmd.Output()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return nil, fmt.Errorf("%s: %w: %s", cmd.Args[0], err, strings.TrimSpace(string(exit.Stderr)))
	}
	if err != nil {
		return nil, fmt.Errorf("run %s: %w", cmd.Args[0], err)
	}

	return output, nil
}

func (git gitRepo) run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = git.root

	return commandOutput(cmd)
}

func (git gitRepo) tagCommit(ctx context.Context, tag string) (string, error) {
	output, err := git.run(ctx, "rev-parse", "--verify", "--end-of-options", "refs/tags/"+tag+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("resolve tag %q: %w", tag, err)
	}

	return strings.TrimSpace(string(output)), nil
}

func (git gitRepo) releaseRange(ctx context.Context, previous, tag string) (releaseRange, error) {
	target, err := git.tagCommit(ctx, tag)
	if err != nil {
		return releaseRange{}, err
	}

	if previous == "" {
		output, err := git.run(
			ctx, "describe",
			"--first-parent", "--tags", "--abbrev=0",
			"--match", "v*.*.*", "--exclude", "*-*",
			target+"^",
		)
		if err != nil {
			return releaseRange{}, fmt.Errorf("find previous release tag for %q: %w", tag, err)
		}

		previous = strings.TrimSpace(string(output))
	}

	base, err := git.tagCommit(ctx, previous)
	if err != nil {
		return releaseRange{}, err
	}

	if _, err := git.run(ctx, "merge-base", "--is-ancestor", base, target); err != nil {
		return releaseRange{}, fmt.Errorf("check that %s precedes %s: %w", previous, tag, err)
	}

	return releaseRange{
		previousTag: previous,
		base:        base,
		target:      target,
	}, nil
}

func (git gitRepo) history(ctx context.Context, base, target string) ([]commit, error) {
	output, err := git.run(ctx, "log", "--first-parent", "--reverse", "--format=%H%x09%P%x09%s", base+".."+target, "--")
	if err != nil {
		return nil, err
	}

	var commits []commit
	for line := range strings.SplitSeq(strings.TrimSuffix(string(output), "\n"), "\n") {
		if line == "" {
			continue
		}

		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 {
			return nil, fmt.Errorf("unexpected git log entry %q", line)
		}

		commits = append(
			commits, commit{
				sha:     parts[0],
				subject: parts[2],
				merge:   strings.Contains(parts[1], " "),
			},
		)
	}

	return commits, nil
}
