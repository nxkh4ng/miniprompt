package miniprompt

import (
	"io"
	"os"

	"golang.org/x/term"
)

// This file is the engine's only contact with the operating system:
// asking the terminal how big it is, and checking that
// both streams are terminals.
//
// Raw mode and Windows VT switching arrive with the first widget,
// which is their only caller.

// defaultCols and defaultRows are the size assumed when the output is not a
// terminal or its size cannot be read.
const (
	defaultCols = 80
	defaultRows = 24
)

// pasteEnable and pasteDisable turn bracketed paste on and off,
// so a pasted newline arrives as one evPaste instead of submitting the prompt.
const (
	pasteEnable  = ansiCSI + "?2004h"
	pasteDisable = ansiCSI + "?2004l"
)

// terminalSize reports the output size in cells, falling back per dimension
// when w is not a terminal or its size cannot be read.
func terminalSize(w io.Writer) (cols, rows int) {
	f, ok := w.(*os.File)
	if !ok {
		return defaultCols, defaultRows
	}

	cols, rows, err := term.GetSize(int(f.Fd()))
	if err != nil {
		return defaultCols, defaultRows
	}

	if cols <= 0 {
		cols = defaultCols
	}
	if rows <= 0 {
		rows = defaultRows
	}

	return cols, rows
}

// terminalFiles reports whether r and w are both terminals,
// returning them as files when they are.
func terminalFiles(r io.Reader, w io.Writer) (*os.File, *os.File, bool) {
	rf, rok := r.(*os.File)
	wf, wok := w.(*os.File)
	if !rok || !wok {
		return nil, nil, false
	}

	if !term.IsTerminal(int(rf.Fd())) || !term.IsTerminal(int(wf.Fd())) {
		return nil, nil, false
	}

	return rf, wf, true
}

// liveSession runs wd on a terminal in raw mode and
// restores the terminal on every exit path.
//
// Cleanup is best effort: a terminal that is already gone cannot be restored,
// and a cleanup failure must not turn a collected answer into a failed prompt.
// Only the prompt's own error is returned. No signal handler is installed; see
// the package docs for the app-owned SIGTERM pattern.
func liveSession[T any](r, w *os.File, wd widget[T]) (T, error) {
	var zero T

	state, err := term.MakeRaw(int(r.Fd()))
	if err != nil {
		return zero, err
	}

	// Raw mode also disables output processing on the same TTY,
	// so every newline the screen writes is already "\r\n".
	// Best effort; see the liveSession doc.
	defer func() {
		_ = term.Restore(int(r.Fd()), state)
	}()

	restoreVT, err := enableVT(w)
	if err != nil {
		return zero, err
	}
	defer restoreVT()

	if _, err := io.WriteString(w, pasteEnable); err != nil {
		return zero, err
	}
	// Best effort; see the liveSession doc.
	defer func() {
		_, _ = io.WriteString(w, pasteDisable)
	}()

	// Best effort; a prompt may have hidden the cursor and then failed
	// before screen.finish or screen.clear could show it again.
	defer func() {
		_, _ = io.WriteString(w, ansiCursorShow)
	}()

	return run(wd, r, w)
}
