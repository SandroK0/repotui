package git

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Change is one file that differs from HEAD. Code is M, A, D, R, U (merge conflict) or ? (untracked); OldPath is set
// for renames. Added and Deleted count lines; Binary is set when git can't count them. Staged and Unstaged say where
// its edits are, for a change in the working folder: a file can have both.
type Change struct {
	Path             string
	OldPath          string
	Code             string
	Added, Deleted   int
	Binary           bool
	Staged, Unstaged bool
}

// FileDiff is one file's change: git's unified diff of it, and the whole file on either side. Before and After are empty
// where there is no file, or where it is too large to be worth reading in full.
type FileDiff struct {
	OldPath, Path string
	Patch         []string
	Before, After string
}

// maxContent is the largest file read in full for a FileDiff.
const maxContent = 512 << 10

// Changes lists every file that differs from HEAD, staged or not, including each untracked file.
func (r Repo) Changes() ([]Change, error) {
	out, err := r.read("status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	var list []Change
	fields := strings.Split(out, "\x00")
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if len(f) < 4 {
			continue
		}
		x, y, path := f[0], f[1], f[3:]
		c := Change{Path: path, Staged: x != ' ' && x != '?', Unstaged: y != ' ' && y != '?'}
		switch {
		case x == '?':
			c.Code = "?"
		case x == 'U' || y == 'U' || (x == 'A' && y == 'A') || (x == 'D' && y == 'D'):
			c.Code = "U"
			c.Staged, c.Unstaged = false, true
		case x == 'R' || y == 'R':
			c.Code = "R"
			if i+1 < len(fields) {
				i++
				c.OldPath = fields[i]
			}
		case x == 'A':
			c.Code = "A"
		case x == 'D' || y == 'D':
			c.Code = "D"
		default:
			c.Code = "M"
		}
		list = append(list, c)
	}
	if err := r.countLines(list); err != nil {
		return nil, err
	}
	return list, nil
}

// lineStat is one file's line counts from git diff --numstat.
type lineStat struct {
	added, deleted int
	binary         bool
}

// countLines fills in each change's added and deleted line counts, matching what Diff shows for it.
func (r Repo) countLines(list []Change) error {
	stats, err := r.numstat(r.diffBase())
	if err != nil {
		return err
	}
	for i := range list {
		c := &list[i]
		if c.Code == "?" {
			lines, binary, err := r.untrackedLines(c.Path)
			if err != nil {
				return err
			}
			c.Added, c.Binary = len(lines), binary
			continue
		}
		// A rename git didn't pair up shows as its old path deleted and its new path added.
		for _, p := range []string{c.OldPath, c.Path} {
			if s, ok := stats[p]; ok && p != "" {
				c.Added += s.added
				c.Deleted += s.deleted
				c.Binary = c.Binary || s.binary
			}
		}
	}
	return nil
}

// numstat returns line counts for every file that differs between two commits, or between one and the working folder,
// keyed by its current path.
func (r Repo) numstat(revs ...string) (map[string]lineStat, error) {
	out, err := r.read(append([]string{"diff", "--numstat", "-z", "--no-ext-diff", "-M"}, revs...)...)
	if err != nil {
		return nil, err
	}
	stats := map[string]lineStat{}
	fields := strings.Split(out, "\x00")
	for i := 0; i < len(fields); i++ {
		parts := strings.SplitN(fields[i], "\t", 3)
		if len(parts) != 3 {
			continue
		}
		path := parts[2]
		// A rename leaves the path empty and puts the old and new paths in the next two fields.
		if path == "" && i+2 < len(fields) {
			path = fields[i+2]
			i += 2
		}
		var s lineStat
		if parts[0] == "-" {
			s.binary = true
		} else {
			fmt.Sscanf(parts[0], "%d", &s.added)
			fmt.Sscanf(parts[1], "%d", &s.deleted)
		}
		stats[path] = s
	}
	return stats, nil
}

