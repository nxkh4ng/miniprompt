package miniprompt

import (
	"errors"
	"strings"
	"testing"
)

// String forms of the Style constants, for expectations compared byte by byte.
// They derive from theme.go, so the SGR values have one source of truth.
const (
	sgrReset   = string(Reset)
	sgrDim     = string(Dim)
	sgrReverse = string(Reverse)
	sgrRed     = string(Red)
)

func TestStyleWrap(t *testing.T) {
	tests := []struct {
		name  string
		style Style
		text  string
		want  string
	}{
		{"zero style keeps text", "", "abc", "abc"},
		{"style wraps and resets", Style(sgrRed), "abc", sgrRed + "abc" + sgrReset},
		{"no text draws nothing", Style(sgrRed), "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.style.wrap(tt.text); got != tt.want {
				t.Fatalf("wrap(%q) = %q; want %q", tt.text, got, tt.want)
			}
		})
	}
}

func TestColor(t *testing.T) {
	tests := []struct {
		name string
		got  Style
		want string
	}{
		{"terminal foreground", Color(Red, false), "\x1b[31m"},
		{"terminal background", Color(Red, true), "\x1b[41m"},
		{"bright foreground", Color(BrightRed, false), "\x1b[91m"},
		{"bright background", Color(BrightRed, true), "\x1b[101m"},
		{"hex foreground", Color("#ff8700", false), "\x1b[38;2;255;135;0m"},
		{"hex background", Color("#ff8700", true), "\x1b[48;2;255;135;0m"},
		{"hex ignores case", Color("#FF8700", false), "\x1b[38;2;255;135;0m"},
		{"hex black", Color("#000000", false), "\x1b[38;2;0;0;0m"},
		{"short hex", Color("#ff870", false), ""},
		{"bad hex digit", Color("#ff87zz", false), ""},
		{"hex needs the hash", Color("ff8700", false), ""},
		{"palette index rejected", Color("205", false), ""},
		{"attribute rejected", Color(string(Bold), false), ""},
		{"name rejected", Color("red", false), ""},
		{"empty", Color("", true), ""},
		{"missing m suffix", Color("\x1b[31", false), ""},
		{"non numeric body", Color("\x1b[3Am", false), ""},
		{"invalid hex background", Color("#nope", true), ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if string(tt.got) != tt.want {
				t.Fatalf("style = %q; want %q", tt.got, tt.want)
			}
		})
	}
}

func TestRgbColor(t *testing.T) {
	tests := []struct {
		name string
		got  Style
		want string
	}{
		{"foreground", RgbColor(1, 2, 3, false), "\x1b[38;2;1;2;3m"},
		{"background", RgbColor(255, 0, 10, true), "\x1b[48;2;255;0;10m"},
		{"black", RgbColor(0, 0, 0, false), "\x1b[38;2;0;0;0m"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if string(tt.got) != tt.want {
				t.Fatalf("style = %q; want %q", tt.got, tt.want)
			}
		})
	}
}

func TestTerminalColors(t *testing.T) {
	tests := []struct {
		name  string
		color string
		fg    string
		bg    string
	}{
		{"black", Black, "30", "40"},
		{"red", Red, "31", "41"},
		{"green", Green, "32", "42"},
		{"yellow", Yellow, "33", "43"},
		{"blue", Blue, "34", "44"},
		{"purple", Purple, "35", "45"},
		{"cyan", Cyan, "36", "46"},
		{"white", White, "37", "47"},
		{"bright black", BrightBlack, "90", "100"},
		{"bright red", BrightRed, "91", "101"},
		{"bright green", BrightGreen, "92", "102"},
		{"bright yellow", BrightYellow, "93", "103"},
		{"bright blue", BrightBlue, "94", "104"},
		{"bright purple", BrightPurple, "95", "105"},
		{"bright cyan", BrightCyan, "96", "106"},
		{"bright white", BrightWhite, "97", "107"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, want := string(Color(tt.color, false)), ansiCSI+tt.fg+"m"; got != want {
				t.Fatalf("foreground = %q; want %q", got, want)
			}
			if got, want := string(Color(tt.color, true)), ansiCSI+tt.bg+"m"; got != want {
				t.Fatalf("background = %q; want %q", got, want)
			}
		})
	}
}

