package tui

import (
	"crypto/sha256"
	"fmt"
	"path"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/SandroK0/repotui/internal/diff"
	"github.com/SandroK0/repotui/internal/git"
)

// changeSource is where the changes being looked at come from: a repo's working folder, or one of its stashes.
// Sources are compared with ==.
type changeSource interface {
	Changes() ([]git.Change, error)
	Diff(git.Change) (git.FileDiff, error)
}

var (
	_ changeSource = git.Repo{}
	_ changeSource = git.Stash{}
)

// review is the diff view: the changed files in a sidebar, and the selected one's diff beside it.
type review struct {
	width, height int // of the whole screen
	idx           int // the repo's row in the list
	name          string
	source        changeSource

	files    []git.Change
	selected int
	listTop  int  // first sidebar row on screen
	inDiff   bool // keys scroll the diff rather than move through the files

	shown git.Change // the file in diff; lags behind selected while the next one loads
	diff  diff.Diff
	print string // fingerprint of what diff was built from, to skip rebuilding it when nothing changed

	watching bool // a refresh of the working folder is under way
	top      int  // first diff line on screen

	notice    string // result of the last thing done here, until the next key
	noticeErr bool

	committing bool   // the commit message is being typed
	message    string // of the commit

	dragging  bool // the sidebar's edge is being dragged
	splitting bool // the rule between the old and new versions is being dragged

	// Choices that last until the app is closed.
	layout diff.Layout
	theme  int
	sideW  int // sidebar width the user picked; 0 until they resize it
	split  int // the old version's share of a side-by-side diff in percent; 0 for half
}

// changesMsg is a source's list of changes. from is the screen that asked for it.
type changesMsg struct {
	idx    int
	from   mode
	source changeSource
	list   []git.Change
	err    error
}

// diffMsg is a file's diff. raw is set when it came plain, to be highlighted next. unchanged means it is the same
// as the one on screen, and diff is empty.
type diffMsg struct {
	source    changeSource
	change    git.Change
	diff      diff.Diff
	raw       *git.FileDiff
	print     string
	unchanged bool
}

func loadChanges(idx int, source changeSource, from mode) tea.Cmd {
	return func() tea.Msg {
		list, err := source.Changes()
		return changesMsg{idx: idx, from: from, source: source, list: list, err: err}
	}
}

// loadDiff reads a file's diff. When it matches the fingerprint of the one on screen, it says so rather than building
// it again, which is what makes refreshing an open diff every few seconds cheap.
func loadDiff(source changeSource, c git.Change, onScreen string) tea.Cmd {
	return func() tea.Msg {
		d, err := source.Diff(c)
		if err != nil {
			return diffMsg{source: source, change: c, diff: diff.Message("Could not read the diff: " + err.Error())}
		}
		print := fingerprint(d)
		switch {
		case print == onScreen:
			return diffMsg{source: source, change: c, print: print, unchanged: true}
		case diff.Slow(d):
			return diffMsg{source: source, change: c, diff: diff.Plain(d), raw: &d, print: print}
		}
		return diffMsg{source: source, change: c, diff: diff.New(d), print: print}
	}
}

func highlightDiff(source changeSource, c git.Change, d git.FileDiff, print string) tea.Cmd {
	return func() tea.Msg {
		return diffMsg{source: source, change: c, diff: diff.New(d), print: print}
	}
}

// fingerprint sums up everything a diff is drawn from.
func fingerprint(d git.FileDiff) string {
	h := sha256.New()
	for _, s := range append([]string{d.OldPath, d.Path, d.Before, d.After}, d.Patch...) {
		fmt.Fprintf(h, "%d:%s", len(s), s)
	}
	return string(h.Sum(nil))
}

// watch reads the working folder again, so an open diff keeps up with edits made outside repotui. It does nothing
// for a stash, which doesn't change, while a refresh is still under way, or while a commit message is being typed.
func (v review) watch() (review, tea.Cmd) {
	r, ok := v.source.(git.Repo)
	if !ok || v.watching || v.committing {
		return v, nil
	}
	v.watching = true
	return v, loadChanges(v.idx, r, modeDiff)
}

