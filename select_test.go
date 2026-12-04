package miniprompt

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestSelectView(t *testing.T) {
	tests := []struct {
		name     string
		sel      Select[string]
		selected int
		cols     int
		rows     int
		want     []string
		wantRow  int
		wantCol  int
	}{
		{
			name: "first",
			sel: Select[string]{
				Label:   "City",
				Options: []string{"HCM", "Ha Noi", "Da Nang"},
			},
			cols:    40,
			rows:    10,
			want:    []string{"? City:", "  > HCM", "    Ha Noi", "    Da Nang"},
			wantRow: 1,
			wantCol: 4,
		},
		{
			name: "middle",
			sel: Select[string]{
				Label:   "City",
				Options: []string{"HCM", "Ha Noi", "Da Nang"},
			},
			selected: 1,
			cols:     40,
			rows:     10,
			want:     []string{"? City:", "    HCM", "  > Ha Noi", "    Da Nang"},
			wantRow:  2,
			wantCol:  4,
		},
		{
			name: "last",
			sel: Select[string]{
				Label:   "City",
				Options: []string{"HCM", "Ha Noi", "Da Nang"},
			},
			selected: 2,
			cols:     40,
			rows:     10,
			want:     []string{"? City:", "    HCM", "    Ha Noi", "  > Da Nang"},
			wantRow:  3,
			wantCol:  4,
		},
		{
			name: "no options",
			sel:  Select[string]{Label: "City"},
			cols: 40,
			rows: 10,
			want: []string{"? City:"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newSelectWidget(tt.sel)
			w.selected = tt.selected

			f := w.view(tt.cols, tt.rows)
			if !f.cursorHidden {
				t.Fatal("cursorHidden = false; want true")
			}
			if !slices.Equal(f.lines, tt.want) {
				t.Fatalf("lines = %q; want %q", f.lines, tt.want)
			}
			if f.cursorRow != tt.wantRow || f.cursorCol != tt.wantCol {
				t.Fatalf("cursor = %d,%d; want %d,%d",
					f.cursorRow, f.cursorCol, tt.wantRow, tt.wantCol)
			}
		})
	}
}

// TestSelectViewport pins that the selected option is always visible when the
// list is longer than the block.
func TestSelectViewport(t *testing.T) {
	options := make([]string, 10)
	for i := range options {
		options[i] = string(rune('0' + i))
	}

	for selected := range options {
		w := newSelectWidget(Select[string]{Label: "Pick", Options: options})
		w.selected = selected

		f := w.view(20, 5) // header + 3 options

		if len(f.lines) > 4 {
			t.Fatalf("selected=%d: lines = %d; want <= 4", selected, len(f.lines))
		}
		if f.cursorRow <= 0 || f.cursorRow >= len(f.lines) {
			t.Fatalf("selected=%d: cursorRow = %d; lines = %d",
				selected, f.cursorRow, len(f.lines))
		}
		if !strings.HasPrefix(f.lines[f.cursorRow], "  > ") {
			t.Fatalf("selected=%d: cursor line = %q; want selected pointer",
				selected, f.lines[f.cursorRow])
		}
	}
}

func TestSelectHandle(t *testing.T) {
	sel := Select[string]{Label: "City", Options: []string{"HCM", "Ha Noi", "Da Nang"}}

	tests := []struct {
		name     string
		selected int
		ev       event
		want     int
		wantAct  action
	}{
		{"up at first", 0, event{kind: evUp}, 0, actRedraw},
		{"down", 0, event{kind: evDown}, 1, actRedraw},
		{"down at last", 2, event{kind: evDown}, 2, actRedraw},
		{"home", 2, event{kind: evHome}, 0, actRedraw},
		{"end", 0, event{kind: evEnd}, 2, actRedraw},
		{"enter", 1, event{kind: evEnter}, 1, actSubmit},
		{"interrupt", 1, event{kind: evInterrupt}, 1, actCancel},
		{"page up ignored", 1, event{kind: evPageUp}, 1, actRedraw},
		{"page down ignored", 1, event{kind: evPageDown}, 1, actRedraw},
		{"tab ignored", 1, event{kind: evTab}, 1, actRedraw},
		{"rune ignored", 1, event{kind: evRune, r: 'x'}, 1, actRedraw},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newSelectWidget(sel)
			w.selected = tt.selected

			if got := w.handle(tt.ev); got != tt.wantAct {
				t.Fatalf("action = %v; want %v", got, tt.wantAct)
			}
			if w.selected != tt.want {
				t.Fatalf("selected = %d; want %d", w.selected, tt.want)
			}
		})
	}
}

