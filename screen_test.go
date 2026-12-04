package miniprompt

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestScreenDraw(t *testing.T) {
	tests := []struct {
		name     string
		f        frame
		prev     int // height before the draw
		prevRow  int // cursorRow before the draw
		want     string
		wantRows int
		wantRow  int
	}{
		{
			name:     "one row",
			f:        frame{lines: []string{"? Name a"}, cursorCol: 8},
			want:     "\r\x1b[K? Name a\x1b[9G",
			wantRows: 1,
		},
		{
			name:     "footer only",
			f:        frame{footer: "✗ no", cursorCol: 0},
			want:     "\r\x1b[K✗ no\x1b[1G",
			wantRows: 1,
		},
		{
			name:     "error row",
			f:        frame{lines: []string{"? Name ab"}, footer: "✗ too short", cursorCol: 9},
			prev:     1,
			want:     "\r\x1b[K? Name ab\r\n\x1b[K✗ too short\x1b[1A\x1b[10G",
			wantRows: 2,
		},
		{
			name:     "red footer",
			f:        frame{lines: []string{"? Name ab"}, footer: "✗ no", footerSGR: Red, cursorCol: 9},
			prev:     1,
			want:     "\r\x1b[K? Name ab\r\n\x1b[K\x1b[31m✗ no\x1b[0m\x1b[1A\x1b[10G",
			wantRows: 2,
		},
		{
			name:     "clears the error row",
			f:        frame{lines: []string{"? Name abc"}, cursorCol: 10},
			prev:     2,
			want:     "\r\x1b[K? Name abc\r\n\x1b[K\x1b[1A\x1b[11G",
			wantRows: 1,
		},
		{
			name:     "cursor at column zero",
			f:        frame{lines: []string{"Name "}, cursorCol: 0},
			want:     "\r\x1b[KName \x1b[1G",
			wantRows: 1,
		},
		{
			name: "three lines",
			f: frame{
				lines:     []string{"one", "two", "three"},
				cursorRow: 1,
				cursorCol: 2,
			},
			want:     "\r\x1b[Kone\r\n\x1b[Ktwo\r\n\x1b[Kthree\x1b[1A\x1b[3G",
			wantRows: 3,
			wantRow:  1,
		},
		{
			name: "repaints from the block top",
			f: frame{
				lines:     []string{"one", "two"},
				cursorRow: 1,
				cursorCol: 1,
			},
			prev:     2,
			prevRow:  1,
			want:     "\x1b[1A\r\x1b[Kone\r\n\x1b[Ktwo\x1b[2G",
			wantRows: 2,
			wantRow:  1,
		},
		{
			name:     "shrinks to one line",
			f:        frame{lines: []string{"done"}, cursorCol: 4},
			prev:     3,
			prevRow:  2,
			want:     "\x1b[2A\r\x1b[Kdone\r\n\x1b[K\r\n\x1b[K\x1b[2A\x1b[5G",
			wantRows: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder

			s := &screen{w: &out, height: tt.prev, cursorRow: tt.prevRow}
			if err := s.draw(tt.f, defaultRows); err != nil {
				t.Fatalf("err = %v; want nil", err)
			}

			if out.String() != tt.want {
				t.Fatalf("out = %q; want %q", out.String(), tt.want)
			}

			if s.height != tt.wantRows || s.cursorRow != tt.wantRow {
				t.Fatalf("state = %d,%d; want %d,%d",
					s.height, s.cursorRow, tt.wantRows, tt.wantRow)
			}
		})
	}
}

