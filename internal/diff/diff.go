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
	return build(f, true)
}

// Plain prepares a diff without syntax highlighting, which is quick even for a big file.
func Plain(f git.FileDiff) Diff {
	return build(f, false)
}

// Slow reports whether highlighting a file's diff takes long enough to be worth showing it plain first.
func Slow(f git.FileDiff) bool {
	return len(f.Before)+len(f.After) > 128<<10 || len(f.Patch) > 2000
}

func build(f git.FileDiff, syntax bool) Diff {
	lines := parseDiff(f.Patch)
	markChangedWords(lines)
	if syntax {
		addSyntax(lines, f)
	}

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

// FileLine is the line of the changed file shown at line pos of a layout, or the nearest one to it, counting from 1.
func (d Diff) FileLine(pos int, layout Layout) int {
	if layout == SideBySide {
		pos = d.Convert(pos, SideBySide, Unified)
	}
	pos = max(0, min(pos, len(d.lines)-1))
	for i := pos; i < len(d.lines); i++ {
		if d.lines[i].new > 0 {
			return d.lines[i].new
		}
	}
	for i := min(pos, len(d.lines)-1); i >= 0; i-- {
		if d.lines[i].new > 0 {
			return d.lines[i].new
		}
	}
	return 1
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
