package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/SandroK0/repotui/internal/diff"
	"github.com/SandroK0/repotui/internal/git"
)

// stashPicker is the list of a repo's stashes.
type stashPicker struct {
	repo   string
	list   []git.Stash
	cursor int
}

type stashesMsg struct {
	idx  int
	list []git.Stash
	err  error
}

func loadStashes(idx int, r git.Repo) tea.Cmd {
	return func() tea.Msg {
		list, err := r.Stashes()
		return stashesMsg{idx: idx, list: list, err: err}
	}
}

func (m model) openStashes(msg stashesMsg) model {
	// Ignore a late reply when the user has already moved on to something else.
	if msg.idx != m.cursor || m.mode != modeList {
		return m
	}
	name := m.selected().Name
	switch {
	case msg.err != nil:
		m.addLog(name, "stashes: "+msg.err.Error(), true)
	case len(msg.list) == 0:
		m.addLog(name, "no stashes", false)
	default:
		m.stashes, m.mode = stashPicker{repo: name, list: msg.list}, modeStashes
	}
	return m
}

func (m model) updateStashes(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := &m.stashes
	s := p.list[p.cursor]
	switch msg.String() {
	case "esc", "q", "left", "h":
		m.mode = modeList
	case "?":
		m.help = true
	case "up", "k":
		p.cursor = max(0, p.cursor-1)
	case "down", "j":
		p.cursor = min(len(p.list)-1, p.cursor+1)
	case "enter", "right", "l":
		return m, loadChanges(m.cursor, s, modeStashes)
	case "a":
		return m.applyStash(s, false)
	case "p":
		return m.applyStash(s, true)
	}
	return m, nil
}

// applyStash brings back the whole of a stash and returns to the repo list, where the result is logged.
func (m model) applyStash(s git.Stash, pop bool) (tea.Model, tea.Cmd) {
	if m.repos[m.cursor].busy {
		return m, nil
	}
	m.mode = modeList
	return m, tea.Batch(tea.DisableMouse, m.start(m.cursor, func(git.Repo) (string, error) {
		if pop {
			return "pop stash", s.Pop()
		}
		return "apply stash", s.Apply()
	}))
}

// applyStashFile brings back the file selected in the diff view and stays there, so more can follow.
func (m model) applyStashFile(s git.Stash) (tea.Model, tea.Cmd) {
	if m.repos[m.cursor].busy {
		return m, nil
	}
	c := m.review.file()
	m.review = m.review.notify("applying "+c.Path+"…", false)
	return m, m.start(m.cursor, func(git.Repo) (string, error) { return "apply " + c.Path, s.ApplyFile(c) })
}

func (p stashPicker) view(inner, visible int) string {
	lines := []string{
		accentStyle.Render("Stashes") + dimStyle.Render(fmt.Sprintf(" · %s · %d", p.repo, len(p.list))),
		"",
	}
	start := max(0, p.cursor-visible+1)
	for i := start; i < len(p.list) && i < start+visible; i++ {
		s := p.list[i]
		age := dimStyle.Render(s.Age)
		textW := max(1, inner-4-lipgloss.Width(age))
		text := pad(truncate(diff.Printable(s.Text), textW), textW)
		if i == p.cursor {
			lines = append(lines, accentStyle.Render("▌ "+text)+"  "+age)
		} else {
			lines = append(lines, "  "+text+"  "+age)
		}
	}
	return pickerStyle.Width(inner + 2).Render(strings.Join(lines, "\n"))
}
