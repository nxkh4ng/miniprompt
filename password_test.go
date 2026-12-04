package miniprompt

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// passwordHeader is the header the tests expect for the "Password" label: the
// pending glyph, the label, and the space view adds before the line. The limit
// is wide enough that the header is never cut.
func passwordHeader() string {
	return headerLine(Glyphs{}, "Password", styles{}, defaultCols) + " "
}

func passwordPrefix() int {
	return displayWidth(passwordHeader())
}

func TestPasswordViewHidden(t *testing.T) {
	w := newPasswordWidget(Password{Label: "Password"})
	w.ed.insertText("s3cr3t")

	f := w.view(40, defaultRows)
	if f.lines[0] != "? Password " {
		t.Fatalf("line = %q; want the header only", f.lines[0])
	}

	if !f.cursorHidden {
		t.Fatal("cursorHidden = false; want true")
	}

	prefix := passwordPrefix()
	if f.cursorCol != prefix {
		t.Fatalf("cursorCol = %d; want %d", f.cursorCol, prefix)
	}

	if strings.Contains(f.lines[0], "s3cr3t") {
		t.Fatalf("line = %q; want no secret", f.lines[0])
	}
}

func TestPasswordViewHiddenPlaceholder(t *testing.T) {
	w := newPasswordWidget(Password{Label: "Password", Placeholder: "enter"})

	f := w.view(40, defaultRows)
	want := "? Password " + sgrDim + "enter" + sgrReset
	if f.lines[0] != want {
		t.Fatalf("line = %q; want %q", f.lines[0], want)
	}

	if !f.cursorHidden {
		t.Fatal("cursorHidden = false; want true")
	}
}

func TestPasswordViewMask(t *testing.T) {
	w := newPasswordWidget(Password{Label: "Password", Mask: '*'})
	w.ed.insertText("abc")

	f := w.view(40, defaultRows)
	if f.lines[0] != "? Password ***" {
		t.Fatalf("line = %q; want %q", f.lines[0], "? Password ***")
	}

	if f.cursorHidden {
		t.Fatal("cursorHidden = true; want false")
	}

	prefix := passwordPrefix()
	if f.cursorCol != prefix+3 {
		t.Fatalf("cursorCol = %d; want %d", f.cursorCol, prefix+3)
	}
}

func TestPasswordViewMaskUnicodeInput(t *testing.T) {
	w := newPasswordWidget(Password{Label: "Password", Mask: '*'})
	w.ed.insertText("世界")

	f := w.view(40, defaultRows)
	if f.lines[0] != "? Password **" {
		t.Fatalf("line = %q; want one mask per rune", f.lines[0])
	}

	prefix := passwordPrefix()
	if f.cursorCol != prefix+2 {
		t.Fatalf("cursorCol = %d; want %d", f.cursorCol, prefix+2)
	}
}

func TestPasswordViewMaskWideRune(t *testing.T) {
	w := newPasswordWidget(Password{Label: "Password", Mask: '名'})
	w.ed.insertText("abc")

	f := w.view(40, defaultRows)
	if f.lines[0] != "? Password 名名名" {
		t.Fatalf("line = %q; want three wide masks", f.lines[0])
	}

	prefix := passwordPrefix()
	if f.cursorCol != prefix+6 {
		t.Fatalf("cursorCol = %d; want %d", f.cursorCol, prefix+6)
	}
}

func TestPasswordViewEmptyPlaceholder(t *testing.T) {
	tests := []struct {
		name string
		in   Password
		hid  bool
	}{
		{"hidden", Password{Label: "Password", Placeholder: "enter"}, true},
		{"mask", Password{Label: "Password", Placeholder: "enter", Mask: '*'}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newPasswordWidget(tt.in).view(40, defaultRows)
			want := "? Password " + sgrDim + "enter" + sgrReset
			if f.lines[0] != want {
				t.Fatalf("line = %q; want %q", f.lines[0], want)
			}

			if f.cursorHidden != tt.hid {
				t.Fatalf("cursorHidden = %v; want %v", f.cursorHidden, tt.hid)
			}

			prefix := passwordPrefix()
			if f.cursorCol != prefix {
				t.Fatalf("cursorCol = %d; want %d", f.cursorCol, prefix)
			}
		})
	}
}

