package git

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SandroK0/repotui/internal/git/gittest"
)

var (
	run        = gittest.Run
	commit     = gittest.Commit
	isolateGit = gittest.Isolate
)

func setup(t *testing.T) (upstream string, repo Repo) {
	t.Helper()
	upstream, clone := gittest.Clone(t)
	return upstream, Repo{Name: "clone", Path: clone}
}

func status(t *testing.T, r Repo) Status {
	t.Helper()
	s, err := r.Status()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStatusOfFreshClone(t *testing.T) {
	_, repo := setup(t)

	s := status(t, repo)

	head := run(t, repo.Path, "rev-parse", "HEAD")
	if s != (Status{Branch: "main", Commit: head, HasUpstream: true}) {
		t.Fatalf("got %+v", s)
	}
}

func TestStatusOfDetachedHead(t *testing.T) {
	_, repo := setup(t)
	run(t, repo.Path, "checkout", "-q", "--detach")

	s := status(t, repo)

	if !s.Detached() || s.Branch != "" || s.Commit == "" {
		t.Fatalf("got %+v", s)
	}
}

func TestStatusOfRepoWithoutCommits(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "main")
	repo := Repo{Name: "empty", Path: dir}

	s := status(t, repo)
	at, err := repo.CommitTime()

	if s.Branch != "main" || s.Commit != "" || s.Detached() || err != nil || !at.IsZero() {
		t.Fatalf("status %+v, commit time %v, %v", s, at, err)
	}
}

func TestStatusOfMergeWithConflicts(t *testing.T) {
	_, repo := setup(t)
	run(t, repo.Path, "checkout", "-q", "-b", "side")
	os.WriteFile(filepath.Join(repo.Path, "readme"), []byte("side"), 0o644)
	run(t, repo.Path, "commit", "-q", "-am", "side")
	run(t, repo.Path, "checkout", "-q", "main")
	os.WriteFile(filepath.Join(repo.Path, "readme"), []byte("main"), 0o644)
	run(t, repo.Path, "commit", "-q", "-am", "main")
	cmd := exec.Command("git", "merge", "side")
	cmd.Dir = repo.Path
	cmd.Run() // fails on the conflict, as intended

	s := status(t, repo)
	list, err := repo.Changes()

	if s.State != "merging" || s.Conflicts != 1 || s.Changes != 1 || err != nil || len(list) != 1 || list[0].Code != "U" {
		t.Fatalf("status %+v, changes %+v, %v", s, list, err)
	}
}

func TestCommitTimeIsHeads(t *testing.T) {
	_, repo := setup(t)
	want := run(t, repo.Path, "log", "-1", "--format=%ct")

	at, err := repo.CommitTime()

	if err != nil || fmt.Sprint(at.Unix()) != want {
		t.Fatalf("got %v, %v; want %s", at.Unix(), err, want)
	}
}

func TestStageUnstageAndCommit(t *testing.T) {
	_, repo := setup(t)
	os.WriteFile(filepath.Join(repo.Path, "readme"), []byte("edited"), 0o644)
	os.WriteFile(filepath.Join(repo.Path, "new"), []byte("new"), 0o644)
	changes := func() map[string]Change {
		t.Helper()
		list, err := repo.Changes()
		if err != nil {
			t.Fatal(err)
		}
		byPath := map[string]Change{}
		for _, c := range list {
			byPath[c.Path] = c
		}
		return byPath
	}

	for _, c := range changes() {
		if err := repo.Stage(c); err != nil {
			t.Fatal(err)
		}
	}
	got := changes()
	if !got["readme"].Staged || got["readme"].Unstaged || got["new"].Code != "A" || !got["new"].Staged {
		t.Fatalf("after staging: %+v", got)
	}

	if err := repo.Unstage(got["new"]); err != nil {
		t.Fatal(err)
	}
	if got := changes(); got["new"].Code != "?" || got["new"].Staged {
		t.Fatalf("after unstaging new: %+v", got)
	}

	if err := repo.Commit("edit readme"); err != nil {
		t.Fatal(err)
	}
	got = changes()
	if _, left := got["readme"]; left || len(got) != 1 || run(t, repo.Path, "log", "-1", "--format=%s") != "edit readme" {
		t.Fatalf("after commit: %+v", got)
	}
}

