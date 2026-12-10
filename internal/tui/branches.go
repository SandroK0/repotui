package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/SandroK0/repotui/internal/git"
)

// branchPicker is a list of branches that narrows as the user types.
type branchPicker struct {
	repo, current string // names of the repo and the branch it is on
	list          []git.Branch
	cursor        int
	filter        string
}

type branchesMsg struct {
	idx  int
	list []git.Branch
	err  error
}

func loadBranches(idx int, r git.Repo) tea.Cmd {
	return func() tea.Msg {
		list, err := r.Branches()
		return branchesMsg{idx: idx, list: list, err: err}
	}
}

func (m model) openBranches(msg branchesMsg) model {
	// Ignore a late reply when the user has already moved on to something else.
	if msg.idx != m.cursor || m.mode != modeList {
		return m
	}
	v := m.repos[msg.idx]
	if msg.err != nil {
		m.addLog(v.repo.Name, "branches: "+msg.err.Error(), true)
		return m
	}
	m.branches = branchPicker{repo: v.repo.Name, current: v.status.Branch, list: msg.list}
	m.mode = modeBranches
	return m
}

func (m model) updateBranches(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	p := &m.branches
	list := p.matches()
	switch msg.Type {
	case tea.KeyEsc:
		m.mode = modeList
	case tea.KeyUp, tea.KeyCtrlP:
		p.cursor = max(0, p.cursor-1)
	case tea.KeyDown, tea.KeyCtrlN:
		p.cursor = max(0, min(len(list)-1, p.cursor+1))
	case tea.KeyEnter:
		if len(list) == 0 {
			return m, nil
		}
		name := list[p.cursor].Name
		m.mode = modeList
		return m, m.start(m.cursor, func(r git.Repo) (string, error) { return "checkout " + name, r.Checkout(name) })
	case tea.KeyBackspace:
		p.filter, p.cursor = dropLast(p.filter), 0
	case tea.KeyRunes:
		p.filter += string(msg.Runes)
		p.cursor = 0
	}
	return m, nil
}

func (p branchPicker) matches() []git.Branch {
	var out []git.Branch
	for _, b := range p.list {
		if strings.Contains(strings.ToLower(b.Name), strings.ToLower(p.filter)) {
			out = append(out, b)
		}
	}
	return out
}

func (p branchPicker) view(inner, visible int) string {
	list := p.matches()
	lines := []string{
		accentStyle.Render("Switch branch") + dimStyle.Render(" · "+p.repo),
		accentStyle.Render("/ ") + p.filter + accentStyle.Render("█"),
		"",
	}
	start := 0
	if p.cursor >= visible {
		start = p.cursor - visible + 1
	}
	for i := start; i < len(list) && i < start+visible; i++ {
		b := list[i]
		tag := ""
		if b.Remote {
			tag = dimStyle.Render("  remote")
		}
		if b.Name == p.current {
			tag = okStyle.Render("  ● current")
		}
		name := truncate(b.Name, inner-lipgloss.Width(tag)-2)
		if i == p.cursor {
			lines = append(lines, accentStyle.Render("▌ "+name)+tag)
		} else {
			lines = append(lines, "  "+name+tag)
		}
	}
	if len(list) == 0 {
		lines = append(lines, dimStyle.Render("  no matching branches"))
	} else {
		lines = append(lines, "", dimStyle.Render(fmt.Sprintf("  %d/%d", p.cursor+1, len(list))))
	}
	return pickerStyle.Width(inner + 2).Render(strings.Join(lines, "\n"))
}

func (m model) updateNewBranch(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.mode = modeList
	case tea.KeyEnter:
		m.mode = modeList
		name := strings.TrimSpace(m.newBranch)
		if name == "" {
			return m, nil
		}
		return m, m.start(m.cursor, func(r git.Repo) (string, error) { return "new branch " + name, r.CreateBranch(name) })
	case tea.KeyBackspace:
		m.newBranch = dropLast(m.newBranch)
	case tea.KeyRunes:
		m.newBranch += string(msg.Runes)
	case tea.KeySpace:
		m.newBranch += "-"
	}
	return m, nil
}
