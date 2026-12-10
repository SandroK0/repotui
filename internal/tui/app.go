// Package tui is repotui's interface in the terminal.
package tui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/SandroK0/repotui/internal/diff"
	"github.com/SandroK0/repotui/internal/git"
)

// Run shows repos full screen until the user quits. root is the folder they were found from.
func Run(root string, repos []git.Repo) error {
	m := newModel(root, repos)
	if !lipgloss.HasDarkBackground() {
		m.review.theme = 1
	}
	_, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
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
	busy      bool
	msg       string
	failed    bool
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
	idx    int
	status git.Status
	err    error
}

type actionDoneMsg struct {
	idx   int
	label string
	err   error
}

type tickMsg struct{}

type spinMsg struct{}

func loadStatus(idx int, r git.Repo) tea.Cmd {
	return func() tea.Msg {
		s, err := r.Status()
		return statusMsg{idx: idx, status: s, err: err}
	}
}

func tick() tea.Cmd {
	return tea.Tick(3*time.Second, func(time.Time) tea.Msg { return tickMsg{} })
}

func spin() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg { return spinMsg{} })
}

func (m model) refresh() tea.Cmd {
	var cmds []tea.Cmd
	for i, v := range m.repos {
		if !v.busy {
			cmds = append(cmds, loadStatus(i, v.repo))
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
	v.busy, v.msg, v.failed = false, msg.label, msg.err != nil
	if msg.err != nil {
		v.msg = msg.label + ": " + msg.err.Error()
	}
	m.addLog(v.repo.Name, v.msg, v.failed)
	if m.mode == modeDiff && msg.idx == m.cursor {
		icon := "✓ "
		if v.failed {
			icon = "✗ "
		}
		m.review = m.review.notify(icon+v.msg, v.failed)
	}
	return m, loadStatus(msg.idx, v.repo)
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
		return m, tea.Batch(m.refresh(), tick())
	case spinMsg:
		m.frame++
		return m, spin()
	case statusMsg:
		v := &m.repos[msg.idx]
		v.statusErr = msg.err
		if msg.err == nil {
			v.status = msg.status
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
			m.review = m.review.show(msg)
		}
	case tea.MouseMsg:
		if m.mode == modeDiff {
			var cmd tea.Cmd
			m.review, cmd = m.review.handleMouse(msg)
			return m, cmd
		}
	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlC {
			return m, tea.Quit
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
		return m.header(w) + "\n\n" + errStyle.Render(" No git repos found in "+tildify(m.root)) + "\n\n" + helpLine(w, "q", "quit") + "\n"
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
		sections = append(sections, helpLine(w,
			"↑↓", "move", "/", "search", "enter", "branches", "p/P", "pull one/all", "f/F", "fetch one/all",
			"m/M", "master/main one/all", "s/S", "stash one/all", "z", "stashes", "n", "new branch", "d", "diff", "r", "refresh", "q", "quit"))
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
	// Ignore a late reply when the user has already moved on to something else.
	if m.mode != msg.from || msg.idx != m.cursor || (m.mode == modeDiff && msg.source != m.review.source) {
		return m, nil
	}
	switch {
	case msg.err != nil:
		m.addLog(m.selected().Name, "changes: "+msg.err.Error(), true)
		return m, nil
	case len(msg.list) == 0:
		m.mode = modeList
		m.addLog(m.selected().Name, "no changes", false)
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
	if s, ok := m.review.stash(); ok {
		switch msg.String() {
		case "a":
			return m.applyStashFile(s)
		case "A":
			return m.applyStash(s, false)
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
