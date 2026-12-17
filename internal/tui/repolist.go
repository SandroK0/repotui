package tui

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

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
		cmd := m.refresh()
		return m, cmd
	case "?":
		m.help = true
		return m, nil
	case "o":
		m.recent = !m.recent
		return m, nil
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
	case "y":
		switch {
		case v.status.Branch != "":
			return m, copyText("branch "+v.status.Branch, v.status.Branch)
		case v.status.Commit != "":
			return m, copyText("commit "+shortHash(v.status.Commit), v.status.Commit)
		}
	case "n":
		m.mode, m.newBranch = modeNewBranch, ""
	case "d":
		if v.status.Changes == 0 {
			m.addLog(v.repo.Name, "no changes to diff, the working folder is clean", false)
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
			m.addLog(v.repo.Name, "nothing to stash, the working folder is clean", false)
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

// order is the repos' indexes in the order they are shown: by name, or by newest commit first.
func (m model) order() []int {
	idx := make([]int, len(m.repos))
	for i := range idx {
		idx[i] = i
	}
	if m.recent {
		sort.SliceStable(idx, func(a, b int) bool {
			return m.repos[idx[a]].committed.After(m.repos[idx[b]].committed)
		})
	}
	return idx
}

func (m *model) moveCursor(dir int) {
	order := m.order()
	at := slices.Index(order, m.cursor)
	for i := at + dir; i >= 0 && i < len(order); i += dir {
		if m.matches(m.repos[order[i]]) {
			m.cursor = order[i]
			return
		}
	}
}

func (m *model) fixCursor() {
	if m.matches(m.repos[m.cursor]) {
		return
	}
	for _, i := range m.order() {
		if m.matches(m.repos[i]) {
			m.cursor = i
			return
		}
	}
}

func shortHash(h string) string {
	return h[:min(7, len(h))]
}

// age says how long ago t was, in a few characters.
func age(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 14*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	case d < 60*24*time.Hour:
		return fmt.Sprintf("%dw ago", int(d.Hours()/24/7))
	case d < 365*24*time.Hour:
		return fmt.Sprintf("%dmo ago", int(d.Hours()/24/30))
	}
	return fmt.Sprintf("%dy ago", int(d.Hours()/24/365))
}

// flashFor is how long a finished action's result stays spelled out on its row.
const flashFor = 4 * time.Second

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
	if s.Conflicts > 0 {
		cell = errStyle.Render(fmt.Sprintf("● %d, %d conflicted", s.Changes, s.Conflicts))
	}
	if counts := lineCounts(s.Added, s.Deleted); counts != "" {
		cell += " " + counts
	}
	return cell
}

// lastCell is the table's COMMITTED column: how long ago HEAD was committed.
func lastCell(v repoRow, now time.Time) string {
	switch {
	case v.statusErr != nil:
		return dimStyle.Render("–")
	case v.committed.IsZero() && v.status.Branch != "" && v.status.Commit == "":
		return dimStyle.Render("no commits")
	case v.committed.IsZero():
		return ""
	}
	return dimStyle.Render(age(v.committed, now))
}

// branchCell is the table's BRANCH column: the branch, or the commit when HEAD is detached, and any operation left
// half done.
func branchCell(s git.Status, w int) string {
	var cell string
	switch {
	case s.Detached():
		cell = warnStyle.Render("detached at " + shortHash(s.Commit))
	case s.Branch == "master" || s.Branch == "main":
		cell = mainStyle.Render(s.Branch)
	default:
		cell = branchStyle.Render(s.Branch)
	}
	if s.State != "" {
		cell += errStyle.Render(" · " + s.State)
	}
	return truncate(cell, w)
}

// statusCell is the last column: a spinner while an action runs, then its result, spelled out for a moment.
func (m model) statusCell(v repoRow, now time.Time) string {
	recent := now.Sub(v.doneAt) < flashFor
	switch {
	case v.busy:
		return accentStyle.Render(spinner[m.frame%len(spinner)])
	case v.statusErr != nil:
		return errStyle.Render("✗")
	case v.failed && recent:
		return errStyle.Render("✗ " + v.label + " failed")
	case v.failed:
		return errStyle.Render("✗")
	case v.msg != "" && recent:
		return okStyle.Render("✓ " + v.label)
	case v.msg != "":
		return okStyle.Render("✓")
	}
	return ""
}

func (m model) table(inner int) string {
	const syncW = 9
	now := time.Now()
	nameW, chgW, lastW := len("REPO"), len("CHANGES"), len("COMMITTED")
	for _, v := range m.repos {
		nameW = max(nameW, len(v.repo.Name))
		chgW = max(chgW, lipgloss.Width(changesCell(v.status)))
		lastW = max(lastW, lipgloss.Width(lastCell(v, now)))
	}
	// The result column takes what is left over, up to a point, once the branch has room.
	stW := 12
	branchW := inner - 2 - nameW - 2 - syncW - 2 - chgW - 2 - lastW - 2 - stW
	if branchW < 14 {
		// Drop the commit age before squeezing the branch.
		branchW += lastW + 2
		lastW = 0
	}
	if branchW < 14 {
		stW = max(1, stW-(14-branchW))
		branchW = inner - 2 - nameW - 2 - syncW - 2 - chgW - 2 - stW
	}
	branchW = max(8, branchW)

	head := "  " + pad(headerStyle.Render("REPO"), nameW) + "  " + pad(headerStyle.Render("BRANCH"), branchW) + "  " +
		pad(headerStyle.Render("SYNC"), syncW) + "  " + pad(headerStyle.Render("CHANGES"), chgW)
	if lastW > 0 {
		title := "COMMITTED"
		if m.recent {
			title += " ↓"
		}
		head += "  " + pad(headerStyle.Render(truncate(title, lastW)), lastW)
	}
	rows := []string{head, dimStyle.Render(strings.Repeat("─", inner))}

	shown := 0
	for _, i := range m.order() {
		v := m.repos[i]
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

		br := branchCell(s, branchW)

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

		row := marker + pad(name, nameW) + "  " + pad(br, branchW) + "  " + pad(sync, syncW) + "  " + pad(chg, chgW)
		if lastW > 0 {
			row += "  " + pad(lastCell(v, now), lastW)
		}
		row += "  " + truncate(m.statusCell(v, now), stW)
		rows = append(rows, truncate(row, inner))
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
