// Package diff shows git's diff of one file the way GitHub does: numbered, syntax highlighted and with the changed words
// marked, in one column or two.
package diff

import (
	"fmt"
	"strings"

	"github.com/SandroK0/repotui/internal/git"
	"github.com/charmbracelet/lipgloss"
)

// Layout is how a diff is arranged on screen.
type Layout int

const (
	Unified Layout = iota
	SideBySide
)

// Diff is one file's diff, ready to draw. Added and Deleted count its lines.
type Diff struct {
	Added, Deleted int
	lines          []line
	rows           []row
	numW           int // columns the longest line number needs
}

// New prepares a diff. Highlighting a big file takes a while, so keep it off the UI loop.
func New(f git.FileDiff) Diff {
	lines := parseDiff(f.Patch)
	markChangedWords(lines)
	addSyntax(lines, f)

	d := Diff{lines: lines, rows: sideBySide(lines), numW: 3}
	for _, l := range lines {
		d.numW = max(d.numW, len(fmt.Sprint(max(l.old, l.new))))
		switch l.kind {
		case lineAdd:
			d.Added++
		case lineDel:
			d.Deleted++
		}
	}
	return d
}

// Message stands in for a diff that could not be read.
func Message(text string) Diff {
	return New(git.FileDiff{Patch: []string{text}})
}

// Len is how many lines tall the diff is in a layout.
func (d Diff) Len(layout Layout) int {
	if layout == SideBySide {
		return len(d.rows)
	}
	return len(d.lines)
}

// Convert finds the line of one layout that shows the same part of the file as line pos of another.
func (d Diff) Convert(pos int, from, to Layout) int {
	switch {
	case from == to:
		return pos
	case from == SideBySide:
		if pos < len(d.rows) {
			return d.rows[pos].src()
		}
		return len(d.lines)
	}
	for i, r := range d.rows {
		if r.src() >= pos {
			return i
		}
	}
	return len(d.rows)
}

// Render draws the diff from line top down, as exactly h lines of exactly w columns.
func (d Diff) Render(t Theme, layout Layout, top, w, h int) []string {
	var out []string
	for i := max(0, top); i < min(d.Len(layout), top+h); i++ {
		if layout == SideBySide {
			out = append(out, t.splitLine(d.lines, d.rows[i], w, d.numW))
		} else {
			out = append(out, t.unifiedLine(d.lines[i], w, d.numW))
		}
	}
	blank := lipgloss.NewStyle().Background(t.context.bg).Render(strings.Repeat(" ", w))
	for len(out) < h {
		out = append(out, blank)
	}
	return out
}
