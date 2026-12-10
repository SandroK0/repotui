package diff

import "strings"

// row is one line of the side-by-side view, as indexes into the unified lines. A side with no line is -1.
// Hunk headers and notes span both columns and have the same index on both sides.
type row struct {
	left, right int
}

// src is the first unified line the row came from, to keep the scroll position when toggling.
func (r row) src() int {
	if r.left >= 0 {
		return r.left
	}
	return r.right
}

// sideBySide pairs a unified diff's lines into rows: context on both sides, and each run of removed lines next to
// the added lines that follow it.
func sideBySide(lines []line) []row {
	var rows []row
	var dels, adds []int
	flush := func() {
		for i := range max(len(dels), len(adds)) {
			r := row{-1, -1}
			if i < len(dels) {
				r.left = dels[i]
			}
			if i < len(adds) {
				r.right = adds[i]
			}
			rows = append(rows, r)
		}
		dels, adds = nil, nil
	}
	for i, l := range lines {
		switch l.kind {
		case lineDel:
			if len(adds) > 0 {
				flush()
			}
			dels = append(dels, i)
		case lineAdd:
			adds = append(adds, i)
		default:
			// "\ No newline at end of file" only makes sense in the unified view.
			if l.kind == lineNote && strings.HasPrefix(l.text, "\\") {
				continue
			}
			flush()
			rows = append(rows, row{i, i})
		}
	}
	flush()
	return rows
}
