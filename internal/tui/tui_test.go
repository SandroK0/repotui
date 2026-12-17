package tui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SandroK0/repotui/internal/diff"
	"github.com/SandroK0/repotui/internal/git"
	"github.com/SandroK0/repotui/internal/git/gittest"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	run = gittest.Run
)

func setup(t *testing.T) (upstream string, repo git.Repo) {
	t.Helper()
	upstream, clone := gittest.Clone(t)
	return upstream, git.Repo{Name: "clone", Path: clone}
}

// drive feeds a command's messages back into the model until nothing is left to run.
func drive(m tea.Model, cmd tea.Cmd) tea.Model {
	if cmd == nil {
		return m
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			m = drive(m, c)
		}
		return m
	}
	m, next := m.Update(msg)
	return drive(m, next)
}

func press(m tea.Model, keys ...string) tea.Model {
	for _, k := range keys {
		var msg tea.KeyMsg
		switch k {
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		var cmd tea.Cmd
		m, cmd = m.Update(msg)
		m = drive(m, cmd)
	}
	return m
}

func newTestModel(t *testing.T, repos ...git.Repo) model {
	t.Helper()
	var m tea.Model = newModel(t.TempDir(), repos)
	m, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	mm := m.(model)
	cmd := mm.refresh()
	return drive(mm, cmd).(model)
}

func TestDiffKeyOnCleanRepoOnlyLogs(t *testing.T) {
	_, repo := setup(t)

	m := press(newTestModel(t, repo), "d").(model)

	if m.mode != modeList || len(m.log) != 1 || !strings.HasPrefix(m.log[0].text, "no changes") {
		t.Fatalf("mode %v, log %+v", m.mode, m.log)
	}
}

func TestDiffSidebarSwitchesFilesAndFocus(t *testing.T) {
	_, repo := setup(t)
	os.WriteFile(filepath.Join(repo.Path, "readme"), []byte("edited\n"), 0o644)
	os.Mkdir(filepath.Join(repo.Path, "src"), 0o755)
	os.WriteFile(filepath.Join(repo.Path, "src", "new.go"), []byte("package hello\n"), 0o644)
	var m tea.Model = newTestModel(t, repo)

	m = press(m, "d")
	view := m.View()
	for _, want := range []string{"2 files", "readme", "src/", "new.go", "+edited"} {
		if !strings.Contains(view, want) {
			t.Errorf("after d: missing %q\n%s", want, view)
		}
	}

	m = press(m, "j")
	if got := m.(model); got.review.selected != 1 || !strings.Contains(m.View(), "+package hello") {
		t.Fatalf("after j: cursor %d\n%s", got.review.selected, m.View())
	}
	m = press(m, "enter", "k")
	if got := m.(model); !got.review.inDiff || got.review.selected != 1 {
		t.Fatalf("k should scroll once the diff has focus: inDiff %v, cursor %d", got.review.inDiff, got.review.selected)
	}
	m = press(m, "p")
	if got := m.(model); got.review.selected != 0 || !strings.Contains(m.View(), "+edited") {
		t.Fatalf("after p: cursor %d\n%s", got.review.selected, m.View())
	}

	m = press(m, "esc")
	if got := m.(model); got.mode != modeDiff || got.review.inDiff {
		t.Fatalf("after esc: mode %v, inDiff %v", got.mode, got.review.inDiff)
	}
	m = press(m, "esc")
	if m.(model).mode != modeList {
		t.Fatalf("after second esc: mode %v", m.(model).mode)
	}
}

func TestDiffViewFillsTheScreenExactly(t *testing.T) {
	_, repo := setup(t)
	os.WriteFile(filepath.Join(repo.Path, "readme"), []byte("one\r\n\t"+strings.Repeat("日本 ", 100)+"\x1b[31m\n"), 0o644)
	for i := range 40 {
		dir := filepath.Join(repo.Path, fmt.Sprintf("some/quite/long/folder/name/number%d", i))
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "a-file-with-a-long-name-日本語.go"), []byte("package x\n"), 0o644)
	}
	m := press(newTestModel(t, repo), "d")
	for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 101, Height: 30}, {Width: 200, Height: 50}} {
		m, _ = m.Update(size)
		for _, keys := range [][]string{nil, {"s"}, {"t"}, {"j"}, {"enter"}, {"c"}, {"a", "c", "x"}, {"esc", "s"}, {"?"}, {"x"}} {
			m = press(m, keys...)
			lines := strings.Split(m.View(), "\n")
			if len(lines) != size.Height {
				t.Errorf("%v %v: %d lines", size, keys, len(lines))
			}
			for i, l := range lines[1:] {
				if w := lipgloss.Width(l); w > size.Width {
					t.Errorf("%v %v: line %d is %d wide: %q", size, keys, i+1, w, l)
				}
			}
		}
	}
}

