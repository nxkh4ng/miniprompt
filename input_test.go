package miniprompt

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode"
)

var errEmpty = errors.New("cannot be empty")

func TestInputView(t *testing.T) {
	tests := []struct {
		name    string
		in      Input
		keys    string
		cols    int
		want    string
		wantCol int
	}{
		{
			name:    "empty",
			in:      Input{Label: "Name"},
			cols:    40,
			want:    "? Name ",
			wantCol: 7,
		},
		{
			name:    "placeholder",
			in:      Input{Label: "Name", Placeholder: "type here"},
			cols:    40,
			want:    "? Name " + sgrDim + "type here" + sgrReset,
			wantCol: 7,
		},
		{
			name:    "placeholder cut to cols",
			in:      Input{Label: "Name", Placeholder: "abcdefgh"},
			cols:    12,
			want:    "? Name " + sgrDim + "abcde" + sgrReset, // avail = 12-7 = 5
			wantCol: 7,
		},
		{
			name:    "typed",
			in:      Input{Label: "Name"},
			keys:    "Al",
			cols:    40,
			want:    "? Name Al",
			wantCol: 9,
		},
		{
			name:    "custom glyph",
			in:      Input{Glyphs: Glyphs{Pending: "→"}, Label: "Name"},
			cols:    40,
			want:    "→ Name ",
			wantCol: 7,
		},
		{
			name:    "label newline",
			in:      Input{Label: "Na\nme"},
			cols:    40,
			want:    "? Na me ",
			wantCol: 8,
		},
		{
			name:    "label tab",
			in:      Input{Label: "Na\tme"},
			cols:    40,
			want:    "? Na me ",
			wantCol: 8,
		},
		{
			name:    "label esc",
			in:      Input{Label: "\x1b[31mred"},
			cols:    40,
			want:    "?  [31mred ",
			wantCol: 11,
		},
		{
			name:    "placeholder newline",
			in:      Input{Label: "Name", Placeholder: "hi\nthere"},
			cols:    40,
			want:    "? Name " + sgrDim + "hi there" + sgrReset,
			wantCol: 7,
		},
		{
			name:    "placeholder esc",
			in:      Input{Label: "Name", Placeholder: "\x1b[2mhint"},
			cols:    40,
			want:    "? Name " + sgrDim + " [2mhint" + sgrReset,
			wantCol: 7,
		},
		{
			name:    "glyph esc",
			in:      Input{Glyphs: Glyphs{Pending: "\x1b[1m?"}, Label: "Name"},
			cols:    40,
			want:    " [1m? Name ",
			wantCol: 11,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newInputWidget(tt.in)
			for _, r := range tt.keys {
				w.handle(event{kind: evRune, r: r})
			}

			f := w.view(tt.cols, defaultRows)
			if f.lines[0] != tt.want {
				t.Fatalf("line = %q; want %q", f.lines[0], tt.want)
			}

			if f.cursorCol != tt.wantCol {
				t.Fatalf("cursorCol = %d; want %d", f.cursorCol, tt.wantCol)
			}
		})
	}
}

// TestInputViewSmallHeight pins that Input ignores rows: it always draws the
// same single editing row, even on a short terminal.
func TestInputViewSmallHeight(t *testing.T) {
	f := newInputWidget(Input{Label: "Name"}).view(20, 3)

	if len(f.lines) != 1 || f.cursorRow != 0 || f.footer != "" {
		t.Fatalf("frame = %+v; want one row and no footer", f)
	}
}

// TestInputViewCursorMatchesWidth pins that cursorCol is measured on the text
// actually drawn: once control runes are flattened, an empty line puts the
// cursor at the end of the rendered header.
func TestInputViewCursorMatchesWidth(t *testing.T) {
	for _, label := range []string{"Name", "Na\tme", "a\nb", "\x1b[31mred", "\x00\x7f"} {
		t.Run(fmt.Sprintf("%q", label), func(t *testing.T) {
			f := newInputWidget(Input{Label: label}).view(40, defaultRows)

			if len(f.lines) != 1 {
				t.Fatalf("lines = %d; want 1", len(f.lines))
			}

			if got, want := f.cursorCol, displayWidth(f.lines[0]); got != want {
				t.Fatalf("cursorCol = %d; want displayWidth(%q) = %d", got, f.lines[0], want)
			}

			if strings.ContainsFunc(f.lines[0], unicode.IsControl) {
				t.Fatalf("line = %q; want no control rune", f.lines[0])
			}
		})
	}
}