// untrackedLines reads an untracked file's lines, or reports it as binary.
func (r Repo) untrackedLines(path string) (lines []string, binary bool, err error) {
	raw, err := os.ReadFile(filepath.Join(r.Path, path))
	if err != nil {
		return nil, false, err
	}
	if strings.ContainsRune(string(raw), 0) {
		return nil, true, nil
	}
	text := strings.TrimSuffix(string(raw), "\n")
	if text == "" {
		return nil, false, nil
	}
	return strings.Split(text, "\n"), false, nil
}

// diffBase is HEAD, or the empty tree when the repo has no commits yet.
func (r Repo) diffBase() string {
	if _, err := r.read("rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		return emptyTree
	}
	return "HEAD"
}

// Diff is one uncommitted change, covering staged and unstaged edits together.
func (r Repo) Diff(c Change) (FileDiff, error) {
	patch, err := r.patch(c)
	if err != nil {
		return FileDiff{}, err
	}
	d := FileDiff{OldPath: c.oldPath(), Path: c.Path, Patch: patch}
	if c.existedBefore() {
		d.Before = r.fileAt(r.diffBase(), d.OldPath)
	}
	if c.Code != "D" {
		full := filepath.Join(r.Path, c.Path)
		if info, err := os.Stat(full); err == nil && info.Mode().IsRegular() && info.Size() <= maxContent {
			if text, err := os.ReadFile(full); err == nil {
				d.After = string(text)
			}
		}
	}
	return d, nil
}

// fileAt is a file's content in a commit, or empty if it isn't there.
func (r Repo) fileAt(rev, path string) string {
	text, err := r.gitRaw("show", rev+":"+path)
	if err != nil || len(text) > maxContent {
		return ""
	}
	return text
}

// oldPath is where the file was before the change.
func (c Change) oldPath() string {
	if c.OldPath != "" {
		return c.OldPath
	}
	return c.Path
}

func (c Change) existedBefore() bool {
	return c.Code != "?" && c.Code != "A"
}

// patch is the unified diff of one change against HEAD, covering staged and unstaged edits together.
// An untracked file is shown as entirely added.
func (r Repo) patch(c Change) ([]string, error) {
	if c.Code == "?" {
		lines, binary, err := r.untrackedLines(c.Path)
		switch {
		case err != nil:
			return nil, err
		case binary:
			return []string{"Binary file " + c.Path + " is untracked"}, nil
		case len(lines) == 0:
			return []string{"Empty file " + c.Path + " is untracked"}, nil
		}
		out := []string{fmt.Sprintf("@@ -0,0 +1,%d @@", len(lines))}
		for _, l := range lines {
			out = append(out, "+"+l)
		}
		return out, nil
	}

	args := []string{"diff", "--no-color", "--no-ext-diff", "-M", r.diffBase(), "--"}
	if c.OldPath != "" {
		args = append(args, c.OldPath)
	}
	out, err := r.gitRaw(append(args, c.Path)...)
	if err != nil {
		return nil, err
	}
	out = strings.TrimRight(out, "\n")
	if out == "" {
		return []string{"No differences"}, nil
	}
	return strings.Split(out, "\n"), nil
}

// paths is every path a change touches: both sides of a rename.
func (c Change) paths() []string {
	if c.OldPath != "" {
		return []string{c.OldPath, c.Path}
	}
	return []string{c.Path}
}

// Stage adds all of a change's edits to the next commit.
func (r Repo) Stage(c Change) error {
	_, err := r.git(append([]string{"add", "--all", "--"}, c.paths()...)...)
	return err
}

// Unstage takes a change out of the next commit and leaves its edits in the folder.
func (r Repo) Unstage(c Change) error {
	if r.diffBase() == emptyTree {
		_, err := r.git(append([]string{"rm", "--cached", "--quiet", "-r", "--"}, c.paths()...)...)
		return err
	}
	_, err := r.git(append([]string{"reset", "--quiet", "HEAD", "--"}, c.paths()...)...)
	return err
}

// Commit commits what is staged, with a one-line message.
func (r Repo) Commit(message string) error {
	_, err := r.git("commit", "--quiet", "-m", message)
	return err
}