func TestMouseInDiffView(t *testing.T) {
	_, repo := setup(t)
	os.Mkdir(filepath.Join(repo.Path, "src"), 0o755)
	for i := range 60 {
		os.WriteFile(filepath.Join(repo.Path, "src", fmt.Sprintf("file%02d", i)), []byte(strings.Repeat("x\n", 100)), 0o644)
	}
	m := press(newTestModel(t, repo), "d")
	mouse := func(x, y int, b tea.MouseButton) model {
		t.Helper()
		next, cmd := m.Update(tea.MouseMsg{X: x, Y: y, Button: b, Action: tea.MouseActionPress})
		m = drive(next, cmd)
		return m.(model)
	}
	// clickOn clicks the sidebar line showing a file, found in what is really on screen.
	clickOn := func(name string) model {
		t.Helper()
		for y, l := range strings.Split(m.View(), "\n") {
			if x := strings.Index(l, name); x >= 0 && y > 2 {
				return mouse(8, y, tea.MouseButtonLeft)
			}
		}
		t.Fatalf("%s is not on screen:\n%s", name, m.View())
		return model{}
	}

	if got := clickOn("file05"); got.review.files[got.review.selected].Path != "src/file05" || got.review.shown.Path != "src/file05" {
		t.Fatalf("clicked file05, got %q showing %q", got.review.files[got.review.selected].Path, got.review.shown.Path)
	}
	if got := mouse(8, 3, tea.MouseButtonLeft); got.review.selected != 5 {
		t.Fatalf("clicking a folder heading moved to %d", got.review.selected)
	}
	if got := mouse(60, 10, tea.MouseButtonLeft); !got.review.inDiff {
		t.Fatal("clicking the diff should focus it")
	}
	if got := mouse(60, 10, tea.MouseButtonWheelDown); got.review.top != 3 || got.review.listTop != 0 {
		t.Fatalf("wheel over the diff: diff %d, files %d", got.review.top, got.review.listTop)
	}
	for range 30 {
		mouse(8, 10, tea.MouseButtonWheelDown)
	}
	if got := m.(model); got.review.top != 3 || got.review.selected != 5 {
		t.Fatalf("wheel over the files: diff %d, file %d", got.review.top, got.review.selected)
	}
	before := m.(model).review.listTop
	if got := clickOn("file58"); got.review.files[got.review.selected].Path != "src/file58" || got.review.inDiff || got.review.listTop != before {
		t.Fatalf("clicked file58 after scrolling, got %q, inDiff %v, scroll %d from %d", got.review.files[got.review.selected].Path, got.review.inDiff, got.review.listTop, before)
	}
	if got := press(m, "k", "k").(model); got.review.selected != 56 {
		t.Fatalf("keys after a click: file %d", got.review.selected)
	}
}