func TestUnstageBeforeFirstCommit(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(dir, "a"), []byte("a"), 0o644)
	run(t, dir, "add", "a")
	repo := Repo{Name: "empty", Path: dir}

	if err := repo.Unstage(Change{Path: "a", Code: "A"}); err != nil {
		t.Fatal(err)
	}
	if list, err := repo.Changes(); err != nil || len(list) != 1 || list[0].Code != "?" {
		t.Fatalf("got %+v, %v", list, err)
	}
}

func TestStatusCountsChangedAndUntrackedFiles(t *testing.T) {
	_, repo := setup(t)
	os.WriteFile(filepath.Join(repo.Path, "readme"), []byte("edited"), 0o644)
	os.WriteFile(filepath.Join(repo.Path, "new"), []byte("new"), 0o644)

	s := status(t, repo)
	if s.Changes != 2 || s.Added != 2 || s.Deleted != 1 {
		t.Fatalf("got %+v, want 2 changes, +2 -1", s)
	}
}

func TestStatusReportsAheadAndBehind(t *testing.T) {
	upstream, repo := setup(t)
	commit(t, upstream, "theirs")
	run(t, upstream, "push", "-q")
	commit(t, repo.Path, "mine")
	if err := repo.Fetch(); err != nil {
		t.Fatal(err)
	}

	s := status(t, repo)

	if s.Ahead != 1 || s.Behind != 1 {
		t.Fatalf("ahead %d behind %d, want 1 and 1", s.Ahead, s.Behind)
	}
}

func TestStatusOfBranchWithoutUpstream(t *testing.T) {
	_, repo := setup(t)
	if err := repo.CreateBranch("local-only"); err != nil {
		t.Fatal(err)
	}

	s := status(t, repo)

	if s.Branch != "local-only" || s.HasUpstream {
		t.Fatalf("got %+v", s)
	}
}

func TestBranchesListsLocalThenRemoteOnlyWithoutDuplicates(t *testing.T) {
	upstream, repo := setup(t)
	run(t, upstream, "checkout", "-q", "-b", "feature")
	commit(t, upstream, "feature")
	run(t, upstream, "push", "-q", "origin", "feature")
	repo.Fetch()
	repo.CreateBranch("mine")

	branches, err := repo.Branches()
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]bool{"main": false, "mine": false, "feature": true}
	if len(branches) != len(want) {
		t.Fatalf("got %+v", branches)
	}
	for i, b := range branches {
		remote, ok := want[b.Name]
		if !ok || remote != b.Remote {
			t.Fatalf("unexpected %+v in %+v", b, branches)
		}
		if b.Remote && i < 2 {
			t.Fatalf("remote branch listed before local ones: %+v", branches)
		}
	}
}

func TestCheckoutOfRemoteOnlyBranchTracksIt(t *testing.T) {
	upstream, repo := setup(t)
	run(t, upstream, "checkout", "-q", "-b", "feature")
	run(t, upstream, "push", "-q", "origin", "feature")
	repo.Fetch()

	if err := repo.Checkout("feature"); err != nil {
		t.Fatal(err)
	}

	if s := status(t, repo); s.Branch != "feature" || !s.HasUpstream {
		t.Fatalf("got %+v", s)
	}
}

func TestCheckoutOfUnknownBranchReturnsGitsMessage(t *testing.T) {
	_, repo := setup(t)

	err := repo.Checkout("nope")

	if err == nil || !strings.Contains(err.Error(), "'nope' did not match") || strings.Contains(err.Error(), "\n") {
		t.Fatalf("err = %v", err)
	}
}

