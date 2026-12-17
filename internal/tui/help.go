package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// keyGroup is a heading and the keys under it, as pairs of key and what it does.
type keyGroup struct {
	title string
	keys  []string
}

var listKeys = []keyGroup{
	{"Move", []string{
		"↑↓ jk", "move between repos",
		"/", "search repo or branch",
		"esc", "clear the search",
		"o", "sort: name / last commit",
	}},
	{"Selected repo", []string{
		"enter b", "switch branch",
		"n", "new branch",
		"d", "diff its changes",
		"z", "its stashes",
		"p", "pull",
		"f", "fetch",
		"m", "switch to master/main",
		"s", "stash changes",
		"y", "copy the branch name",
	}},
	{"All repos (or search matches)", []string{
		"P", "pull",
		"F", "fetch",
		"M", "switch to master/main",
		"S", "stash changes",
	}},
	{"Other", []string{
		"r", "refresh now",
		"?", "this help",
		"q", "quit",
	}},
}

var stashKeys = []keyGroup{
	{"Stashes", []string{
		"↑↓ jk", "move",
		"enter", "look through its files",
		"a", "apply, keep the stash",
		"p", "pop: apply, drop the stash",
		"esc q", "back",
	}},
}

var diffKeys = []keyGroup{
	{"Files", []string{
		"↑↓ jk", "switch file / scroll",
		"enter tab", "into the diff and back",
		"n p", "next / previous file",
		"esc q", "back",
	}},
	{"Scroll", []string{
		"space b", "page down / up",
		"^d ^u", "half page down / up",
		"g G", "top / bottom",
	}},
	{"Change", []string{
		"a", "stage / unstage file",
		"c", "commit staged files",
		"e", "edit at this line",
		"y", "copy the file's path",
		"● ◐", "staged / partly staged",
	}},
	{"View", []string{
		"< > =", "file list width",
		"{ } =", "old / new split",
		"s", "side by side / unified",
		"t", "dark / light theme",
		"r", "reload",
	}},
}

// stashDiffKeys replaces the Change group when the diff is of a stash.
var stashDiffKeys = keyGroup{"Stash", []string{
	"a", "apply this file",
	"A", "apply the whole stash",
	"e", "edit the file at this line",
	"y", "copy the file's path",
}}

// helpScreen lists every key of a screen, in two columns when they fit inner.
func helpScreen(groups []keyGroup, inner int) string {
	var blocks []string
	total := 0
	for _, g := range groups {
		keyW := 0
		for i := 0; i < len(g.keys); i += 2 {
			keyW = max(keyW, lipgloss.Width(g.keys[i]))
		}
		lines := []string{headerStyle.Render(strings.ToUpper(g.title))}
		for i := 0; i+1 < len(g.keys); i += 2 {
			lines = append(lines, accentStyle.Render(pad(g.keys[i], keyW))+"  "+g.keys[i+1])
		}
		blocks = append(blocks, strings.Join(lines, "\n"))
		total += len(lines) + 1
	}

	colW := 0
	for _, b := range blocks {
		colW = max(colW, lipgloss.Width(b))
	}
	body := strings.Join(blocks, "\n\n")
	if 2*colW+4 <= inner && len(blocks) > 1 {
		// Fill the left column to about half the height, the rest goes right.
		var left, right []string
		height := 0
		for _, b := range blocks {
			if height < total/2 {
				left = append(left, b)
				height += lipgloss.Height(b) + 1
			} else {
				right = append(right, b)
			}
		}
		col := lipgloss.NewStyle().Width(colW + 4)
		body = lipgloss.JoinHorizontal(lipgloss.Top, col.Render(strings.Join(left, "\n\n")), strings.Join(right, "\n\n"))
	}
	return pickerStyle.Width(inner + 2).Render(accentStyle.Render("Keys") + "\n\n" + body)
}

// fitHeight cuts or pads text to exactly h lines.
func fitHeight(text string, h int) string {
	lines := strings.Split(text, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}
