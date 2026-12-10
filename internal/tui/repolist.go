package tui

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/SandroK0/repotui/internal/git"
)

func (m model) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if len(m.repos) == 0 {
		if msg.String() == "q" {
			return m, tea.Quit
		}
		return m, nil
	}
	v := m.repos[m.cursor]
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "/":
		m.mode = modeSearch
		return m, nil
	case "esc":
		m.search = ""
		return m, nil
	case "r":
		return m, m.refresh()
	}
	if !m.matches(v) {
		return m, nil
	}
	switch msg.String() {
	case "up", "k":
		m.moveCursor(-1)
	case "down", "j":
		m.moveCursor(1)
	case "enter", "b":
		return m, loadBranches(m.cursor, v.repo)
	case "z":
		return m, loadStashes(m.cursor, v.repo)
	case "n":
		m.mode, m.newBranch = modeNewBranch, ""
	case "d":
		if v.status.Changes == 0 {
			m.addLog(v.repo.Name, "no changes", false)
			return m, nil
		}
		return m, loadChanges(m.cursor, v.repo, modeList)
	case "P":
		return m, m.startAll(pull, nil)
	case "F":
		return m, m.startAll(fetch, nil)
	case "M":
		return m, m.startAll(checkoutDefault, nil)
	case "S":
		return m, m.startAll(stash, func(v repoRow) bool { return v.status.Changes > 0 })
	}

	if v.busy {
		return m, nil
	}
	switch msg.String() {
	case "p":
		return m, m.start(m.cursor, pull)
	case "f":
		return m, m.start(m.cursor, fetch)
	case "m":
		return m, m.start(m.cursor, checkoutDefault)
	case "s":
		if v.status.Changes == 0 {
			m.addLog(v.repo.Name, "nothing to stash", false)
			return m, nil
		}
		return m, m.start(m.cursor, stash)
	}
	return m, nil
}

func (m model) updateSearch(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.search, m.mode = "", modeList
	case tea.KeyEnter:
		m.mode = modeList
	case tea.KeyUp, tea.KeyCtrlP:
		m.moveCursor(-1)
	case tea.KeyDown, tea.KeyCtrlN:
		m.moveCursor(1)
	case tea.KeyBackspace:
		m.search = dropLast(m.search)
	case tea.KeyRunes:
		m.search += string(msg.Runes)
	}
	m.fixCursor()
	return m, nil
}

func (m model) matches(v repoRow) bool {
	q := strings.ToLower(m.search)
	return strings.Contains(strings.ToLower(v.repo.Name), q) || strings.Contains(strings.ToLower(v.status.Branch), q)
}

func (m *model) moveCursor(dir int) {
	for i := m.cursor + dir; i >= 0 && i < len(m.repos); i += dir {
		if m.matches(m.repos[i]) {
			m.cursor = i
			return
		}
	}
}

func (m *model) fixCursor() {
	if m.matches(m.repos[m.cursor]) {
		return
	}
	for i, v := range m.repos {
		if m.matches(v) {
			m.cursor = i
			return
		}
	}
}