func TestCheckoutDefaultUsesOriginsDefaultBranch(t *testing.T) {
	_, repo := setup(t)
	repo.CreateBranch("elsewhere")

	name, err := repo.CheckoutDefault()

	if err != nil || name != "main" || status(t, repo).Branch != "main" {
		t.Fatalf("name %q err %v", name, err)
	}
}

func TestCheckoutDefaultFallsBackToLocalMaster(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "master")
	commit(t, dir, "readme")
	run(t, dir, "checkout", "-q", "-b", "elsewhere")
	repo := Repo{Name: "solo", Path: dir}

	name, err := repo.CheckoutDefault()

	if err != nil || name != "master" || status(t, repo).Branch != "master" {
		t.Fatalf("name %q err %v", name, err)
	}
}

func TestStashIncludesUntrackedFiles(t *testing.T) {
	_, repo := setup(t)
	os.WriteFile(filepath.Join(repo.Path, "readme"), []byte("edited"), 0o644)
	os.WriteFile(filepath.Join(repo.Path, "new"), []byte("new"), 0o644)

	if err := repo.Stash(); err != nil {
		t.Fatal(err)
	}

	if got := status(t, repo).Changes; got != 0 {
		t.Fatalf("Changes = %d after stash", got)
	}
	if list := run(t, repo.Path, "stash", "list"); !strings.Contains(list, "repotui ") {
		t.Fatalf("stash list = %q", list)
	}
}

func TestPullFastForwards(t *testing.T) {
	upstream, repo := setup(t)
	commit(t, upstream, "theirs")
	run(t, upstream, "push", "-q")

	if err := repo.Pull(); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(repo.Path, "theirs")); err != nil {
		t.Fatal("pulled file missing")
	}
	if s := status(t, repo); s.Behind != 0 {
		t.Fatalf("still behind: %+v", s)
	}
}

func TestChangesListsEachKindOfChange(t *testing.T) {
	_, repo := setup(t)
	commit(t, repo.Path, "gone")
	commit(t, repo.Path, "old")
	os.WriteFile(filepath.Join(repo.Path, "readme"), []byte("edited"), 0o644)
	os.Remove(filepath.Join(repo.Path, "gone"))
	run(t, repo.Path, "mv", "old", "renamed")
	os.WriteFile(filepath.Join(repo.Path, "staged"), []byte("s"), 0o644)
	run(t, repo.Path, "add", "staged")
	os.MkdirAll(filepath.Join(repo.Path, "dir"), 0o755)
	os.WriteFile(filepath.Join(repo.Path, "dir", "untracked"), []byte("u"), 0o644)

	got, err := repo.Changes()
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]Change{
		"readme":        {Path: "readme", Code: "M", Added: 1, Deleted: 1, Unstaged: true},
		"gone":          {Path: "gone", Code: "D", Deleted: 1, Unstaged: true},
		"renamed":       {Path: "renamed", OldPath: "old", Code: "R", Staged: true},
		"staged":        {Path: "staged", Code: "A", Added: 1, Staged: true},
		"dir/untracked": {Path: "dir/untracked", Code: "?", Added: 1},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for _, c := range got {
		if want[c.Path] != c {
			t.Errorf("got %+v, want %+v", c, want[c.Path])
		}
	}
}

func TestChangesCountLinesAcrossStagedAndUnstagedEdits(t *testing.T) {
	_, repo := setup(t)
	os.WriteFile(filepath.Join(repo.Path, "readme"), []byte("one\ntwo\n"), 0o644)
	run(t, repo.Path, "add", "readme")
	os.WriteFile(filepath.Join(repo.Path, "readme"), []byte("one\ntwo\nthree\n"), 0o644)
	os.WriteFile(filepath.Join(repo.Path, "new"), []byte("a\nb\nc\n"), 0o644)
	os.WriteFile(filepath.Join(repo.Path, "blob"), []byte{0, 1, 2}, 0o644)

	got, err := repo.Changes()
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]Change{
		"readme": {Path: "readme", Code: "M", Added: 3, Deleted: 1, Staged: true, Unstaged: true},
		"new":    {Path: "new", Code: "?", Added: 3},
		"blob":   {Path: "blob", Code: "?", Binary: true},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for _, c := range got {
		if want[c.Path] != c {
			t.Errorf("got %+v, want %+v", c, want[c.Path])
		}
	}
}

