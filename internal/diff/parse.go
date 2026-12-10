package diff

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/SandroK0/repotui/internal/git"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

type lineKind int

const (
	lineContext lineKind = iota
	lineAdd
	lineDel
	lineHunk
	lineNote
)

type token struct {
	text string
	kind chroma.TokenType
}

// line is one line of a unified diff, without its leading sign. A line number is zero on the side the line isn't
// on. Runes emphFrom to emphTo are the part that differs from the line it replaces or is replaced by.
type line struct {
	kind             lineKind
	text             string
	old, new         int
	tokens           []token
	emphFrom, emphTo int
}

// addSyntax highlights the lines of a diff. It goes by the whole file rather than the diff itself: a hunk in the middle
// of a file doesn't say whether it is inside a comment, a PHP block or a Vue template.
func addSyntax(lines []line, f git.FileDiff) {
	before, after := highlight(f.OldPath, f.Before), highlight(f.Path, f.After)
	for i := range lines {
		l := &lines[i]
		file, n := after, l.new
		if l.kind == lineDel {
			file, n = before, l.old
		}
		if n < 1 || n > len(file) {
			continue
		}
		// The file may have changed since the diff was read.
		text := ""
		for _, t := range file[n-1] {
			text += t.text
		}
		if text == l.text {
			l.tokens = file[n-1]
		}
	}
}

// highlight splits a file into syntax tokens, line by line. It returns nothing for an unknown kind of file.
func highlight(name, text string) [][]token {
	lexer := lexers.Match(filepath.Base(name))
	if lexer == nil {
		return nil
	}
	parts := strings.Split(text, "\n")
	for i, p := range parts {
		parts[i] = Printable(p)
	}
	it, err := chroma.Coalesce(lexer).Tokenise(nil, strings.Join(parts, "\n"))
	if err != nil {
		return nil
	}
	lines := [][]token{nil}
	for _, t := range it.Tokens() {
		for i, s := range strings.Split(t.Value, "\n") {
			if i > 0 {
				lines = append(lines, nil)
			}
			if s != "" {
				lines[len(lines)-1] = append(lines[len(lines)-1], token{s, t.Type})
			}
		}
	}
	return lines
}

// Printable makes text safe to show on one line of the terminal. It expands tabs, so a line's width is known, and drops control characters that would upset the terminal.
func Printable(s string) string {
	s = strings.ReplaceAll(s, "\t", "    ")
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "�"))
}

// parseDiff turns git's unified diff into numbered lines. The file headers are dropped, since the view already names
// the file, unless there is nothing else to show (a binary file, or a rename without edits).
func parseDiff(raw []string) []line {
	var out []line
	oldN, newN, oldLeft, newLeft := 0, 0, 0, 0
	seenHunk := false
	for _, s := range raw {
		inHunk := oldLeft > 0 || newLeft > 0
		switch {
		case !inHunk && strings.HasPrefix(s, "@@"):
			if !seenHunk {
				out, seenHunk = nil, true
			}
			oldN, oldLeft, newN, newLeft = hunkRange(s)
			out = append(out, line{kind: lineHunk, text: Printable(s)})
		case strings.HasPrefix(s, "\\"):
			out = append(out, line{kind: lineNote, text: Printable(s)})
		case inHunk && strings.HasPrefix(s, "-"):
			out = append(out, line{kind: lineDel, text: Printable(s[1:]), old: oldN})
			oldN++
			oldLeft--
		case inHunk && strings.HasPrefix(s, "+"):
			out = append(out, line{kind: lineAdd, text: Printable(s[1:]), new: newN})
			newN++
			newLeft--
		case inHunk:
			out = append(out, line{text: Printable(strings.TrimPrefix(s, " ")), old: oldN, new: newN})
			oldN++
			newN++
			oldLeft--
			newLeft--
		case !seenHunk || strings.HasPrefix(s, "diff --git") || strings.HasPrefix(s, "Binary files"):
			out = append(out, line{kind: lineNote, text: Printable(s)})
		}
	}
	return out
}

// hunkRange reads "@@ -oldStart,oldCount +newStart,newCount @@"; a missing count means 1.
func hunkRange(s string) (oldStart, oldCount, newStart, newCount int) {
	oldCount, newCount = 1, 1
	if f := strings.Fields(s); len(f) >= 3 {
		fmt.Sscanf(f[1], "-%d,%d", &oldStart, &oldCount)
		fmt.Sscanf(f[2], "+%d,%d", &newStart, &newCount)
	}
	return
}

// markChangedWords finds the differing part of each removed line and the added line that takes its place.
func markChangedWords(lines []line) {
	for i := 0; i < len(lines); {
		if lines[i].kind != lineDel {
			i++
			continue
		}
		adds := i
		for adds < len(lines) && lines[adds].kind == lineDel {
			adds++
		}
		end := adds
		for end < len(lines) && lines[end].kind == lineAdd {
			end++
		}
		for d, a := i, adds; d < adds && a < end; d, a = d+1, a+1 {
			from, dTo, aTo := changedRange([]rune(lines[d].text), []rune(lines[a].text))
			lines[d].emphFrom, lines[d].emphTo = from, dTo
			lines[a].emphFrom, lines[a].emphTo = from, aTo
		}
		i = end
	}
}

// changedRange returns where two versions of a line differ, widened to whole words: from..aTo in a and from..bTo in b.
// It returns an empty range when the lines have too little in common for that to mean anything.
func changedRange(a, b []rune) (from, aTo, bTo int) {
	word := func(s []rune, i int) bool {
		return i >= 0 && i < len(s) && (unicode.IsLetter(s[i]) || unicode.IsDigit(s[i]) || s[i] == '_')
	}
	for from < len(a) && from < len(b) && a[from] == b[from] {
		from++
	}
	for word(a, from-1) && (word(a, from) || word(b, from)) {
		from--
	}
	aTo, bTo = len(a), len(b)
	for aTo > from && bTo > from && a[aTo-1] == b[bTo-1] {
		aTo--
		bTo--
	}
	for word(a, aTo) && (word(a, aTo-1) || word(b, bTo-1)) {
		aTo++
		bTo++
	}
	same := len(strings.ReplaceAll(string(a[:from])+string(a[aTo:]), " ", ""))
	longest := max(len(strings.ReplaceAll(string(a), " ", "")), len(strings.ReplaceAll(string(b), " ", "")))
	if same*3 < longest {
		return 0, 0, 0
	}
	return from, aTo, bTo
}