// TestScreenDrawClampsCursorRow pins the guard that keeps a widget's bad
// cursorRow from parking the cursor on a row that does not exist.
func TestScreenDrawClampsCursorRow(t *testing.T) {
	tests := []struct {
		name    string
		f       frame
		want    string
		wantRow int
	}{
		{
			name:    "too large",
			f:       frame{lines: []string{"a", "b"}, cursorRow: 9, cursorCol: 1},
			want:    "\r\x1b[Ka\r\n\x1b[Kb\x1b[2G",
			wantRow: 1,
		},
		{
			name:    "negative",
			f:       frame{lines: []string{"a", "b"}, cursorRow: -3, cursorCol: 1},
			want:    "\r\x1b[Ka\r\n\x1b[Kb\x1b[1A\x1b[2G",
			wantRow: 0,
		},
		{
			// cursorRow == len(lines) is the footer row; the body has room for
			// it, so the cursor stops on the last body row instead.
			name:    "footer row is not body",
			f:       frame{lines: []string{"a", "b"}, footer: "✗ no", cursorRow: 2, cursorCol: 1},
			want:    "\r\x1b[Ka\r\n\x1b[Kb\r\n\x1b[K✗ no\x1b[1A\x1b[2G",
			wantRow: 1,
		},
		{
			name:    "footer only keeps row zero",
			f:       frame{footer: "✗ no", cursorRow: 9, cursorCol: 1},
			want:    "\r\x1b[K✗ no\x1b[2G",
			wantRow: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder

			s := &screen{w: &out}
			if err := s.draw(tt.f, defaultRows); err != nil {
				t.Fatalf("err = %v; want nil", err)
			}

			if out.String() != tt.want {
				t.Fatalf("out = %q; want %q", out.String(), tt.want)
			}

			if s.cursorRow != tt.wantRow {
				t.Fatalf("cursorRow = %d; want %d", s.cursorRow, tt.wantRow)
			}
		})
	}
}

// TestScreenDrawKeepsLastCellOfFullWidthRow pins issue #15: a full-width row
// keeps its last cell. virtualTerm models deferred wrap, so the old order fails.
func TestScreenDrawKeepsLastCellOfFullWidthRow(t *testing.T) {
	line := "? Name nxkh4" // exactly 12 cells
	vt := &virtualTerm{cols: 12}
	s := &screen{w: vt}

	if err := s.draw(frame{lines: []string{line}, cursorCol: 7}, defaultRows); err != nil {
		t.Fatalf("draw: %v", err)
	}

	grid := vt.grid()
	if len(grid) == 0 || grid[0] != line {
		t.Fatalf("grid = %q; want first row %q", grid, line)
	}

	if vt.row != 0 || vt.col != 7 {
		t.Fatalf("cursor = %d,%d; want 0,7", vt.row, vt.col)
	}
}

func TestScreenFinish(t *testing.T) {
	tests := []struct {
		name      string
		height    int
		cursorRow int
		lines     []string
		want      string
	}{
		{
			name:  "no previous block",
			lines: []string{"done"},
			want:  "\r\x1b[Kdone\r\n",
		},
		{
			name:      "shrinks block",
			height:    4,
			cursorRow: 2,
			lines:     []string{"done"},
			want:      "\x1b[2A\r\x1b[Kdone\r\n\x1b[K\r\n\x1b[K\r\n\x1b[K\x1b[2A",
		},
		{
			name:   "grows past the block",
			height: 1,
			lines:  []string{"a", "b"},
			want:   "\r\x1b[Ka\r\n\x1b[Kb\r\n",
		},
		{
			name:   "empty result",
			height: 2,
			lines:  nil,
			want:   "\r\r\n\x1b[K\r\n\x1b[K\x1b[1A",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder

			s := &screen{w: &out, height: tt.height, cursorRow: tt.cursorRow}
			if err := s.finish(tt.lines, defaultRows); err != nil {
				t.Fatalf("err = %v; want nil", err)
			}

			if out.String() != tt.want {
				t.Fatalf("out = %q; want %q", out.String(), tt.want)
			}

			if s.height != 0 || s.cursorRow != 0 {
				t.Fatalf("state = %d,%d; want 0,0", s.height, s.cursorRow)
			}
		})
	}
}