func TestSelectRunSubmit(t *testing.T) {
	var out strings.Builder

	got, err := run(
		newSelectWidget(Select[string]{
			Label:   "City",
			Options: []string{"HCM", "Ha Noi", "Da Nang"},
		}),
		strings.NewReader("\x1b[B\r"),
		&out,
	)
	if err != nil || got != "Ha Noi" {
		t.Fatalf("run = %q, %v; want Ha Noi, nil", got, err)
	}

	if !strings.Contains(out.String(), "\r\x1b[K✓ City: Ha Noi") {
		t.Fatalf("out = %q; want final line", out.String())
	}
}

func TestSelectRunCancel(t *testing.T) {
	var out strings.Builder

	_, err := run(
		newSelectWidget(Select[string]{Label: "City", Options: []string{"HCM", "Ha Noi"}}),
		strings.NewReader("\x03"),
		&out,
	)
	if !errors.Is(err, ErrCanceled) {
		t.Fatalf("err = %v; want ErrCanceled", err)
	}
}

func TestSelectNoOptions(t *testing.T) {
	var out bytes.Buffer

	_, err := Select[string]{Label: "City"}.RunWith(strings.NewReader(""), &out)
	if !errors.Is(err, ErrNoOptions) {
		t.Fatalf("err = %v; want ErrNoOptions", err)
	}
}

func TestSelectNotTerminal(t *testing.T) {
	var out bytes.Buffer

	_, err := Select[string]{
		Label:   "City",
		Options: []string{"HCM"},
	}.RunWith(strings.NewReader("x"), &out)
	if !errors.Is(err, ErrNotTerminal) {
		t.Fatalf("err = %v; want ErrNotTerminal", err)
	}
}

// selectCity tests that fmt.Sprint uses fmt.Stringer for option labels.
type selectCity struct {
	Name string
}

func (c selectCity) String() string { return c.Name }

func TestSelectStringer(t *testing.T) {
	w := newSelectWidget(Select[selectCity]{
		Label: "City",
		Options: []selectCity{
			{Name: "HCM"},
			{Name: "Ha Noi"},
		},
	})

	f := w.view(40, 10)
	if !slices.Equal(f.lines, []string{"? City:", "  > HCM", "    Ha Noi"}) {
		t.Fatalf("lines = %q; want Stringer labels", f.lines)
	}
}

func TestSelectNonComparable(t *testing.T) {
	options := [][]string{{"a"}, {"b"}}

	w := newSelectWidget(Select[[]string]{Label: "Pick", Options: options})
	w.handle(event{kind: evDown})

	got, err := w.submit()
	if err != nil || !slices.Equal(got, options[1]) {
		t.Fatalf("submit = %v, %v; want %v, nil", got, err, options[1])
	}
}

func TestSelectFitsRowsAndWidth(t *testing.T) {
	sel := Select[string]{
		Label:    strings.Repeat("L", 40),
		Options:  []string{strings.Repeat("o", 100), "short", "third"},
		MaxItems: 2,
		Pointer:  strings.Repeat(">", 100),
	}

	for rows := 2; rows <= 10; rows++ {
		for cols := 1; cols <= 40; cols++ {
			w := newSelectWidget(sel)
			f := w.view(cols, rows)

			if len(f.lines) > rows-1 {
				t.Fatalf("rows=%d cols=%d: lines = %d; want <= %d",
					rows, cols, len(f.lines), rows-1)
			}
			for _, line := range f.lines {
				if got := displayWidth(line); got > cols {
					t.Fatalf("rows=%d cols=%d: line width = %d: %q",
						rows, cols, got, line)
				}
			}
		}
	}
}

func TestSelectFinalCut(t *testing.T) {
	value := strings.Repeat("x", 100)
	vt := &virtualTerm{}

	got, err := run(
		newSelectWidget(Select[string]{Label: "Pick", Options: []string{value}}),
		strings.NewReader("\r"),
		vt,
	)
	if err != nil || got != value {
		t.Fatalf("run = %q, %v; want full value, nil", got, err)
	}

	grid := vt.grid()
	if len(grid) == 0 {
		t.Fatal("grid empty; want final line")
	}
	if w := displayWidth(grid[0]); w > defaultCols-1 {
		t.Fatalf("final width = %d; want <= %d", w, defaultCols-1)
	}
}

func TestSelectMaxItems(t *testing.T) {
	options := []string{"a", "b", "c", "d", "e"}

	tests := []struct {
		name     string
		max      int
		rows     int
		selected int
		wantLen  int
	}{
		{"auto", 0, 10, 0, 6},          // header + all 5 options
		{"limit two", 2, 10, 0, 3},     // header + 2
		{"limit one", 1, 10, 4, 2},     // header + selected
		{"terminal wins", 10, 5, 0, 4}, // rows-2 = 3
		{"negative is auto", -1, 10, 0, 6},
		{"limit larger than list", 20, 10, 0, 6},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newSelectWidget(Select[string]{
				Label:    "Pick",
				Options:  options,
				MaxItems: tt.max,
			})
			w.selected = tt.selected

			f := w.view(20, tt.rows)
			if len(f.lines) != tt.wantLen {
				t.Fatalf("lines = %d; want %d", len(f.lines), tt.wantLen)
			}
			if f.cursorRow <= 0 || f.cursorRow >= len(f.lines) {
				t.Fatalf("cursorRow = %d; lines = %d", f.cursorRow, len(f.lines))
			}
			if !strings.HasPrefix(f.lines[f.cursorRow], "  > ") {
				t.Fatalf("cursor line = %q; want selected pointer", f.lines[f.cursorRow])
			}
		})
	}
}

