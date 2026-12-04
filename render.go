package miniprompt

import (
	"strings"
	"unicode"
)

// optionIndent is the indent before the pointer or its padding, shared by the
// list widgets Select and MultiSelect.
const optionIndent = "  "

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
// row. cursorHidden hides the hardware cursor while the frame is shown.
// footer, when not empty, is drawn on one plain-text row below lines;
// prepareFrame flattens and cuts it to width. footerSGR, when not empty, is the
// style screen.draw wraps that row in after the footer is prepared, so styling
// never affects the width.
type frame struct {
	lines        []string
	cursorRow    int
	cursorCol    int
	cursorHidden bool
	footer       string
	footerSGR    Style
}

// rows reports how many screen rows the frame occupies, at least one.
func (f frame) rows() int {
	n := len(f.lines)
	if f.footer != "" {
		n++
	}

	return max(n, 1)
}

// prepareLine returns s ready to draw on one row: control runes are flattened
// to spaces and the result is cut to cols-1 cells, leaving the last cell empty
// so the row cannot trigger a deferred wrap.
func prepareLine(s string, cols int) string {
	return cut(oneLine(s), cols-1)
}

// prepareFrame returns f ready to draw: its footer is prepared with
// prepareLine. That keeps a widget footer from triggering a deferred wrap or
// adding a row, which would shift the rest of the block.
//
// It is the single place a footer is prepared, so the initial draw, every
// redraw and a rejected submit all cut the footer exactly once.
func prepareFrame(f frame, cols int) frame {
	f.footer = prepareLine(f.footer, cols)
	return f
}

// prepareFinal returns the transcript rows ready to draw: each line is
// prepared with prepareLine. A long value therefore cannot wrap and shift the
// block; the transcript may show a cut value, but the value returned to the
// caller is never cut.
func prepareFinal(lines []string, cols int) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = prepareLine(line, cols)
	}

	return out
}

// rowText cuts a, b and c together to limit cells and returns the part of each
// that survives. Cutting them as one string keeps the plain layout: the first
// rune that does not fit ends the row, and the byte offsets show where each
// part stops, so each part can be wrapped in its own Style afterwards.
//
// The parts must be plain text: cut measures cells, and an SGR sequence would
// be counted as cells.
func rowText(limit int, a, b, c string) (pa, pb, pc string) {
	s := cut(a+b+c, limit)

	pa = s[:min(len(a), len(s))]
	s = s[len(pa):]
	pb = s[:min(len(b), len(s))]
	pc = s[len(pb):]

	return pa, pb, pc
}

// rowLine renders one row from three plain parts with one Style each. The parts
// are cut to limit cells first, so a style never changes the layout. When no
// part is styled, which is the default, the row is cut as one string and no
// part is wrapped.
func rowLine(limit int, a, b, c string, sa, sb, sc Style) string {
	if sa == "" && sb == "" && sc == "" {
		return cut(a+b+c, limit)
	}

	pa, pb, pc := rowText(limit, a, b, c)

	return sa.wrap(pa) + sb.wrap(pb) + sc.wrap(pc)
}

// headerLine renders the header shared by every prompt, cut to limit cells,
// with the glyph and the label in their own styles.
func headerLine(g Glyphs, label string, st styles, limit int) string {
	return rowLine(limit, glyphText(g.Pending, "?"), oneLine(label), "", st.pending, st.label, "")
}

// headerRow renders the header row Input and Password share: the glyph, the
// label and the space before the line, cut to limit cells. It returns the row
// and its width in cells, because a styled row cannot be measured with
// displayWidth.
func headerRow(g Glyphs, label string, st styles, limit int) (header string, width int) {
	glyph := glyphText(g.Pending, "?")
	label = oneLine(label)

	if st.pending == "" && st.label == "" {
		header = cut(glyph+label+" ", limit)
		return header, displayWidth(header)
	}

	pg, pl, ps := rowText(limit, glyph, label, " ")
	header = st.pending.wrap(pg) + st.label.wrap(pl) + ps

	return header, displayWidth(pg) + displayWidth(pl) + displayWidth(ps)
}

// doneText renders the final line left in the transcript after a submit.
// label and value are flattened to one line. A non-empty label gets one colon;
// an empty label is omitted, leaving the glyph and value.
func doneText(g Glyphs, label, value string) string {
	label = oneLine(label)
	value = oneLine(value)

	if label == "" {
		return glyphText(g.Done, "✓") + value
	}

	if !strings.HasSuffix(label, ":") {
		label += ":"
	}

	return glyphText(g.Done, "✓") + label + " " + value
}

// failText renders the footer for a rejected submit.
//
// The message is flattened to one line; prepareFrame cuts it to the terminal
// width, so a validator returning a multi-line message cannot break the block.
func failText(g Glyphs, err error) string {
	return glyphText(g.Fail, "✗") + oneLine(err.Error())
}

// optionPointer returns the prefix that marks the cursor row: it defaults to
// "> ", gains a trailing space when missing, and is cut to cols-1 cells.
func optionPointer(pointer string, cols int) string {
	pointer = oneLine(pointer)
	if pointer == "" {
		pointer = "> "
	} else if !strings.HasSuffix(pointer, " ") {
		pointer += " "
	}

	return cut(pointer, max(cols-1, 0))
}

// optionPad returns spaces as wide as pointer, so a row without the cursor
// lines up with the cursor row.
func optionPad(pointer string) string {
	return strings.Repeat(" ", displayWidth(pointer))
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

// scrollOffset returns the index of the first visible option in a window of
// maxItems rows.
//
// The selection keeps at least one row of context above and below while the
// list is longer than the window, so the block scrolls once the cursor reaches
// the middle instead of pinning it to the bottom row. The window still stops at
// the first and last option, so context is only guaranteed in the middle of the
// list.
//
// A window with no rows, or one that already fits every option, starts at 0.
func scrollOffset(selected, maxItems, total int) int {
	if maxItems <= 0 || total <= maxItems {
		return 0
	}

	return min(
		max(selected-(maxItems-1)/2, 0),
		total-maxItems,
	)
}
