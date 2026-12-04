package miniprompt

import (
	"strconv"
	"strings"
)

// Style is one or more ANSI SGR sequences, such as Bold or Red.
//
// The zero value keeps the default style. Styles compose with +:
//
//	miniprompt.Bold + miniprompt.Red
//
// A Style is applied to text that has already been cut to the terminal width,
// so it changes colour, never layout. Only SGR sequences survive: any other
// escape in a Style is dropped when a prompt starts, so a typo cannot clear a
// row, move the cursor or switch the screen buffer.
type Style string

// SGR attributes, the terminal colours and the reset the renderer emits after
// every styled run.
const (
	Reset     Style = ansiCSI + "0m"
	Bold      Style = ansiCSI + "1m"
	Dim       Style = ansiCSI + "2m"
	Italic    Style = ansiCSI + "3m"
	Underline Style = ansiCSI + "4m"
	Reverse   Style = ansiCSI + "7m"

	// Terminal colours. The terminal maps each code to its own palette, so
	// these follow its theme. Use one directly for a foreground, or pass it to
	// Color for a background.
	Black  = ansiCSI + "30m"
	Red    = ansiCSI + "31m"
	Green  = ansiCSI + "32m"
	Yellow = ansiCSI + "33m"
	Blue   = ansiCSI + "34m"
	Purple = ansiCSI + "35m"
	Cyan   = ansiCSI + "36m"
	White  = ansiCSI + "37m"

	BrightBlack  = ansiCSI + "90m"
	BrightRed    = ansiCSI + "91m"
	BrightGreen  = ansiCSI + "92m"
	BrightYellow = ansiCSI + "93m"
	BrightBlue   = ansiCSI + "94m"
	BrightPurple = ansiCSI + "95m"
	BrightCyan   = ansiCSI + "96m"
	BrightWhite  = ansiCSI + "97m"
)

// Color returns a style for a terminal colour or a truecolour.
//
// value is either one of the terminal colour constants such as Red, or a
// truecolour written as "#rrggbb". A terminal colour follows the terminal
// theme; a truecolour is fixed. isBG draws the colour behind the text instead
// of on it. A value that is neither returns the empty Style, which leaves the
// text in the terminal's default colour.
func Color(value string, isBG bool) Style {
	if hex, ok := strings.CutPrefix(value, "#"); ok {
		r, g, b, ok := hexToRGB(hex)
		if !ok {
			return ""
		}
		return RgbColor(r, g, b, isBG)
	}

	code, ok := sgrCode(value)
	if !ok {
		return ""
	}

	if isBG {
		code += 10 // 30-37 -> 40-47; 90-97 -> 100-107
	}

	return Style(ansiCSI + strconv.Itoa(code) + "m")
}

// RgbColor returns a truecolour style from raw channels, for a colour computed
// at run time. isBG draws the colour behind the text instead of on it.
func RgbColor(r, g, b uint8, isBG bool) Style {
	prefix := "38;2;"
	if isBG {
		prefix = "48;2;"
	}

	channels := strconv.Itoa(int(r)) + ";" +
		strconv.Itoa(int(g)) + ";" +
		strconv.Itoa(int(b))

	return Style(ansiCSI + prefix + channels + "m")
}

// hexToRGB parses the six hex digits of a truecolour value.
func hexToRGB(s string) (r, g, b uint8, ok bool) {
	if len(s) != 6 {
		return 0, 0, 0, false
	}

	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}

	return uint8(v >> 16), uint8(v >> 8), uint8(v), true
}

// sgrCode parses a terminal colour style such as "\x1b[31m" into its palette
// code. Only the codes the constants use are accepted.
func sgrCode(s string) (int, bool) {
	body, ok := strings.CutPrefix(s, ansiCSI)
	if !ok {
		return 0, false
	}

	body, ok = strings.CutSuffix(body, "m")
	if !ok {
		return 0, false
	}

	n, err := strconv.Atoi(body)
	if err != nil {
		return 0, false
	}

	switch {
	case n >= 30 && n <= 37, n >= 90 && n <= 97:
		return n, true
	}

	return 0, false
}

