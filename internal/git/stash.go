package git

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Stash saves every uncommitted change, untracked files included, and leaves the folder clean.
func (r Repo) Stash() error {
	_, err := r.git("stash", "push", "--include-untracked", "-m", "repotui "+time.Now().Format("2006-01-02 15:04"))
	return err
}

// Stash is one saved entry. It is identified by its commit, since stash@{n} shifts whenever another is added or removed.
type Stash struct {
	repo Repo
	sha  string
	Text string // git's description, such as "On main: half-done idea"
	Age  string
}

// Stashes lists a repo's stashes, newest first.
func (r Repo) Stashes() ([]Stash, error) {
	out, err := r.git("stash", "list", "--format=%H%x09%cr%x09%gs")
	if err != nil || out == "" {
		return nil, err
	}
	var list []Stash
	for _, l := range strings.Split(out, "\n") {
		if f := strings.SplitN(l, "\t", 3); len(f) == 3 {
			list = append(list, Stash{repo: r, sha: f[0], Age: f[1], Text: f[2]})
		}
	}
	return list, nil
}

// commits is the two commits whose difference is one stashed file. Untracked files live in a commit of their own.
func (s Stash) commits(c Change) (from, to string) {
	if c.Code == "?" {
		return emptyTree, s.sha + "^3"
	}
	return s.sha + "^1", s.sha
}

// Changes lists the files in a stash.
func (s Stash) Changes() ([]Change, error) {
	out, err := s.repo.gitRaw("diff", "--name-status", "-z", "--no-ext-diff", "-M", s.sha+"^1", s.sha)
	if err != nil {
		return nil, err
	}
	stats, err := s.repo.numstat(s.sha+"^1", s.sha)
	if err != nil {
		return nil, err
	}
	add := func(list []Change, c Change, stats map[string]lineStat) []Change {
		st := stats[c.Path]
		c.Added, c.Deleted, c.Binary = st.added, st.deleted, st.binary
		return append(list, c)
	}

	var list []Change
	fields := strings.Split(out, "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		c := Change{Code: "M", Path: fields[i+1]}
		switch fields[i][0] {
		case 'A', 'D':
			c.Code = fields[i][:1]
		case 'R':
			if i+2 >= len(fields) {
				return nil, errors.New("could not read the stash's files")
			}
			c = Change{Code: "R", OldPath: fields[i+1], Path: fields[i+2]}
			i++
		}
		list = add(list, c, stats)
	}

	if _, err := s.repo.git("rev-parse", "--verify", "--quiet", s.sha+"^3"); err != nil {
		return list, nil
	}
	if out, err = s.repo.gitRaw("diff", "--name-only", "-z", "--no-ext-diff", emptyTree, s.sha+"^3"); err != nil {
		return nil, err
	}
	if stats, err = s.repo.numstat(emptyTree, s.sha+"^3"); err != nil {
		return nil, err
	}
	for _, p := range strings.Split(strings.TrimSuffix(out, "\x00"), "\x00") {
		if p != "" {
			list = add(list, Change{Code: "?", Path: p}, stats)
		}
	}
	return list, nil
}

// patch is one stashed file's change as a patch that git apply understands, whatever the user's git config says.
func (s Stash) patch(c Change) (string, error) {
	from, to := s.commits(c)
	args := []string{"--literal-pathspecs", "diff", "--no-color", "--no-ext-diff", "--no-textconv", "--binary", "--full-index",
		"--src-prefix=a/", "--dst-prefix=b/", "-M", from, to, "--"}
	if c.OldPath != "" {
		args = append(args, c.OldPath)
	}
	return s.repo.gitRaw(append(args, c.Path)...)
}

// Diff is one change in the stash.
func (s Stash) Diff(c Change) (FileDiff, error) {
	d := FileDiff{OldPath: c.oldPath(), Path: c.Path}
	if c.Binary {
		d.Patch = []string{"Binary file"}
		return d, nil
	}
	patch, err := s.patch(c)
	if err != nil {
		return FileDiff{}, err
	}
	d.Patch = strings.Split(strings.TrimRight(patch, "\n"), "\n")
	from, to := s.commits(c)
	if c.existedBefore() {
		d.Before = s.repo.fileAt(from, d.OldPath)
	}
	if c.Code != "D" {
		d.After = s.repo.fileAt(to, c.Path)
	}
	return d, nil
}

// Apply brings back everything in a stash and keeps the stash.
func (s Stash) Apply() error {
	return stashError(s.repo.gitRaw("stash", "apply", s.sha))
}

// Pop brings back everything in a stash and then removes it. git keeps the stash if that didn't go cleanly.
func (s Stash) Pop() error {
	list, err := s.repo.Stashes()
	if err != nil {
		return err
	}
	for i, other := range list {
		if other.sha == s.sha {
			return stashError(s.repo.gitRaw("stash", "pop", fmt.Sprintf("stash@{%d}", i)))
		}
	}
	return errors.New("that stash no longer exists")
}

// ApplyFile brings back one file from a stash, on top of whatever is in the folder now.
func (s Stash) ApplyFile(c Change) error {
	patch, err := s.patch(c)
	if err != nil {
		return err
	}
	out, err := s.repo.gitInput(patch, "apply", "--whitespace=nowarn", "-")
	if err != nil && c.Code != "?" {
		// The lines around the change have moved on since it was stashed: let git merge the two.
		out, err = s.repo.gitInput(patch, "apply", "--whitespace=nowarn", "--3way", "-")
	}
	return stashError(out, err)
}

// stashError turns git's output into one line that says what to do.
func stashError(out string, err error) error {
	has := func(s string) bool { return strings.Contains(out, s) }
	switch {
	case err == nil:
		return nil
	case has("CONFLICT") || has("with conflicts"):
		return errors.New("applied with conflicts, resolve them in the files")
	case has("already exists"):
		return errors.New("new files you already have were left as they are")
	case has("would be overwritten") || has("does not match index") || has("patch does not apply"):
		return errors.New("clashes with your current changes, commit or stash them first")
	}
	return err
}
