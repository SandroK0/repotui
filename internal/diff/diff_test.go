package diff

import (
	"strings"
	"testing"

	"github.com/SandroK0/repotui/internal/git"
	"github.com/alecthomas/chroma/v2"
	"github.com/charmbracelet/lipgloss"
)

func TestDiffIsHighlightedFromTheWholeFile(t *testing.T) {
	// The hunk doesn't include the "<?php" that makes the rest PHP.
	src := "<?php\n" + strings.Repeat("\n", 20) + "return 1;\n"
	d := New(git.FileDiff{
		OldPath: "a.php", Path: "a.php",
		Before: src, After: strings.Replace(src, "1;", "22;", 1),
		Patch: []string{"@@ -22 +22 @@", "-return 1;", "+return 22;"},
	})

	if d.Added != 1 || d.Deleted != 1 {
		t.Errorf("counts +%d -%d", d.Added, d.Deleted)
	}
	for _, l := range d.lines[1:] {
		if len(l.tokens) == 0 || l.tokens[0].text != "return" || !l.tokens[0].kind.InCategory(chroma.Keyword) {
			t.Errorf("%q tokens: %+v", l.text, l.tokens)
		}
	}
}

func TestRenderFillsItsSpaceExactly(t *testing.T) {
	d := New(git.FileDiff{Path: "x", Patch: []string{
		"@@ -1,2 +1,3 @@", " keep \x1b[31m\tthis", "-" + strings.Repeat("日本 ", 60), "+short", "+more\r",
	}})
	for _, theme := range Themes {
		for _, layout := range []Layout{Unified, SideBySide} {
			for _, size := range [][3]int{{40, 2, 0}, {41, 12, 0}, {120, 12, 0}, {40, 4, 15}, {120, 4, 85}, {41, 4, 1}, {41, 4, 99}} {
				out := d.Render(theme, layout, size[2], 1, size[0], size[1])
				if len(out) != size[1] {
					t.Errorf("%v: %d lines", size, len(out))
				}
				for _, l := range out {
					if lipgloss.Width(l) != size[0] {
						t.Errorf("%v: line is %d wide: %q", size, lipgloss.Width(l), l)
					}
				}
			}
		}
	}
}

func TestConvertKeepsTheSamePartOfTheFile(t *testing.T) {
	d := New(git.FileDiff{Patch: []string{"@@ -1,3 +1,3 @@", "-a", "-b", "+c", "+d", " tail"}})

	if got := d.Convert(5, Unified, SideBySide); got != 3 {
		t.Errorf("tail in side by side: %d", got)
	}
	if got := d.Convert(3, SideBySide, Unified); got != 5 {
		t.Errorf("tail in unified: %d", got)
	}
}

func TestParseDiffTreatsDashesInsideAHunkAsContent(t *testing.T) {
	got := parseDiff([]string{
		"diff --git a/q.sql b/q.sql", "index 1..2", "--- a/q.sql", "+++ b/q.sql",
		"@@ -1,2 +1 @@", "--- old comment", " keep",
	})
	if len(got) != 3 || got[1].kind != lineDel || got[1].text != "-- old comment" || got[2].new != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestChangedRangeCoversWholeWords(t *testing.T) {
	a, b := "return oldName(x)", "return oldThing(x)"
	from, aTo, bTo := changedRange([]rune(a), []rune(b))
	if a[from:aTo] != "oldName" || b[from:bTo] != "oldThing" {
		t.Errorf("got %q and %q", a[from:aTo], b[from:bTo])
	}
	if _, to, _ := changedRange([]rune("alpha"), []rune("something else")); to != 0 {
		t.Errorf("unrelated lines marked up to %d", to)
	}
}

func TestSideBySidePairsRemovedWithAddedLines(t *testing.T) {
	lines := parseDiff([]string{
		"@@ -10,4 +10,5 @@ func x",
		" keep",
		"-old a",
		"-old b",
		"+new a",
		"+new b",
		"+new c",
		"\\ No newline at end of file",
		" tail",
	})
	rows := sideBySide(lines)

	want := []row{{0, 0}, {1, 1}, {2, 4}, {3, 5}, {-1, 6}, {8, 8}}
	if len(rows) != len(want) {
		t.Fatalf("got %+v", rows)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d: got %+v, want %+v", i, rows[i], want[i])
		}
	}
}

func TestFileLineIsTheChangedFilesLine(t *testing.T) {
	d := New(git.FileDiff{Patch: []string{"@@ -10,3 +20,3 @@", " a", "-b", "+c", " d"}})

	for _, tc := range []struct {
		pos    int
		layout Layout
		want   int
	}{
		{0, Unified, 20}, // the hunk header goes to the line after it
		{1, Unified, 20},
		{2, Unified, 21}, // a removed line goes to the line that replaced it
		{4, Unified, 22},
		{2, SideBySide, 21},
		{99, Unified, 22},
	} {
		if got := d.FileLine(tc.pos, tc.layout); got != tc.want {
			t.Errorf("line %d of %v: %d, want %d", tc.pos, tc.layout, got, tc.want)
		}
	}
}

func TestPlainDiffHasNoSyntax(t *testing.T) {
	f := git.FileDiff{Path: "a.go", After: "package a\n", Patch: []string{"@@ -0,0 +1 @@", "+package a"}}

	if got := Plain(f).lines[1].tokens; got != nil {
		t.Fatalf("tokens %+v", got)
	}
	if got := New(f).lines[1].tokens; got == nil {
		t.Fatal("New should highlight")
	}
	if Slow(f) || !Slow(git.FileDiff{After: strings.Repeat("x", 200<<10)}) {
		t.Fatal("Slow is wrong about file size")
	}
}
