// Package gittest makes throwaway git repos for tests. They need no network and ignore the user's own git config.
package gittest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Run runs git in dir and returns its output.
func Run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// Commit adds a file holding its own name to the repo at dir.
func Commit(t *testing.T, dir, file string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(file), 0o644); err != nil {
		t.Fatal(err)
	}
	Run(t, dir, "add", file)
	Run(t, dir, "commit", "-q", "-m", file)
}

// Isolate hides the user's git config from the test.
func Isolate(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
}

// Clone returns a clone of a local origin on main, plus a second working copy ("upstream") that can push to that origin.
func Clone(t *testing.T) (upstream, clone string) {
	t.Helper()
	Isolate(t)
	dir := t.TempDir()
	origin := filepath.Join(dir, "origin.git")
	Run(t, dir, "init", "-q", "--bare", "-b", "main", origin)

	upstream = filepath.Join(dir, "upstream")
	Run(t, dir, "clone", "-q", origin, upstream)
	Commit(t, upstream, "readme")
	Run(t, upstream, "push", "-q", "origin", "main")

	clone = filepath.Join(dir, "clone")
	Run(t, dir, "clone", "-q", origin, clone)
	return upstream, clone
}