func TestSelectPointer(t *testing.T) {
	tests := []struct {
		name     string
		pointer  string
		selected int
		want     []string
		wantCol  int
	}{
		{
			name:     "default",
			selected: 1,
			want:     []string{"? Pick:", "    a", "  > b"},
			wantCol:  4,
		},
		{
			name:     "arrow",
			pointer:  "→",
			selected: 1,
			want:     []string{"? Pick:", "    a", "  → b"},
			wantCol:  4,
		},
		{
			name:     "wide pointer",
			pointer:  ">>",
			selected: 1,
			want:     []string{"? Pick:", "     a", "  >> b"},
			wantCol:  5,
		},
		{
			name:     "hidden pointer",
			pointer:  " ",
			selected: 1,
			want:     []string{"? Pick:", "   a", "   b"},
			wantCol:  3,
		},
		{
			name:     "control flattened",
			pointer:  "\t> ",
			selected: 1,
			want:     []string{"? Pick:", "     a", "   > b"},
			wantCol:  5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newSelectWidget(Select[string]{
				Label:   "Pick",
				Options: []string{"a", "b"},
				Pointer: tt.pointer,
			})
			w.selected = tt.selected

			f := w.view(20, 10)
			if !slices.Equal(f.lines, tt.want) {
				t.Fatalf("lines = %q; want %q", f.lines, tt.want)
			}
			if f.cursorCol != tt.wantCol {
				t.Fatalf("cursorCol = %d; want %d", f.cursorCol, tt.wantCol)
			}
		})
	}
}

// TestSelectCentredWindow pins the scroll position: the selection keeps one row
// of context above and below while the list is longer than the block.
func TestSelectCentredWindow(t *testing.T) {
	sel := Select[string]{
		Label:    "Pick",
		Options:  []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"},
		MaxItems: 5,
	}

	tests := []struct {
		name     string
		selected int
		want     []string
		wantRow  int
	}{
		{
			name:     "top",
			selected: 0,
			want:     []string{"? Pick:", "  > a", "    b", "    c", "    d", "    e"},
			wantRow:  1,
		},
		{
			name:     "centred",
			selected: 4,
			want:     []string{"? Pick:", "    c", "    d", "  > e", "    f", "    g"},
			wantRow:  3,
		},
		{
			name:     "bottom",
			selected: 8,
			want:     []string{"? Pick:", "    e", "    f", "    g", "    h", "  > i"},
			wantRow:  5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newSelectWidget(sel)
			w.selected = tt.selected

			f := w.view(20, 24)
			if !slices.Equal(f.lines, tt.want) {
				t.Fatalf("lines = %q; want %q", f.lines, tt.want)
			}
			if f.cursorRow != tt.wantRow {
				t.Fatalf("cursorRow = %d; want %d", f.cursorRow, tt.wantRow)
			}
		})
	}
}

// TestSelectHandleUp pins the move back from a later option.
func TestSelectHandleUp(t *testing.T) {
	w := newSelectWidget(Select[string]{Label: "City", Options: []string{"a", "b"}})
	w.selected = 1

	if got := w.handle(event{kind: evUp}); got != actRedraw {
		t.Fatalf("action = %v; want %v", got, actRedraw)
	}
	if w.selected != 0 {
		t.Fatalf("selected = %d; want 0", w.selected)
	}
}

// TestSelectSubmitGuards pins the defensive checks: a widget built without
// options, or with a selection outside the list, returns ErrNoOptions instead
// of panicking.
func TestSelectSubmitGuards(t *testing.T) {
	t.Run("no options", func(t *testing.T) {
		if _, err := newSelectWidget(Select[string]{}).submit(); !errors.Is(err, ErrNoOptions) {
			t.Fatalf("err = %v; want ErrNoOptions", err)
		}
	})

	t.Run("selection out of range", func(t *testing.T) {
		w := newSelectWidget(Select[string]{Options: []string{"a"}})

		w.selected = 1
		if _, err := w.submit(); !errors.Is(err, ErrNoOptions) {
			t.Fatalf("selected=1: err = %v; want ErrNoOptions", err)
		}

		w.selected = -1
		if _, err := w.submit(); !errors.Is(err, ErrNoOptions) {
			t.Fatalf("selected=-1: err = %v; want ErrNoOptions", err)
		}
	})
}
