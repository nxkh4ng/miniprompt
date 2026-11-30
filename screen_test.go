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
			want:     "\r? Name a\x1b[K\x1b[9G",
			wantRows: 1,
		},
		{
			name:     "footer only",
			f:        frame{footer: "✗ no", cursorCol: 0},
			want:     "\r✗ no\x1b[K\x1b[1G",
			wantRows: 1,
		},
		{
			name:     "error row",
			f:        frame{lines: []string{"? Name ab"}, footer: "✗ too short", cursorCol: 9},
			prev:     1,
			want:     "\r? Name ab\x1b[K\r\n✗ too short\x1b[K\x1b[1A\x1b[10G",
			wantRows: 2,
		},
		{
			name:     "clears the error row",
			f:        frame{lines: []string{"? Name abc"}, cursorCol: 10},
			prev:     2,
			want:     "\r? Name abc\x1b[K\r\n\x1b[K\x1b[1A\x1b[11G",
			wantRows: 2,
		},
		{
			name:     "cursor at column zero",
			f:        frame{lines: []string{"Name "}, cursorCol: 0},
			want:     "\rName \x1b[K\x1b[1G",
			wantRows: 1,
		},
		{
			name: "three lines",
			f: frame{
				lines:     []string{"one", "two", "three"},
				cursorRow: 1,
				cursorCol: 2,
			},
			want:     "\rone\x1b[K\r\ntwo\x1b[K\r\nthree\x1b[K\x1b[1A\x1b[3G",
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
			want:     "\x1b[1A\rone\x1b[K\r\ntwo\x1b[K\x1b[2G",
			wantRows: 2,
			wantRow:  1,
		},
		{
			name:     "shrinks to one line",
			f:        frame{lines: []string{"done"}, cursorCol: 4},
			prev:     3,
			prevRow:  2,
			want:     "\x1b[2A\rdone\x1b[K\r\n\x1b[K\r\n\x1b[K\x1b[2A\x1b[5G",
			wantRows: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder

			s := &screen{w: &out, height: tt.prev, cursorRow: tt.prevRow}
			if err := s.draw(tt.f); err != nil {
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
			want:    "\ra\x1b[K\r\nb\x1b[K\x1b[2G",
			wantRow: 1,
		},
		{
			name:    "negative",
			f:       frame{lines: []string{"a", "b"}, cursorRow: -3, cursorCol: 1},
			want:    "\ra\x1b[K\r\nb\x1b[K\x1b[1A\x1b[2G",
			wantRow: 0,
		},
		{
			// cursorRow == len(lines) is the footer row; the body has room for
			// it, so the cursor stops on the last body row instead.
			name:    "footer row is not body",
			f:       frame{lines: []string{"a", "b"}, footer: "✗ no", cursorRow: 2, cursorCol: 1},
			want:    "\ra\x1b[K\r\nb\x1b[K\r\n✗ no\x1b[K\x1b[1A\x1b[2G",
			wantRow: 1,
		},
		{
			name:    "footer only keeps row zero",
			f:       frame{footer: "✗ no", cursorRow: 9, cursorCol: 1},
			want:    "\r✗ no\x1b[K\x1b[2G",
			wantRow: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder

			s := &screen{w: &out}
			if err := s.draw(tt.f); err != nil {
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
			want:  "\rdone\x1b[K\r\n",
		},
		{
			name:      "shrinks block",
			height:    4,
			cursorRow: 2,
			lines:     []string{"done"},
			want:      "\x1b[2A\rdone\x1b[K\r\n\x1b[K\r\n\x1b[K\r\n\x1b[K\x1b[2A",
		},
		{
			name:   "grows past the block",
			height: 1,
			lines:  []string{"a", "b"},
			want:   "\ra\x1b[K\r\nb\x1b[K\r\n",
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
			if err := s.finish(tt.lines); err != nil {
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
			if err := s.clear(); err != nil {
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
	if err := s.draw(frame{lines: []string{"a"}, cursorHidden: true}); err != nil {
		t.Fatalf("draw: %v", err)
	}
	if !strings.HasPrefix(out.String(), ansiCursorHide) {
		t.Fatalf("out = %q; want hide sequence first", out.String())
	}
	if !s.hidden {
		t.Fatal("screen.hidden = false; want true")
	}

	before := strings.Count(out.String(), ansiCursorHide)
	if err := s.draw(frame{lines: []string{"b"}, cursorHidden: true}); err != nil {
		t.Fatalf("second draw: %v", err)
	}
	if got := strings.Count(out.String(), ansiCursorHide); got != before {
		t.Fatalf("hide count = %d; want %d", got, before)
	}

	if err := s.finish([]string{"done"}); err != nil {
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
	if err := s.draw(frame{lines: []string{"a"}, cursorHidden: true}); err != nil {
		t.Fatalf("draw: %v", err)
	}
	if err := s.clear(); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if !strings.Contains(out.String(), ansiCursorShow) {
		t.Fatalf("out = %q; want show sequence", out.String())
	}
	if s.hidden {
		t.Fatal("screen.hidden = true after clear; want false")
	}
}

// TestScreenWriteError pins that a failing writer is reported, not swallowed.
func TestScreenWriteError(t *testing.T) {
	s := &screen{w: errWriter{err: errors.New("write failed")}}

	if err := s.draw(frame{lines: []string{"a"}}); err == nil {
		t.Fatal("draw: err = nil; want write error")
	}

	if err := s.finish([]string{"a"}); err == nil {
		t.Fatal("finish: err = nil; want write error")
	}

	if err := s.clear(); err == nil {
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

	if err := s.draw(first); err != nil {
		t.Fatalf("first draw: %v", err)
	}

	if err := s.draw(second); err != nil {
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

	if err := s.draw(tall); err != nil {
		t.Fatalf("tall draw: %v", err)
	}

	if err := s.draw(short); err != nil {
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

	if err := s.draw(block); err != nil {
		t.Fatalf("draw: %v", err)
	}

	if err := s.finish([]string{"✓ ok"}); err != nil {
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
// It understands only CSI n A, CSI n G and CSI K and treats every rune as one
// cell, so it must not be used with wide or zero-width content.
type virtualTerm struct {
	rows [][]rune
	row  int
	col  int
}

func (v *virtualTerm) Write(p []byte) (int, error) {
	s := string(p)

	for i := 0; i < len(s); {
		switch s[i] {
		case 0x1b:
			i = v.escape(s, i)
		case '\r':
			v.col = 0
			i++
		case '\n':
			v.row++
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
	case 'G':
		v.col = n - 1
	case 'K':
		if v.row < len(v.rows) && v.col < len(v.rows[v.row]) {
			v.rows[v.row] = v.rows[v.row][:v.col]
		}
	}

	return j + 1
}

func (v *virtualTerm) put(r rune) {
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
}

func (v *virtualTerm) grid() []string {
	lines := make([]string, len(v.rows))
	for i, row := range v.rows {
		lines[i] = strings.TrimRight(string(row), " ")
	}

	return lines
}
