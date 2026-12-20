package releasenotes

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"slices"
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

func (git gitRepo) releaseRange(ctx context.Context, previous, tag, mode string) (releaseRange, error) {
	target, err := git.tagCommit(ctx, tag)
	if err != nil {
		return releaseRange{}, err
	}

	if previous == "" {
		previous, err = git.previousTag(ctx, target, mode)
		if err != nil {
			return releaseRange{}, err
		}
	}

	if previous == "" {
		return releaseRange{target: target}, nil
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

func (git gitRepo) previousTag(ctx context.Context, target, mode string) (string, error) {
	parent, err := git.run(ctx, "rev-list", "--first-parent", "--skip=1", "--max-count=1", target)
	if err != nil {
		return "", err
	}

	parentSHA := strings.TrimSpace(string(parent))
	if parentSHA == "" {
		return "", nil
	}

	args := []string{"describe", "--first-parent", "--tags", "--abbrev=0", "--always"}

	prefix := "v"

	if mode == ModeMulti {
		prefix = "release-"

		args = append(args, "--match", "release-*")
	} else {
		args = append(args, "--match", "v*.*.*", "--exclude", "*-*")
	}

	args = append(args, parentSHA)

	output, err := git.run(ctx, args...)
	if err != nil {
		return "", fmt.Errorf("find previous release tag: %w", err)
	}

	previous := strings.TrimSpace(string(output))
	if !strings.HasPrefix(previous, prefix) {
		return "", nil
	}

	return previous, nil
}

func (git gitRepo) history(ctx context.Context, base, target string) ([]commit, error) {
	revision := target

	if base != "" {
		revision = base + ".." + target
	}

	output, err := git.run(ctx, "log", "--first-parent", "--reverse", "--format=%H%x09%P%x09%s", revision, "--")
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

func (git gitRepo) moduleDirs(ctx context.Context, ref string) ([]string, error) {
	output, err := git.run(ctx, "ls-tree", "-r", "-z", "--name-only", ref)
	if err != nil {
		return nil, fmt.Errorf("list modules at %s: %w", ref, err)
	}

	var dirs []string

	for file := range strings.SplitSeq(string(output), "\x00") {
		if path.Base(file) != "go.mod" {
			continue
		}

		parts := strings.Split(file, "/")
		if slices.Contains(parts, "vendor") || slices.Contains(parts, "testdata") {
			continue
		}

		dirs = append(dirs, path.Dir(file))
	}

	slices.Sort(dirs)

	return dirs, nil
}

func (git gitRepo) changedFiles(ctx context.Context, sha string) ([]string, error) {
	output, err := git.run(
		ctx, "diff-tree",
		"--root", "--no-commit-id", "--name-only", "--no-renames",
		"--diff-merges=first-parent", "-r", "-z", sha,
	)
	if err != nil {
		return nil, fmt.Errorf("list changed files for %s: %w", sha, err)
	}

	if len(output) == 0 {
		return nil, nil
	}

	return strings.Split(strings.TrimSuffix(string(output), "\x00"), "\x00"), nil
}
