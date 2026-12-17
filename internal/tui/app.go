// Package tui is repotui's interface in the terminal.
package tui

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/SandroK0/repotui/internal/diff"
	"github.com/SandroK0/repotui/internal/git"
)

// Run shows repos full screen until the user quits. root is the folder they were found from. Choices such as the
// theme are kept for next time.
func Run(root string, repos []git.Repo) error {
	path := prefsPath()
	saved := loadPrefs(path)
	m, themed := newModel(root, repos).withPrefs(saved)
	if !themed && !lipgloss.HasDarkBackground() {
		m.review.theme = 1
	}
	final, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	if fm, ok := final.(model); ok && path != "" {
		fm.prefs(saved).save(path) // Losing them is not worth an error on the way out.
	}
	return err
}

// mode is which screen has the keyboard.
type mode int

const (
	modeList mode = iota
	modeSearch
	modeBranches
	modeNewBranch
	modeStashes
	modeDiff
)

// repoRow is one row of the table: the latest git snapshot, refreshed on a timer, and the state of the last action run
// from the app.
type repoRow struct {
	repo      git.Repo
	status    git.Status
	statusErr error
	committed time.Time // when HEAD was committed
	loading   bool      // a status read is under way
	busy      bool
	label     string // the last action, such as "pull"
	msg       string // its result, for the activity panel
	failed    bool
	doneAt    time.Time // when it finished
}

type logEntry struct {
	at     time.Time
	repo   string
	text   string
	failed bool
}

type model struct {
	root          string
	repos         []repoRow
	cursor        int
	mode          mode
	search        string
	width, height int
	frame         int // of the spinner
	log           []logEntry
	branches      branchPicker
	newBranch     string
	stashes       stashPicker
	review        review
	recent        bool // sort by last commit rather than by name
	help          bool // the key help covers the screen
}

func newModel(root string, repos []git.Repo) model {
	m := model{root: root, review: review{layout: diff.SideBySide}}
	for _, r := range repos {
		m.repos = append(m.repos, repoRow{repo: r})
	}
	return m.resize(100, 24)
}

func (m model) resize(w, h int) model {
	m.width, m.height = w, h
	m.review = m.review.resize(w, h)
	return m
}

// selected is the repo the cursor is on.
func (m model) selected() git.Repo {
	return m.repos[m.cursor].repo
}

type statusMsg struct {
	idx       int
	status    git.Status
	committed time.Time
	err       error
}

type actionDoneMsg struct {
	idx   int
	label string
	err   error
}

type tickMsg struct{}

type spinMsg struct{}

// statusSlots and actionSlots limit how many repos git works on at once, so a big folder doesn't start a hundred git
// processes every few seconds, or a hundred downloads at once.
var (
	statusSlots = make(chan struct{}, 8)
	actionSlots = make(chan struct{}, 6)
)

// loadStatus reads a repo's status. It only asks for the commit time when HEAD has moved since the last read.
func loadStatus(idx int, v repoRow) tea.Cmd {
	r, prev, committed := v.repo, v.status.Commit, v.committed
	return func() tea.Msg {
		statusSlots <- struct{}{}
		defer func() { <-statusSlots }()
		s, err := r.Status()
		if err == nil && (s.Commit != prev || committed.IsZero()) {
			committed, _ = r.CommitTime()
		}
		if s.Commit == "" {
			committed = time.Time{}
		}
		return statusMsg{idx: idx, status: s, committed: committed, err: err}
	}
}

func tick() tea.Cmd {
	return tea.Tick(3*time.Second, func(time.Time) tea.Msg { return tickMsg{} })
}

func spin() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg { return spinMsg{} })
}

// refresh reads every repo's status, except one whose last read hasn't come back yet or that is busy.
func (m *model) refresh() tea.Cmd {
	var cmds []tea.Cmd
	for i := range m.repos {
		if v := &m.repos[i]; !v.busy && !v.loading {
			v.loading = true
			cmds = append(cmds, loadStatus(i, *v))
		}
	}
	return tea.Batch(cmds...)
}

func (m model) Init() tea.Cmd {
	return tea.Batch(m.refresh(), tick(), spin())
}

// action changes a repo. It returns the label shown in the activity panel.
type action func(r git.Repo) (label string, err error)

