package miniprompt

import (
	"strings"
	"unicode"
)

// Glyphs are the leading symbols for the three states every prompt shares:
// waiting for input, accepted, and rejected.
//
// The zero value draws "? ", "✓ " and "✗ ". A single space (" ") hides the
// glyph; any other value is drawn followed by one space. Fields are plain
// text: control runes are replaced with spaces when drawn, and ANSI escapes
// are not supported.
//
// Glyphs does not cover a widget's own symbols; those belong to the widget,
// because they describe content, not prompt state.
type Glyphs struct {
	Pending string
	Done    string
	Fail    string
}

// frame is one rendered prompt block.
//
// lines holds one entry per row and may contain ANSI styling. cursorRow and
// cursorCol are 0-based: cursorRow indexes lines, cursorCol is a cell in that
// row. footer, when not empty, is drawn on one plain-text row below lines;
// prepareFrame flattens and cuts it to width.
type frame struct {
	lines     []string
	cursorRow int
	cursorCol int
	footer    string
}

// rows reports how many screen rows the frame occupies, at least one.
func (f frame) rows() int {
	n := len(f.lines)
	if f.footer != "" {
		n++
	}

	return max(n, 1)
}

// prepareFrame returns f ready to draw: its footer is flattened to one line
// and cut to cols-1 cells. That keeps a widget footer from triggering a
// deferred wrap or adding a row, which would shift the rest of the block.
//
// It is the single place a footer is prepared, so the initial draw, every
// redraw and a rejected submit all cut the footer exactly once.
func prepareFrame(f frame, cols int) frame {
	f.footer = cut(oneLine(f.footer), cols-1)
	return f
}

// headerText renders the first line shared by every prompt:
// the pending glyph followed by the label, flattened to one line.
//
// It has no trailing space, so a widget decides whether its content needs one.
func headerText(g Glyphs, label string) string {
	return glyphText(g.Pending, "?") + oneLine(label)
}

// doneText renders the final line left in the transcript after a submit.
// label and value are flattened to one line.
func doneText(g Glyphs, label, value string) string {
	return glyphText(g.Done, "✓") + oneLine(label) + " " + oneLine(value)
}

// failText renders the footer for a rejected submit.
//
// The message is flattened to one line; prepareFrame cuts it to the terminal
// width, so a validator returning a multi-line message cannot break the block.
func failText(g Glyphs, err error) string {
	return glyphText(g.Fail, "✗") + oneLine(err.Error())
}

// oneLine replaces control runes with spaces so a message containing
// a newline or tab cannot break the block layout.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

// glyphText returns one glyph followed by a space.
//
// An empty glyph uses def; a single space hides the glyph. Control runes are
// flattened to spaces first, so a tab glyph counts as a space and is hidden.
func glyphText(g, def string) string {
	g = oneLine(g)

	switch g {
	case "":
		return def + " "
	case " ":
		return ""
	default:
		return g + " "
	}
}
