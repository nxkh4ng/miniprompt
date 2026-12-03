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

// draw repaints the reserved block with f, using rows as the current terminal
// height.
//
// It goes back to the first row of the block, draws the new frame,
// clears rows left over from a taller previous frame, and shrinks the block to
// the new frame. That keeps a cleared footer row from counting as a blank row
// of the block later. Finally it puts the cursor where f asks.
// Each row is cleared before it is written, so a full-width row keeps its
// last cell on terminals that keep the cursor wrap-pending.
// The whole repaint is one Write(), so the terminal never shows it half done.
//
// A block taller than the screen means the terminal shrank: its first row is
// gone, so the old height cannot be used to find it. The block is restarted at
// the current cursor row instead of clearing rows that no longer exist.
func (s *screen) draw(f frame, rows int) error {
	rows = max(rows, 1)

	if s.height > rows {
		s.height, s.cursorRow = 0, 0
	}

	frameRows := min(f.rows(), rows)
	blockRows := min(max(frameRows, s.height), rows)

	// The cursor belongs to the body, never the footer. A frame that only has
	// a footer still has one row, so its cursor row is 0.
	lastRow := max(len(f.lines)-1, 0)
	cursorRow := min(max(f.cursorRow, 0), lastRow)
	cursorRow = min(cursorRow, blockRows-1)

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

	for i := range frameRows {
		if i > 0 {
			sb.WriteString("\r\n")
		}

		sb.WriteString(ansiClearLine)

		line := f.footer
		switch {
		case i < len(f.lines):
			line = f.lines[i]
		case f.footerSGR != "":
			line = f.footerSGR + line + sgrReset
		}

		sb.WriteString(line)
	}

	for i := frameRows; i < blockRows; i++ {
		sb.WriteString("\r\n")
		sb.WriteString(ansiClearLine)
	}

	moveUp(&sb, blockRows-1-cursorRow)
	moveCol(&sb, f.cursorCol)

	// The rows past the new frame are cleared, so the block shrinks to the
	// frame. Keeping the old height would count those blank rows as part of the
	// block and leave them behind on clear.
	s.height = frameRows
	s.cursorRow = cursorRow

	_, err := io.WriteString(s.w, sb.String())
	return err
}

// finish replaces the block with the final lines and leaves the cursor on
// the row below them, so the next output starts on a clean row.
// State is reset, so the next prompt starts fresh.
//
// rows is the current terminal height. If the block is taller than the screen,
// its first row is gone and the old height must not be replayed; the final
// lines are written from the current cursor row instead.
func (s *screen) finish(lines []string, rows int) error {
	rows = max(rows, 1)

	stale := s.height > rows
	if stale {
		s.height, s.cursorRow = 0, 0
	}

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

		// After a shrink the row below may still hold a row of the old block,
		// because its real height is unknown. Clear it so the next output
		// starts on a clean row.
		if stale {
			sb.WriteString(ansiClearLine)
		}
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
//
// rows is the current terminal height. If the block is taller than the screen,
// only its visible tail exists; clearing walks down the current height from the
// top so the cursor lands below it without replaying the old height.
func (s *screen) clear(rows int) error {
	rows = max(rows, 1)

	var sb strings.Builder

	switch {
	case s.height == 0:
		sb.WriteString("\r")
	case s.height > rows:
		moveUp(&sb, rows-1)

		for range rows {
			sb.WriteString("\r\n")
		}
	default:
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
