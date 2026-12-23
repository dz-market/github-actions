package releasenotes

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

type moduleNotes struct {
	version        string
	initialRelease bool
	pullRequests   []string
	entries        releaseNotes
}

type multiNotes struct {
	general releaseNotes
	modules map[string]*moduleNotes
}

func collectMultiNotes(ctx context.Context, git gitRepo, repo string, revisions releaseRange, commits []commit) (multiNotes, error) {
	previous, err := git.readManifest(ctx, revisions.base)
	if err != nil {
		return multiNotes{}, err
	}

	current, err := git.readManifest(ctx, revisions.target)
	if err != nil {
		return multiNotes{}, err
	}

	dirs, err := git.moduleDirs(ctx, revisions.target)
	if err != nil {
		return multiNotes{}, err
	}

	notes, err := newMultiNotes(previous, current, dirs)
	if err != nil {
		return multiNotes{}, err
	}

	if err := notes.checkTags(ctx, git); err != nil {
		return multiNotes{}, err
	}

	if revisions.base != "" {
		if err := notes.addDependencies(ctx, git, revisions); err != nil {
			return multiNotes{}, err
		}
	}

	items, err := collectChanges(ctx, repo, commits)
	if err != nil {
		return multiNotes{}, err
	}

	for _, item := range items {
		if err := notes.addChange(ctx, git, item); err != nil {
			return multiNotes{}, err
		}
	}

	return notes, nil
}

func newMultiNotes(previous, current manifest, dirs []string) (multiNotes, error) {
	notes := multiNotes{
		general: make(releaseNotes),
		modules: make(map[string]*moduleNotes, len(dirs)),
	}

	for _, dir := range dirs {
		_, previousExists := previous.Modules[dir]
		_, currentExists := current.Modules[dir]

		notes.modules[dir] = &moduleNotes{
			version:        current.newVersion(previous, dir),
			initialRelease: currentExists && !previousExists,
			entries:        make(releaseNotes),
		}
	}

	for dir := range current.Modules {
		if _, ok := notes.modules[dir]; !ok {
			return multiNotes{}, fmt.Errorf("module %q has no go.mod", dir)
		}
	}

	for _, dir := range slices.Sorted(maps.Keys(previous.Modules)) {
		if _, ok := current.Modules[dir]; ok {
			continue
		}

		notes.general[changes] = append(
			notes.general[changes],
			fmt.Sprintf("Remove %#q from the module manifest.", dir),
		)
	}

	return notes, nil
}

func (notes multiNotes) checkTags(ctx context.Context, git gitRepo) error {
	for _, dir := range slices.Sorted(maps.Keys(notes.modules)) {
		module := notes.modules[dir]

		if module.version == "" {
			continue
		}

		tag := moduleTag(dir, module.version)

		if _, err := git.tagCommit(ctx, tag); err != nil {
			return fmt.Errorf("resolve module tag %q: %w", tag, err)
		}
	}

	return nil
}

func (notes multiNotes) addChange(ctx context.Context, git gitRepo, item change) error {
	section, _ := classify(item.subject)
	if section == dependencies {
		return nil
	}

	dir := commitScope(item.subject)

	if _, ok := notes.modules[dir]; !ok {
		files, err := git.changedFiles(ctx, item.sha)
		if err != nil {
			return err
		}

		dir = notes.moduleForFiles(files)
	}

	if module, ok := notes.modules[dir]; ok {
		module.entries.merge(item.entries)

		if module.initialRelease && item.prLink != "" {
			module.pullRequests = append(module.pullRequests, item.prLink)
		}

		return nil
	}

	notes.general.merge(item.entries)

	return nil
}

func (notes multiNotes) moduleForFiles(files []string) string {
	var result string

	for _, file := range files {
		dir := notes.moduleForFile(file)

		if dir == "" {
			continue
		}

		if result != "" && result != dir {
			return ""
		}

		result = dir
	}

	return result
}

