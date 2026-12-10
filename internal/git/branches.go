package git

import (
	"errors"
	"strings"
)

type Branch struct {
	Name   string
	Remote bool
}

// Branches lists local branches, then branches that only exist on a remote, each group most recently committed first.
func (r Repo) Branches() ([]Branch, error) {
	out, err := r.git("for-each-ref", "--sort=-committerdate", "--format=%(refname)", "refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}
	refs := strings.Split(out, "\n")
	seen := map[string]bool{}
	var local, remote []Branch
	for _, ref := range refs {
		if name, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
			seen[name] = true
			local = append(local, Branch{Name: name})
		}
	}
	for _, ref := range refs {
		rest, ok := strings.CutPrefix(ref, "refs/remotes/")
		if !ok {
			continue
		}
		_, name, ok := strings.Cut(rest, "/")
		if !ok || name == "HEAD" || seen[name] {
			continue
		}
		seen[name] = true
		remote = append(remote, Branch{Name: name, Remote: true})
	}
	return append(local, remote...), nil
}

// Checkout switches to a branch, creating a tracking branch when it only exists on a remote.
func (r Repo) Checkout(name string) error {
	_, err := r.git("checkout", name)
	return err
}

// CreateBranch makes a branch from where the repo is now and switches to it.
func (r Repo) CreateBranch(name string) error {
	_, err := r.git("checkout", "-b", name)
	return err
}

// CheckoutDefault switches to origin's default branch, falling back to a local master or main, and returns the branch it chose.
func (r Repo) CheckoutDefault() (string, error) {
	name := ""
	if out, err := r.git("symbolic-ref", "--short", "refs/remotes/origin/HEAD"); err == nil {
		name = strings.TrimPrefix(out, "origin/")
	} else {
		for _, b := range []string{"master", "main"} {
			if _, err := r.git("rev-parse", "--verify", "--quiet", "refs/heads/"+b); err == nil {
				name = b
				break
			}
		}
	}
	if name == "" {
		return "", errors.New("no default branch found")
	}
	return name, r.Checkout(name)
}

// Pull only fast-forwards: a branch that has diverged is left alone and reported as an error.
func (r Repo) Pull() error {
	_, err := r.git("pull", "--ff-only")
	return err
}

// Fetch also drops branches that were deleted on the remote.
func (r Repo) Fetch() error {
	_, err := r.git("fetch", "--prune")
	return err
}
