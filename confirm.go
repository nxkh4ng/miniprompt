package miniprompt

import (
	"io"
	"os"
)

// Confirm asks a yes-or-no question.
//
// The block is one row: the pending glyph, the label as written, and a hint
// such as "(y/N)" whose capital letter marks the default answer. Pressing y or
// n submits at once, Enter submits Default, and Ctrl+C cancels. Case does not
// matter, so Y and N answer too; any other key leaves the prompt open.
//
// The result is true for yes and false for no. The final transcript line is
// "✓ Label: Yes" or "✓ Label: No". Label is drawn as written, so write the
// question mark yourself: Label: "Continue?".
//
// The zero value asks an empty question and defaults to no.
type Confirm struct {
	// Theme selects the style of each part of the prompt.
	Theme Theme

	// Glyphs customise the pending, done and fail symbols.
	Glyphs Glyphs

	// Label is drawn after the pending glyph, as written.
	Label string

	// Default is the answer Enter submits and the one the hint marks with a
	// capital letter.
	Default bool
}

// Run prompts on os.Stdin and os.Stdout.
func (c Confirm) Run() (bool, error) {
	return c.RunWith(os.Stdin, os.Stdout)
}

// RunWith runs the prompt on r and w.
//
// Both streams must be terminals: a prompt is a live, full-duplex session and
// there is no pipe fallback, so scripts and CI get ErrNotTerminal instead of a
// silent answer.
func (c Confirm) RunWith(r io.Reader, w io.Writer) (bool, error) {
	rf, wf, ok := terminalFiles(r, w)
	if !ok {
		return false, ErrNotTerminal
	}

	return liveSession(rf, wf, newConfirmWidget(c))
}

// confirmWidget adapts Confirm to the widget interface the driver runs.
type confirmWidget struct {
	st     styles
	in     Confirm
	answer bool
}

func newConfirmWidget(in Confirm) *confirmWidget {
	return &confirmWidget{in: in, st: in.Theme.resolve()}
}

// view draws one row: the header and the answer hint. Confirm never paginates,
// so it ignores rows, and the answer is taken on the next key, so the hardware
// cursor stays hidden like Select's.
func (w *confirmWidget) view(cols, _ int) frame {
	hint := "(y/N)"
	if w.in.Default {
		hint = "(Y/n)"
	}

	sep := ""
	if w.in.Label != "" {
		sep = " "
	}

	line := rowLine(
		max(cols-1, 0),
		glyphText(w.in.Glyphs.Pending, "?"),
		oneLine(w.in.Label),
		sep+hint,
		w.st.pending,
		w.st.label,
		"",
	)

	return frame{
		lines:        []string{line},
		cursorHidden: true,
	}
}

// handle takes the answer. y and n submit at once, Enter submits Default, and
// Ctrl+C cancels. Any other key leaves the prompt open.
func (w *confirmWidget) handle(ev event) action {
	switch ev.kind {
	case evRune:
		switch ev.r {
		case 'y', 'Y':
			w.answer = true
			return actSubmit
		case 'n', 'N':
			w.answer = false
			return actSubmit
		}
	case evEnter:
		w.answer = w.in.Default
		return actSubmit
	case evInterrupt:
		return actCancel
	}

	return actRedraw
}

// submit returns the answer handle chose.
func (w *confirmWidget) submit() (bool, error) {
	return w.answer, nil
}

// final leaves one transcript line: "✓ Label: Yes" or "✓ Label: No".
func (w *confirmWidget) final(v bool) []string {
	value := "No"
	if v {
		value = "Yes"
	}

	return []string{doneText(w.in.Glyphs, w.in.Label, value)}
}

// glyphs returns the leading symbols drawn in each prompt state.
func (w *confirmWidget) glyphs() Glyphs {
	return w.in.Glyphs
}

func (w *confirmWidget) styles() styles {
	return w.st
}