func (notes multiNotes) moduleForFile(file string) string {
	dir := path.Dir(file)

	for {
		if _, ok := notes.modules[dir]; ok {
			return dir
		}

		if dir == "." || dir == "/" {
			return ""
		}

		dir = path.Dir(dir)
	}
}

func (notes multiNotes) addDependencies(ctx context.Context, git gitRepo, revisions releaseRange) error {
	previousDirs, err := git.moduleDirs(ctx, revisions.base)
	if err != nil {
		return err
	}

	goChanges := make(map[string]string)

	for _, dir := range previousDirs {
		module, ok := notes.modules[dir]
		if !ok {
			continue
		}

		before, err := git.readMod(ctx, revisions.base, dir)
		if err != nil {
			return err
		}

		after, err := git.readMod(ctx, revisions.target, dir)
		if err != nil {
			return err
		}

		updates := dependencyChanges(before, after)

		if len(updates) > 0 {
			module.entries[dependencies] = updates
		}

		goChanges[dir] = goVersionChange(before, after)
	}

	notes.addGoChanges(goChanges)

	return nil
}

func (notes multiNotes) addGoChanges(updates map[string]string) {
	if len(updates) == 0 {
		return
	}

	if update := commonGoChange(updates); update != "" {
		notes.general[dependencies] = append(notes.general[dependencies], update)

		return
	}

	for dir, update := range updates {
		if update == "" {
			continue
		}

		entries := notes.modules[dir].entries
		entries[dependencies] = slices.Insert(entries[dependencies], 0, update)
	}
}

func commonGoChange(updates map[string]string) string {
	var common string

	for _, update := range updates {
		if update == "" {
			return ""
		}

		if common != "" && common != update {
			return ""
		}

		common = update
	}

	return common
}

func (notes multiNotes) markdown(serverURL, repo, compare string) string {
	var markdown strings.Builder

	if len(notes.general) > 0 {
		markdown.WriteString("## General\n\n")

		writeEntries(&markdown, notes.general, "")

		markdown.WriteString("\n")
	}

	hasModules := false

	for _, dir := range slices.Sorted(maps.Keys(notes.modules)) {
		module := notes.modules[dir]

		if module.version == "" && len(module.entries) == 0 {
			continue
		}

		if !hasModules {
			markdown.WriteString("## Modules\n\n")

			hasModules = true
		}

		heading := moduleHeading(serverURL, repo, dir, module.version)

		fmt.Fprintf(&markdown, "- %s\n", heading)

		if module.initialRelease {
			markdown.WriteString("  - **Release**: Initial release.")

			if len(module.pullRequests) > 0 {
				fmt.Fprintf(&markdown, " (%s)", strings.Join(module.pullRequests, ", "))
			}

			markdown.WriteString("\n")
		}

		writeEntries(&markdown, module.entries, "  ")

		markdown.WriteString("\n")
	}

	fmt.Fprintf(&markdown, "**Full Changelog**: %s\n", compare)

	return markdown.String()
}

func writeEntries(markdown *strings.Builder, notes releaseNotes, indent string) {
	for _, section := range sections {
		for _, entry := range notes[section] {
			fmt.Fprintf(markdown, "%s- **%s**: %s\n", indent, category(section), entry)
		}
	}
}

func moduleHeading(serverURL, repo, dir, version string) string {
	if version == "" {
		return fmt.Sprintf("%#q", dir)
	}

	return fmt.Sprintf("%#q: [%s](%s/%s/tree/%s)", dir, version, serverURL, repo, moduleTag(dir, version))
}

func category(section string) string {
	switch section {
	case features:
		return "Feature"
	case changes:
		return "Change"
	case fixes:
		return "Fix"
	case breaking:
		return "Breaking Change"
	case tests:
		return "Test"
	case dependencies:
		return "Dependency Update"
	default:
		return section
	}
}
