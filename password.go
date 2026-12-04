package miniprompt

import (
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

// Password prompts for a line of text without showing what is typed.
//
// Mask sets what is drawn for each rune. Its zero value draws nothing, like
// sudo or ssh; any other value is drawn once per typed rune. The line is
// edited with the same keys as Input. Placeholder is drawn dim while the line
// is empty, and Validate runs on submit.
//
// Run returns the plain password. The final transcript line shows "(empty)",
// "(hidden)" or the repeated mask, never the password itself.
//
// The zero value is ready to use and hides the input.
type Password struct {
	// Theme selects the style of each part of the prompt.
	Theme Theme

	// Glyphs customise the pending, done and fail symbols.
	Glyphs Glyphs

	// Label is shown after the pending glyph.
	Label string

	// Placeholder is a dim hint shown while the line is empty.
	Placeholder string

	// Mask is drawn once per typed rune. The zero value hides the input
	// entirely, like sudo or ssh; any other value is used as the mask.
	Mask rune

	// Validate, when set, is called on submit. Returning an error keeps the
	// prompt open and shows the message under it.
	Validate func(string) error
}

// Run prompts on os.Stdin and os.Stdout.
func (p Password) Run() (string, error) {
	return p.RunWith(os.Stdin, os.Stdout)
}

// RunWith runs the prompt on r and w.
//
// Both streams must be terminals: a prompt is a live, full-duplex session and
// there is no pipe fallback, so scripts and CI get ErrNotTerminal instead of a
// silent empty value.
func (p Password) RunWith(r io.Reader, w io.Writer) (string, error) {
	rf, wf, ok := terminalFiles(r, w)
	if !ok {
		return "", ErrNotTerminal
	}

	return liveSession(rf, wf, newPasswordWidget(p))
}

// passwordWidget adapts Password to the widget interface the driver runs.
type passwordWidget struct {
	in        Password
	ed        editor
	st        styles
	maskText  string
	maskWidth int
}

// newPasswordWidget normalises Mask once, so each redraw costs only the
// visible cells.
func newPasswordWidget(in Password) *passwordWidget {
	w := &passwordWidget{in: in, st: in.Theme.resolve()}
	if in.Mask != 0 {
		w.maskText = oneLine(string(in.Mask))
		w.maskWidth = displayWidth(w.maskText)
	}
	return w
}

// view draws one editing row. Password never paginates, so it ignores rows.
func (w *passwordWidget) view(cols, _ int) frame {
	const minEdit = 5

	header, prefix := headerRow(w.in.Glyphs, w.in.Label, w.st, max(cols-minEdit, 0))
	avail := cols - prefix

	if len(w.ed.buf) == 0 {
		if w.in.Placeholder != "" {
			header += w.st.placeholder.wrap(
				cut(oneLine(w.in.Placeholder), avail),
			)
		}

		return frame{
			lines:        []string{header},
			cursorCol:    prefix,
			cursorHidden: w.maskWidth == 0,
		}
	}

	if w.maskWidth == 0 {
		return frame{
			lines:        []string{header},
			cursorCol:    prefix,
			cursorHidden: true,
		}
	}

	perRow := (avail - 1) / w.maskWidth
	if perRow <= 0 {
		return frame{lines: []string{header}, cursorCol: prefix}
	}

	e := &w.ed
	n := len(e.buf)
	lo := min(
		max(e.cursor-perRow+1, 0),
		max(n-perRow, 0),
	)
	hi := min(lo+perRow, n)

	line := header
	if start, end, ok := e.selection(); ok {
		s := min(max(start, lo), hi) - lo
		t := min(max(end, lo), hi) - lo

		line += strings.Repeat(w.maskText, s)
		if s < t {
			line += w.st.selection.wrap(strings.Repeat(w.maskText, t-s))
		}
		line += strings.Repeat(w.maskText, hi-lo-t)
	} else {
		line += strings.Repeat(w.maskText, hi-lo)
	}

	return frame{
		lines:     []string{line},
		cursorCol: prefix + (e.cursor-lo)*w.maskWidth,
	}
}

func (w *passwordWidget) handle(ev event) action {
	return lineHandle(&w.ed, ev)
}

func (w *passwordWidget) submit() (string, error) {
	v := w.ed.text()
	if w.in.Validate != nil {
		return v, w.in.Validate(v)
	}
	return v, nil
}

// final leaves one transcript line. It never draws the password itself.
func (w *passwordWidget) final(s string) []string {
	return []string{
		doneText(w.in.Glyphs, w.in.Label, w.transcript(s)),
	}
}

func (w *passwordWidget) glyphs() Glyphs {
	return w.in.Glyphs
}

func (w *passwordWidget) styles() styles {
	return w.st
}

// transcript returns what the final line shows. It uses only the rune count of
// s, so the password never reaches the screen.
func (w *passwordWidget) transcript(s string) string {
	n := utf8.RuneCountInString(s)

	switch {
	case n == 0:
		return "(empty)"
	case w.maskWidth == 0:
		return "(hidden)"
	default:
		return strings.Repeat(w.maskText, n)
	}
}