func TestInputHandle(t *testing.T) {
	tests := []struct {
		name       string
		ev         event
		wantBuf    string
		wantCursor int
		wantAction action
	}{
		{"backspace", event{kind: evBackspace}, "hello worl", 10, actRedraw},
		{"delete at end is a no-op", event{kind: evDelete}, "hello world", 11, actRedraw},
		{"left", event{kind: evLeft}, "hello world", 10, actRedraw},
		{"home", event{kind: evHome}, "hello world", 0, actRedraw},
		{"end", event{kind: evEnd}, "hello world", 11, actRedraw},
		{"word left", event{kind: evWordLeft}, "hello world", 6, actRedraw},
		{"word right at end", event{kind: evWordRight}, "hello world", 11, actRedraw},
		{"kill word left", event{kind: evKillWordLeft}, "hello ", 6, actRedraw},
		{"kill word right at end", event{kind: evKillWordRight}, "hello world", 11, actRedraw},
		{"paste", event{kind: evPaste, text: "!"}, "hello world!", 12, actRedraw},
		{"enter", event{kind: evEnter}, "hello world", 11, actSubmit},
		{"interrupt", event{kind: evInterrupt}, "hello world", 11, actCancel},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newInputWidget(Input{})
			w.ed.insertText("hello world")

			if got := w.handle(tt.ev); got != tt.wantAction {
				t.Fatalf("action = %v; want %v", got, tt.wantAction)
			}

			if w.ed.text() != tt.wantBuf || w.ed.cursor != tt.wantCursor {
				t.Fatalf("editor = %q, %d; want %q, %d",
					w.ed.text(), w.ed.cursor, tt.wantBuf, tt.wantCursor)
			}
		})
	}
}

func TestInputViewClipsLongLine(t *testing.T) {
	w := newInputWidget(Input{Label: "Name"})
	w.ed.insertText(strings.Repeat("ab", 40)) // 80 cells

	f := w.view(20, defaultRows) // prefix 7, avail 13, window 12
	if dw := displayWidth(f.lines[0]); dw > 20 {
		t.Fatalf("width = %d; want <= 20", dw)
	}

	if !strings.HasSuffix(f.lines[0], "ab") {
		t.Fatalf("line = %q; want the tail visible", f.lines[0])
	}

	if f.cursorCol != 19 {
		t.Fatalf("cursorCol = %d; want 19", f.cursorCol)
	}
}

func TestInputViewWindowFollowsCursor(t *testing.T) {
	w := newInputWidget(Input{Label: "Name"})
	w.ed.insertText(strings.Repeat("ab", 40))
	w.ed.home()

	f := w.view(20, defaultRows)
	if !strings.HasPrefix(strings.TrimPrefix(f.lines[0], "? Name "), "ababab") {
		t.Fatalf("line = %q; want the head visible", f.lines[0])
	}

	if f.cursorCol != 7 {
		t.Fatalf("cursorCol = %d; want 7", f.cursorCol)
	}
}

func TestInputViewSelection(t *testing.T) {
	w := newInputWidget(Input{Label: "Name"})
	w.ed.insertText("Alice")
	w.handle(event{kind: evSelectAll})

	f := w.view(40, defaultRows)
	want := "? Name " + sgrReverse + "Alice" + sgrReset
	if f.lines[0] != want {
		t.Fatalf("line = %q; want %q", f.lines[0], want)
	}

	if f.cursorCol != 12 {
		t.Fatalf("cursorCol = %d; want 12", f.cursorCol)
	}
}

func TestInputViewSelectionClipped(t *testing.T) {
	w := newInputWidget(Input{Label: "Name"})
	w.ed.insertText(strings.Repeat("ab", 40))
	w.handle(event{kind: evSelectAll})

	f := w.view(20, defaultRows)
	line := f.lines[0]

	// The window holds 12 cells of the selection, wrapped in one reverse.
	if strings.Count(line, sgrReverse) != 1 || !strings.HasSuffix(line, "ab"+sgrReset) {
		t.Fatalf("line = %q; want one clipped reverse video", line)
	}

	if f.cursorCol >= 20 {
		t.Fatalf("cursorCol = %d; want inside the line", f.cursorCol)
	}
}

func TestRunInputSubmit(t *testing.T) {
	var out strings.Builder

	got, err := run(
		newInputWidget(Input{Label: "Name"}),
		strings.NewReader("Alice\r"),
		&out,
	)
	if err != nil || got != "Alice" {
		t.Fatalf("run = %q, %v; want Alice, nil", got, err)
	}

	if !strings.HasSuffix(out.String(), "\r\x1b[K✓ Name: Alice\r\n") {
		t.Fatalf("out = %q; want the final line", out.String())
	}
}

