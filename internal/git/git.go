// Package git reads and changes git repos by running the git command. It never prompts, and stops any command that takes
// longer than a minute. Errors are one line, fit to show as they are.
package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const gitTimeout = 60 * time.Second

// Repo is a git repo, known to the user as Name.
type Repo struct {
	Name string
	Path string
}

// emptyTree is git's well-known hash of an empty tree, used as the base when a repo has no commits yet.
const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

func (r Repo) git(args ...string) (string, error) {
	out, err := r.gitRaw(args...)
	return strings.TrimSpace(out), err
}

// gitRaw runs git and returns its output untouched, for formats where leading spaces matter.
func (r Repo) gitRaw(args ...string) (string, error) {
	return r.gitInput("", args...)
}

// gitInput is gitRaw with text for git to read.
func (r Repo) gitInput(input string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = r.Path
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	raw, err := cmd.CombinedOutput()
	out := string(raw)

	switch {
	case ctx.Err() == context.DeadlineExceeded:
		return out, fmt.Errorf("git %s timed out after %s", args[0], gitTimeout)
	case err != nil && out != "":
		return out, errors.New(lastLine(out))
	}
	return out, err
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