func TestPasswordViewClipped(t *testing.T) {
	header := passwordHeader()
	prefix := displayWidth(header)
	perRow := 20 - prefix - 1 // one cell stays free for the cursor

	w := newPasswordWidget(Password{Label: "Password", Mask: '*'})
	w.ed.insertText(strings.Repeat("ab", 40)) // 80 runes

	f := w.view(20, defaultRows)
	want := header + strings.Repeat("*", perRow)
	if f.lines[0] != want {
		t.Fatalf("line = %q; want the clipped tail %q", f.lines[0], want)
	}

	if f.cursorCol != prefix+perRow {
		t.Fatalf("cursorCol = %d; want %d", f.cursorCol, prefix+perRow)
	}
}

func TestPasswordViewWindowFollowsCursor(t *testing.T) {
	header := passwordHeader()
	prefix := displayWidth(header)
	perRow := 20 - prefix - 1 // one cell stays free for the cursor

	w := newPasswordWidget(Password{Label: "Password", Mask: '*'})
	w.ed.insertText(strings.Repeat("ab", 40))
	w.ed.home()

	f := w.view(20, defaultRows)
	want := header + strings.Repeat("*", perRow)
	if f.lines[0] != want {
		t.Fatalf("line = %q; want the head visible %q", f.lines[0], want)
	}

	if f.cursorCol != prefix {
		t.Fatalf("cursorCol = %d; want %d", f.cursorCol, prefix)
	}
}

func TestPasswordViewSelection(t *testing.T) {
	w := newPasswordWidget(Password{Label: "Password", Mask: '*'})
	w.ed.insertText("abc")
	w.ed.selectAll()

	f := w.view(40, defaultRows)
	want := "? Password " + sgrReverse + "***" + sgrReset
	if f.lines[0] != want {
		t.Fatalf("line = %q; want %q", f.lines[0], want)
	}

	prefix := passwordPrefix()
	if f.cursorCol != prefix+3 {
		t.Fatalf("cursorCol = %d; want %d", f.cursorCol, prefix+3)
	}
}

func TestPasswordViewHiddenSelection(t *testing.T) {
	w := newPasswordWidget(Password{Label: "Password"})
	w.ed.insertText("abc")
	w.ed.selectAll()

	f := w.view(40, defaultRows)
	if f.lines[0] != "? Password " {
		t.Fatalf("line = %q; want the header only", f.lines[0])
	}

	if !f.cursorHidden {
		t.Fatal("cursorHidden = false; want true")
	}

	if strings.Contains(f.lines[0], sgrReverse) {
		t.Fatal("line contains a selection highlight; want none in hidden mode")
	}
}

func TestPasswordFinal(t *testing.T) {
	tests := []struct {
		name  string
		in    Password
		value string
		want  string
	}{
		{"hidden", Password{Label: "Password"}, "s3cr3t", "✓ Password: (hidden)"},
		{"hidden without label", Password{}, "s3cr3t", "✓ (hidden)"},
		{"mask", Password{Label: "Password", Mask: '*'}, "abc", "✓ Password: ***"},
		{"mask without label", Password{Mask: '*'}, "abc", "✓ ***"},
		{"empty", Password{Label: "Password"}, "", "✓ Password: (empty)"},
		{"empty with mask", Password{Label: "Password", Mask: '*'}, "", "✓ Password: (empty)"},
		{"mask counts runes", Password{Label: "Password", Mask: '*'}, "世界", "✓ Password: **"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := newPasswordWidget(tt.in).final(tt.value)
			if len(got) != 1 || got[0] != tt.want {
				t.Fatalf("final = %q; want [%q]", got, tt.want)
			}
		})
	}
}

func TestPasswordFinalDoesNotLeak(t *testing.T) {
	const secret = "s3cr3t"

	for _, in := range []Password{
		{Label: "Password"},
		{Label: "Password", Mask: '*'},
	} {
		line := newPasswordWidget(in).final(secret)[0]
		if strings.Contains(line, secret) {
			t.Fatalf("final = %q; want no secret", line)
		}
	}
}

