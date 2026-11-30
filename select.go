package miniprompt

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// selectOptionIndent is the indent before the pointer or its padding.
const selectOptionIndent = "  "

// ErrNoOptions is returned when Select has no options.
var ErrNoOptions = errors.New("miniprompt: no options")

// Select prompts the user to choose one of Options.
//
// Options are rendered with fmt.Sprint. A value type that implements
// fmt.Stringer controls how it appears; there is no per-option label function.
// A non-empty Label is followed by a colon on the header, and the final line
// uses the same "✓ Label: value" form as Input.
//
// Up and Down move the selection, Home and End jump to the first and last
// option, Enter submits and Ctrl+C cancels. PageUp and PageDown are not
// handled yet. The hardware cursor is hidden; the pointer marks the selection.
//
// The zero value has no options and Run returns ErrNoOptions. A select needs
// at least three terminal rows to show the header and one option.
type Select[T any] struct {
	// Glyphs customise the pending, done and fail symbols.
	Glyphs Glyphs

	// Label is shown on the header row, followed by a colon when non-empty.
	Label string

	// Options are the values the user can choose from. The first option is
	// selected initially.
	Options []T

	// MaxItems limits how many option rows are visible at once. Zero or a
	// negative value means automatic: fill the rows the terminal allows. A
	// value larger than the terminal allows is capped by the terminal.
	MaxItems int

	// Pointer is the prefix before the selected option. It defaults to "> ".
	// A trailing space is added if missing, so "→" draws as "→ ". Other
	// options are padded with spaces to the same width. Set Pointer to a
	// single space to hide the marker.
	Pointer string
}

// Run prompts on os.Stdin and os.Stdout.
func (s Select[T]) Run() (T, error) {
	return s.RunWith(os.Stdin, os.Stdout)
}

// RunWith runs the prompt on r and w.
//
// Both streams must be terminals. If Options is empty, RunWith returns
// ErrNoOptions before checking the streams.
func (s Select[T]) RunWith(r io.Reader, w io.Writer) (T, error) {
	var zero T

	if len(s.Options) == 0 {
		return zero, ErrNoOptions
	}

	rf, wf, ok := terminalFiles(r, w)
	if !ok {
		return zero, ErrNotTerminal
	}

	return liveSession(rf, wf, newSelectWidget(s))
}

// selectWidget adapts Select to the widget interface the driver runs.
type selectWidget[T any] struct {
	in       Select[T]
	selected int
}

func newSelectWidget[T any](in Select[T]) *selectWidget[T] {
	return &selectWidget[T]{in: in}
}

// view draws the header and the visible options. The viewport is derived from
// selected and rows, so view never mutates the widget. The hardware cursor is
// hidden; the pointer is the only visual cursor.
func (w *selectWidget[T]) view(cols, rows int) frame {
	maxItems := min(
		max(rows-2, 0),
		len(w.in.Options),
	)
	if w.in.MaxItems > 0 {
		maxItems = min(maxItems, w.in.MaxItems)
	}

	offset := 0
	if maxItems > 0 && len(w.in.Options) > maxItems {
		offset = min(
			max(w.selected-maxItems+1, 0),
			len(w.in.Options)-maxItems,
		)
	}

	pointer := oneLine(w.in.Pointer)
	if pointer == "" {
		pointer = "> "
	} else if !strings.HasSuffix(pointer, " ") {
		pointer += " "
	}
	pointer = cut(pointer, max(cols-1, 0))
	pad := strings.Repeat(" ", displayWidth(pointer))

	label := w.in.Label
	if label != "" && !strings.HasSuffix(label, ":") {
		label += ":"
	}

	lines := make([]string, 0, 1+maxItems)
	lines = append(
		lines,
		prepareLine(
			headerText(w.in.Glyphs, label),
			cols,
		),
	)

	for i := offset; i < len(w.in.Options) && len(lines) <= maxItems; i++ {
		prefix := selectOptionIndent + pad
		if i == w.selected {
			prefix = selectOptionIndent + pointer
		}

		lines = append(
			lines,
			prepareLine(
				prefix+fmt.Sprint(w.in.Options[i]),
				cols,
			),
		)
	}

	cursorRow := 0
	cursorCol := 0
	if maxItems > 0 && len(w.in.Options) > 0 {
		cursorRow = 1 + w.selected - offset
		cursorCol = min(
			displayWidth(selectOptionIndent+pointer),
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

// handle moves the selection. Up/Down clamp at the ends; PageUp/PageDown,
// Left/Right and Tab are intentionally not handled yet.
func (w *selectWidget[T]) handle(ev event) action {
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
	case evEnter:
		return actSubmit
	case evInterrupt:
		return actCancel
	}

	return actRedraw
}

// submit returns the selected value. The options are checked again so a
// widget with no options cannot panic.
func (w *selectWidget[T]) submit() (T, error) {
	var zero T

	if len(w.in.Options) == 0 {
		return zero, ErrNoOptions
	}

	if w.selected < 0 || w.selected >= len(w.in.Options) {
		return zero, ErrNoOptions
	}

	return w.in.Options[w.selected], nil
}

// final leaves one transcript line: "✓ Label: value".
func (w *selectWidget[T]) final(v T) []string {
	return []string{
		doneText(w.in.Glyphs, w.in.Label, fmt.Sprint(v)),
	}
}

func (w *selectWidget[T]) glyphs() Glyphs {
	return w.in.Glyphs
}