func TestChangesOfCleanRepoIsEmpty(t *testing.T) {
	_, repo := setup(t)

	got, err := repo.Changes()

	if err != nil || len(got) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestDiffCombinesStagedAndUnstagedEdits(t *testing.T) {
	_, repo := setup(t)
	os.WriteFile(filepath.Join(repo.Path, "readme"), []byte("one\n"), 0o644)
	run(t, repo.Path, "add", "readme")
	os.WriteFile(filepath.Join(repo.Path, "readme"), []byte("one\ntwo\n"), 0o644)

	d, err := repo.Diff(Change{Path: "readme", Code: "M"})
	if err != nil {
		t.Fatal(err)
	}

	text := strings.Join(d.Patch, "\n")
	for _, want := range []string{"-readme", "+one", "+two", "@@"} {
		if !strings.Contains(text, want) {
			t.Errorf("diff missing %q:\n%s", want, text)
		}
	}
}

func TestDiffShowsUntrackedFileAsAdded(t *testing.T) {
	_, repo := setup(t)
	os.WriteFile(filepath.Join(repo.Path, "new"), []byte("a\nb\n"), 0o644)

	d, err := repo.Diff(Change{Path: "new", Code: "?"})

	if err != nil || strings.Join(d.Patch, "\n") != "@@ -0,0 +1,2 @@\n+a\n+b" {
		t.Fatalf("got %q, %v", d.Patch, err)
	}
}

func TestDiffWorksBeforeTheFirstCommit(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	os.WriteFile(filepath.Join(dir, "a"), []byte("hello\n"), 0o644)
	run(t, dir, "add", "a")
	repo := Repo{Name: "fresh", Path: dir}

	d, err := repo.Diff(Change{Path: "a", Code: "A"})

	if err != nil || !strings.Contains(strings.Join(d.Patch, "\n"), "+hello") {
		t.Fatalf("got %q, %v", d.Patch, err)
	}
}
func TestStatusOfMissingFolder(t *testing.T) {
	_, err := Repo{Path: filepath.Join(t.TempDir(), "gone")}.Status()

	if err == nil || err.Error() != "folder not found" {
		t.Fatalf("err = %v", err)
	}
}

func TestStatusOfFolderInsideAnotherRepoIsNotARepo(t *testing.T) {
	_, repo := setup(t)
	inner := filepath.Join(repo.Path, "plain")
	os.Mkdir(inner, 0o755)

	_, err := Repo{Path: inner}.Status()

	if err == nil || err.Error() != "not a git repo" {
		t.Fatalf("err = %v", err)
	}
}

func TestDiffHasTheWholeFileOnBothSides(t *testing.T) {
	_, repo := setup(t)
	os.WriteFile(filepath.Join(repo.Path, "readme"), []byte("edited\n"), 0o644)
	os.WriteFile(filepath.Join(repo.Path, "new"), []byte("hello\n"), 0o644)

	for _, c := range []struct {
		change        Change
		before, after string
	}{
		{Change{Path: "readme", Code: "M"}, "readme", "edited\n"},
		{Change{Path: "new", Code: "?"}, "", "hello\n"},
	} {
		d, err := repo.Diff(c.change)
		if err != nil || d.Before != c.before || d.After != c.after {
			t.Errorf("%s: got %q and %q, %v", c.change.Path, d.Before, d.After, err)
		}
	}
}