func pull(r git.Repo) (string, error)  { return "pull", r.Pull() }
func fetch(r git.Repo) (string, error) { return "fetch", r.Fetch() }
func stash(r git.Repo) (string, error) { return "stash", r.Stash() }

func checkoutDefault(r git.Repo) (string, error) {
	name, err := r.CheckoutDefault()
	return "checkout " + name, err
}

// start runs an action on a repo in the background. A repo is busy until its action is done.
func (m *model) start(idx int, run action) tea.Cmd {
	v := &m.repos[idx]
	v.busy, v.msg, v.failed = true, "", false
	r := v.repo
	return func() tea.Msg {
		actionSlots <- struct{}{}
		defer func() { <-actionSlots }()
		label, err := run(r)
		return actionDoneMsg{idx: idx, label: label, err: err}
	}
}

// startAll runs an action on every idle repo that matches the search and that want, if given, accepts.
func (m *model) startAll(run action, want func(repoRow) bool) tea.Cmd {
	var cmds []tea.Cmd
	for i, v := range m.repos {
		if !v.busy && m.matches(v) && (want == nil || want(v)) {
			cmds = append(cmds, m.start(i, run))
		}
	}
	return tea.Batch(cmds...)
}

func (m model) finishAction(msg actionDoneMsg) (model, tea.Cmd) {
	v := &m.repos[msg.idx]
	v.busy, v.label, v.msg, v.failed, v.doneAt = false, msg.label, msg.label, msg.err != nil, time.Now()
	if msg.err != nil {
		v.msg = msg.label + ": " + msg.err.Error()
	}
	m.addLog(v.repo.Name, v.msg, v.failed)
	v.loading = true
	cmds := []tea.Cmd{loadStatus(msg.idx, *v)}
	if m.mode == modeDiff && msg.idx == m.cursor {
		icon := "✓ "
		if v.failed {
			icon = "✗ "
		}
		m.review = m.review.notify(icon+v.msg, v.failed)
		// The working folder may have changed under the diff.
		if r, ok := m.review.source.(git.Repo); ok {
			cmds = append(cmds, loadChanges(msg.idx, r, modeDiff))
		}
	}
	return m, tea.Batch(cmds...)
}

func (m *model) addLog(repo, text string, failed bool) {
	m.log = append(m.log, logEntry{at: time.Now(), repo: repo, text: text, failed: failed})
	if len(m.log) > 4 {
		m.log = m.log[len(m.log)-4:]
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		return m.resize(msg.Width, msg.Height), nil
	case tickMsg:
		cmds := []tea.Cmd{m.refresh(), tick()}
		if m.mode == modeDiff {
			var cmd tea.Cmd
			m.review, cmd = m.review.watch()
			cmds = append(cmds, cmd)
		}
		return m, tea.Batch(cmds...)
	case spinMsg:
		m.frame++
		return m, spin()
	case statusMsg:
		v := &m.repos[msg.idx]
		v.statusErr, v.loading = msg.err, false
		if msg.err == nil {
			v.status, v.committed = msg.status, msg.committed
		}
	case actionDoneMsg:
		return m.finishAction(msg)
	case branchesMsg:
		return m.openBranches(msg), nil
	case stashesMsg:
		return m.openStashes(msg), nil
	case changesMsg:
		return m.openReview(msg)
	case diffMsg:
		if m.mode == modeDiff {
			var cmd tea.Cmd
			m.review, cmd = m.review.show(msg)
			return m, cmd
		}
	case noticeMsg:
		if m.mode == modeDiff {
			m.review = m.review.notify(msg.text, msg.failed)
		}
	case copiedMsg:
		text := "copied " + msg.what
		if msg.err != nil {
			text = "copy: " + msg.err.Error()
		}
		if m.mode == modeDiff {
			m.review = m.review.notify(text, msg.err != nil)
		} else {
			m.addLog(m.selected().Name, text, msg.err != nil)
		}
	case editedMsg:
		if m.mode != modeDiff {
			return m, nil
		}
		if msg.err != nil {
			m.review = m.review.notify("editor: "+msg.err.Error(), true)
		}
		// Running the editor turned the mouse off.
		cmds := []tea.Cmd{tea.EnableMouseCellMotion}
		if r, ok := m.review.source.(git.Repo); ok {
			cmds = append(cmds, loadChanges(m.cursor, r, modeDiff))
		}
		return m, tea.Batch(cmds...)
	case tea.MouseMsg:
		if m.mode == modeDiff && !m.help {
			var cmd tea.Cmd
			m.review, cmd = m.review.handleMouse(msg)
			return m, cmd
		}
	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlC {
			return m, tea.Quit
		}
		if m.help {
			m.help = false
			return m, nil
		}
		switch m.mode {
		case modeList:
			return m.updateList(msg)
		case modeSearch:
			return m.updateSearch(msg)
		case modeBranches:
			return m.updateBranches(msg)
		case modeNewBranch:
			return m.updateNewBranch(msg)
		case modeStashes:
			return m.updateStashes(msg)
		case modeDiff:
			return m.updateReview(msg)
		}
	}
	return m, nil
}

