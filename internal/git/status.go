package git

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Status is a repo's state at a glance.
type Status struct {
	Branch        string
	Ahead, Behind int
	HasUpstream   bool
	Changes       int
	// Added and Deleted total the changed lines across every changed file.
	Added, Deleted int
}

func (r Repo) Status() (Status, error) {
	// Without these checks a path inside another repo would silently report that repo's status.
	if _, err := os.Stat(r.Path); err != nil {
		return Status{}, errors.New("folder not found")
	}
	if _, err := os.Stat(filepath.Join(r.Path, ".git")); err != nil {
		return Status{}, errors.New("not a git repo")
	}
	out, err := r.git("status", "--porcelain=v2", "--branch")
	if err != nil {
		return Status{}, err
	}
	var s Status
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "# branch.head "):
			s.Branch = strings.TrimPrefix(line, "# branch.head ")
		case strings.HasPrefix(line, "# branch.upstream "):
			s.HasUpstream = true
		case strings.HasPrefix(line, "# branch.ab "):
			fmt.Sscanf(strings.TrimPrefix(line, "# branch.ab "), "+%d -%d", &s.Ahead, &s.Behind)
		case line != "" && !strings.HasPrefix(line, "#"):
			s.Changes++
		}
	}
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
