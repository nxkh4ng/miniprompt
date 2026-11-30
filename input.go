package miniprompt

import (
	"io"
	"os"
	"strings"
)

// Input prompts for a single line of text.
//
// Enter submits the line and Ctrl+C cancels. The line is edited in place with
// the arrow keys, Home, End, Backspace, Delete, paste, Ctrl+A (select all),
// Ctrl+W (delete the word before the cursor), Ctrl+Delete (delete the word
// after it) and the word jumps.
//
// Placeholder is drawn dim while the line is empty. A line wider than the
// terminal scrolls so the cursor stays visible, a label is cut when the
// terminal is too narrow to show it beside the edit window, and Validate runs
// on submit.
//
// Label, Placeholder and Glyphs are drawn as plain text on one line; control
// runes in them are replaced with spaces.
//
// The zero value is ready to use.
type Input struct {
	// Glyphs customise the pending, done and fail symbols.
	Glyphs Glyphs

	// Label is shown after the pending glyph.
	Label string

	// Placeholder is a dim hint shown while the line is empty.
	Placeholder string

	// Validate, when set, is called on submit. Returning an error keeps
	// the prompt open and shows the message under it.
	Validate func(string) error
}

// Run prompts on os.Stdin and os.Stdout.
func (in Input) Run() (string, error) {
	return in.RunWith(os.Stdin, os.Stdout)
}

// RunWith runs the prompt on r and w.
//
// Both streams must be terminals: a prompt is a live, full-duplex session
// and there is no pipe fallback, so scripts and CI get ErrNotTerminal
// instead of a silent empty value.
func (in Input) RunWith(r io.Reader, w io.Writer) (string, error) {
	rf, wf, ok := terminalFiles(r, w)
	if !ok {
		return "", ErrNotTerminal
	}

	return liveSession(rf, wf, newInputWidget(in))
}

// inputWidget adapts Input to the widget interface the driver runs.
type inputWidget struct {
	in Input
	ed editor
}

func newInputWidget(in Input) *inputWidget {
	return &inputWidget{in: in}
}

// view draws one editing row. Input never paginates, so it ignores rows.
func (w *inputWidget) view(cols, _ int) frame {
	// minEdit is the space the header must leave for the line: the cursor
	// cell plus four cells of text, so a two-cell rune just typed is always
	// visible. clipWindow only walks back avail-1 cells.
	const minEdit = 5

	e := &w.ed

	// The header gives up cells first: on a terminal narrower than minEdit
	// it disappears entirely and the line uses the whole width.
	header := cut(
		headerText(w.in.Glyphs, w.in.Label)+" ",
		max(cols-minEdit, 0),
	)
	prefix := displayWidth(header)
	avail := cols - prefix

	if len(e.buf) == 0 {
		if w.in.Placeholder != "" {
			header += sgrDim + cut(oneLine(w.in.Placeholder), avail) + sgrReset
		}
		return frame{lines: []string{header}, cursorCol: prefix}
	}

	var sb strings.Builder
	sb.WriteString(header)

	lo, hi := clipWindow(e.buf, e.cursor, avail)
	start, end, ok := e.selection()

	if s, t := min(max(start, lo), hi), min(max(end, lo), hi); ok && s < t {
		sb.WriteString(string(e.buf[lo:s]))
		sb.WriteString(sgrReverse)
		sb.WriteString(string(e.buf[s:t]))
		sb.WriteString(sgrReset)
		sb.WriteString(string(e.buf[t:hi]))
	} else {
		sb.WriteString(string(e.buf[lo:hi]))
	}

	return frame{
		lines:     []string{sb.String()},
		cursorRow: 0,
		cursorCol: prefix + displayWidth(string(e.buf[lo:e.cursor])),
	}
}

// clipWindow returns the buffer range [lo,hi) that fits avail cells while
// keeping the cursor on screen. It allows avail-1 cells of text before the
// cursor and one cell for the cursor itself, so a rune wider than avail-1
// cannot be shown; view passes at least minEdit cells to keep the rune just
// typed visible. The cursor can still land on the last cell of the line.
func clipWindow(buf []rune, cursor, avail int) (lo, hi int) {
	// Walk back from the cursor until avail-1 cells are used
	w := 0
	lo = cursor
	for lo > 0 {
		rw := runeWidth(buf[lo-1])
		if w+rw > avail-1 {
			break
		}
		w += rw
		lo--
	}

	// Extend forward from the cursor while everything fits.
	w = displayWidth(string(buf[lo:cursor]))
	hi = cursor
	for hi < len(buf) {
		rw := runeWidth(buf[hi])
		if w+rw > avail {
			break
		}
		w += rw
		hi++
	}

	return lo, hi
}

func (w *inputWidget) handle(ev event) action {
	switch ev.kind {
	case evRune:
		w.ed.insert(ev.r)
	case evPaste:
		w.ed.insertText(ev.text)
	case evBackspace:
		w.ed.backspace()
	case evDelete:
		w.ed.delete()
	case evLeft:
		w.ed.left()
	case evRight:
		w.ed.right()
	case evHome:
		w.ed.home()
	case evEnd:
		w.ed.end()
	case evWordLeft:
		w.ed.wordLeft()
	case evWordRight:
		w.ed.wordRight()
	case evKillWordLeft:
		w.ed.killWordLeft()
	case evKillWordRight:
		w.ed.killWordRight()
	case evSelectAll:
		w.ed.selectAll()
	case evEnter:
		return actSubmit
	case evInterrupt:
		return actCancel
	}

	return actRedraw
}

func (w *inputWidget) submit() (string, error) {
	v := w.ed.text()
	return v, w.in.check(v)
}

func (w *inputWidget) final(v string) []string {
	return []string{doneText(w.in.Glyphs, w.in.Label, v)}
}

func (w *inputWidget) glyphs() Glyphs {
	return w.in.Glyphs
}

// check runs the optional validator.
func (in Input) check(value string) error {
	if in.Validate == nil {
		return nil
	}

	return in.Validate(value)
}
