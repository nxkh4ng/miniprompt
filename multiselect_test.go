package miniprompt

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestMultiSelectView(t *testing.T) {
	tests := []struct {
		name     string
		ms       MultiSelect[string]
		selected int
		picked   []int
		cols     int
		rows     int
		want     []string
		wantRow  int
		wantCol  int
	}{
		{
			name: "default box",
			ms: MultiSelect[string]{
				Label:   "Music",
				Options: []string{"Classic", "Metal", "Pop"},
			},
			cols:    40,
			rows:    10,
			want:    []string{"? Music:", "  > [ ] Classic", "    [ ] Metal", "    [ ] Pop"},
			wantRow: 1,
			wantCol: 4,
		},
		{
			name: "checked middle",
			ms: MultiSelect[string]{
				Label:   "Music",
				Options: []string{"Classic", "Metal", "Pop"},
			},
			selected: 1,
			picked:   []int{1},
			cols:     40,
			rows:     10,
			want:     []string{"? Music:", "    [ ] Classic", "  > [x] Metal", "    [ ] Pop"},
			wantRow:  2,
			wantCol:  4,
		},
		{
			name: "hidden box",
			ms: MultiSelect[string]{
				Label:   "Music",
				Options: []string{"Classic", "Metal", "Pop"},
				Box:     Box{Checked: " ", Unchecked: " "},
			},
			cols:    40,
			rows:    10,
			want:    []string{"? Music:", "  > Classic", "    Metal", "    Pop"},
			wantRow: 1,
			wantCol: 4,
		},
		{
			name: "no options",
			ms:   MultiSelect[string]{Label: "Music"},
			cols: 40,
			rows: 10,
			want: []string{"? Music:"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newMultiSelectWidget(tt.ms)
			w.selected = tt.selected
			for _, i := range tt.picked {
				w.picked[i] = true
			}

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

// TestMultiSelectViewport pins that the current option is always visible when
// the list is longer than the block.
func TestMultiSelectViewport(t *testing.T) {
	options := make([]string, 10)
	for i := range options {
		options[i] = string(rune('0' + i))
	}

	for selected := range options {
		w := newMultiSelectWidget(MultiSelect[string]{Label: "Pick", Options: options})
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

func TestMultiSelectHandle(t *testing.T) {
	ms := MultiSelect[string]{Label: "Music", Options: []string{"Classic", "Metal", "Pop"}}

	tests := []struct {
		name     string
		selected int
		picked   []bool
		ev       event
		wantSel  int
		wantPick []bool
		wantAct  action
	}{
		{"up at first", 0, nil, event{kind: evUp}, 0, nil, actRedraw},
		{"down", 0, nil, event{kind: evDown}, 1, nil, actRedraw},
		{"down at last", 2, nil, event{kind: evDown}, 2, nil, actRedraw},
		{"home", 2, nil, event{kind: evHome}, 0, nil, actRedraw},
		{"end", 0, nil, event{kind: evEnd}, 2, nil, actRedraw},
		{"space checks", 1, nil, event{kind: evRune, r: ' '}, 1, []bool{false, true, false}, actRedraw},
		{"space unchecks", 1, []bool{false, true, false}, event{kind: evRune, r: ' '}, 1, []bool{false, false, false}, actRedraw},
		{"other rune ignored", 1, nil, event{kind: evRune, r: 'x'}, 1, nil, actRedraw},
		{"enter", 1, nil, event{kind: evEnter}, 1, nil, actSubmit},
		{"interrupt", 1, nil, event{kind: evInterrupt}, 1, nil, actCancel},
		{"page up ignored", 1, nil, event{kind: evPageUp}, 1, nil, actRedraw},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newMultiSelectWidget(ms)
			w.selected = tt.selected
			if tt.picked != nil {
				copy(w.picked, tt.picked)
			}

			if got := w.handle(tt.ev); got != tt.wantAct {
				t.Fatalf("action = %v; want %v", got, tt.wantAct)
			}
			if w.selected != tt.wantSel {
				t.Fatalf("selected = %d; want %d", w.selected, tt.wantSel)
			}
			if tt.wantPick != nil && !slices.Equal(w.picked, tt.wantPick) {
				t.Fatalf("picked = %v; want %v", w.picked, tt.wantPick)
			}
		})
	}
}

func TestMultiSelectRunSubmit(t *testing.T) {
	var out strings.Builder

	// down + space checks Metal; up + space checks Classic; enter submits.
	got, err := run(
		newMultiSelectWidget(MultiSelect[string]{
			Label:   "Music",
			Options: []string{"Classic", "Metal", "Pop"},
		}),
		strings.NewReader("\x1b[B \x1b[A \r"),
		&out,
	)
	if err != nil || !slices.Equal(got, []string{"Classic", "Metal"}) {
		t.Fatalf("run = %q, %v; want [Classic Metal], nil", got, err)
	}

	if !strings.Contains(out.String(), "\r\x1b[K✓ Music: Classic, Metal") {
		t.Fatalf("out = %q; want final line", out.String())
	}
}

func TestMultiSelectRunEmpty(t *testing.T) {
	var out strings.Builder

	got, err := run(
		newMultiSelectWidget(MultiSelect[string]{Label: "Music", Options: []string{"Pop"}}),
		strings.NewReader("\r"),
		&out,
	)
	if err != nil || got != nil {
		t.Fatalf("run = %v, %v; want nil, nil", got, err)
	}

	if !strings.Contains(out.String(), "✓ Music: (none)") {
		t.Fatalf("out = %q; want (none)", out.String())
	}
}

func TestMultiSelectValidate(t *testing.T) {
	var out strings.Builder

	ms := MultiSelect[string]{
		Label:   "Music",
		Options: []string{"Classic", "Metal"},
		Validate: func(picked []string) error {
			if len(picked) == 0 {
				return errors.New("choose at least 1")
			}
			return nil
		},
	}

	// enter rejects the empty selection; space checks Classic; enter submits.
	got, err := run(newMultiSelectWidget(ms), strings.NewReader("\r \r"), &out)
	if err != nil || !slices.Equal(got, []string{"Classic"}) {
		t.Fatalf("run = %q, %v; want [Classic], nil", got, err)
	}

	if !strings.Contains(out.String(), "✗ choose at least 1") {
		t.Fatalf("out = %q; want validation footer", out.String())
	}
}

func TestMultiSelectRunCancel(t *testing.T) {
	var out strings.Builder

	_, err := run(
		newMultiSelectWidget(MultiSelect[string]{Label: "Music", Options: []string{"Pop"}}),
		strings.NewReader("\x03"),
		&out,
	)
	if !errors.Is(err, ErrCanceled) {
		t.Fatalf("err = %v; want ErrCanceled", err)
	}
}

func TestMultiSelectNoOptions(t *testing.T) {
	var out bytes.Buffer

	_, err := MultiSelect[string]{Label: "Music"}.RunWith(strings.NewReader(""), &out)
	if !errors.Is(err, ErrNoOptions) {
		t.Fatalf("err = %v; want ErrNoOptions", err)
	}
}

func TestMultiSelectNotTerminal(t *testing.T) {
	var out bytes.Buffer

	_, err := MultiSelect[string]{
		Label:   "Music",
		Options: []string{"Pop"},
	}.RunWith(strings.NewReader("x"), &out)
	if !errors.Is(err, ErrNotTerminal) {
		t.Fatalf("err = %v; want ErrNotTerminal", err)
	}
}

func TestMultiSelectBox(t *testing.T) {
	tests := []struct {
		name string
		box  Box
		want []string
	}{
		{
			name: "default",
			box:  Box{},
			want: []string{"? Pick:", "    [ ] a", "  > [ ] b"},
		},
		{
			name: "custom",
			box:  Box{Checked: "◉", Unchecked: "○"},
			want: []string{"? Pick:", "    ○ a", "  > ○ b"},
		},
		{
			name: "empty field defaults",
			box:  Box{Checked: ""},
			want: []string{"? Pick:", "    [ ] a", "  > [ ] b"},
		},
		{
			name: "both hidden",
			box:  Box{Checked: " ", Unchecked: " "},
			want: []string{"? Pick:", "    a", "  > b"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newMultiSelectWidget(MultiSelect[string]{
				Label:   "Pick",
				Options: []string{"a", "b"},
				Box:     tt.box,
			})
			w.selected = 1

			f := w.view(20, 10)
			if !slices.Equal(f.lines, tt.want) {
				t.Fatalf("lines = %q; want %q", f.lines, tt.want)
			}
		})
	}
}

func TestMultiSelectCheckedMark(t *testing.T) {
	w := newMultiSelectWidget(MultiSelect[string]{
		Label:   "Pick",
		Options: []string{"a", "b"},
		Box:     Box{Checked: "◉", Unchecked: "○"},
	})
	w.picked[1] = true

	f := w.view(20, 10)
	want := []string{"? Pick:", "  > ○ a", "    ◉ b"}
	if !slices.Equal(f.lines, want) {
		t.Fatalf("lines = %q; want %q", f.lines, want)
	}
}

// multiCity tests that fmt.Sprint uses fmt.Stringer for option labels.
type multiCity struct {
	Name string
}

func (c multiCity) String() string { return c.Name }

func TestMultiSelectStringer(t *testing.T) {
	w := newMultiSelectWidget(MultiSelect[multiCity]{
		Label:   "City",
		Options: []multiCity{{Name: "HCM"}, {Name: "Ha Noi"}},
	})

	f := w.view(40, 10)
	if !slices.Equal(f.lines, []string{"? City:", "  > [ ] HCM", "    [ ] Ha Noi"}) {
		t.Fatalf("lines = %q; want Stringer labels", f.lines)
	}
}

func TestMultiSelectNonComparable(t *testing.T) {
	options := [][]string{{"a"}, {"b"}}

	w := newMultiSelectWidget(MultiSelect[[]string]{Label: "Pick", Options: options})
	w.handle(event{kind: evDown})
	w.handle(event{kind: evRune, r: ' '})

	got, err := w.submit()
	if err != nil || len(got) != 1 || !slices.Equal(got[0], []string{"b"}) {
		t.Fatalf("submit = %v, %v; want [[b]], nil", got, err)
	}
}

func TestMultiSelectFitsRowsAndWidth(t *testing.T) {
	ms := MultiSelect[string]{
		Label:    strings.Repeat("L", 40),
		Options:  []string{strings.Repeat("o", 100), "short", "third"},
		MaxItems: 2,
		Pointer:  strings.Repeat(">", 100),
		Box:      Box{Checked: strings.Repeat("c", 50), Unchecked: "u"},
	}

	for rows := 2; rows <= 10; rows++ {
		for cols := 1; cols <= 40; cols++ {
			w := newMultiSelectWidget(ms)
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

func TestMultiSelectFinalCut(t *testing.T) {
	value := strings.Repeat("x", 100)
	vt := &virtualTerm{}

	got, err := run(
		newMultiSelectWidget(MultiSelect[string]{Label: "Pick", Options: []string{value}}),
		strings.NewReader(" \r"),
		vt,
	)
	if err != nil || !slices.Equal(got, []string{value}) {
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

// TestMultiSelectCentredWindow pins the same scroll position for the checkbox
// layout, which shares scrollOffset with Select.
func TestMultiSelectCentredWindow(t *testing.T) {
	w := newMultiSelectWidget(MultiSelect[string]{
		Label:    "Pick",
		Options:  []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"},
		MaxItems: 5,
	})
	w.selected = 4

	f := w.view(20, 24)

	want := []string{"? Pick:", "    [ ] c", "    [ ] d", "  > [ ] e", "    [ ] f", "    [ ] g"}
	if !slices.Equal(f.lines, want) {
		t.Fatalf("lines = %q; want %q", f.lines, want)
	}
	if f.cursorRow != 3 {
		t.Fatalf("cursorRow = %d; want 3", f.cursorRow)
	}
}

// TestMultiSelectSubmitNoOptions pins the defensive check: a widget built
// without options returns ErrNoOptions instead of panicking.
func TestMultiSelectSubmitNoOptions(t *testing.T) {
	if _, err := newMultiSelectWidget(MultiSelect[string]{}).submit(); !errors.Is(err, ErrNoOptions) {
		t.Fatalf("err = %v; want ErrNoOptions", err)
	}
}
