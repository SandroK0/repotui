package tui

import (
	"fmt"
	"strings"

	"github.com/SandroK0/repotui/internal/git"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var (
	accent = lipgloss.AdaptiveColor{Dark: "#58a6ff", Light: "#0969da"}
	teal   = lipgloss.Color("86")
	orange = lipgloss.Color("214")
	green  = lipgloss.Color("42")
	red    = lipgloss.Color("203")
	yellow = lipgloss.Color("221")
	grey   = lipgloss.Color("243")
	border = lipgloss.Color("238")

	badgeStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#ffffff")).Background(lipgloss.Color("#1f6feb"))
	headerStyle = lipgloss.NewStyle().Foreground(grey).Bold(true)
	dimStyle    = lipgloss.NewStyle().Foreground(grey)
	accentStyle = lipgloss.NewStyle().Foreground(accent).Bold(true)
	branchStyle = lipgloss.NewStyle().Foreground(teal)
	mainStyle   = lipgloss.NewStyle().Foreground(orange)
	okStyle     = lipgloss.NewStyle().Foreground(green)
	errStyle    = lipgloss.NewStyle().Foreground(red)
	warnStyle   = lipgloss.NewStyle().Foreground(yellow)
	boxStyle    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).Padding(0, 1)
	pickerStyle = boxStyle.BorderForeground(accent)

	spinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
)

var (
	addStyle    = lipgloss.NewStyle().Foreground(green)
	delStyle    = lipgloss.NewStyle().Foreground(red)
	renameStyle = lipgloss.NewStyle().Foreground(teal)
)

func changeCode(code string) string {
	switch code {
	case "A", "?":
		return addStyle.Render(code)
	case "D", "U":
		return delStyle.Render(code)
	case "R":
		return renameStyle.Render(code)
	}
	return warnStyle.Render(code)
}

// lineCounts renders "+added -deleted" in diff colours, leaving out a side that is zero.
func lineCounts(added, deleted int) string {
	var parts []string
	if added > 0 {
		parts = append(parts, addStyle.Render(fmt.Sprintf("+%d", added)))
	}
	if deleted > 0 {
		parts = append(parts, delStyle.Render(fmt.Sprintf("-%d", deleted)))
	}
	return strings.Join(parts, " ")
}

func changeCounts(c git.Change) string {
	if c.Binary {
		return dimStyle.Render("binary")
	}
	return lineCounts(c.Added, c.Deleted)
}

// truncate shortens text to n columns.
func truncate(s string, n int) string {
	if n <= 0 {
		return ""
	}
	return ansi.Truncate(s, n, "…")
}

func pad(s string, w int) string {
	return s + strings.Repeat(" ", max(0, w-lipgloss.Width(s)))
}

// dropLast removes the last character of what the user has typed.
func dropLast(s string) string {
	r := []rune(s)
	return string(r[:max(0, len(r)-1)])
}

// helpLine lists keys and what they do, centred, over as many lines as they need.
func helpLine(width int, keys ...string) string {
	var lines []string
	line := ""
	for i := 0; i+1 < len(keys); i += 2 {
		item := accentStyle.Render(keys[i]) + " " + dimStyle.Render(keys[i+1])
		if line != "" && lipgloss.Width(line)+3+lipgloss.Width(item) > width-8 {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += dimStyle.Render(" · ")
		}
		line += item
	}
	lines = append(lines, line)
	for i, l := range lines {
		lines[i] = lipgloss.PlaceHorizontal(width, lipgloss.Center, l)
	}
	return strings.Join(lines, "\n")
}
