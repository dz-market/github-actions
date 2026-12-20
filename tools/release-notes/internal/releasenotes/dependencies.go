package releasenotes

import (
	"context"
	"fmt"
	"path"
	"slices"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"
)

func (git gitRepo) readMod(ctx context.Context, ref, dir string) (*modfile.File, error) {
	file := ref + ":" + path.Join(dir, "go.mod")

	output, err := git.run(ctx, "show", file)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", file, err)
	}

	return modfile.Parse(file, output, nil)
}

func dependencyChanges(before, after *modfile.File) []string {
	old := make(map[string]string, len(before.Require))

	for _, requirement := range before.Require {
		old[requirement.Mod.Path] = requirement.Mod.Version
	}

	var bumps []string

	for _, requirement := range after.Require {
		if requirement.Indirect {
			continue
		}

		module, version := requirement.Mod.Path, requirement.Mod.Version

		previous, ok := old[module]
		if !ok || semver.Compare(version, previous) <= 0 {
			continue
		}

		bumps = append(bumps, fmt.Sprintf("Bump %#q from %#q to %#q.", module, previous, version))
	}

	slices.Sort(bumps)

	return bumps
}

func goVersionChange(before, after *modfile.File) string {
	if before.Go == nil || after.Go == nil {
		return ""
	}

	if before.Go.Version == after.Go.Version {
		return ""
	}

	return fmt.Sprintf("Bump Go from %#q to %#q.", before.Go.Version, after.Go.Version)
}
