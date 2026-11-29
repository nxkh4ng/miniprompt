package miniprompt

import (
	"io"
	"os"

	"golang.org/x/term"
)

// This file is the engine's only contact with the operating system:
// asking the terminal how wide it is, and checking that
// both streams are terminals.
//
// Raw mode and Windows VT switching arrive with the first widget,
// which is their only caller.

// defaultCols is the width assumed when the output is not a terminal.
const defaultCols = 80

// terminalWidth reports the output width in cells,
// or defaultCols when w is not a terminal or its size cannot be read.
func terminalWidth(w io.Writer) int {
	f, ok := w.(*os.File)
	if !ok {
		return defaultCols
	}

	cols, _, err := term.GetSize(int(f.Fd()))
	if err != nil || cols <= 0 {
		return defaultCols
	}

	return cols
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