func tildify(p string) string {
	if home := os.Getenv("HOME"); home != "" && strings.HasPrefix(p, home) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

func (m model) header(w int) string {
	changed, behind := 0, 0
	for _, v := range m.repos {
		if v.status.Changes > 0 {
			changed++
		}
		if v.status.Behind > 0 {
			behind++
		}
	}
	summary := dimStyle.Render(fmt.Sprintf("%d repos", len(m.repos)))
	if changed > 0 {
		summary += dimStyle.Render(" · ") + warnStyle.Render(fmt.Sprintf("%d changed", changed))
	}
	if behind > 0 {
		summary += dimStyle.Render(" · ") + warnStyle.Render(fmt.Sprintf("%d behind", behind))
	}
	badge := badgeStyle.Render(" ⎇ repotui ")
	pathW := w - lipgloss.Width(badge) - lipgloss.Width(summary) - 5
	left := badge + dimStyle.Render("  "+truncate(tildify(m.root), pathW))
	gap := max(2, w-lipgloss.Width(left)-lipgloss.Width(summary)-1)
	return left + strings.Repeat(" ", gap) + summary
}

// changesCell is the table's CHANGES column: how many files changed and their total changed lines.
func changesCell(s git.Status) string {
	if s.Changes == 0 {
		return dimStyle.Render("clean")
	}
	cell := warnStyle.Render(fmt.Sprintf("● %d", s.Changes))
	if counts := lineCounts(s.Added, s.Deleted); counts != "" {
		cell += " " + counts
	}
	return cell
}

func (m model) table(inner int) string {
	const syncW, stW = 9, 1
	nameW, chgW := len("REPO"), len("CHANGES")
	for _, v := range m.repos {
		nameW = max(nameW, len(v.repo.Name))
		chgW = max(chgW, lipgloss.Width(changesCell(v.status)))
	}
	branchW := max(12, inner-nameW-syncW-chgW-stW-10)

	rows := []string{
		"  " + pad(headerStyle.Render("REPO"), nameW) + "  " + pad(headerStyle.Render("BRANCH"), branchW) + "  " +
			pad(headerStyle.Render("SYNC"), syncW) + "  " + pad(headerStyle.Render("CHANGES"), chgW),
		dimStyle.Render(strings.Repeat("─", inner)),
	}

	shown := 0
	for i, v := range m.repos {
		if !m.matches(v) {
			continue
		}
		shown++
		s := v.status
		selected := i == m.cursor && (m.mode == modeList || m.mode == modeSearch)

		marker, name := "  ", v.repo.Name
		if selected {
			marker, name = accentStyle.Render("▌ "), accentStyle.Render(v.repo.Name)
		} else if i == m.cursor {
			name = lipgloss.NewStyle().Bold(true).Render(v.repo.Name)
		}

		bs := branchStyle
		if s.Branch == "master" || s.Branch == "main" {
			bs = mainStyle
		}
		br := bs.Render(truncate(s.Branch, branchW))

		sync := dimStyle.Render("local")
		if s.HasUpstream {
			sync = okStyle.Render("✓ synced")
			if s.Ahead > 0 || s.Behind > 0 {
				sync = ""
				if s.Ahead > 0 {
					sync += okStyle.Render(fmt.Sprintf("↑%d ", s.Ahead))
				}
				if s.Behind > 0 {
					sync += warnStyle.Render(fmt.Sprintf("↓%d", s.Behind))
				}
			}
		}

		chg := changesCell(s)

		if v.statusErr != nil {
			br, sync, chg = errStyle.Render(truncate(v.statusErr.Error(), branchW)), dimStyle.Render("–"), dimStyle.Render("–")
		}

		status := " "
		switch {
		case v.busy:
			status = accentStyle.Render(spinner[m.frame%len(spinner)])
		case v.failed, v.statusErr != nil:
			status = errStyle.Render("✗")
		case v.msg != "":
			status = okStyle.Render("✓")
		}

		rows = append(rows, marker+pad(name, nameW)+"  "+pad(br, branchW)+"  "+pad(sync, syncW)+"  "+pad(chg, chgW)+"  "+status)
	}
	if shown == 0 {
		rows = append(rows, dimStyle.Render("  no repos match “"+m.search+"”"))
	}
	return boxStyle.Width(inner + 2).Render(strings.Join(rows, "\n"))
}

func (m model) activity(inner int) string {
	if len(m.log) == 0 {
		return ""
	}
	nameW := 0
	for _, e := range m.log {
		nameW = max(nameW, len(e.repo))
	}
	lines := []string{headerStyle.Render("ACTIVITY")}
	for i := len(m.log) - 1; i >= 0; i-- {
		e := m.log[i]
		icon, ts := okStyle.Render("✓"), okStyle
		if e.failed {
			icon, ts = errStyle.Render("✗"), errStyle
		}
		prefix := dimStyle.Render(e.at.Format("15:04:05")) + "  " + icon + " " + pad(e.repo, nameW) + "  "
		lines = append(lines, prefix+ts.Render(truncate(e.text, inner-lipgloss.Width(prefix))))
	}
	return boxStyle.Width(inner + 2).Render(strings.Join(lines, "\n"))
}