// TestRunInputFinalCut pins the final-line policy: the transcript row is cut
// to cols-1 so it cannot wrap, while run still returns the full value.
func TestRunInputFinalCut(t *testing.T) {
	value := strings.Repeat("a", 100)
	vt := &virtualTerm{}

	got, err := run(newInputWidget(Input{Label: "Name"}), strings.NewReader(value+"\r"), vt)
	if err != nil || got != value {
		t.Fatalf("run = %q, %v; want the full value, nil", got, err)
	}

	grid := vt.grid()
	if len(grid) == 0 {
		t.Fatal("grid empty; want the final line")
	}

	if w := displayWidth(grid[0]); w > defaultCols-1 {
		t.Fatalf("final width = %d; want <= %d", w, defaultCols-1)
	}

	if vt.row != 1 {
		t.Fatalf("cursor row = %d; want 1", vt.row)
	}
}

func TestRunInputValidate(t *testing.T) {
	in := Input{
		Label: "Name",
		Validate: func(s string) error {
			if s == "" {
				return errEmpty
			}
			return nil
		},
	}

	var out strings.Builder

	got, err := run(newInputWidget(in), strings.NewReader("\rAb\r"), &out)
	if err != nil || got != "Ab" {
		t.Fatalf("run = %q, %v; want Ab, nil", got, err)
	}

	if !strings.Contains(out.String(), "✗ cannot be empty") {
		t.Fatalf("out = %q; want the validator message", out.String())
	}
}

func TestRunInputCancel(t *testing.T) {
	var out strings.Builder

	_, err := run(newInputWidget(Input{Label: "Name"}), strings.NewReader("\x03"), &out)
	if !errors.Is(err, ErrCanceled) {
		t.Fatalf("err = %v; want ErrCanceled", err)
	}

	if !strings.HasSuffix(out.String(), "\r\n\x1b[K") {
		t.Fatalf("out = %q; want cancel below the block", out.String())
	}
}

func TestRunInputPaste(t *testing.T) {
	var out strings.Builder

	got, err := run(
		newInputWidget(Input{Label: "Name"}),
		strings.NewReader(pasteStart+"ab c"+pasteEnd+"\r"),
		&out,
	)
	if err != nil || got != "ab c" {
		t.Fatalf("run = %q, %v; want \"ab c\", nil", got, err)
	}
}

func TestInputRunWithNotTerminal(t *testing.T) {
	var out bytes.Buffer

	_, err := Input{Label: "Name"}.RunWith(strings.NewReader("x"), &out)
	if !errors.Is(err, ErrNotTerminal) {
		t.Fatalf("err = %v; want ErrNotTerminal", err)
	}
}

// TestInputViewLongHeader pins that the header is cut before the prefix is
// measured, so a long label or glyph cannot hide the rune just typed or push
// the row past cols.
func TestInputViewLongHeader(t *testing.T) {
	tests := []struct {
		name    string
		in      Input
		keys    string
		want    string
		wantCol int
	}{
		{
			name:    "normal label unchanged",
			in:      Input{Label: "Name"},
			keys:    "x",
			want:    "? Name x",
			wantCol: 8,
		},
		{
			name:    "label leaves one cell",
			in:      Input{Label: strings.Repeat("L", 16)},
			keys:    "x",
			want:    "? " + strings.Repeat("L", 13) + "x", // budget = 20-5 = 15
			wantCol: 16,
		},
		{
			name:    "long label",
			in:      Input{Label: strings.Repeat("L", 40)},
			keys:    "x",
			want:    "? " + strings.Repeat("L", 13) + "x",
			wantCol: 16,
		},
		{
			name:    "wide rune",
			in:      Input{Label: strings.Repeat("L", 16)},
			keys:    "世界",
			want:    "? " + strings.Repeat("L", 13) + "世界",
			wantCol: 19,
		},
		{
			name:    "long glyph",
			in:      Input{Glyphs: Glyphs{Pending: strings.Repeat("名", 20)}, Label: "Name"},
			keys:    "x",
			want:    strings.Repeat("名", 7) + "x", // cut never splits a two-cell rune
			wantCol: 15,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newInputWidget(tt.in)
			for _, r := range tt.keys {
				w.handle(event{kind: evRune, r: r})
			}

			f := w.view(20, defaultRows)
			if f.lines[0] != tt.want {
				t.Fatalf("line = %q; want %q", f.lines[0], tt.want)
			}

			if got := displayWidth(f.lines[0]); got > 20 {
				t.Fatalf("width = %d; want <= 20", got)
			}

			if f.cursorCol != tt.wantCol {
				t.Fatalf("cursorCol = %d; want %d", f.cursorCol, tt.wantCol)
			}
		})
	}
}