// open starts over on another source. files must not be empty.
func (v review) open(idx int, name string, source changeSource, files []git.Change) (review, tea.Cmd) {
	return review{
		width: v.width, height: v.height, layout: v.layout, theme: v.theme, sideW: v.sideW, split: v.split,
		idx: idx, name: name, source: source,
	}.setFiles(files)
}

// setFiles replaces the list of files, staying on the selected one if it is still there. files must not be empty.
func (v review) setFiles(files []git.Change) (review, tea.Cmd) {
	current := ""
	if len(v.files) > 0 {
		current = v.file().Path
	}
	sortChanges(files)
	v.files = files
	v.selected = min(v.selected, len(files)-1)
	for i, c := range files {
		if c.Path == current {
			v.selected = i
		}
	}
	v = v.revealSelected()
	return v, v.loadSelected()
}

// sortChanges orders files by folder then name, the way the sidebar groups them.
func sortChanges(list []git.Change) {
	sort.SliceStable(list, func(i, j int) bool {
		di, ni := path.Split(list[i].Path)
		dj, nj := path.Split(list[j].Path)
		if di != dj {
			return di < dj
		}
		return ni < nj
	})
}

func (v review) file() git.Change {
	return v.files[v.selected]
}

// stash is the stash being looked at, if the source is one.
func (v review) stash() (git.Stash, bool) {
	s, ok := v.source.(git.Stash)
	return s, ok
}

func (v review) loadSelected() tea.Cmd {
	onScreen := ""
	if v.shown.Path == v.file().Path {
		onScreen = v.print
	}
	return loadDiff(v.source, v.file(), onScreen)
}

func (v review) selectFile(i int) (review, tea.Cmd) {
	i = max(0, min(i, len(v.files)-1))
	if i == v.selected {
		return v, nil
	}
	v.selected = i
	v = v.revealSelected()
	return v, v.loadSelected()
}

// show displays a loaded diff, keeping the scroll position when it is a reload of the file on screen. A big file
// comes plain first, and is highlighted after.
func (v review) show(msg diffMsg) (review, tea.Cmd) {
	// Ignore a late reply for a file the user has already moved off.
	if msg.source != v.source || msg.change.Path != v.file().Path {
		return v, nil
	}
	if msg.unchanged && msg.change.Path == v.shown.Path {
		v.shown = msg.change
		return v, nil
	}
	if msg.change.Path != v.shown.Path {
		v.top = 0
	}
	v.shown, v.diff, v.print = msg.change, msg.diff, msg.print
	var cmd tea.Cmd
	if msg.raw != nil {
		cmd = highlightDiff(msg.source, msg.change, *msg.raw, msg.print)
	}
	return v.clampScroll(), cmd
}

// staged counts the files with staged edits.
func (v review) staged() int {
	n := 0
	for _, c := range v.files {
		if c.Staged {
			n++
		}
	}
	return n
}

func (v review) resize(w, h int) review {
	v.width, v.height = w, h
	return v.revealSelected().clampScroll()
}

// notify shows the outcome of an action above the key help.
func (v review) notify(text string, failed bool) review {
	v.notice, v.noticeErr = text, failed
	return v.clampScroll()
}

func (v review) diffLen() int {
	return v.diff.Len(v.layout)
}

func (v review) clampScroll() review {
	v.top = max(0, min(v.top, v.diffLen()-v.diffHeight()))
	return v
}

// diffHeight is how many diff lines fit on screen besides the header, the pane's title and borders, and the key help.
func (v review) diffHeight() int {
	return max(3, v.height-1-3-lipgloss.Height(v.help()))
}