func TestDiffShowsLineCountsInFileListAndTitle(t *testing.T) {
	_, repo := setup(t)
	os.WriteFile(filepath.Join(repo.Path, "readme"), []byte("one\ntwo\n"), 0o644)
	os.WriteFile(filepath.Join(repo.Path, "new"), []byte("a\nb\nc\n"), 0o644)
	var m tea.Model = newTestModel(t, repo)

	m = press(m, "d")
	view := m.View()
	for _, want := range []string{"+5 -1", "+2 -1", "+3"} {
		if !strings.Contains(view, want) {
			t.Errorf("file list missing %q:\n%s", want, view)
		}
	}

	m = press(m, "j")
	if got := m.(model); got.review.diff.Added != 2 || got.review.diff.Deleted != 1 || !strings.Contains(m.View(), "+2 -1") {
		t.Fatalf("diff counts +%d -%d\n%s", got.review.diff.Added, got.review.diff.Deleted, m.View())
	}
}

func TestRefreshKeepsDiffScrollPosition(t *testing.T) {
	_, repo := setup(t)
	var lines []string
	for i := range 100 {
		lines = append(lines, strings.Repeat("x", i%7+1))
	}
	os.WriteFile(filepath.Join(repo.Path, "long"), []byte(strings.Join(lines, "\n")), 0o644)
	m := press(newTestModel(t, repo), "d", "enter", "j", "j", "j")

	mm := m.(model)
	cmd := mm.refresh()
	m = drive(mm, cmd)

	if got := m.(model); got.mode != modeDiff || got.review.top != 3 {
		t.Fatalf("mode %v, scroll %d", got.mode, got.review.top)
	}
}

func TestLateDiffIsIgnoredAfterLeaving(t *testing.T) {
	_, repo := setup(t)
	os.WriteFile(filepath.Join(repo.Path, "new"), []byte("hello\n"), 0o644)
	m := press(newTestModel(t, repo), "d").(model)
	cmd := m.review.loadSelected()
	m = press(m, "esc").(model)

	got, _ := m.Update(cmd())

	if got.(model).mode != modeList {
		t.Fatalf("mode %v", got.(model).mode)
	}
}

func TestSplitToggleKeepsPlaceAndShowsBothSides(t *testing.T) {
	_, repo := setup(t)
	var lines []string
	for i := range 60 {
		lines = append(lines, fmt.Sprintf("line %d", i+1))
	}
	run(t, repo.Path, "rm", "-q", "readme")
	os.WriteFile(filepath.Join(repo.Path, "long"), []byte(strings.Join(lines, "\n")+"\n"), 0o644)
	run(t, repo.Path, "add", "long")
	run(t, repo.Path, "commit", "-q", "-m", "long")
	for i := range lines {
		lines[i] = fmt.Sprintf("changed %d", i+1)
	}
	os.WriteFile(filepath.Join(repo.Path, "long"), []byte(strings.Join(lines, "\n")+"\n"), 0o644)
	m := press(newTestModel(t, repo), "d", "enter")

	view := m.View()
	if m.(model).review.layout != diff.SideBySide || !strings.Contains(view, "line 1 ") || !strings.Contains(view, "changed 1 ") || !strings.Contains(view, "│") {
		t.Fatalf("split view:\n%s", view)
	}

	m = press(m, "j", "j", "s")
	if got := m.(model); got.review.layout != diff.Unified || got.review.top != 2 {
		t.Fatalf("back to unified: split %v, scroll %d", got.review.layout, got.review.top)
	}
}
func TestSidebarResizes(t *testing.T) {
	_, repo := setup(t)
	os.WriteFile(filepath.Join(repo.Path, "readme"), []byte("edited\n"), 0o644)
	m := press(newTestModel(t, repo), "d")
	width := func() int { return m.(model).review.sidebarWidth() }
	start := width()

	if m = press(m, ">", ">"); width() != start+8 {
		t.Fatalf("after >>: %d, started at %d", width(), start)
	}
	for range 50 {
		m = press(m, "<")
	}
	if width() != minSidebar {
		t.Fatalf("narrowest: %d", width())
	}

	mouse := func(x int, action tea.MouseAction) {
		next, cmd := m.Update(tea.MouseMsg{X: x, Y: 10, Button: tea.MouseButtonLeft, Action: action})
		m = drive(next, cmd)
	}
	mouse(minSidebar-1, tea.MouseActionPress)
	mouse(49, tea.MouseActionMotion)
	mouse(49, tea.MouseActionRelease)
	mouse(70, tea.MouseActionMotion)
	if width() != 50 || m.(model).review.dragging {
		t.Fatalf("after dragging to column 49: %d, dragging %v", width(), m.(model).review.dragging)
	}
	for _, l := range strings.Split(m.View(), "\n") {
		if lipgloss.Width(l) > 100 {
			t.Fatalf("line is %d wide: %q", lipgloss.Width(l), l)
		}
	}
	if !strings.Contains(strings.Split(m.View(), "\n")[2], "1 file") {
		t.Fatalf("view:\n%s", m.View())
	}

	m = press(m, "esc", "d")
	if width() != 50 {
		t.Fatalf("width not kept when reopening: %d", width())
	}
	if m = press(m, "="); width() != start {
		t.Fatalf("after =: %d", width())
	}
}

