// Package workspace decides which repos to show.
package workspace

import (
	"github.com/SandroK0/repotui/internal/git"

	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const configName = ".repotui.conf"

// Load returns the git repos directly inside root plus the extra repos listed in root's .repotui.conf, sorted by name.
//
// When root is itself a repo it is included too. A folder deeper inside a repo, with no repos or config of its own,
// gives just the repo around it.
//
// Each config line is a path, optionally named: "~/code/sdk" or "sdk = ~/code/sdk".
// Blank lines and lines starting with # are ignored; relative paths are relative to root.
func Load(root string) ([]git.Repo, error) {
	repos := findRepos(root)
	around, inRepo := enclosingRepo(root)
	if inRepo && around.Path == root {
		repos = append(repos, around)
		sort.SliceStable(repos, func(i, j int) bool { return repos[i].Name < repos[j].Name })
	}

	data, err := os.ReadFile(filepath.Join(root, configName))
	if errors.Is(err, fs.ErrNotExist) {
		if len(repos) == 0 && inRepo {
			repos = []git.Repo{around}
		}
		return repos, nil
	}
	if err != nil {
		return nil, err
	}

	seen := map[string]bool{}
	for _, r := range repos {
		seen[r.Path] = true
	}
	for n, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, path, named := strings.Cut(line, "=")
		if !named {
			name, path = "", name
		}
		name, path = strings.TrimSpace(name), strings.TrimSpace(path)
		if path == "" {
			return nil, fmt.Errorf("%s line %d: missing path", configName, n+1)
		}
		path = expandPath(root, path)
		if name == "" {
			name = filepath.Base(path)
		}
		if seen[path] {
			continue
		}
		seen[path] = true
		repos = append(repos, git.Repo{Name: name, Path: path})
	}

	sort.SliceStable(repos, func(i, j int) bool { return repos[i].Name < repos[j].Name })
	return repos, nil
}

func findRepos(root string) []git.Repo {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var repos []git.Repo
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p := filepath.Join(root, e.Name())
		if _, err := os.Stat(filepath.Join(p, ".git")); err == nil {
			repos = append(repos, git.Repo{Name: e.Name(), Path: p})
		}
	}
	sort.Slice(repos, func(i, j int) bool { return repos[i].Name < repos[j].Name })
	return repos
}

// enclosingRepo returns the repo that dir is in, whether at its top or in one of its subfolders.
func enclosingRepo(dir string) (git.Repo, bool) {
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return git.Repo{Name: filepath.Base(dir), Path: dir}, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return git.Repo{}, false
		}
		dir = parent
	}
}

func expandPath(root, path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		path = filepath.Join(os.Getenv("HOME"), path[1:])
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	return filepath.Clean(path)
}
