package diff

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// unifiedLine renders "old new ± code".
func (t Theme) unifiedLine(l line, w, numW int) string {
	c := t.colors(l.kind)
	if l.kind == lineHunk || l.kind == lineNote {
		return t.spanLine(l, w, 2*numW+3)
	}
	gutter := " " + lineNumber(l.old, numW) + " " + lineNumber(l.new, numW) + " "
	return lipgloss.NewStyle().Background(c.num).Foreground(t.Muted).Render(gutter) + t.code(l, w-len(gutter))
}

// splitLine renders one side-by-side row, the old file's line in the left column and the new one's in the right.
func (t Theme) splitLine(lines []line, r row, half, w, numW int) string {
	if r.left == r.right {
		if l := lines[r.left]; l.kind == lineHunk || l.kind == lineNote {
			return t.spanLine(l, w, numW+2)
		}
	}
	cell := func(i, w int, old bool) string {
		if i < 0 {
			return lipgloss.NewStyle().Background(t.blank).Render(strings.Repeat(" ", w))
		}
		l := lines[i]
		n := l.new
		if old {
			n = l.old
		}
		gutter := " " + lineNumber(n, numW) + " "
		return lipgloss.NewStyle().Background(t.colors(l.kind).num).Foreground(t.Muted).Render(gutter) + t.code(l, w-len(gutter))
	}
	// Each side keeps room for its line numbers and a little code.
	least := numW + 6
	half = max(min(half, w-1-least), min(least, (w-1)/2))
	rule := lipgloss.NewStyle().Background(t.context.bg).Foreground(t.Muted).Render("│")
	return cell(r.left, half, true) + rule + cell(r.right, w-1-half, false)
}

// spanLine renders a hunk header or note across the whole pane, its text lined up with the code below.
func (t Theme) spanLine(l line, w, gutterW int) string {
	c := t.colors(l.kind)
	textW := max(0, w-gutterW)
	return lipgloss.NewStyle().Background(c.num).Render(strings.Repeat(" ", gutterW)) +
		lipgloss.NewStyle().Background(c.bg).Foreground(t.Muted).Render(pad(ansi.Truncate(" "+l.text, textW, "…"), textW))
}

func lineNumber(n, w int) string {
	if n == 0 {
		return strings.Repeat(" ", w)
	}
	return fmt.Sprintf("%*d", w, n)
}

// code renders a line's sign and highlighted text, filling w columns with the line's background.
func (t Theme) code(l line, w int) string {
	c := t.colors(l.kind)
	base := lipgloss.NewStyle().Background(c.bg).Foreground(t.Fg)
	sign, signStyle := " ", base
	switch l.kind {
	case lineAdd:
		sign, signStyle = "+", base.Foreground(t.Added)
	case lineDel:
		sign, signStyle = "-", base.Foreground(t.Deleted)
	}
	textW := max(0, w-2)
	text := []rune(ansi.Truncate(l.text, textW, "…"))

	// Cut the text wherever the colour changes: at the end of a token, or of the changed words.
	var b strings.Builder
	b.WriteString(signStyle.Render(sign))
	emit := func(from, to int, style lipgloss.Style) {
		for from < to {
			next, s := to, style
			switch {
			case from < l.emphFrom:
				next = min(to, l.emphFrom)
			case from < l.emphTo:
				next, s = min(to, l.emphTo), style.Background(c.emph)
			}
			b.WriteString(s.Render(string(text[from:next])))
			from = next
		}
	}
	at := 0
	for _, tok := range l.tokens {
		to := min(len(text), at+len([]rune(tok.text)))
		emit(at, to, base.Foreground(t.tokenColor(tok.kind)))
		at = to
	}
	emit(at, len(text), base)
	b.WriteString(base.Render(strings.Repeat(" ", max(0, w-1-lipgloss.Width(string(text))))))
	return b.String()
}

func pad(s string, w int) string {
	return s + strings.Repeat(" ", max(0, w-lipgloss.Width(s)))
}
