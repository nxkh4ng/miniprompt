package miniprompt

import (
	"fmt"
	"io"
	"strings"
)

// screen draws one prompt block in place.
//
// A block is a group of rows owned by the prompt, and
// the hardware cursor is always somewhere inside it.
// The zero value is ready to use and means nothing has been drawn yet.
type screen struct {
	w io.Writer

	// height is the number of rows the block occupies,
	// always at least cursorRow+1.
	height int

	// cursorRow is the row inside the block that holds the cursor, 0-based.
	cursorRow int

	// hidden reports whether the hardware cursor is currently hidden.
	hidden bool
}

// draw repaints the reserved block with f.
//
// It goes back to the first row of the block, draws the new frame,
// clears rows left over from a taller previous frame, and
// puts the cursor where f asks.
// Each row is cleared before it is written, so a full-width row keeps its
// last cell on terminals that keep the cursor wrap-pending.
// The whole repaint is one Write(), so the terminal never shows it half done.
func (s *screen) draw(f frame) error {
	frameRows := f.rows()
	blockRows := max(f.rows(), s.height)

	// The cursor belongs to the body, never the footer. A frame that only has
	// a footer still has one row, so its cursor row is 0.
	lastRow := max(len(f.lines)-1, 0)
	cursorRow := min(max(f.cursorRow, 0), lastRow)

	var sb strings.Builder

	if f.cursorHidden != s.hidden {
		if f.cursorHidden {
			sb.WriteString(ansiCursorHide)
		} else {
			sb.WriteString(ansiCursorShow)
		}
		s.hidden = f.cursorHidden
	}

	moveUp(&sb, s.cursorRow)
	sb.WriteString("\r")

	for i := range f.rows() {
		if i > 0 {
			sb.WriteString("\r\n")
		}

		sb.WriteString(ansiClearLine)

		line := f.footer
		if i < len(f.lines) {
			line = f.lines[i]
		}

		sb.WriteString(line)
	}

	for i := frameRows; i < blockRows; i++ {
		sb.WriteString("\r\n")
		sb.WriteString(ansiClearLine)
	}

	moveUp(&sb, blockRows-1-cursorRow)
	moveCol(&sb, f.cursorCol)

	s.height = blockRows
	s.cursorRow = cursorRow

	_, err := io.WriteString(s.w, sb.String())
	return err
}

// finish replaces the block with the final lines and leaves the cursor on
// the row below them, so the next output starts on a clean row.
// State is reset, so the next prompt starts fresh.
func (s *screen) finish(lines []string) error {
	var sb strings.Builder

	moveUp(&sb, s.cursorRow)
	sb.WriteString("\r")

	for i, line := range lines {
		if i > 0 {
			sb.WriteString("\r\n")
		}

		sb.WriteString(ansiClearLine)
		sb.WriteString(line)
	}

	if s.height > len(lines) {
		for range s.height - len(lines) {
			sb.WriteString("\r\n")
			sb.WriteString(ansiClearLine)
		}

		moveUp(&sb, s.height-len(lines)-1)
	} else {
		sb.WriteString("\r\n")
	}

	if s.hidden {
		sb.WriteString(ansiCursorShow)
		s.hidden = false
	}

	s.height, s.cursorRow = 0, 0
	_, err := io.WriteString(s.w, sb.String())
	return err
}

// clear moves below the block and clears the row there.
//
// The block itself stays visible: that is what a cancel looks like, with
// the shell prompt appearing under the question that was abandoned.
func (s *screen) clear() error {
	var sb strings.Builder

	if s.height == 0 {
		sb.WriteString("\r")
	} else {
		moveUp(&sb, s.cursorRow)

		for range s.height {
			sb.WriteString("\r\n")
		}
	}
	sb.WriteString(ansiClearLine)

	if s.hidden {
		sb.WriteString(ansiCursorShow)
		s.hidden = false
	}

	s.height, s.cursorRow = 0, 0
	_, err := io.WriteString(s.w, sb.String())
	return err
}

// moveUp moves the cursor up n rows with CSI n A.
//
// n <= 0 emits nothing, because the terminal reads a parameter of 0 as 1, so
// ESC[0A would move one row the wrong way.
func moveUp(sb *strings.Builder, n int) {
	if n > 0 {
		fmt.Fprintf(sb, ansiCSI+"%dA", n)
	}
}

// moveCol puts the cursor on an absolute 0-based column with CSI n G.
// ANSI columns start at 1, hence the +1; a negative col is treated as 0.
func moveCol(sb *strings.Builder, col int) {
	fmt.Fprintf(sb, ansiCSI+"%dG", max(col, 0)+1)
}
