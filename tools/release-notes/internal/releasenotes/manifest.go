package releasenotes

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/goccy/go-yaml"
	"golang.org/x/mod/semver"
)

type manifest struct {
	Modules map[string]string `yaml:"modules"`
}

func (git gitRepo) readManifest(ctx context.Context, ref string) (manifest, error) {
	if ref == "" {
		return manifest{Modules: make(map[string]string)}, nil
	}

	data, err := git.run(ctx, "show", ref+":versions.yml")
	if err != nil {
		return manifest{}, fmt.Errorf("read versions.yml at %s: %w", ref, err)
	}

	result, err := parseManifest(data)
	if err != nil {
		return manifest{}, fmt.Errorf("parse versions.yml at %s: %w", ref, err)
	}

	return result, nil
}

func parseManifest(data []byte) (manifest, error) {
	var result manifest

	if err := yaml.UnmarshalWithOptions(data, &result, yaml.Strict()); err != nil {
		return manifest{}, fmt.Errorf("decode versions.yml: %w", err)
	}

	if len(result.Modules) == 0 {
		return manifest{}, errors.New("versions.yml: modules must not be empty")
	}

	for dir, version := range result.Modules {
		if !fs.ValidPath(dir) || dir == "." {
			return manifest{}, fmt.Errorf("invalid module directory %q", dir)
		}

		if !semver.IsValid(version) || semver.Canonical(version) != version {
			return manifest{}, fmt.Errorf("invalid version for %s: %q", dir, version)
		}
	}

	return result, nil
}

func (current manifest) newVersion(previous manifest, dir string) string {
	version := current.Modules[dir]

	if previous.Modules[dir] == version {
		return ""
	}

	return version
}

func moduleTag(dir, version string) string {
	major := semver.Major(version)

	if major != "v0" && major != "v1" {
		dir = strings.TrimSuffix(dir, "/"+major)
	}

	return dir + "/" + version
}