func TestLateBranchListIsIgnoredAfterMovingOn(t *testing.T) {
	_, repo := setup(t)
	m := newTestModel(t, repo)
	cmd := loadBranches(0, repo)
	m = press(m, "/").(model)

	got, _ := m.Update(cmd())

	if got.(model).mode != modeSearch {
		t.Fatalf("mode %v", got.(model).mode)
	}
}

func TestStashKeys(t *testing.T) {
	_, r := setup(t)
	write := func(name, text string) { os.WriteFile(filepath.Join(r.Path, name), []byte(text), 0o644) }
	write("code.go", "package a\n\nvar x = 1\n")
	run(t, r.Path, "add", ".")
	run(t, r.Path, "commit", "-q", "-m", "code")
	write("code.go", "package a\n\nvar x = 2\n")
	write("new file", "hello\n")
	if err := r.Stash(); err != nil {
		t.Fatal(err)
	}
	changed := func() bool {
		b, _ := os.ReadFile(filepath.Join(r.Path, "code.go"))
		return string(b) == "package a\n\nvar x = 2\n"
	}
	m := press(newTestModel(t, r), "z")
	if m.(model).mode != modeStashes || !strings.Contains(m.View(), "repotui") {
		t.Fatalf("after z:\n%s", m.View())
	}
	m = press(m, "enter")
	got := m.(model)
	if got.mode != modeDiff || !strings.Contains(m.View(), "Stash · 2 files") {
		t.Fatalf("after enter: mode %v\n%s", got.mode, m.View())
	}
	for got.review.files[got.review.selected].Path != "code.go" {
		m = press(m, "j")
		got = m.(model)
	}
	if !strings.Contains(m.View(), "+var x = 2") {
		t.Fatalf("stashed diff:\n%s", m.View())
	}
	m = press(m, "a")
	if m.(model).mode != modeDiff || !strings.Contains(m.View(), "apply code.go") || !changed() {
		t.Fatalf("after a:\n%s", m.View())
	}
	if h := strings.Count(m.View(), "\n") + 1; h != 30 {
		t.Errorf("view is %d lines tall", h)
	}
	m = press(m, "esc")
	if got := m.(model); got.mode != modeStashes {
		t.Fatalf("after esc: mode %v", got.mode)
	}
	run(t, r.Path, "checkout", "-q", ".")
	m = press(m, "p")
	if list, _ := r.Stashes(); m.(model).mode != modeList || len(list) != 0 || !strings.Contains(m.View(), "pop stash") {
		t.Fatalf("after p: %d stashes\n%s", len(list), m.View())
	}
	if m = press(m, "z"); m.(model).mode != modeList || !strings.Contains(m.View(), "no stashes") {
		t.Fatalf("z with no stashes:\n%s", m.View())
	}
}