func (v review) help() string {
	w := v.width
	if v.committing {
		n := v.staged()
		what := fmt.Sprintf("Commit %d staged files", n)
		if n == 1 {
			what = "Commit 1 staged file"
		}
		prompt := accentStyle.Render(what+" › ") + truncate(diff.Printable(v.message), w-lipgloss.Width(what)-8) + accentStyle.Render("█")
		return " " + prompt + "\n" + helpLine(w, "enter", "commit", "esc", "cancel")
	}
	keys := []string{"↑↓/jk", "switch file", "enter", "scroll diff"}
	if v.inDiff {
		keys = []string{"↑↓/jk", "scroll", "n/p", "next/prev file", "space/b", "page"}
	}
	if _, ok := v.stash(); ok {
		keys = append(keys, "a", "apply file", "A", "apply all")
	} else {
		keys = append(keys, "a", "stage", "c", "commit")
	}
	keys = append(keys, "e", "edit", "s", "layout")
	if v.layout == diff.SideBySide {
		keys = append(keys, "{/}", "split")
	}
	keys = append(keys, "?", "all keys")
	if v.inDiff {
		keys = append(keys, "esc", "files")
	} else {
		keys = append(keys, "esc", "back")
	}
	help := helpLine(w, keys...)
	if v.notice != "" {
		style := okStyle
		if v.noticeErr {
			style = errStyle
		}
		help = lipgloss.PlaceHorizontal(w, lipgloss.Center, style.Render(truncate(diff.Printable(v.notice), w-2))) + "\n" + help
	}
	return help
}

// handleKey reports done when the user wants to leave the view.
func (v review) handleKey(key string) (_ review, _ tea.Cmd, done bool) {
	page := v.diffHeight()
	switch key {
	case "n", "]":
		v, cmd := v.selectFile(v.selected + 1)
		return v, cmd, false
	case "p", "[":
		v, cmd := v.selectFile(v.selected - 1)
		return v, cmd, false
	case "r":
		return v, loadChanges(v.idx, v.source, modeDiff), false
	case "<", ">":
		step := sidebarStep
		if key == "<" {
			step = -step
		}
		v.sideW = v.sidebarWidth() + step
		v.sideW = v.sidebarWidth()
	case "{", "}":
		if v.layout != diff.SideBySide {
			break
		}
		if v.split == 0 {
			v.split = 50
		}
		if key == "{" {
			v.split = max(diff.MinSplit, v.split-splitStep)
		} else {
			v.split = min(diff.MaxSplit, v.split+splitStep)
		}
	case "=":
		v.sideW, v.split = 0, 0
	case "t":
		v.theme = (v.theme + 1) % len(diff.Themes)
	case "tab":
		v.inDiff = !v.inDiff
	case " ", "pgdown", "ctrl+f":
		v.top += page
	case "b", "pgup", "ctrl+b":
		v.top -= page
	case "ctrl+d":
		v.top += page / 2
	case "ctrl+u":
		v.top -= page / 2
	case "g", "home":
		v.top = 0
	case "G", "end":
		v.top = v.diffLen()
	case "s":
		v = v.toggleLayout()
	case "up", "k":
		if !v.inDiff {
			v, cmd := v.selectFile(v.selected - 1)
			return v, cmd, false
		}
		v.top--
	case "down", "j":
		if !v.inDiff {
			v, cmd := v.selectFile(v.selected + 1)
			return v, cmd, false
		}
		v.top++
	case "enter", "right", "l":
		v.inDiff = true
	case "esc", "q", "left", "h":
		switch {
		case v.inDiff:
			v.inDiff = false
		case key == "esc" || key == "q":
			return v, nil, true
		}
	}
	return v.clampScroll(), nil, false
}

// wheelStep is how many lines one notch of the mouse wheel scrolls.
const wheelStep = 3

