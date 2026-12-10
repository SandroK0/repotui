package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func read(t *testing.T, r Repo, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.Path, name))
	if err != nil {
		return "<missing>"
	}
	return string(b)
}

func write(t *testing.T, r Repo, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(r.Path, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// setupStash stashes an edit, a deletion, a rename and an untracked file.
func setupStash(t *testing.T) (Repo, Stash) {
	t.Helper()
	_, r := setup(t)
	write(t, r, "code.go", "package a\n\nvar x = 1\n")
	write(t, r, "[id].vue", "page\n")
	write(t, r, "i.vue", "other\n")
	write(t, r, "gone", "bye\n")
	write(t, r, "old-name", "one\ntwo\nthree\nfour\n")
	run(t, r.Path, "add", ".")
	run(t, r.Path, "commit", "-q", "-m", "files")

	write(t, r, "code.go", "package a\n\nvar x = 2\n")
	write(t, r, "[id].vue", "page edited\n")
	write(t, r, "i.vue", "other edited\n")
	run(t, r.Path, "rm", "-q", "gone")
	run(t, r.Path, "mv", "old-name", "new-name")
	write(t, r, "untracked file", "hello\n")
	if err := r.Stash(); err != nil {
		t.Fatal(err)
	}
	list, err := r.Stashes()
	if err != nil || len(list) != 1 || !strings.Contains(list[0].Text, "repotui") {
		t.Fatalf("stashes %+v err %v", list, err)
	}
	return r, list[0]
}

func stashed(t *testing.T, s Stash, path string) Change {
	t.Helper()
	list, err := s.Changes()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range list {
		if c.Path == path {
			return c
		}
	}
	t.Fatalf("%s not in %+v", path, list)
	return Change{}
}

func TestStashChangesListsEveryKindOfFile(t *testing.T) {
	_, s := setupStash(t)
	for path, code := range map[string]string{"code.go": "M", "gone": "D", "new-name": "R", "untracked file": "?"} {
		c := stashed(t, s, path)
		if c.Code != code {
			t.Errorf("%s: code %q", path, c.Code)
		}
		if _, err := s.Diff(c); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
	if c := stashed(t, s, "code.go"); c.Added != 1 || c.Deleted != 1 {
		t.Errorf("counts %+v", c)
	}
}

func TestApplyStashFileBringsBackOnlyThatFile(t *testing.T) {
	r, s := setupStash(t)
	// Config that changes the shape of a diff must not break the patch.
	run(t, r.Path, "config", "diff.noprefix", "true")
	run(t, r.Path, "config", "color.ui", "always")
	for _, path := range []string{"[id].vue", "untracked file", "gone", "new-name"} {
		if err := s.ApplyFile(stashed(t, s, path)); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
	for name, want := range map[string]string{
		"[id].vue": "page edited\n", "i.vue": "other\n", "code.go": "package a\n\nvar x = 1\n",
		"untracked file": "hello\n", "gone": "<missing>", "old-name": "<missing>", "new-name": "one\ntwo\nthree\nfour\n",
	} {
		if got := read(t, r, name); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
	if list, _ := r.Stashes(); len(list) != 1 {
		t.Errorf("stash should be kept, have %d", len(list))
	}
}

func TestApplyStashFileNeverOverwritesLocalEdits(t *testing.T) {
	r, s := setupStash(t)
	write(t, r, "code.go", "mine\n")
	write(t, r, "untracked file", "mine\n")
	for _, path := range []string{"code.go", "untracked file"} {
		if err := s.ApplyFile(stashed(t, s, path)); err == nil {
			t.Errorf("%s: expected an error", path)
		}
		if got := read(t, r, path); got != "mine\n" {
			t.Errorf("%s was changed to %q", path, got)
		}
	}
}

func TestApplyStashFileReportsConflicts(t *testing.T) {
	r, s := setupStash(t)
	write(t, r, "code.go", "package a\n\nvar x = 3\n")
	run(t, r.Path, "commit", "-qam", "newer")

	err := s.ApplyFile(stashed(t, s, "code.go"))

	if err == nil || !strings.Contains(err.Error(), "conflicts") || !strings.Contains(read(t, r, "code.go"), "<<<<<<<") {
		t.Fatalf("err %v\n%s", err, read(t, r, "code.go"))
	}
}

func TestPopStashRemovesTheRightOne(t *testing.T) {
	r, s := setupStash(t)
	write(t, r, "readme", "newer\n")
	if err := r.Stash(); err != nil {
		t.Fatal(err)
	}
	if err := s.Pop(); err != nil {
		t.Fatal(err)
	}
	list, _ := r.Stashes()
	if len(list) != 1 || list[0].sha == s.sha || read(t, r, "code.go") != "package a\n\nvar x = 2\n" {
		t.Fatalf("left %+v", list)
	}
	if err := s.Pop(); err == nil {
		t.Fatal("popping a stash that is gone should fail")
	}
}

func TestPopStashKeepsItOnConflict(t *testing.T) {
	r, s := setupStash(t)
	write(t, r, "code.go", "package a\n\nvar x = 3\n")
	run(t, r.Path, "commit", "-qam", "newer")

	err := s.Pop()

	if list, _ := r.Stashes(); err == nil || !strings.Contains(err.Error(), "conflicts") || len(list) != 1 {
		t.Fatalf("err %v, %d stashes", err, len(list))
	}
}
