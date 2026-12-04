package miniprompt

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// MultiSelect prompts the user to pick any number of Options.
//
// Space toggles the checkbox on the current option, Up and Down move the
// cursor, Home and End jump to the first and last option, Enter submits and
// Ctrl+C cancels. The hardware cursor is hidden; the pointer marks the current
// option. Options are rendered with fmt.Sprint, so implement fmt.Stringer for a
// custom label.
//
// The result holds the picked values in Options order, not toggle order, and is
// nil when nothing is picked. Validate, when set, runs on submit with the
// picked values; returning an error keeps the prompt open and shows the message
// under it. Toggling is never blocked by Validate. The final line is
// "✓ Label: a, b", or "✓ Label: (none)" when the result is empty.
//
// The zero value has no options and Run returns ErrNoOptions. A multi-select
// needs at least three terminal rows to show the header and one option.
type MultiSelect[T any] struct {
	// Theme selects the style of each part of the prompt.
	Theme Theme

	// Glyphs customise the pending, done and fail symbols.
	Glyphs Glyphs

	// Label is shown on the header row, followed by a colon when non-empty.
	Label string

	// Options are the values the user can choose from.
	Options []T

	// MaxItems limits how many option rows are visible at once. Zero or a
	// negative value means automatic: fill the rows the terminal allows. A
	// value larger than the terminal allows is capped by the terminal. The
	// list scrolls so the current option stays near the middle, with options
	// visible above and below it.
	MaxItems int

	// Pointer is the prefix before the current option. It defaults to "> ".
	// A trailing space is added if missing, so "→" draws as "→ ". Other
	// options are padded with spaces to the same width. Set Pointer to a
	// single space to hide the marker.
	Pointer string

	// Box customises the checked and unchecked marks.
	Box Box

	// Validate, when set, is called on submit with the picked values in
	// Options order. Returning an error keeps the prompt open and shows the
	// message under it. It receives nil when nothing is picked.
	Validate func([]T) error
}

// Box customises the two checkbox marks MultiSelect draws before each option.
//
// The zero value draws "[x]" and "[ ]". An empty field also draws its default;
// a single space (" ") hides that mark. Both marks are padded to the same
// width and followed by one space, so the labels stay aligned. When both marks
// are hidden the checkbox column disappears and the option starts right after
// the pointer.
//
// Marks are plain text: control runes are replaced with spaces, and ANSI
// escapes are shown as literal characters.
type Box struct {
	// Checked is the mark drawn on a picked option. Empty means "[x]".
	Checked string

	// Unchecked is the mark drawn on an unpicked option. Empty means "[ ]".
	Unchecked string
}

// Run prompts on os.Stdin and os.Stdout.
func (m MultiSelect[T]) Run() ([]T, error) {
	return m.RunWith(os.Stdin, os.Stdout)
}

// RunWith runs the prompt on r and w.
//
// Both streams must be terminals. If Options is empty, RunWith returns
// ErrNoOptions before checking the streams.
func (m MultiSelect[T]) RunWith(r io.Reader, w io.Writer) ([]T, error) {
	if len(m.Options) == 0 {
		return nil, ErrNoOptions
	}

	rf, wf, ok := terminalFiles(r, w)
	if !ok {
		return nil, ErrNotTerminal
	}

	return liveSession(rf, wf, newMultiSelectWidget(m))
}

// multiSelectWidget adapts MultiSelect to the widget interface the driver runs.
type multiSelectWidget[T any] struct {
	in       MultiSelect[T]
	selected int
	st       styles

	// picked[i] reports whether Options[i] is checked.
	picked []bool
}

// newMultiSelectWidget sizes the checkbox state to the options.
func newMultiSelectWidget[T any](in MultiSelect[T]) *multiSelectWidget[T] {
	return &multiSelectWidget[T]{
		in:     in,
		st:     in.Theme.resolve(),
		picked: make([]bool, len(in.Options)),
	}
}

