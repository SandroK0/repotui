// Package git reads and changes git repos by running the git command. It never prompts, stops a command that reads a
// repo after 15 seconds and any other after a minute. Errors are one line, fit to show as they are.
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

// gitTimeout limits commands that may use the network or run hooks; readTimeout limits ones that only read the repo.
const (
	gitTimeout  = 60 * time.Second
	readTimeout = 15 * time.Second
)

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
	return r.run(gitTimeout, input, args...)
}

// read runs a command that only reads the repo. It takes no locks, so it never gets in the way of the user's own git
// commands, and gives up sooner.
func (r Repo) read(args ...string) (string, error) {
	return r.run(readTimeout, "", append([]string{"--no-optional-locks"}, args...)...)
}

func (r Repo) run(timeout time.Duration, input string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = r.Path
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	cmd.Env = append(os.Environ(), noPrompts()...)
	raw, err := cmd.CombinedOutput()
	out := string(raw)

	switch {
	case ctx.Err() == context.DeadlineExceeded:
		return out, fmt.Errorf("git %s timed out after %s", gitCommand(args), timeout)
	case err != nil && out != "":
		return out, errors.New(lastLine(out))
	}
	return out, err
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// noPrompts is the environment that stops git and the tools it runs from asking for anything. A prompt would wait
// forever with no one to answer it, or draw over the screen.
func noPrompts() []string {
	env := []string{"GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never"}
	// ssh asks on the terminal itself, not through git, for passphrases and unknown host keys.
	if os.Getenv("GIT_SSH_COMMAND") == "" && os.Getenv("GIT_SSH") == "" {
		env = append(env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	}
	return env
}

// gitCommand is the git subcommand in args, skipping options that come before it.
func gitCommand(args []string) string {
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			return a
		}
	}
	return args[0]
}