// handleMouse opens a clicked file, focuses a clicked pane, and scrolls whichever pane the pointer is over.
func (v review) handleMouse(msg tea.MouseMsg) (review, tea.Cmd) {
	sideW := v.sidebarWidth()
	switch msg.Action {
	case tea.MouseActionMotion:
		if v.dragging {
			// The edge follows the pointer: the sidebar's right border sits in the column under it.
			v.sideW = msg.X + 1
			v.sideW = v.sidebarWidth()
		}
		if v.splitting {
			// So does the rule between the versions.
			w := v.diffWidth()
			v.split = max(diff.MinSplit, min(diff.MaxSplit, (msg.X-v.diffLeft())*100/max(1, w-1)))
		}
		return v, nil
	case tea.MouseActionRelease:
		v.dragging, v.splitting = false, false
		return v, nil
	}
	overFiles := msg.X < sideW
	// The header, the pane's border and its title come before the first row.
	row := msg.Y - 3
	onRow := row >= 0 && row < v.diffHeight()

	switch msg.Button {
	case tea.MouseButtonLeft:
		// The two borders where the panes meet are the sidebar's edge, to drag.
		if (msg.X == sideW-1 || msg.X == sideW) && msg.Y > 0 && msg.Y < 3+v.diffHeight() {
			v.dragging = true
			return v, nil
		}
		if v.layout == diff.SideBySide && onRow && row > 0 {
			if rule := v.diffLeft() + diff.SplitColumn(v.split, v.diffWidth()); msg.X >= rule-1 && msg.X <= rule+1 {
				v.splitting = true
				return v, nil
			}
		}
		if !overFiles {
			v.inDiff = v.inDiff || (msg.Y > 0 && msg.Y < 3+v.diffHeight())
			break
		}
		rows := sidebarRows(v.files)
		if i := v.sidebarTop() + row; onRow && i < len(rows) && rows[i] >= 0 {
			v.inDiff = false
			return v.selectFile(rows[i])
		}
	case tea.MouseButtonWheelUp, tea.MouseButtonWheelDown:
		step := wheelStep
		if msg.Button == tea.MouseButtonWheelUp {
			step = -step
		}
		if overFiles {
			v.listTop = v.sidebarTop() + step
			v.listTop = v.sidebarTop()
		} else {
			v.top += step
		}
	}
	return v.clampScroll(), nil
}

// toggleLayout switches layouts, keeping the same part of the file on screen.
func (v review) toggleLayout() review {
	to := diff.SideBySide
	if v.layout == diff.SideBySide {
		to = diff.Unified
	}
	v.top = v.diff.Convert(v.top, v.layout, to)
	v.layout = to
	return v
}

// panes is the whole diff view: the changed files on the left and the selected file's diff on the right.
func (v review) panes() string {
	rows := v.diffHeight() + 1
	sideW := v.sidebarWidth()
	files, code := boxStyle, boxStyle.Padding(0)
	if v.inDiff {
		code = code.BorderForeground(accent)
	} else {
		files = files.BorderForeground(accent)
	}
	diffW := v.diffWidth()
	return lipgloss.JoinHorizontal(lipgloss.Top,
		files.Width(sideW-2).Render(strings.Join(v.sidebar(sideW-4, rows), "\n")),
		code.Width(diffW).Render(strings.Join(v.diffPane(diffW, rows), "\n")))
}

// Limits on the sidebar's width, and how much one key press changes it or the split between the versions.
const (
	minSidebar  = 16
	minDiffPane = 40
	sidebarStep = 4
	splitStep   = 5
)

// diffWidth is the width of the diff inside its border.
func (v review) diffWidth() int {
	return max(20, v.width-v.sidebarWidth()-2)
}

// diffLeft is the screen column where the diff starts, inside its border.
func (v review) diffLeft() int {
	return v.sidebarWidth() + 1
}

// sidebarWidth is the sidebar's width including its border: the user's choice if they made one, kept on screen and
// leaving room for the diff.
func (v review) sidebarWidth() int {
	w := v.sideW
	if w == 0 {
		w = max(24, min(v.width*3/10, 44))
	}
	return max(minSidebar, min(w, v.width-minDiffPane))
}

// sidebarRows is what each sidebar row below the title shows: an index into files, or -1 for a folder heading.
func sidebarRows(files []git.Change) []int {
	var rows []int
	lastDir := ""
	for i, c := range files {
		if dir, _ := path.Split(c.Path); dir != lastDir {
			lastDir = dir
			rows = append(rows, -1)
		}
		rows = append(rows, i)
	}
	return rows
}

// sidebarTop is the first sidebar row on screen, kept within the list.
func (v review) sidebarTop() int {
	return max(0, min(v.listTop, len(sidebarRows(v.files))-v.diffHeight()))
}

// revealSelected scrolls the sidebar just enough to show the selected file, with its folder heading if it has one.
func (v review) revealSelected() review {
	rows := sidebarRows(v.files)
	v.listTop = v.sidebarTop()
	for i, f := range rows {
		if f != v.selected {
			continue
		}
		first := i
		if i > 0 && rows[i-1] < 0 {
			first--
		}
		v.listTop = max(min(v.listTop, first), i-v.diffHeight()+1)
	}
	return v
}