// TestInputViewLongLabelPlaceholder pins that the placeholder is cut to the
// window the cut header leaves, not to zero.
func TestInputViewLongLabelPlaceholder(t *testing.T) {
	w := newInputWidget(Input{Label: strings.Repeat("L", 16), Placeholder: "abcdefgh"})

	f := w.view(20, defaultRows)
	want := "? " + strings.Repeat("L", 13) + sgrDim + "abcde" + sgrReset
	if f.lines[0] != want {
		t.Fatalf("line = %q; want %q", f.lines[0], want)
	}

	if f.cursorCol != 15 {
		t.Fatalf("cursorCol = %d; want 15", f.cursorCol)
	}
}

// TestInputViewLongLabelSelection pins that a selection is clipped to the
// editing window, not to the full terminal width.
func TestInputViewLongLabelSelection(t *testing.T) {
	w := newInputWidget(Input{Label: strings.Repeat("L", 16)})
	w.ed.insertText(strings.Repeat("ab", 40))
	w.handle(event{kind: evSelectAll})

	f := w.view(20, defaultRows)
	want := "? " + strings.Repeat("L", 13) + sgrReverse + "abab" + sgrReset
	if f.lines[0] != want {
		t.Fatalf("line = %q; want %q", f.lines[0], want)
	}

	if f.cursorCol != 19 {
		t.Fatalf("cursorCol = %d; want 19", f.cursorCol)
	}
}

// TestInputViewNarrowTerminalCutsLabel pins the minEdit trade-off: with five
// cells reserved for the line, a normal label is cut on a 10-column terminal.
func TestInputViewNarrowTerminalCutsLabel(t *testing.T) {
	w := newInputWidget(Input{Label: "Name"})
	w.handle(event{kind: evRune, r: 'x'})

	f := w.view(10, defaultRows)
	if f.lines[0] != "? Namx" {
		t.Fatalf("line = %q; want %q", f.lines[0], "? Namx")
	}

	if f.cursorCol != 6 {
		t.Fatalf("cursorCol = %d; want 6", f.cursorCol)
	}
}

// TestInputViewFitsWidth pins the invariants for every narrow width: the row
// never exceeds cols and the cursor always stays on it. Buffers are typed
// without a selection, so the lines contain no ANSI and displayWidth applies.
func TestInputViewFitsWidth(t *testing.T) {
	labels := []string{
		"",
		"Name",
		strings.Repeat("L", 16),
		strings.Repeat("L", 40),
		strings.Repeat("名", 20),
	}
	buffers := []string{"", "x", "世界", strings.Repeat("ab", 40)}

	for _, label := range labels {
		for _, buf := range buffers {
			for cols := 1; cols <= 40; cols++ {
				w := newInputWidget(Input{Label: label})
				w.ed.insertText(buf)

				f := w.view(cols, defaultRows)
				if got := displayWidth(f.lines[0]); got > cols {
					t.Fatalf("label=%q buf=%q cols=%d: width = %d", label, buf, cols, got)
				}

				if f.cursorCol < 0 || f.cursorCol >= cols {
					t.Fatalf("label=%q buf=%q cols=%d: cursorCol = %d", label, buf, cols, f.cursorCol)
				}
			}
		}
	}
}

// TestRunInputFullWidthPlaceholder pins issue #15: a full-width placeholder
// keeps its last cell.
func TestRunInputFullWidthPlaceholder(t *testing.T) {
	vt := &virtualTerm{cols: 12}

	_, err := runWithSize(
		newInputWidget(Input{Label: "Name", Placeholder: "nxkh4ng"}),
		strings.NewReader("\x03"),
		vt,
		fixedSize(12, defaultRows),
	)
	if !errors.Is(err, ErrCanceled) {
		t.Fatalf("err = %v; want ErrCanceled", err)
	}

	want := "? Name nxkh4"
	grid := vt.grid()
	if len(grid) == 0 || grid[0] != want {
		t.Fatalf("grid = %q; want first row %q", grid, want)
	}
}

// TestRunInputTypedFullWidthAtHome pins issue #15: a full-width typed line
// with the cursor at Home keeps its last cell.
func TestRunInputTypedFullWidthAtHome(t *testing.T) {
	vt := &virtualTerm{cols: 20}
	keys := strings.Repeat("a", 26) + "\x1b[H\x03"

	_, err := runWithSize(
		newInputWidget(Input{Label: "Name"}),
		strings.NewReader(keys),
		vt,
		fixedSize(20, defaultRows),
	)
	if !errors.Is(err, ErrCanceled) {
		t.Fatalf("err = %v; want ErrCanceled", err)
	}

	want := "? Name " + strings.Repeat("a", 13)
	grid := vt.grid()
	if len(grid) == 0 || grid[0] != want {
		t.Fatalf("grid = %q; want first row %q", grid, want)
	}
}

func fixedSize(cols, rows int) func() (int, int) {
	return func() (int, int) {
		return cols, rows
	}
}