// TestTerminalColorConstants pins that the constants are untyped, so a Theme
// field accepts them directly and Color accepts them as a string.
func TestTerminalColorConstants(t *testing.T) {
	theme := Theme{Pending: Red, Pointer: BrightBlue}

	if theme.Pending != Style(sgrRed) {
		t.Fatalf("Pending = %q; want %q", theme.Pending, sgrRed)
	}
	if theme.Pointer != "\x1b[94m" {
		t.Fatalf("Pointer = %q; want %q", theme.Pointer, "\x1b[94m")
	}
	if got := Color(Cyan, false); got != "\x1b[36m" {
		t.Fatalf("Color = %q; want %q", got, "\x1b[36m")
	}
}

func TestThemeInvalidColor(t *testing.T) {
	if got := (Theme{Pending: Color("nope", false)}).resolve().pending; got != "" {
		t.Fatalf("pending = %q; want empty", got)
	}
}

// TestWidgetStyles pins that the driver can read back the theme and glyphs a
// widget resolved, including the widgets whose submit never fails.
func TestWidgetStyles(t *testing.T) {
	theme := Theme{Pending: Red, Label: Bold}
	glyphs := Glyphs{Pending: ">"}

	t.Run("confirm", func(t *testing.T) {
		w := newConfirmWidget(Confirm{Theme: theme, Glyphs: glyphs})

		if got := w.styles(); got != theme.resolve() {
			t.Fatalf("styles = %+v; want %+v", got, theme.resolve())
		}
		if got := w.glyphs(); got != glyphs {
			t.Fatalf("glyphs = %+v; want %+v", got, glyphs)
		}
	})

	t.Run("select", func(t *testing.T) {
		w := newSelectWidget(Select[string]{
			Theme:   theme,
			Glyphs:  glyphs,
			Options: []string{"a"},
		})

		if got := w.styles(); got != theme.resolve() {
			t.Fatalf("styles = %+v; want %+v", got, theme.resolve())
		}
		if got := w.glyphs(); got != glyphs {
			t.Fatalf("glyphs = %+v; want %+v", got, glyphs)
		}
	})
}

// TestThemeKeepsTranscriptPlain pins the plain-transcript goal: a themed prompt
// leaves the final line with no styling around it.
func TestThemeKeepsTranscriptPlain(t *testing.T) {
	in := Input{Theme: Theme{Pending: Bold + Red, Label: Bold}, Label: "Name"}

	var out strings.Builder
	if _, err := run(newInputWidget(in), strings.NewReader("Alice\r"), &out); err != nil {
		t.Fatalf("run = %v; want nil", err)
	}

	const final = "\r\x1b[K✓ Name: Alice\r\n"
	if !strings.HasSuffix(out.String(), final) {
		t.Fatalf("out = %q; want it to end with %q", out.String(), final)
	}
}

