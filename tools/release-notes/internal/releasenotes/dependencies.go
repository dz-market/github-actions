package releasenotes

import (
	"context"
	"fmt"
	"slices"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"
)

func (git gitRepo) readMod(ctx context.Context, ref string) (*modfile.File, error) {
	path := ref + ":go.mod"

	output, err := git.run(ctx, "show", path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	return modfile.Parse(path, output, nil)
}

func dependencyChanges(before, after *modfile.File) []string {
	old := make(map[string]string, len(before.Require))
	for _, requirement := range before.Require {
		old[requirement.Mod.Path] = requirement.Mod.Version
	}

	var bumps []string
	for _, requirement := range after.Require {
		path, version := requirement.Mod.Path, requirement.Mod.Version

		if previous, ok := old[path]; ok && semver.Compare(version, previous) > 0 {
			bumps = append(bumps, fmt.Sprintf("Bump `%s` from `%s` to `%s`.", path, previous, version))
		}
	}
	slices.Sort(bumps)

	if before.Go != nil && after.Go != nil && before.Go.Version != after.Go.Version {
		bumps = slices.Insert(bumps, 0, fmt.Sprintf("Bump Go from `%s` to `%s`.", before.Go.Version, after.Go.Version))
	}

	return bumps
}