// view draws the header and the visible options. The viewport is derived from
// selected and rows, so view never mutates the widget. scrollOffset keeps the
// selection near the middle, so a scrolled list shows options above and below
// it. The hardware cursor is hidden; the pointer is the only visual cursor.
func (w *multiSelectWidget[T]) view(cols, rows int) frame {
	maxItems := min(
		max(rows-2, 0),
		len(w.in.Options),
	)
	if w.in.MaxItems > 0 {
		maxItems = min(maxItems, w.in.MaxItems)
	}

	offset := scrollOffset(w.selected, maxItems, len(w.in.Options))
	pointer := optionPointer(w.in.Pointer, cols)
	pad := optionPad(pointer)
	checked, unchecked := w.in.Box.marks()

	label := w.in.Label
	if label != "" && !strings.HasSuffix(label, ":") {
		label += ":"
	}

	lines := make([]string, 0, 1+maxItems)
	lines = append(
		lines,
		headerLine(
			w.in.Glyphs,
			label,
			w.st,
			max(cols-1, 0),
		),
	)

	for i := offset; i < len(w.in.Options) && len(lines) <= maxItems; i++ {
		prefix := optionIndent + pad
		prefixStyle := Style("")
		textStyle := w.st.option

		if i == w.selected {
			prefix = optionIndent + pointer
			prefixStyle = w.st.pointer
			textStyle = w.st.selected
		}

		box := unchecked
		boxStyle := w.st.unchecked
		if w.picked[i] {
			box = checked
			boxStyle = w.st.checked
		}

		lines = append(lines, rowLine(
			max(cols-1, 0),
			prefix,
			box,
			oneLine(fmt.Sprint(w.in.Options[i])),
			prefixStyle,
			boxStyle,
			textStyle,
		))
	}

	cursorRow := 0
	cursorCol := 0
	if maxItems > 0 && len(w.in.Options) > 0 {
		cursorRow = 1 + w.selected - offset
		cursorCol = min(
			displayWidth(optionIndent+pointer),
			max(cols-1, 0),
		)
	}

	return frame{
		lines:        lines,
		cursorRow:    cursorRow,
		cursorCol:    cursorCol,
		cursorHidden: true,
	}
}

// handle moves the cursor and toggles checkboxes. Up/Down clamp at the ends;
// Space toggles the current option; Enter submits and Ctrl+C cancels.
func (w *multiSelectWidget[T]) handle(ev event) action {
	switch ev.kind {
	case evUp:
		if w.selected > 0 {
			w.selected--
		}
	case evDown:
		if w.selected < len(w.in.Options)-1 {
			w.selected++
		}
	case evHome:
		w.selected = 0
	case evEnd:
		if n := len(w.in.Options); n > 0 {
			w.selected = n - 1
		}
	case evRune:
		if ev.r == ' ' && w.selected >= 0 && w.selected < len(w.picked) {
			w.picked[w.selected] = !w.picked[w.selected]
		}
	case evEnter:
		return actSubmit
	case evInterrupt:
		return actCancel
	}

	return actRedraw
}

// submit returns the picked values in Options order, then runs Validate. The
// result is nil when nothing is picked. The options are checked again so a
// widget with no options cannot panic.
func (w *multiSelectWidget[T]) submit() ([]T, error) {
	if len(w.in.Options) == 0 {
		return nil, ErrNoOptions
	}

	var picked []T
	for i, opt := range w.in.Options {
		if w.picked[i] {
			picked = append(picked, opt)
		}
	}

	if w.in.Validate != nil {
		if err := w.in.Validate(picked); err != nil {
			return nil, err
		}
	}

	return picked, nil
}

// final leaves one transcript line: "✓ Label: a, b", or "✓ Label: (none)".
func (w *multiSelectWidget[T]) final(v []T) []string {
	return []string{
		doneText(w.in.Glyphs, w.in.Label, multiValue(v)),
	}
}

// glyphs returns the leading symbols drawn in each prompt state.
func (w *multiSelectWidget[T]) glyphs() Glyphs {
	return w.in.Glyphs
}

func (w *multiSelectWidget[T]) styles() styles {
	return w.st
}

// multiValue formats picked for the transcript: values joined with ", ", or
// "(none)" when empty.
func multiValue[T any](v []T) string {
	if len(v) == 0 {
		return "(none)"
	}

	parts := make([]string, len(v))
	for i, item := range v {
		parts[i] = fmt.Sprint(item)
	}

	return strings.Join(parts, ", ")
}

// marks returns the checked and unchecked marks padded to a common width and
// followed by one space. When both marks are hidden it returns empty strings,
// so the option starts right after the pointer.
func (b Box) marks() (checked, unchecked string) {
	c := boxMark(b.Checked, "[x]")
	u := boxMark(b.Unchecked, "[ ]")

	width := max(displayWidth(c), displayWidth(u))
	if width == 0 {
		return "", ""
	}

	return padTo(c, width) + " ", padTo(u, width) + " "
}

// boxMark returns mark, defaulting to def when empty and to "" when mark is a
// single space (hidden). Control runes are flattened to spaces.
func boxMark(mark, def string) string {
	mark = oneLine(mark)

	switch mark {
	case "":
		return def
	case " ":
		return ""
	default:
		return mark
	}
}

// padTo right-pads s with spaces until it is width cells wide. It pads by
// display width, not byte length, so a wide rune keeps the column aligned.
func padTo(s string, width int) string {
	if n := width - displayWidth(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}