func TestPasswordHandle(t *testing.T) {
	tests := []struct {
		name       string
		ev         event
		wantBuf    string
		wantCursor int
		wantAction action
	}{
		{"backspace", event{kind: evBackspace}, "hello worl", 10, actRedraw},
		{"left", event{kind: evLeft}, "hello world", 10, actRedraw},
		{"select all", event{kind: evSelectAll}, "hello world", 11, actRedraw},
		{"paste", event{kind: evPaste, text: "!"}, "hello world!", 12, actRedraw},
		{"enter", event{kind: evEnter}, "hello world", 11, actSubmit},
		{"interrupt", event{kind: evInterrupt}, "hello world", 11, actCancel},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newPasswordWidget(Password{})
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

func TestPasswordRunHidden(t *testing.T) {
	var out strings.Builder

	got, err := run(newPasswordWidget(Password{Label: "Password"}), strings.NewReader("s3cr3t\r"), &out)
	if err != nil || got != "s3cr3t" {
		t.Fatalf("run = %q, %v; want s3cr3t, nil", got, err)
	}

	if strings.Contains(out.String(), "s3cr3t") {
		t.Fatalf("out = %q; want no secret", out.String())
	}

	if !strings.Contains(out.String(), "✓ Password: (hidden)") {
		t.Fatalf("out = %q; want the hidden final line", out.String())
	}
}

func TestPasswordRunMask(t *testing.T) {
	var out strings.Builder

	got, err := run(newPasswordWidget(Password{Label: "Password", Mask: '*'}), strings.NewReader("s3cr3t\r"), &out)
	if err != nil || got != "s3cr3t" {
		t.Fatalf("run = %q, %v; want s3cr3t, nil", got, err)
	}

	if strings.Contains(out.String(), "s3cr3t") {
		t.Fatalf("out = %q; want no secret", out.String())
	}

	if !strings.Contains(out.String(), "✓ Password: ******") {
		t.Fatalf("out = %q; want the masked final line", out.String())
	}
}

func TestPasswordRunEmpty(t *testing.T) {
	var out strings.Builder

	got, err := run(newPasswordWidget(Password{Label: "Password", Mask: '*'}), strings.NewReader("\r"), &out)
	if err != nil || got != "" {
		t.Fatalf("run = %q, %v; want empty, nil", got, err)
	}

	if !strings.Contains(out.String(), "✓ Password: (empty)") {
		t.Fatalf("out = %q; want the empty final line", out.String())
	}
}

func TestPasswordRunValidate(t *testing.T) {
	in := Password{
		Label: "Password",
		Mask:  '*',
		Validate: func(s string) error {
			if s == "" {
				return errors.New("password required")
			}
			return nil
		},
	}

	var out strings.Builder

	got, err := run(newPasswordWidget(in), strings.NewReader("\rabc\r"), &out)
	if err != nil || got != "abc" {
		t.Fatalf("run = %q, %v; want abc, nil", got, err)
	}

	if !strings.Contains(out.String(), "✗ password required") {
		t.Fatalf("out = %q; want the validator message", out.String())
	}

	if !strings.Contains(out.String(), "✓ Password: ***") {
		t.Fatalf("out = %q; want the masked final line", out.String())
	}
}

func TestPasswordRunCancel(t *testing.T) {
	var out strings.Builder

	_, err := run(newPasswordWidget(Password{Label: "Password"}), strings.NewReader("\x03"), &out)
	if !errors.Is(err, ErrCanceled) {
		t.Fatalf("err = %v; want ErrCanceled", err)
	}
}

func TestPasswordRunWithNotTerminal(t *testing.T) {
	var out bytes.Buffer

	_, err := Password{Label: "Password"}.RunWith(strings.NewReader("x"), &out)
	if !errors.Is(err, ErrNotTerminal) {
		t.Fatalf("err = %v; want ErrNotTerminal", err)
	}
}

// TestPasswordViewFitsWidth pins the invariants for every width: the row never
// exceeds cols and the cursor always stays on it. No placeholder or selection
// is used, so the lines contain no ANSI and displayWidth applies.
func TestPasswordViewFitsWidth(t *testing.T) {
	inputs := []Password{
		{Label: "Password"},
		{Label: "Password", Mask: '*'},
		{Label: "Password", Mask: '名'},
	}
	buffers := []string{"", "x", "世界", strings.Repeat("ab", 40)}

	for _, in := range inputs {
		for _, buf := range buffers {
			for cols := 1; cols <= 40; cols++ {
				w := newPasswordWidget(in)
				w.ed.insertText(buf)

				f := w.view(cols, defaultRows)
				if len(f.lines) != 1 {
					t.Fatalf("mask=%q buf=%q cols=%d: lines = %d", in.Mask, buf, cols, len(f.lines))
				}

				if got := displayWidth(f.lines[0]); got > cols {
					t.Fatalf("mask=%q buf=%q cols=%d: width = %d", in.Mask, buf, cols, got)
				}

				if f.cursorCol < 0 || f.cursorCol >= cols {
					t.Fatalf("mask=%q buf=%q cols=%d: cursorCol = %d", in.Mask, buf, cols, f.cursorCol)
				}
			}
		}
	}
}

func BenchmarkPasswordViewLong(b *testing.B) {
	w := newPasswordWidget(Password{Label: "Password", Mask: '*'})
	w.ed.insertText(strings.Repeat("a", 1<<16))

	for b.Loop() {
		w.view(80, defaultRows)
	}
}