func (m model) View() string {
	w := m.width
	inner := w - 4

	if len(m.repos) == 0 {
		box := pickerStyle.Width(inner + 2).Render(strings.Join([]string{
			warnStyle.Render("No git repos in " + tildify(m.root)),
			"",
			"repotui lists the git repos directly inside a folder. Run it on the folder that holds",
			"your repos, or from inside a single repo:",
			"",
			accentStyle.Render("  repotui ~/code"),
			"",
			dimStyle.Render("Repos that live somewhere else can be listed in a .repotui.conf here, one path per line."),
		}, "\n"))
		return m.header(w) + "\n" + box + "\n" + helpLine(w, "q", "quit") + "\n"
	}

	if m.help {
		keys := listKeys
		switch m.mode {
		case modeDiff:
			keys = diffKeys
			if _, ok := m.review.stash(); ok {
				keys = slices.Clone(diffKeys)
				keys[2] = stashDiffKeys
			}
		case modeStashes:
			keys = stashKeys
		}
		footer := helpLine(w, "any key", "close")
		box := fitHeight(helpScreen(keys, inner), max(1, m.height-1-lipgloss.Height(footer)))
		return strings.Join([]string{m.header(w), box, footer}, "\n")
	}

	if m.mode == modeDiff {
		return strings.Join([]string{m.header(w), m.review.panes(), m.review.help()}, "\n")
	}

	sections := []string{m.header(w), m.table(inner)}

	switch m.mode {
	case modeSearch:
		sections = append(sections,
			" "+accentStyle.Render("/")+" "+m.search+accentStyle.Render("█"),
			helpLine(w, "type", "filter by repo or branch", "↑↓", "move", "enter", "keep filter", "esc", "clear"))
	case modeList:
		if m.search != "" {
			sections = append(sections, " "+dimStyle.Render("filter: ")+accentStyle.Render(m.search)+dimStyle.Render("  (esc to clear, actions on all apply to these only)"))
		}
		if a := m.activity(inner); a != "" {
			sections = append(sections, a)
		}
		sort := "sort by last commit"
		if m.recent {
			sort = "sort by name"
		}
		sections = append(sections, helpLine(w,
			"↑↓", "move", "/", "search", "enter", "branches", "d", "diff", "p/P", "pull one/all", "f/F", "fetch one/all",
			"o", sort, "?", "all keys", "q", "quit"))
	case modeNewBranch:
		box := accentStyle.Render("New branch") + dimStyle.Render(" · "+m.selected().Name) + "\n" +
			accentStyle.Render("› ") + m.newBranch + accentStyle.Render("█")
		sections = append(sections, pickerStyle.Width(inner+2).Render(box), helpLine(w, "enter", "create", "esc", "cancel"))
	case modeBranches:
		visible := max(5, m.height-len(m.repos)-16)
		sections = append(sections, m.branches.view(inner, visible),
			helpLine(w, "type", "filter", "↑↓", "move", "enter", "checkout", "esc", "back"))
	case modeStashes:
		visible := max(3, m.height-len(m.repos)-12)
		sections = append(sections, m.stashes.view(inner, visible),
			helpLine(w, "↑↓/jk", "move", "enter", "view files", "a", "apply, keep stash", "p", "pop: apply and remove stash", "esc", "back"))
	}
	return strings.Join(sections, "\n")
}

