package diff

import (
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/lipgloss"
)

// lineColors are the backgrounds of one kind of diff line: its text, its line numbers, and the words that changed.
type lineColors struct {
	bg, num, emph lipgloss.TerminalColor
}

// Theme colours the diff pane. It paints its own background, so it looks the same on any terminal.
type Theme struct {
	Name              string
	Fg, Muted         lipgloss.TerminalColor
	Added, Deleted    lipgloss.TerminalColor // text colour of the line counts and signs
	Title             lipgloss.TerminalColor // background of the file header
	blank             lipgloss.TerminalColor // background of a side with no line
	context, add, del lineColors
	hunk              lineColors
	syntax            *chroma.Style
}

// shade is a colour with hand-picked fallbacks for terminals without true colour, where the nearest match to
// GitHub's faint tints would be plain grey.
func shade(hex, ansi256, ansi string) lipgloss.TerminalColor {
	return lipgloss.CompleteColor{TrueColor: hex, ANSI256: ansi256, ANSI: ansi}
}

func plain(c lipgloss.TerminalColor) lineColors { return lineColors{c, c, c} }

// Themes are the ones to choose from. The first suits dark terminals and the second light ones.
var Themes = []Theme{
	{
		Name:    "GitHub dark",
		Fg:      shade("#e6edf3", "254", "15"),
		Muted:   shade("#8d96a0", "245", "7"),
		Added:   shade("#3fb950", "71", "10"),
		Deleted: shade("#f85149", "203", "9"),
		Title:   shade("#161b22", "235", "0"),
		blank:   shade("#161b22", "234", "0"),
		context: plain(shade("#0d1117", "233", "0")),
		add:     lineColors{shade("#12261e", "22", "0"), shade("#1c4328", "22", "0"), shade("#1f6b36", "28", "2")},
		del:     lineColors{shade("#25171c", "52", "0"), shade("#532426", "52", "0"), shade("#7d2f2e", "88", "1")},
		hunk:    lineColors{shade("#111d2e", "17", "0"), shade("#16304f", "17", "0"), shade("#111d2e", "17", "0")},
		syntax:  styles.Get("github-dark"),
	},
	{
		Name:    "GitHub light",
		Fg:      shade("#1f2328", "235", "0"),
		Muted:   shade("#59636e", "241", "8"),
		Added:   shade("#1a7f37", "28", "2"),
		Deleted: shade("#d1242f", "160", "1"),
		Title:   shade("#f6f8fa", "255", "15"),
		blank:   shade("#f6f8fa", "255", "15"),
		context: plain(shade("#ffffff", "231", "15")),
		add:     lineColors{shade("#dafbe1", "194", "15"), shade("#aceebb", "157", "15"), shade("#aceebb", "157", "10")},
		del:     lineColors{shade("#ffebe9", "224", "15"), shade("#ffcecb", "217", "15"), shade("#ffcecb", "217", "9")},
		hunk:    lineColors{shade("#ddf4ff", "195", "15"), shade("#b6e3ff", "153", "15"), shade("#ddf4ff", "195", "15")},
		syntax:  styles.Get("github"),
	},
}

func (t Theme) colors(k lineKind) lineColors {
	switch k {
	case lineAdd:
		return t.add
	case lineDel:
		return t.del
	case lineHunk:
		return t.hunk
	}
	return t.context
}

func (t Theme) tokenColor(tt chroma.TokenType) lipgloss.TerminalColor {
	if tt == 0 || tt == chroma.Error {
		return t.Fg
	}
	if c := t.syntax.Get(tt).Colour; c.IsSet() {
		return lipgloss.Color(c.String())
	}
	return t.Fg
}
