package miniprompt

import (
	"bytes"
	"errors"
	"strings"
	"testing"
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
			cols:    10,
			want:    "? Name " + sgrDim + "abc" + sgrReset, // avail = 10-7 = 3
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newInputWidget(tt.in)
			for _, r := range tt.keys {
				w.handle(event{kind: evRune, r: r})
			}

			f := w.view(tt.cols)
			if f.lines[0] != tt.want {
				t.Fatalf("line = %q; want %q", f.lines[0], tt.want)
			}

			if f.cursorCol != tt.wantCol {
				t.Fatalf("cursorCol = %d; want %d", f.cursorCol, tt.wantCol)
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

	f := w.view(20) // prefix 7, avail 13, window 12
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

	f := w.view(20)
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

	f := w.view(40)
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

	f := w.view(20)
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

	got, err := run(newInputWidget(Input{Label: "Name"}), strings.NewReader("Alice\r"), &out)
	if err != nil || got != "Alice" {
		t.Fatalf("run = %q, %v; want Alice, nil", got, err)
	}

	if !strings.HasSuffix(out.String(), "\r✓ Name Alice\x1b[K\r\n") {
		t.Fatalf("out = %q; want the final line", out.String())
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