func TestNewFeaturesInTheRepoList(t *testing.T) {
	gittest.Isolate(t)
	dir := t.TempDir()
	repoAt := func(name, date string) git.Repo {
		path := filepath.Join(dir, name)
		run(t, dir, "init", "-q", "-b", "main", path)
		os.WriteFile(filepath.Join(path, "f"), []byte(name), 0o644)
		run(t, path, "add", "f")
		cmd := exec.Command("git", "commit", "-q", "-m", name)
		cmd.Dir = path
		cmd.Env = append(os.Environ(), "GIT_COMMITTER_DATE="+date)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return git.Repo{Name: name, Path: path}
	}
	old, recent := repoAt("aaa-old", "2020-01-01T00:00:00"), repoAt("zzz-recent", time.Now().Add(-2*time.Hour).Format(time.RFC3339))
	m := newTestModel(t, old, recent)

	order := func() string {
		view := m.View()
		return fmt.Sprint(strings.Index(view, "aaa-old") < strings.Index(view, "zzz-recent"))
	}
	if !strings.Contains(m.View(), "COMMITTED") || !strings.Contains(m.View(), "2h ago") || order() != "true" {
		t.Fatalf("by name:\n%s", m.View())
	}
	m = press(m, "o").(model)
	if order() != "false" {
		t.Fatalf("by last commit:\n%s", m.View())
	}
	// The cursor follows the order on screen: down from the top goes to the older repo.
	m.cursor = 1
	if m = press(m, "j").(model); m.cursor != 0 {
		t.Fatalf("cursor %d after j from the newest", m.cursor)
	}

	var copied string
	clipboard = func(s string) error { copied = s; return nil }
	t.Cleanup(func() { clipboard = nil })
	if m = press(m, "y").(model); copied != "main" || !strings.Contains(m.log[len(m.log)-1].text, "copied branch main") {
		t.Fatalf("copied %q, log %+v", copied, m.log)
	}

	run(t, old.Path, "checkout", "-q", "--detach")
	mm := m
	cmd := mm.refresh()
	m = drive(mm, cmd).(model)
	if !strings.Contains(m.View(), "detached at") {
		t.Fatalf("detached HEAD not shown:\n%s", m.View())
	}

	if m = press(m, "?").(model); !m.help || !strings.Contains(m.View(), "SELECTED REPO") {
		t.Fatalf("help not shown:\n%s", m.View())
	}
	if m = press(m, "j").(model); m.help || m.cursor != 0 {
		t.Fatalf("a key should only close the help: help %v, cursor %d", m.help, m.cursor)
	}
}

func TestActionResultIsSpelledOutThenShrinks(t *testing.T) {
	_, repo := setup(t)
	m := press(newTestModel(t, repo), "f").(model)

	if !strings.Contains(m.View(), "✓ fetch") {
		t.Fatalf("no result on the row:\n%s", m.View())
	}
	m.repos[0].doneAt = time.Now().Add(-time.Minute)
	if strings.Contains(m.View(), "✓ fetch") || !strings.Contains(m.View(), "✓") {
		t.Fatalf("result should have shrunk:\n%s", m.View())
	}
}

func TestStageAndCommitFromTheDiff(t *testing.T) {
	_, repo := setup(t)
	os.WriteFile(filepath.Join(repo.Path, "readme"), []byte("edited\n"), 0o644)
	os.WriteFile(filepath.Join(repo.Path, "new"), []byte("new\n"), 0o644)
	m := press(newTestModel(t, repo), "d").(model)

	if m = press(m, "c").(model); m.review.committing || !strings.Contains(m.View(), "nothing staged") {
		t.Fatalf("commit with nothing staged:\n%s", m.View())
	}
	m = press(m, "a").(model)
	if !m.review.files[0].Staged || !strings.Contains(m.View(), "●") {
		t.Fatalf("not staged: %+v\n%s", m.review.files, m.View())
	}
	m = press(m, "a", "a").(model)
	if !m.review.files[0].Staged {
		t.Fatalf("a twice should stage again: %+v", m.review.files)
	}

	m = press(m, "c", "f", "i", "x").(model)
	if !strings.Contains(m.View(), "Commit 1 staged file › fix") {
		t.Fatalf("no prompt:\n%s", m.View())
	}
	m = press(m, "enter").(model)
	if got := run(t, repo.Path, "log", "-1", "--format=%s"); got != "fix" {
		t.Fatalf("last commit %q", got)
	}
	if m.mode != modeDiff || len(m.review.files) != 1 || m.review.files[0].Path != "readme" {
		t.Fatalf("mode %v, files %+v", m.mode, m.review.files)
	}
}