func TestScreenClear(t *testing.T) {
	tests := []struct {
		name      string
		height    int
		cursorRow int
		want      string
	}{
		{
			name: "nothing drawn",
			want: "\r\x1b[K",
		},
		{
			name:      "moves below the block",
			height:    3,
			cursorRow: 1,
			want:      "\x1b[1A\r\n\r\n\r\n\x1b[K",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder

			s := &screen{w: &out, height: tt.height, cursorRow: tt.cursorRow}
			if err := s.clear(defaultRows); err != nil {
				t.Fatalf("err = %v; want nil", err)
			}

			if out.String() != tt.want {
				t.Fatalf("out = %q; want %q", out.String(), tt.want)
			}

			if s.height != 0 || s.cursorRow != 0 {
				t.Fatalf("state = %d,%d; want 0,0", s.height, s.cursorRow)
			}
		})
	}
}

func TestScreenCursorHidden(t *testing.T) {
	var out strings.Builder

	s := &screen{w: &out}
	if err := s.draw(frame{lines: []string{"a"}, cursorHidden: true}, defaultRows); err != nil {
		t.Fatalf("draw: %v", err)
	}
	if !strings.HasPrefix(out.String(), ansiCursorHide) {
		t.Fatalf("out = %q; want hide sequence first", out.String())
	}
	if !s.hidden {
		t.Fatal("screen.hidden = false; want true")
	}

	before := strings.Count(out.String(), ansiCursorHide)
	if err := s.draw(frame{lines: []string{"b"}, cursorHidden: true}, defaultRows); err != nil {
		t.Fatalf("second draw: %v", err)
	}
	if got := strings.Count(out.String(), ansiCursorHide); got != before {
		t.Fatalf("hide count = %d; want %d", got, before)
	}

	if err := s.finish([]string{"done"}, defaultRows); err != nil {
		t.Fatalf("finish: %v", err)
	}
	if !strings.Contains(out.String(), ansiCursorShow) {
		t.Fatalf("out = %q; want show sequence", out.String())
	}
	if s.hidden {
		t.Fatal("screen.hidden = true after finish; want false")
	}
}

func TestScreenCursorShownOnClear(t *testing.T) {
	var out strings.Builder

	s := &screen{w: &out}
	if err := s.draw(frame{lines: []string{"a"}, cursorHidden: true}, defaultRows); err != nil {
		t.Fatalf("draw: %v", err)
	}
	if err := s.clear(defaultRows); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if !strings.Contains(out.String(), ansiCursorShow) {
		t.Fatalf("out = %q; want show sequence", out.String())
	}
	if s.hidden {
		t.Fatal("screen.hidden = true after clear; want false")
	}
}

// TestScreenDrawAfterHeightShrink pins issue #16: after the terminal shrinks,
// draw restarts the block at the cursor instead of clearing rows that no longer
// exist. The old code replays the stored height and scrolls the terminal.
func TestScreenDrawAfterHeightShrink(t *testing.T) {
	vt := &virtualTerm{cols: 80, height: 10}
	s := &screen{w: vt}

	tall := frame{
		lines:     []string{"? Pick", "> a", "  b", "  c", "  d", "  e"},
		cursorRow: 4,
		cursorCol: 2,
	}

	if err := s.draw(tall, 10); err != nil {
		t.Fatalf("tall draw: %v", err)
	}

	vt.resize(3)

	short := frame{
		lines:     []string{"? Pick", "> e"},
		cursorRow: 1,
		cursorCol: 2,
	}

	if err := s.draw(short, 3); err != nil {
		t.Fatalf("short draw: %v", err)
	}

	if vt.scrolls != 0 {
		t.Fatalf("scrolls = %d; want 0", vt.scrolls)
	}

	if s.height != 2 || s.cursorRow != 1 {
		t.Fatalf("state = %d,%d; want 2,1", s.height, s.cursorRow)
	}

	want := []string{"  c", "? Pick", "> e"}
	if got := vt.grid(); !slices.Equal(got, want) {
		t.Fatalf("screen = %q; want %q", got, want)
	}

	if vt.row != 2 || vt.col != 2 {
		t.Fatalf("cursor = %d,%d; want 2,2", vt.row, vt.col)
	}
}

