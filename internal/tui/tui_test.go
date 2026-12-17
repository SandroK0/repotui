package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	return drive(m, m.(model).refresh()).(model)
}

func TestDiffKeyOnCleanRepoOnlyLogs(t *testing.T) {
	_, repo := setup(t)

	m := press(newTestModel(t, repo), "d").(model)

	if m.mode != modeList || len(m.log) != 1 || m.log[0].text != "no changes" {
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
		for _, keys := range [][]string{nil, {"s"}, {"t"}, {"j"}, {"enter"}, {"esc", "s"}} {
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

	m = drive(m, m.(model).refresh())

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
