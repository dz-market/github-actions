package releasenotes

import (
	"context"
	"fmt"
	"go/version"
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

	var updates []string

	for _, requirement := range after.Require {
		if requirement.Indirect {
			continue
		}

		module, current := requirement.Mod.Path, requirement.Mod.Version

		previous, ok := old[module]
		if !ok {
			continue
		}

		action := versionAction(semver.Compare(current, previous))
		if action == "" {
			continue
		}

		updates = append(updates, fmt.Sprintf("%s %#q from %#q to %#q.", action, module, previous, current))
	}

	slices.Sort(updates)

	return updates
}

func goVersionChange(before, after *modfile.File) string {
	if before.Go == nil || after.Go == nil {
		return ""
	}

	previous, current := before.Go.Version, after.Go.Version

	action := versionAction(version.Compare("go"+current, "go"+previous))
	if action == "" {
		return ""
	}

	return fmt.Sprintf("%s Go from %#q to %#q.", action, previous, current)
}

func versionAction(cmp int) string {
	switch cmp {
	case 1:
		return "Bump"
	case -1:
		return "Downgrade"
	default:
		return ""
	}
}