// TestScreenFinishAfterHeightShrink pins that a submit after a shrink still
// leaves the final line and does not replay rows beyond the screen.
func TestScreenFinishAfterHeightShrink(t *testing.T) {
	vt := &virtualTerm{cols: 80, height: 10}
	s := &screen{w: vt}

	tall := frame{
		lines:     []string{"? Pick", "> a", "  b", "  c", "  d", "  e"},
		cursorRow: 4,
		cursorCol: 2,
	}

	if err := s.draw(tall, 10); err != nil {
		t.Fatalf("tall draw: %v", err)
	}

	vt.resize(3)

	if err := s.finish([]string{"✓ City: HCM"}, 3); err != nil {
		t.Fatalf("finish: %v", err)
	}

	if vt.scrolls > 1 {
		t.Fatalf("scrolls = %d; want <= 1", vt.scrolls)
	}

	if s.height != 0 || s.cursorRow != 0 {
		t.Fatalf("state = %d,%d; want 0,0", s.height, s.cursorRow)
	}

	if grid := vt.grid(); !slices.Contains(grid, "✓ City: HCM") {
		t.Fatalf("screen = %q; want final line", grid)
	}

	if vt.row != 2 || vt.col != 0 {
		t.Fatalf("cursor = %d,%d; want 2,0", vt.row, vt.col)
	}
}

// TestScreenClearAfterHeightShrink pins that cancel after a shrink keeps the
// visible block and moves the cursor below it without replaying phantom rows.
func TestScreenClearAfterHeightShrink(t *testing.T) {
	vt := &virtualTerm{cols: 80, height: 10}
	s := &screen{w: vt}

	tall := frame{
		lines:     []string{"? Pick", "> a", "  b", "  c", "  d", "  e"},
		cursorRow: 4,
		cursorCol: 2,
	}

	if err := s.draw(tall, 10); err != nil {
		t.Fatalf("tall draw: %v", err)
	}

	vt.resize(3)

	if err := s.clear(3); err != nil {
		t.Fatalf("clear: %v", err)
	}

	if vt.scrolls != 1 {
		t.Fatalf("scrolls = %d; want 1", vt.scrolls)
	}

	if s.height != 0 || s.cursorRow != 0 {
		t.Fatalf("state = %d,%d; want 0,0", s.height, s.cursorRow)
	}

	grid := vt.grid()
	if len(grid) == 0 || grid[0] == "" {
		t.Fatalf("screen = %q; want the block still visible", grid)
	}
}

// TestScreenWriteError pins that a failing writer is reported, not swallowed.
func TestScreenWriteError(t *testing.T) {
	s := &screen{w: errWriter{err: errors.New("write failed")}}

	if err := s.draw(frame{lines: []string{"a"}}, defaultRows); err == nil {
		t.Fatal("draw: err = nil; want write error")
	}

	if err := s.finish([]string{"a"}, defaultRows); err == nil {
		t.Fatal("finish: err = nil; want write error")
	}

	if err := s.clear(defaultRows); err == nil {
		t.Fatal("clear: err = nil; want write error")
	}
}

type errWriter struct{ err error }

func (w errWriter) Write([]byte) (int, error) { return 0, w.err }

