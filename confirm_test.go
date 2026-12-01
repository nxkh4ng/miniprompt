package miniprompt

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestConfirmView(t *testing.T) {
	tests := []struct {
		name string
		con  Confirm
		cols int
		want []string
	}{
		{
			name: "default no",
			con:  Confirm{Label: "Continue?"},
			cols: 40,
			want: []string{"? Continue? (y/N)"},
		},
		{
			name: "default yes",
			con:  Confirm{Label: "Continue?", Default: true},
			cols: 40,
			want: []string{"? Continue? (Y/n)"},
		},
		{
			name: "empty label",
			con:  Confirm{},
			cols: 40,
			want: []string{"? (y/N)"},
		},
		{
			name: "hidden glyph",
			con:  Confirm{Glyphs: Glyphs{Pending: " "}, Label: "Continue?"},
			cols: 40,
			want: []string{"Continue? (y/N)"},
		},
		{
			name: "custom glyph",
			con:  Confirm{Glyphs: Glyphs{Pending: ">"}, Label: "Continue?"},
			cols: 40,
			want: []string{"> Continue? (y/N)"},
		},
		{
			name: "control rune flattened",
			con:  Confirm{Label: "Cont\tinue"},
			cols: 40,
			want: []string{"? Cont inue (y/N)"},
		},
		{
			name: "cut to width",
			con:  Confirm{Label: strings.Repeat("x", 40)},
			cols: 10,
			want: []string{"? xxxxxxx"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newConfirmWidget(tt.con).view(tt.cols, 24)
			if !f.cursorHidden {
				t.Fatal("cursorHidden = false; want true")
			}
			if !slices.Equal(f.lines, tt.want) {
				t.Fatalf("lines = %q; want %q", f.lines, tt.want)
			}
			for _, line := range f.lines {
				if w := displayWidth(line); w > tt.cols {
					t.Fatalf("line width = %d; want <= %d: %q", w, tt.cols, line)
				}
			}
		})
	}
}

func TestConfirmHandle(t *testing.T) {
	tests := []struct {
		name     string
		defaultV bool
		ev       event
		wantAct  action
		wantAns  bool
	}{
		{"y", false, event{kind: evRune, r: 'y'}, actSubmit, true},
		{"Y", false, event{kind: evRune, r: 'Y'}, actSubmit, true},
		{"n", true, event{kind: evRune, r: 'n'}, actSubmit, false},
		{"N", true, event{kind: evRune, r: 'N'}, actSubmit, false},
		{"enter default no", false, event{kind: evEnter}, actSubmit, false},
		{"enter default yes", true, event{kind: evEnter}, actSubmit, true},
		{"other rune ignored", true, event{kind: evRune, r: 'x'}, actRedraw, false},
		{"tab ignored", true, event{kind: evTab}, actRedraw, false},
		{"interrupt", true, event{kind: evInterrupt}, actCancel, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newConfirmWidget(Confirm{Label: "Continue?", Default: tt.defaultV})

			if got := w.handle(tt.ev); got != tt.wantAct {
				t.Fatalf("action = %v; want %v", got, tt.wantAct)
			}
			if w.answer != tt.wantAns {
				t.Fatalf("answer = %v; want %v", w.answer, tt.wantAns)
			}
		})
	}
}

func TestConfirmRunSubmit(t *testing.T) {
	tests := []struct {
		name  string
		con   Confirm
		input string
		want  bool
	}{
		{"y", Confirm{Label: "Continue?"}, "y", true},
		{"n", Confirm{Label: "Continue?"}, "n", false},
		{"uppercase Y", Confirm{Label: "Continue?"}, "Y", true},
		{"enter default no", Confirm{Label: "Continue?"}, "\r", false},
		{"enter default yes", Confirm{Label: "Continue?", Default: true}, "\r", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder

			got, err := run(newConfirmWidget(tt.con), strings.NewReader(tt.input), &out)
			if err != nil || got != tt.want {
				t.Fatalf("run = %v, %v; want %v, nil", got, err, tt.want)
			}

			value := "No"
			if tt.want {
				value = "Yes"
			}
			if !strings.Contains(out.String(), "\r✓ Continue?: "+value+"\x1b[K") {
				t.Fatalf("out = %q; want final line %q", out.String(), value)
			}
		})
	}
}

func TestConfirmRunCancel(t *testing.T) {
	var out strings.Builder

	got, err := run(
		newConfirmWidget(Confirm{Label: "Continue?"}),
		strings.NewReader("\x03"),
		&out,
	)
	if !errors.Is(err, ErrCanceled) {
		t.Fatalf("err = %v; want ErrCanceled", err)
	}
	if got {
		t.Fatalf("run = %v; want false on cancel", got)
	}
}

func TestConfirmNotTerminal(t *testing.T) {
	var out bytes.Buffer

	_, err := Confirm{Label: "Continue?"}.RunWith(strings.NewReader("y"), &out)
	if !errors.Is(err, ErrNotTerminal) {
		t.Fatalf("err = %v; want ErrNotTerminal", err)
	}
}

// TestConfirmFitsWidth pins that the one-row block never draws wider than the
// terminal, whatever cols it is given.
func TestConfirmFitsWidth(t *testing.T) {
	con := Confirm{Label: strings.Repeat("L", 40), Default: true}

	for cols := 1; cols <= 40; cols++ {
		f := newConfirmWidget(con).view(cols, 24)

		if len(f.lines) != 1 {
			t.Fatalf("cols=%d: lines = %d; want 1", cols, len(f.lines))
		}
		if w := displayWidth(f.lines[0]); w > cols {
			t.Fatalf("cols=%d: line width = %d: %q", cols, w, f.lines[0])
		}
	}
}
