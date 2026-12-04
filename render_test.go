package miniprompt

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestGlyphText(t *testing.T) {
	tests := []struct {
		name string
		g    string
		want string
	}{
		{"default", "", "? "},
		{"hidden", " ", ""},
		{"custom", "[?]", "[?] "},
		{"tab hides like space", "\t", ""},
		{"newline flattened", "a\nb", "a b "},
		{"esc flattened", "\x1b[1m?", " [1m? "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := glyphText(tt.g, "?"); got != tt.want {
				t.Fatalf("glyphText(%q) = %q; want %q", tt.g, got, tt.want)
			}
		})
	}
}

func TestHeaderLine(t *testing.T) {
	tests := []struct {
		name  string
		g     Glyphs
		label string
		want  string
	}{
		{"default", Glyphs{}, "Name", "? Name"},
		{"hidden", Glyphs{Pending: " "}, "Name", "Name"},
		{"custom", Glyphs{Pending: "→"}, "Name", "→ Name"},
		{"label newline", Glyphs{}, "a\nb", "? a b"},
		{"label tab", Glyphs{}, "Na\tme", "? Na me"},
		{"label esc", Glyphs{}, "\x1b[31mred", "?  [31mred"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := headerLine(tt.g, tt.label, styles{}, 80); got != tt.want {
				t.Fatalf("headerLine() = %q; want %q", got, tt.want)
			}
		})
	}
}

func TestDoneText(t *testing.T) {
	tests := []struct {
		name  string
		g     Glyphs
		label string
		value string
		want  string
	}{
		{"default", Glyphs{}, "Name", "Alice", "✓ Name: Alice"},
		{"hidden", Glyphs{Done: " "}, "Name", "Alice", "Name: Alice"},
		{"custom", Glyphs{Done: "[✓]"}, "Name", "Alice", "[✓] Name: Alice"},
		{"label newline", Glyphs{}, "Na\nme", "Alice", "✓ Na me: Alice"},
		{"value tab", Glyphs{}, "Name", "Al\tice", "✓ Name: Al ice"},
		{"empty label", Glyphs{}, "", "Alice", "✓ Alice"},
		{"label already has colon", Glyphs{}, "Name:", "Alice", "✓ Name: Alice"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := doneText(tt.g, tt.label, tt.value); got != tt.want {
				t.Fatalf("doneText() = %q; want %q", got, tt.want)
			}
		})
	}
}

func TestFailText(t *testing.T) {
	tests := []struct {
		name string
		g    Glyphs
		msg  string
		want string
	}{
		{"default", Glyphs{}, "too short", "✗ too short"},
		{"hidden", Glyphs{Fail: " "}, "too short", "too short"},
		{"custom", Glyphs{Fail: "[x]"}, "no", "[x] no"},
		{"newline flattened", Glyphs{}, "a\nb\r\nc", "✗ a b  c"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := failText(tt.g, errors.New(tt.msg))
			if got != tt.want {
				t.Fatalf("failText() = %q; want %q", got, tt.want)
			}
		})
	}
}

func TestPrepareFrame(t *testing.T) {
	tests := []struct {
		name   string
		footer string
		cols   int
		want   string
	}{
		{"empty", "", 80, ""},
		{"fits", "✗ short", 80, "✗ short"},
		{"exact width", "abcd", 5, "abcd"},
		{"cut to width", "abcdef", 5, "abcd"},
		{"200 chars", strings.Repeat("a", 200), 80, strings.Repeat("a", 79)},
		{"newline flattened", "a\nb", 80, "a b"},
		{"tab flattened", "a\tb", 80, "a b"},
		{"wide runes cut by cells", strings.Repeat("界", 50), 80, strings.Repeat("界", 39)},
		{"narrower than one cell", "no", 1, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := prepareFrame(frame{footer: tt.footer}, tt.cols)
			if f.footer != tt.want {
				t.Fatalf("footer = %q; want %q", f.footer, tt.want)
			}

			if w := displayWidth(f.footer); w > max(tt.cols-1, 0) {
				t.Fatalf("footer width = %d; want <= %d", w, tt.cols-1)
			}
		})
	}
}