// TestScreenRepaintsMultiLineInPlace guards the invariant that a repaint
// starts at the first row of the block, not at the cursor row of the
// previous frame.
func TestScreenRepaintsMultiLineInPlace(t *testing.T) {
	vt := &virtualTerm{}
	s := &screen{w: vt}

	first := frame{
		lines:     []string{"? Pick", "> a", "  b", "  c"},
		cursorRow: 1,
		cursorCol: 3,
	}
	second := frame{
		lines:     []string{"? Pick", "  a", "> b", "  c"},
		cursorRow: 2,
		cursorCol: 3,
	}

	if err := s.draw(first, defaultRows); err != nil {
		t.Fatalf("first draw: %v", err)
	}

	if err := s.draw(second, defaultRows); err != nil {
		t.Fatalf("second draw: %v", err)
	}

	want := []string{"? Pick", "  a", "> b", "  c"}
	if got := vt.grid(); !slices.Equal(got, want) {
		t.Fatalf("screen = %q; want %q", got, want)
	}

	if vt.row != 2 || vt.col != 3 {
		t.Fatalf("cursor = %d,%d; want 2,3", vt.row, vt.col)
	}
}

// TestScreenDrawClearsStaleRows guards that a block that shrank leaves no text
// from the taller frame below it.
func TestScreenDrawClearsStaleRows(t *testing.T) {
	vt := &virtualTerm{}
	s := &screen{w: vt}

	tall := frame{
		lines:     []string{"? Pick", "> a", "  b", "  c"},
		cursorRow: 3,
		cursorCol: 2,
	}
	short := frame{lines: []string{"? Name"}, cursorCol: 7}

	if err := s.draw(tall, defaultRows); err != nil {
		t.Fatalf("tall draw: %v", err)
	}

	if err := s.draw(short, defaultRows); err != nil {
		t.Fatalf("short draw: %v", err)
	}

	want := []string{"? Name", "", "", ""}
	if got := vt.grid(); !slices.Equal(got, want) {
		t.Fatalf("screen = %q; want %q", got, want)
	}

	if vt.row != 0 || vt.col != 7 {
		t.Fatalf("cursor = %d,%d; want 0,7", vt.row, vt.col)
	}
}

// TestScreenFinishLeavesResult guards the transcript left behind by a submit:
// the block is replaced by the result and the cursor sits on the row below.
func TestScreenFinishLeavesResult(t *testing.T) {
	vt := &virtualTerm{}
	s := &screen{w: vt}

	block := frame{
		lines:     []string{"? Name", "  a"},
		cursorRow: 0,
		cursorCol: 7,
	}

	if err := s.draw(block, defaultRows); err != nil {
		t.Fatalf("draw: %v", err)
	}

	if err := s.finish([]string{"✓ ok"}, defaultRows); err != nil {
		t.Fatalf("finish: %v", err)
	}

	want := []string{"✓ ok", ""}
	if got := vt.grid(); !slices.Equal(got, want) {
		t.Fatalf("screen = %q; want %q", got, want)
	}

	if vt.row != 1 || vt.col != 0 {
		t.Fatalf("cursor = %d,%d; want 1,0", vt.row, vt.col)
	}
}

// virtualTerm applies the cursor controls screen emits to a character grid,
// so tests can assert what the user would see instead of raw escape bytes.
//
// cols is the terminal width in cells; zero means unbounded. When cols is set,
// writing in the last column leaves the cursor wrap-pending: the next
// printable rune starts a new row, and EL erases the cell under the cursor.
// That is the behavior screen must avoid triggering with an EL after content.
//
// height is the visible height in rows; zero means unbounded. When height is
// set, advancing below the last row scrolls the grid and counts the scroll in
// scrolls, so a test can prove screen no longer replays phantom rows.
//
// It understands only CSI n A, CSI n G and CSI K and treats every rune as one
// cell, so it must not be used with wide or zero-width content.
type virtualTerm struct {
	rows [][]rune
	cols int

	height  int
	row     int
	col     int
	scrolls int

	// pending is set after writing in the last column. The next printable
	// rune starts a new row, and EL erases the last cell.
	pending bool
}