// sidebar lists the changed files under their folders, in exactly rows lines.
func (v review) sidebar(w, rows int) []string {
	added, deleted := 0, 0
	for _, c := range v.files {
		added += c.Added
		deleted += c.Deleted
	}
	title := accentStyle.Render(fmt.Sprintf("%d files", len(v.files)))
	if len(v.files) == 1 {
		title = accentStyle.Render("1 file")
	}
	if _, ok := v.stash(); ok {
		title = accentStyle.Render("Stash · ") + title
	}
	if total := lineCounts(added, deleted); total != "" {
		title += " " + total
	}

	all := sidebarRows(v.files)
	top := v.sidebarTop()
	var list []string
	for at := top; at < min(len(all), top+rows-1); at++ {
		i := all[at]
		if i < 0 {
			// Keep the end of a long folder path, which tells folders apart better than the start.
			dir, _ := path.Split(diff.Printable(v.files[all[at+1]].Path))
			if over := lipgloss.Width(dir) - w; over > 0 {
				dir = ansi.TruncateLeft(dir, over+1, "…")
			}
			list = append(list, dimStyle.Render(dir))
			continue
		}
		c := v.files[i]
		_, name := path.Split(diff.Printable(c.Path))
		counts := changeCounts(c)
		nameW := max(1, w-6-lipgloss.Width(counts))
		name = pad(ansi.Truncate(name, nameW, "…"), nameW)
		marker := "  "
		if i == v.selected {
			marker, name = accentStyle.Render("▌ "), accentStyle.Render(name)
		}
		staged := " "
		if _, ok := v.stash(); !ok {
			switch {
			case c.Staged && c.Unstaged:
				staged = warnStyle.Render("◐")
			case c.Staged:
				staged = okStyle.Render("●")
			}
		}
		list = append(list, marker+changeCode(c.Code)+staged+" "+name+" "+counts)
	}

	out := append([]string{ansi.Truncate(title, w, "…")}, list...)
	for len(out) < rows {
		out = append(out, "")
	}
	for i := range out {
		out[i] = ansi.Truncate(out[i], w, "")
	}
	return out
}

// diffPane is the selected file's title and diff, in exactly rows lines of exactly w columns.
func (v review) diffPane(w, rows int) []string {
	return append([]string{v.diffTitle(w)}, v.diff.Render(diff.Themes[v.theme], v.layout, v.split, v.top, w, rows-1)...)
}

func (v review) diffTitle(w int) string {
	t := diff.Themes[v.theme]
	base := lipgloss.NewStyle().Background(t.Title).Foreground(t.Fg)
	if v.shown.Path == "" {
		return base.Foreground(t.Muted).Render(pad(ansi.Truncate(" Loading…", w, "…"), w))
	}
	pos := "all"
	if total, page := v.diffLen(), v.diffHeight(); total > page {
		pos = fmt.Sprintf("%d%%", min(total, v.top+page)*100/total)
	}
	var counts []string
	if v.diff.Added > 0 {
		counts = append(counts, base.Foreground(t.Added).Render(fmt.Sprintf("+%d", v.diff.Added)))
	}
	if v.diff.Deleted > 0 {
		counts = append(counts, base.Foreground(t.Deleted).Render(fmt.Sprintf("-%d", v.diff.Deleted)))
	}
	left := strings.Join(counts, base.Render(" "))
	right := base.Foreground(t.Muted).Render(v.name + " · " + pos + " ")
	nameW := w - lipgloss.Width(left) - lipgloss.Width(right) - 4
	if nameW < 20 {
		right = ""
		nameW = w - lipgloss.Width(left) - 4
	}
	name := base.Bold(true).Render(" " + ansi.Truncate(diff.Printable(changeName(v.shown)), max(1, nameW), "…") + " ")
	gap := base.Render(strings.Repeat(" ", max(0, w-lipgloss.Width(name+left+right))))
	return ansi.Truncate(name+left+gap+right, w, "")
}

func changeName(c git.Change) string {
	if c.OldPath != "" {
		return c.OldPath + " → " + c.Path
	}
	return c.Path
}