func TestPrefsAreKept(t *testing.T) {
	_, repo := setup(t)
	other := git.Repo{Name: "other", Path: repo.Path}
	m := newTestModel(t, repo, other)
	m.review.theme, m.review.layout, m.review.sideW, m.recent, m.cursor = 1, diff.Unified, 30, true, 1
	path := filepath.Join(t.TempDir(), "repotui", "state.json")

	if err := m.prefs(prefs{}).save(path); err != nil {
		t.Fatal(err)
	}
	got, themed := newModel(m.root, []git.Repo{repo, other}).withPrefs(loadPrefs(path))

	if !themed || got.review.theme != 1 || got.review.layout != diff.Unified || got.review.sideW != 30 || !got.recent || got.cursor != 1 {
		t.Fatalf("got theme %d, layout %v, sidebar %d, recent %v, cursor %d", got.review.theme, got.review.layout, got.review.sideW, got.recent, got.cursor)
	}
	if _, themed := newModel(m.root, nil).withPrefs(loadPrefs(filepath.Join(t.TempDir(), "none"))); themed {
		t.Fatal("no saved prefs should leave the theme to the terminal")
	}
}

func TestEditorCommands(t *testing.T) {
	// With no editor set, the first of nvim, vim and vi on the PATH is used.
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")
	for _, e := range []string{"", "vim", "nvim"} {
		if e != "" {
			os.WriteFile(filepath.Join(bin, e), []byte("#!/bin/sh\n"), 0o755)
		}
		want := e
		if want == "" {
			want = "vi"
		}
		if got := editorCommand("/r/f", 12).Args[0]; filepath.Base(got) != want {
			t.Errorf("with %q installed: %q, want %q", e, got, want)
		}
	}

	for editor, want := range map[string]string{
		"nvim":    "nvim +12 /r/f",
		"code -w": "code -w --goto /r/f:12",
		"zed":     "zed /r/f:12",
	} {
		t.Setenv("VISUAL", "")
		t.Setenv("EDITOR", editor)
		if got := strings.Join(editorCommand("/r/f", 12).Args, " "); got != want {
			t.Errorf("EDITOR=%q: %q, want %q", editor, got, want)
		}
	}
}

func TestEmptyFolderExplainsWhatToDo(t *testing.T) {
	m := newTestModel(t)
	if view := m.View(); !strings.Contains(view, "No git repos in") || !strings.Contains(view, ".repotui.conf") {
		t.Fatalf("view:\n%s", view)
	}
}

// watch is one tick of the timer while the diff view is open.
func watch(m tea.Model) tea.Model {
	mm := m.(model)
	var cmd tea.Cmd
	mm.review, cmd = mm.review.watch()
	return drive(mm, cmd)
}