func (v *virtualTerm) Write(p []byte) (int, error) {
	s := string(p)

	for i := 0; i < len(s); {
		switch s[i] {
		case 0x1b:
			i = v.escape(s, i)
		case '\r':
			v.col = 0
			v.pending = false
			i++
		case '\n':
			v.advanceRow()
			i++
		default:
			r, size := utf8.DecodeRuneInString(s[i:])
			v.put(r)
			i += size
		}
	}

	return len(p), nil
}

// escape parses ESC [ params final and returns the next byte offset.
func (v *virtualTerm) escape(s string, i int) int {
	j := i + 2
	for j < len(s) && (s[j] < csiFinalMin || s[j] > csiFinalMax) {
		j++
	}

	if j >= len(s) {
		return len(s)
	}

	n := 1
	if j > i+2 {
		if parsed, err := strconv.Atoi(s[i+2 : j]); err == nil {
			n = parsed
		}
	}

	switch s[j] {
	case 'A':
		v.row = max(v.row-n, 0)
		v.pending = false
	case 'G':
		v.col = n - 1
		v.pending = false
	case 'K':
		col := v.col
		if v.pending {
			col = max(v.cols-1, 0)
		}
		if v.row < len(v.rows) && col < len(v.rows[v.row]) {
			v.rows[v.row] = v.rows[v.row][:col]
		}
		v.pending = false
	}

	return j + 1
}

// advanceRow moves to the next row, scrolling when the visible height is full.
func (v *virtualTerm) advanceRow() {
	v.pending = false

	if v.height <= 0 {
		v.row++
		return
	}

	if v.row < v.height-1 {
		v.row++
		return
	}

	v.scroll()
}

// scroll drops the top row and appends a blank one, like a terminal at its
// bottom row. The cursor stays on the last visible row.
func (v *virtualTerm) scroll() {
	v.scrolls++

	for len(v.rows) < v.height {
		v.rows = append(v.rows, nil)
	}

	v.rows = append(v.rows[1:], nil)
	v.row = v.height - 1
}

// resize changes the visible height. It keeps the rows around the cursor,
// which models a terminal that scrolls to keep the cursor visible.
func (v *virtualTerm) resize(height int) {
	v.height = height

	if height <= 0 {
		return
	}

	if len(v.rows) > height {
		drop := len(v.rows) - height
		v.rows = v.rows[drop:]
		v.row = max(v.row-drop, 0)
	}

	v.row = min(v.row, height-1)
	v.pending = false
}

func (v *virtualTerm) put(r rune) {
	if v.pending {
		v.advanceRow()
		v.col = 0
	}

	for len(v.rows) <= v.row {
		v.rows = append(v.rows, nil)
	}

	line := v.rows[v.row]
	for len(line) < v.col {
		line = append(line, ' ')
	}

	if v.col < len(line) {
		line[v.col] = r
	} else {
		line = append(line, r)
	}

	v.rows[v.row] = line
	v.col++

	if v.cols > 0 && v.col >= v.cols {
		v.col = v.cols - 1
		v.pending = true
	}
}

func (v *virtualTerm) grid() []string {
	lines := make([]string, len(v.rows))
	for i, row := range v.rows {
		lines[i] = strings.TrimRight(string(row), " ")
	}

	return lines
}

// TestScreenDrawShowsCursorAgain pins the draw path that re-shows the hardware
// cursor after a frame hid it.
func TestScreenDrawShowsCursorAgain(t *testing.T) {
	var out strings.Builder
	s := &screen{w: &out}

	if err := s.draw(frame{lines: []string{"a"}, cursorHidden: true}, 24); err != nil {
		t.Fatalf("draw hidden = %v; want nil", err)
	}

	out.Reset()

	if err := s.draw(frame{lines: []string{"a"}}, 24); err != nil {
		t.Fatalf("draw shown = %v; want nil", err)
	}

	if !strings.Contains(out.String(), ansiCursorShow) {
		t.Fatalf("draw = %q; want it to show the cursor", out.String())
	}
}
