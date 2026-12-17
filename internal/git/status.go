package git

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Status is a repo's state at a glance.
type Status struct {
	// Branch is the branch checked out, or empty when HEAD is detached.
	Branch string
	// Commit is HEAD's hash, or empty before the first commit.
	Commit        string
	Ahead, Behind int
	HasUpstream   bool
	Changes       int
	// Conflicts counts files with unresolved merge conflicts; they are counted in Changes too.
	Conflicts int
	// Added and Deleted total the changed lines across every changed file.
	Added, Deleted int
	// State is an operation left half done, such as "merging" or "rebasing", or empty.
	State string
}

// Detached reports whether HEAD is a commit rather than a branch.
func (s Status) Detached() bool {
	return s.Branch == "" && s.Commit != ""
}

func (r Repo) Status() (Status, error) {
	// Without these checks a path inside another repo would silently report that repo's status.
	if _, err := os.Stat(r.Path); err != nil {
		return Status{}, errors.New("folder not found")
	}
	if _, err := os.Stat(filepath.Join(r.Path, ".git")); err != nil {
		return Status{}, errors.New("not a git repo")
	}
	out, err := r.read("status", "--porcelain=v2", "--branch")
	if err != nil {
		return Status{}, err
	}
	var s Status
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		switch {
		case strings.HasPrefix(line, "# branch.oid "):
			if oid := strings.TrimPrefix(line, "# branch.oid "); oid != "(initial)" {
				s.Commit = oid
			}
		case strings.HasPrefix(line, "# branch.head "):
			if head := strings.TrimPrefix(line, "# branch.head "); head != "(detached)" {
				s.Branch = head
			}
		case strings.HasPrefix(line, "# branch.upstream "):
			s.HasUpstream = true
		case strings.HasPrefix(line, "# branch.ab "):
			fmt.Sscanf(strings.TrimPrefix(line, "# branch.ab "), "+%d -%d", &s.Ahead, &s.Behind)
		case strings.HasPrefix(line, "u "):
			s.Conflicts++
			s.Changes++
		case line != "" && !strings.HasPrefix(line, "#"):
			s.Changes++
		}
	}
	s.State = r.state()
	if s.Changes > 0 {
		list, err := r.Changes()
		if err != nil {
			return Status{}, err
		}
		for _, c := range list {
			s.Added += c.Added
			s.Deleted += c.Deleted
		}
	}
	return s, nil
}

// state names the operation the repo is in the middle of, from the files git keeps while one is under way.
func (r Repo) state() string {
	dir, err := r.gitDir()
	if err != nil {
		return ""
	}
	for _, s := range []struct{ file, name string }{
		{"rebase-merge", "rebasing"},
		{"rebase-apply", "rebasing"},
		{"MERGE_HEAD", "merging"},
		{"CHERRY_PICK_HEAD", "cherry-picking"},
		{"REVERT_HEAD", "reverting"},
		{"BISECT_LOG", "bisecting"},
	} {
		if _, err := os.Stat(filepath.Join(dir, s.file)); err == nil {
			return s.name
		}
	}
	return ""
}

// gitDir is the repo's .git folder. In a worktree or a submodule .git is a file that says where the folder is.
func (r Repo) gitDir() (string, error) {
	dot := filepath.Join(r.Path, ".git")
	info, err := os.Stat(dot)
	if err != nil || info.IsDir() {
		return dot, err
	}
	raw, err := os.ReadFile(dot)
	if err != nil {
		return "", err
	}
	dir, ok := strings.CutPrefix(strings.TrimSpace(string(raw)), "gitdir: ")
	if !ok {
		return "", errors.New("unreadable .git file")
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(r.Path, dir)
	}
	return dir, nil
}

// CommitTime is when HEAD was committed, or the zero time before the first commit.
func (r Repo) CommitTime() (time.Time, error) {
	out, err := r.read("log", "-1", "--format=%ct")
	out = strings.TrimSpace(out)
	if err != nil || out == "" {
		// A repo without commits has nothing to log, which is not worth reporting.
		if _, headErr := r.read("rev-parse", "--verify", "--quiet", "HEAD"); headErr != nil {
			return time.Time{}, nil
		}
		return time.Time{}, err
	}
	sec, err := strconv.ParseInt(out, 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(sec, 0), nil
}