func TestPrepareFinal(t *testing.T) {
	label := "✓ Name "

	tests := []struct {
		name  string
		lines []string
		cols  int
		want  []string
	}{
		{"none", nil, 20, []string{}},
		{"fits", []string{"✓ ok"}, 20, []string{"✓ ok"}},
		{
			name:  "long value cut to cols-1",
			lines: []string{label + strings.Repeat("a", 100)},
			cols:  20,
			want:  []string{label + strings.Repeat("a", 12)},
		},
		{
			name:  "each line flattened",
			lines: []string{"a\nb", "c\td"},
			cols:  20,
			want:  []string{"a b", "c d"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := prepareFinal(tt.lines, tt.cols)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("lines = %q; want %q", got, tt.want)
			}

			for _, line := range got {
				if w := displayWidth(line); w > max(tt.cols-1, 0) {
					t.Fatalf("line width = %d; want <= %d", w, tt.cols-1)
				}
			}
		})
	}
}

func TestOneLine(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "plain", "plain"},
		{"newline", "a\nb", "a b"},
		{"crlf", "a\r\nb", "a  b"},
		{"tab", "a\tb", "a b"},
		{"nul", "a\x00b", "a b"},
		{"del", "a\x7fb", "a b"},
		{"unicode kept", "Tên lỗi", "Tên lỗi"},
		{"c1 control", "a\u0085b", "a b"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := oneLine(tt.in); got != tt.want {
				t.Fatalf("oneLine(%q) = %q; want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestFrameRows(t *testing.T) {
	tests := []struct {
		name string
		f    frame
		want int
	}{
		{"empty", frame{}, 1},
		{"one line", frame{lines: []string{"a"}}, 1},
		{"two lines", frame{lines: []string{"a", "b"}}, 2},
		{"footer only", frame{footer: "x"}, 1},
		{"line and footer", frame{lines: []string{"a"}, footer: "x"}, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.f.rows(); got != tt.want {
				t.Fatalf("rows() = %d; want %d", got, tt.want)
			}
		})
	}
}

func TestFrameCursor(t *testing.T) {
	// cursorRow and cursorCol are 0-based and do not change the row count.
	f := frame{
		lines:     []string{"? Name", "  a"},
		cursorRow: 1,
		cursorCol: 4,
	}

	if got := f.rows(); got != 2 {
		t.Fatalf("rows() = %d; want 2", got)
	}

	if f.cursorRow != 1 || f.cursorCol != 4 {
		t.Fatalf("cursor = %d,%d; want 1,4", f.cursorRow, f.cursorCol)
	}
}

func TestScrollOffset(t *testing.T) {
	tests := []struct {
		name                      string
		selected, maxItems, total int
		want                      int
	}{
		{"no items", 0, 5, 0, 0},
		{"no rows", 3, 0, 9, 0},
		{"negative rows", 3, -1, 9, 0},
		{"list fits", 4, 9, 9, 0},
		{"list shorter than window", 2, 20, 9, 0},
		{"first option", 0, 5, 9, 0},
		{"still in the first half", 2, 5, 9, 0},
		{"centred", 4, 5, 9, 2},
		{"centred later", 6, 5, 9, 4},
		{"last window", 8, 5, 9, 4},
		{"even window", 4, 4, 9, 3},
		{"single row", 7, 1, 9, 7},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scrollOffset(tt.selected, tt.maxItems, tt.total)
			if got != tt.want {
				t.Fatalf("scrollOffset(%d, %d, %d) = %d; want %d",
					tt.selected, tt.maxItems, tt.total, got, tt.want)
			}
		})
	}
}

// TestScrollOffsetKeepsSelectionVisible pins the invariant both widgets rely
// on: the window never leaves the list and always holds the selection.
func TestScrollOffsetKeepsSelectionVisible(t *testing.T) {
	for total := 1; total <= 12; total++ {
		for maxItems := 1; maxItems <= 12; maxItems++ {
			rows := min(maxItems, total)

			for selected := range total {
				offset := scrollOffset(selected, maxItems, total)

				if offset < 0 || offset > total-rows {
					t.Fatalf("total=%d maxItems=%d selected=%d: offset = %d; want in [0,%d]",
						total, maxItems, selected, offset, total-rows)
				}
				if selected < offset || selected >= offset+rows {
					t.Fatalf("total=%d maxItems=%d selected=%d: offset = %d hides the selection",
						total, maxItems, selected, offset)
				}
			}
		}
	}
}