// openReview shows changes that have been read, or updates the diff view if it is showing them already.
func (m model) openReview(msg changesMsg) (model, tea.Cmd) {
	if msg.from == modeDiff && msg.source == m.review.source {
		m.review.watching = false
	}
	// Ignore a late reply when the user has already moved on to something else.
	if m.mode != msg.from || msg.idx != m.cursor || (m.mode == modeDiff && msg.source != m.review.source) {
		return m, nil
	}
	switch {
	case msg.err != nil:
		m.addLog(m.selected().Name, "changes: "+msg.err.Error(), true)
		return m, nil
	case len(msg.list) == 0:
		text := "no changes to diff"
		if m.mode == modeDiff {
			text = "no changes left"
		}
		m.mode = modeList
		m.addLog(m.selected().Name, text, false)
		return m, tea.DisableMouse
	}
	var cmd tea.Cmd
	if m.mode == modeDiff {
		m.review, cmd = m.review.setFiles(msg.list)
		return m, cmd
	}
	m.mode = modeDiff
	m.review, cmd = m.review.open(msg.idx, m.selected().Name, msg.source, msg.list)
	// The mouse is only captured here, so text can still be selected normally on the repo list.
	return m, tea.Batch(tea.EnableMouseCellMotion, cmd)
}

func (m model) updateReview(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.review.committing {
		return m.updateCommit(msg)
	}
	m.review = m.review.notify("", false)
	switch msg.String() {
	case "?":
		m.help = true
		return m, nil
	case "e":
		return m.edit()
	case "y":
		p := m.review.file().Path
		return m, copyText(p, p)
	}
	if s, ok := m.review.stash(); ok {
		switch msg.String() {
		case "a":
			return m.applyStashFile(s)
		case "A":
			return m.applyStash(s, false)
		}
	}
	if r, ok := m.review.source.(git.Repo); ok {
		switch msg.String() {
		case "a":
			return m, toggleStaged(m.cursor, r, m.review.file())
		case "c":
			if m.review.staged() == 0 {
				m.review = m.review.notify("nothing staged yet: press a on the files to commit", true)
				return m, nil
			}
			m.review.committing, m.review.message = true, ""
			m.review = m.review.clampScroll()
			return m, nil
		}
	}
	var cmd tea.Cmd
	var done bool
	m.review, cmd, done = m.review.handleKey(msg.String())
	if done {
		m.mode = modeList
		if _, ok := m.review.stash(); ok {
			m.mode = modeStashes
		}
		return m, tea.DisableMouse
	}
	return m, cmd
}

// noticeMsg is a result to show in the diff view.
type noticeMsg struct {
	text   string
	failed bool
}

// toggleStaged stages a file, or unstages it if all of it is staged already, then reads the changes again.
func toggleStaged(idx int, r git.Repo, c git.Change) tea.Cmd {
	return func() tea.Msg {
		var err error
		if c.Staged && !c.Unstaged {
			err = r.Unstage(c)
		} else {
			err = r.Stage(c)
		}
		if err != nil {
			return noticeMsg{text: "✗ " + err.Error(), failed: true}
		}
		list, err := r.Changes()
		return changesMsg{idx: idx, from: modeDiff, source: r, list: list, err: err}
	}
}

// updateCommit is typing the commit message.
func (m model) updateCommit(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := &m.review
	switch msg.Type {
	case tea.KeyEsc:
		v.committing = false
	case tea.KeyEnter:
		text := strings.TrimSpace(v.message)
		if text == "" || m.repos[m.cursor].busy {
			return m, nil
		}
		v.committing = false
		m.review = m.review.notify("committing…", false)
		return m, m.start(m.cursor, func(r git.Repo) (string, error) { return "commit " + text, r.Commit(text) })
	case tea.KeyBackspace:
		v.message = dropLast(v.message)
	case tea.KeyRunes:
		v.message += string(msg.Runes)
	case tea.KeySpace:
		v.message += " "
	}
	m.review = m.review.clampScroll()
	return m, nil
}

// edit opens the selected file in the user's editor, at the line at the top of the diff.
func (m model) edit() (tea.Model, tea.Cmd) {
	c := m.review.file()
	if c.Code == "D" {
		m.review = m.review.notify(c.Path+" was deleted, so there is nothing to open", true)
		return m, nil
	}
	line := 1
	if m.review.shown.Path == c.Path {
		line = m.review.diff.FileLine(m.review.top, m.review.layout)
	}
	cmd := editorCommand(filepath.Join(m.selected().Path, c.Path), line)
	cmd.Dir = m.selected().Path
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg { return editedMsg{err: err} })
}