func TestOpenDiffKeepsUpWithEditsElsewhere(t *testing.T) {
	_, repo := setup(t)
	var lines []string
	for i := range 80 {
		lines = append(lines, fmt.Sprintf("line %d", i+1))
	}
	write := func() {
		os.WriteFile(filepath.Join(repo.Path, "long"), []byte(strings.Join(lines, "\n")+"\n"), 0o644)
	}
	write()
	m := press(newTestModel(t, repo), "d", "enter", "j", "j", "j", "j", "j")
	before := m.(model).review

	// Nothing changed: the diff on screen is kept as it is, not rebuilt.
	m = watch(m)
	if got := m.(model).review; got.top != 5 || got.print != before.print || got.watching {
		t.Fatalf("idle tick: top %d, rebuilt %v, watching %v", got.top, got.print != before.print, got.watching)
	}

	lines[0] = "changed by someone else"
	write()
	os.WriteFile(filepath.Join(repo.Path, "another"), []byte("new\n"), 0o644)
	m = watch(m)
	got := m.(model).review
	if got.top != 5 || got.print == before.print || got.file().Path != "long" || len(got.files) != 2 {
		t.Fatalf("after an edit: top %d, rebuilt %v, file %q, %d files", got.top, got.print != before.print, got.file().Path, len(got.files))
	}
	if !strings.Contains(press(m, "g").View(), "changed by someone else") {
		t.Fatalf("edit not shown:\n%s", press(m, "g").View())
	}
}

func TestWatchLeavesStashesAndCommitMessagesAlone(t *testing.T) {
	_, repo := setup(t)
	os.WriteFile(filepath.Join(repo.Path, "readme"), []byte("edited\n"), 0o644)
	m := press(newTestModel(t, repo), "d").(model)

	m.review.committing = true
	if _, cmd := m.review.watch(); cmd != nil {
		t.Error("refreshed while a commit message was being typed")
	}
	m.review.committing = false
	v, cmd := m.review.watch()
	if cmd == nil || !v.watching {
		t.Fatal("no refresh of the working folder")
	}
	if _, again := v.watch(); again != nil {
		t.Error("started a second refresh while one was under way")
	}

	if err := repo.Stash(); err != nil {
		t.Fatal(err)
	}
	m = press(newTestModel(t, repo), "z", "enter").(model)
	if _, cmd := m.review.watch(); m.mode != modeDiff || cmd != nil {
		t.Errorf("stash: mode %v, refreshed %v", m.mode, cmd != nil)
	}
}

func TestSplitBetweenVersionsMoves(t *testing.T) {
	_, repo := setup(t)
	os.WriteFile(filepath.Join(repo.Path, "readme"), []byte("edited\n"), 0o644)
	m := press(newTestModel(t, repo), "d")
	split := func() int { return m.(model).review.split }

	if m = press(m, "}", "}"); split() != 60 {
		t.Fatalf("after }}: %d", split())
	}
	for range 30 {
		m = press(m, "{")
	}
	if split() != diff.MinSplit {
		t.Fatalf("narrowest: %d", split())
	}

	// Drag the rule from where it is to the middle of the diff.
	v := m.(model).review
	rule := v.diffLeft() + diff.SplitColumn(v.split, v.diffWidth())
	middle := v.diffLeft() + (v.diffWidth()-1)/2
	mouse := func(x int, action tea.MouseAction) {
		next, cmd := m.Update(tea.MouseMsg{X: x, Y: 5, Button: tea.MouseButtonLeft, Action: action})
		m = drive(next, cmd)
	}
	mouse(rule, tea.MouseActionPress)
	mouse(middle, tea.MouseActionMotion)
	mouse(middle, tea.MouseActionRelease)
	mouse(middle+20, tea.MouseActionMotion)
	if split() < 48 || split() > 52 || m.(model).review.splitting {
		t.Fatalf("after dragging to the middle: %d, dragging %v", split(), m.(model).review.splitting)
	}
	for _, l := range strings.Split(m.View(), "\n") {
		if lipgloss.Width(l) > 100 {
			t.Fatalf("line is %d wide: %q", lipgloss.Width(l), l)
		}
	}

	if m = press(m, "esc", "d"); split() < 48 || split() > 52 {
		t.Fatalf("split not kept when reopening: %d", split())
	}
	if m = press(m, "="); split() != 0 {
		t.Fatalf("after =: %d", split())
	}
	// It only applies side by side.
	if m = press(m, "s", "}"); split() != 0 {
		t.Fatalf("moved in the unified layout: %d", split())
	}
}