// Theme selects the style of each part of a prompt.
//
// The zero value draws the default: the glyph and label are plain, the
// placeholder is dim, a selection is reverse and the validation footer is red.
// A field left empty keeps its default, and NoColor drops every style, defaults
// included. A widget ignores fields for parts it does not draw, so one Theme
// can be shared by every prompt:
//
//	theme := miniprompt.Theme{Pointer: miniprompt.Red}
//	miniprompt.Select[string]{Theme: theme, Label: "City", Options: cities}
//
// Styles reach the live block only: the final transcript line is always plain
// text, and a style never changes where a row is cut.
type Theme struct {
	// Pending styles the glyph before the label ("? " by default).
	Pending Style

	// Label styles the label on the header row.
	Label Style

	// Placeholder styles the hint shown while an Input or Password line is
	// empty.
	Placeholder Style

	// Selection styles the selected text inside an Input or Password line.
	Selection Style

	// Pointer styles the indent and marker before the current Select or
	// MultiSelect option.
	Pointer Style

	// Selected styles the label of the current option.
	Selected Style

	// Option styles the labels of the other options.
	Option Style

	// Unchecked styles the mark of an unpicked MultiSelect option.
	Unchecked Style

	// Checked styles the mark of a picked MultiSelect option.
	Checked Style

	// Error styles the validation footer shown after a rejected submit.
	Error Style

	// NoColor draws every part plain, ignoring the fields above.
	NoColor bool
}

// styles is a Theme resolved once when a prompt starts: defaults are filled in
// and every field holds only SGR sequences.
type styles struct {
	pending     Style
	label       Style
	placeholder Style
	selection   Style
	pointer     Style
	selected    Style
	option      Style
	unchecked   Style
	checked     Style
	err         Style
}

// resolve fills in the defaults. NoColor drops every style, so a plain prompt
// emits no styling escape at all.
func (t Theme) resolve() styles {
	if t.NoColor {
		return styles{}
	}

	return styles{
		pending:     sanitizeStyle(t.Pending),
		label:       sanitizeStyle(t.Label),
		placeholder: orStyle(t.Placeholder, Dim),
		selection:   orStyle(t.Selection, Reverse),
		pointer:     sanitizeStyle(t.Pointer),
		selected:    sanitizeStyle(t.Selected),
		option:      sanitizeStyle(t.Option),
		unchecked:   sanitizeStyle(t.Unchecked),
		checked:     sanitizeStyle(t.Checked),
		err:         orStyle(t.Error, Red),
	}
}

// wrap returns text wrapped in the style and closed with a reset, so a style
// cannot leak into the next row or the shell prompt. An empty style, or no
// text, returns text unchanged.
//
// text must already be cut to the terminal width: wrap only adds bytes, and
// cut and displayWidth do not skip SGR sequences.
func (s Style) wrap(text string) string {
	if s == "" || text == "" {
		return text
	}
	return string(s) + text + string(Reset)
}

// sanitizeStyle keeps only complete SGR sequences, so a Style cannot clear a
// row, move the cursor or switch the screen buffer. A sequence body may only
// hold parameter and intermediate bytes, so an escape hidden inside one is
// dropped as well. Parameters are kept as written, because a terminal ignores a
// code it does not know.
func sanitizeStyle(s Style) Style {
	var sb strings.Builder

	for i := 0; i < len(s); i++ {
		if s[i] != ansiESC[0] || i+1 >= len(s) || s[i+1] != '[' {
			continue
		}

		j := i + 2
		for j < len(s) && isCSIBody(s[j]) {
			j++
		}

		if j == len(s) {
			break // truncated sequence: nothing can follow it
		}

		if s[j] == 'm' {
			sb.WriteString(string(s[i : j+1]))
		}

		i = j
	}

	return Style(sb.String())
}

// isCSIBody reports whether b can sit between CSI and its final byte: a
// parameter byte (0x30-0x3f) or an intermediate byte (0x20-0x2f). A control
// byte, ESC included, makes the sequence malformed.
func isCSIBody(b byte) bool {
	return b >= 0x20 && b <= 0x3f
}

// orStyle returns s once sanitised, or def when s holds no SGR sequence.
func orStyle(s, def Style) Style {
	if c := sanitizeStyle(s); c != "" {
		return c
	}
	return def
}