func TestSanitizeStyle(t *testing.T) {
	tests := []struct {
		name string
		in   Style
		want string
	}{
		{"empty", "", ""},
		{"colour kept", Style(sgrRed), sgrRed},
		{"combined kept", Bold + Red, "\x1b[1m\x1b[31m"},
		{"reset kept", Reset, sgrReset},
		{"clear line dropped", Style(ansiClearLine), ""},
		{"cursor hide dropped", Style(ansiCursorHide), ""},
		{"erase display dropped", Style(ansiCSI + "2J"), ""},
		{"plain text dropped", "red", ""},
		{"mixed keeps sgr only", Style(ansiCSI + "2J" + sgrDim + ansiCursorHide), sgrDim},
		{"truncated dropped", "\x1b[38", ""},
		{"embedded escape dropped", Style("\x1b[\x1bm"), ""},
		{"garbage after reset dropped", Style(sgrReset + "junk"), sgrReset},
		{"unknown final dropped", Style(ansiCSI + "5A" + sgrRed), sgrRed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(sanitizeStyle(tt.in)); got != tt.want {
				t.Fatalf("sanitizeStyle(%q) = %q; want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestThemeResolveDefaults(t *testing.T) {
	want := styles{
		placeholder: Dim,
		selection:   Reverse,
		err:         Red,
	}

	if got := (Theme{}).resolve(); got != want {
		t.Fatalf("resolve() = %+v; want %+v", got, want)
	}
}

func TestThemeResolveNoColor(t *testing.T) {
	theme := Theme{Pending: Style(sgrRed), Error: Style(sgrRed), NoColor: true}

	if got := theme.resolve(); got != (styles{}) {
		t.Fatalf("resolve() = %+v; want zero styles", got)
	}
}

func TestThemeResolveCancel(t *testing.T) {
	got := Theme{Placeholder: Reset, Error: Reset}.resolve()

	if got.placeholder != Reset || got.err != Reset {
		t.Fatalf("resolve() = %+v; want reset on both defaults", got)
	}
}

func TestThemeResolveSanitizes(t *testing.T) {
	got := Theme{Pending: Style(ansiCSI + "2J" + sgrRed)}.resolve()

	if got.pending != Red {
		t.Fatalf("pending = %q; want %q", got.pending, sgrRed)
	}
}

func TestInputTheme(t *testing.T) {
	theme := Theme{Pending: Style(sgrRed), Label: Bold}

	t.Run("placeholder", func(t *testing.T) {
		w := newInputWidget(Input{Theme: theme, Label: "Name", Placeholder: "hi"})

		f := w.view(40, defaultRows)
		want := sgrRed + "? " + sgrReset + string(Bold) + "Name" + sgrReset +
			" " + sgrDim + "hi" + sgrReset

		if f.lines[0] != want {
			t.Fatalf("line = %q; want %q", f.lines[0], want)
		}
		if f.cursorCol != 7 {
			t.Fatalf("cursorCol = %d; want 7", f.cursorCol)
		}
	})

	t.Run("selection", func(t *testing.T) {
		w := newInputWidget(Input{Theme: theme, Label: "Name"})
		w.ed.insertText("Alice")
		w.handle(event{kind: evSelectAll})

		f := w.view(40, defaultRows)
		want := sgrRed + "? " + sgrReset + string(Bold) + "Name" + sgrReset +
			" " + sgrReverse + "Alice" + sgrReset

		if f.lines[0] != want {
			t.Fatalf("line = %q; want %q", f.lines[0], want)
		}
	})
}

func TestInputThemeReset(t *testing.T) {
	w := newInputWidget(Input{Theme: Theme{Placeholder: Reset}, Label: "Name", Placeholder: "hi"})

	want := "? Name " + sgrReset + "hi" + sgrReset
	if got := w.view(40, defaultRows).lines[0]; got != want {
		t.Fatalf("line = %q; want %q", got, want)
	}
}

func TestThemeNoColor(t *testing.T) {
	theme := Theme{NoColor: true, Pending: Style(sgrRed), Error: Style(sgrRed)}

	w := newInputWidget(Input{Theme: theme, Label: "Name", Placeholder: "hi"})
	if got, want := w.view(40, defaultRows).lines[0], "? Name hi"; got != want {
		t.Fatalf("line = %q; want %q", got, want)
	}
}

func TestPasswordTheme(t *testing.T) {
	w := newPasswordWidget(Password{
		Theme: Theme{Pending: Style(sgrRed), Label: Bold},
		Label: "Password",
		Mask:  '*',
	})
	w.ed.insertText("abc")
	w.ed.selectAll()

	f := w.view(40, defaultRows)
	want := sgrRed + "? " + sgrReset + string(Bold) + "Password" + sgrReset +
		" " + sgrReverse + "***" + sgrReset

	if f.lines[0] != want {
		t.Fatalf("line = %q; want %q", f.lines[0], want)
	}
}

func TestConfirmTheme(t *testing.T) {
	w := newConfirmWidget(Confirm{
		Theme: Theme{Pending: Style(sgrRed), Label: Bold},
		Label: "Continue?",
	})

	want := sgrRed + "? " + sgrReset + string(Bold) + "Continue?" + sgrReset + " (y/N)"
	if got := w.view(40, defaultRows).lines[0]; got != want {
		t.Fatalf("line = %q; want %q", got, want)
	}
}

func TestSelectTheme(t *testing.T) {
	w := newSelectWidget(Select[string]{
		Theme: Theme{
			Pointer:  Style(sgrRed),
			Selected: Bold,
			Option:   Dim,
		},
		Label:   "City",
		Options: []string{"HCM", "Ha Noi"},
	})

	f := w.view(40, 10)
	want := []string{
		"? City:",
		sgrRed + "  > " + sgrReset + string(Bold) + "HCM" + sgrReset,
		"    " + sgrDim + "Ha Noi" + sgrReset,
	}

	if len(f.lines) != len(want) {
		t.Fatalf("lines = %q; want %q", f.lines, want)
	}
	for i := range want {
		if f.lines[i] != want[i] {
			t.Fatalf("line %d = %q; want %q", i, f.lines[i], want[i])
		}
	}
}

func TestMultiSelectTheme(t *testing.T) {
	w := newMultiSelectWidget(MultiSelect[string]{
		Theme: Theme{
			Pointer:   Red,
			Selected:  Bold,
			Option:    Dim,
			Checked:   Green,
			Unchecked: BrightBlack,
		},
		Label:   "Music",
		Options: []string{"Classic", "Metal"},
	})
	w.picked[1] = true

	f := w.view(40, 10)
	want := []string{
		"? Music:",
		sgrRed + "  > " + sgrReset + "\x1b[90m[ ] " + sgrReset +
			string(Bold) + "Classic" + sgrReset,
		"    " + "\x1b[32m[x] " + sgrReset + sgrDim + "Metal" + sgrReset,
	}

	if len(f.lines) != len(want) {
		t.Fatalf("lines = %q; want %q", f.lines, want)
	}
	for i := range want {
		if f.lines[i] != want[i] {
			t.Fatalf("line %d = %q; want %q", i, f.lines[i], want[i])
		}
	}
}

func TestRunThemeErrorFooter(t *testing.T) {
	in := Input{
		Theme: Theme{Error: Blue},
		Label: "Name",
		Validate: func(string) error {
			return errors.New("no")
		},
	}

	var out strings.Builder
	if _, err := run(newInputWidget(in), strings.NewReader("\r\x03"), &out); !errors.Is(err, ErrCanceled) {
		t.Fatalf("run = %v; want ErrCanceled", err)
	}

	if want := "\x1b[34m✗ no\x1b[0m"; !strings.Contains(out.String(), want) {
		t.Fatalf("out = %q; want %q", out.String(), want)
	}
}

func TestThemeSanitizedAtView(t *testing.T) {
	w := newInputWidget(Input{Theme: Theme{Pending: Style(ansiCSI + "2J" + sgrRed)}, Label: "Name"})

	f := w.view(40, defaultRows)
	if strings.Contains(f.lines[0], ansiCSI+"2J") {
		t.Fatalf("line = %q; want the screen clear dropped", f.lines[0])
	}
	if !strings.Contains(f.lines[0], sgrRed) {
		t.Fatalf("line = %q; want the colour kept", f.lines[0])
	}
}

// stripSGR removes the sequences a theme adds, so a test can compare a styled
// row with the plain one it must not shift.
func stripSGR(s string) string {
	var sb strings.Builder

	for i := 0; i < len(s); {
		if s[i] == ansiESC[0] && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && !isCSIFinal(s[j]) {
				j++
			}
			i = j + 1
			continue
		}

		sb.WriteByte(s[i])
		i++
	}

	return sb.String()
}

func TestThemeKeepsLayout(t *testing.T) {
	theme := Theme{
		Pending:     Bold + RgbColor(255, 0, 0, false),
		Label:       Underline,
		Placeholder: Color(Blue, true),
		Selection:   Reverse,
		Pointer:     RgbColor(0, 0, 255, true),
		Selected:    Italic,
		Option:      Dim,
		Checked:     Green,
		Unchecked:   BrightBlack,
		Error:       Red,
	}

	tests := []struct {
		name   string
		themed frame
		plain  frame
	}{
		{
			name:   "input placeholder",
			themed: newInputWidget(Input{Theme: theme, Label: "Name", Placeholder: "abcdef"}).view(12, defaultRows),
			plain:  newInputWidget(Input{Label: "Name", Placeholder: "abcdef"}).view(12, defaultRows),
		},
		{
			name: "multi select",
			themed: func() frame {
				w := newMultiSelectWidget(MultiSelect[string]{
					Theme:   theme,
					Label:   "Music",
					Options: []string{"Classic", "Metal", "Pop"},
				})
				w.picked[0] = true
				return w.view(20, 10)
			}(),
			plain: func() frame {
				w := newMultiSelectWidget(MultiSelect[string]{
					Label:   "Music",
					Options: []string{"Classic", "Metal", "Pop"},
				})
				w.picked[0] = true
				return w.view(20, 10)
			}(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if len(tt.themed.lines) != len(tt.plain.lines) {
				t.Fatalf("lines = %d; want %d", len(tt.themed.lines), len(tt.plain.lines))
			}

			for i, line := range tt.themed.lines {
				if !strings.Contains(line, ansiESC) {
					t.Fatalf("line %d = %q; want styling", i, line)
				}
				if got, want := stripSGR(line), stripSGR(tt.plain.lines[i]); got != want {
					t.Fatalf("line %d = %q; want %q before styling", i, got, want)
				}
			}

			if tt.themed.cursorCol != tt.plain.cursorCol {
				t.Fatalf("cursorCol = %d; want %d", tt.themed.cursorCol, tt.plain.cursorCol)
			}
		})
	}
}

func FuzzSanitizeStyle(f *testing.F) {
	f.Add("")
	f.Add(sgrRed)
	f.Add(ansiCSI + "2J" + sgrDim)
	f.Add("\x1b[38;5;205m")

	f.Fuzz(func(t *testing.T, in string) {
		got := string(sanitizeStyle(Style(in)))
		if again := string(sanitizeStyle(Style(got))); again != got {
			t.Fatalf("sanitizeStyle(%q) = %q; second pass = %q", in, got, again)
		}

		for i := range len(got) {
			if got[i] == ansiESC[0] && (i+1 >= len(got) || got[i+1] != '[') {
				t.Fatalf("sanitizeStyle(%q) = %q; want only CSI sequences", in, got)
			}
		}
	})
}

func FuzzRowText(f *testing.F) {
	f.Add(0, "", "", "")
	f.Add(5, "ab", "cd", "ef")
	f.Add(-1, "a", "b", "c")
	f.Add(3, "界", "界", "x")

	f.Fuzz(func(t *testing.T, limit int, a, b, c string) {
		pa, pb, pc := rowText(limit, a, b, c)

		if got, want := pa+pb+pc, cut(a+b+c, limit); got != want {
			t.Fatalf("rowText(%d, %q, %q, %q) = %q; want %q", limit, a, b, c, got, want)
		}
	})
}
