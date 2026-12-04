// Package miniprompt renders interactive prompts in a terminal.
//
// A prompt is a block of rows the package repaints in place while it is open.
// On submit the block is replaced by one final line, such as "✓ Name: Alice".
// On cancel it stays visible, with the cursor moved below it. Rows above the
// block are never touched, so a series of prompts reads like a form printed
// into the terminal transcript.
//
// The package provides five widgets:
//
//   - Input reads one line of text.
//   - Password reads one line without showing it.
//   - Select chooses one value from a list.
//   - MultiSelect chooses any number of values from a list.
//   - Confirm asks a yes-or-no question.
//
// Every widget has a Run method that prompts on os.Stdin and os.Stdout, and a
// RunWith method that takes explicit streams. Both streams must be terminals:
// a prompt is a live, full-duplex session with no pipe fallback, so scripts
// and CI receive ErrNotTerminal instead of a silent empty value.
//
// The zero value of Input, Password and Confirm is ready to use. Select and
// MultiSelect need at least one entry in Options.
//
// # Widgets
//
// Input edits a single line in place. Placeholder is drawn dim while the line
// is empty, and Validate runs on submit; returning an error keeps the prompt
// open and shows the message in red below the block.
//
// Password edits a single line the same way without showing it. Mask is drawn
// once per typed rune; its zero value draws nothing, like sudo or ssh.
//
// Select and MultiSelect draw a header and a scrolling list. Options are
// formatted with fmt.Sprint, so implement fmt.Stringer for a custom label.
// MaxItems limits the visible rows, and the list scrolls so the current option
// stays near the middle with a row of context above and below. Pointer changes
// the marker before the current option. MultiSelect adds a checkbox: Space
// toggles it, Validate runs on submit with the picked values, and the result
// holds them in Options order, or nil when nothing is picked.
//
// Confirm draws one row: the pending glyph, Label as written, and a hint such
// as "(y/N)" whose capital letter marks Default. Pressing y or n submits at
// once and Enter submits Default. Label is drawn as written, so include the
// question mark yourself.
//
// # Final line
//
// Every widget leaves one transcript line of the form "✓ Label: value". An
// empty label omits the colon. MultiSelect joins values with ", " and writes
// "(none)" when nothing is picked. Password never writes the value itself: it
// shows "(empty)", "(hidden)" or the repeated mask. The line is plain text:
// control runes are replaced with spaces and the line is cut to the terminal
// width, so a long value may be truncated on screen while Run still returns
// the full value.
//
// # Glyphs
//
// Glyphs customises the leading symbol of the three states a prompt shares:
// Pending, Done and Fail. The zero value draws "?", "✓" and "✗". A single
// space hides the symbol, and any other value is drawn followed by one space.
// Glyphs do not replace a widget's own symbols, such as the Select pointer or
// the MultiSelect checkbox.
//
// # Theme
//
// Theme selects the style of each part of a prompt: the pending glyph, the
// label, a placeholder, a selection, the pointer and options of a list, the
// checkboxes and the validation footer. The zero value keeps the default look
// and NoColor draws every part plain. A field left empty keeps its default, so
// a prompt only spells out the parts it wants to change:
//
//	theme := miniprompt.Theme{
//		Pending: miniprompt.Bold + miniprompt.Red,
//		Pointer: miniprompt.Cyan,
//	}
//
// Styles are ANSI SGR sequences: the terminal colours Black, Red, Green,
// Yellow, Blue, Purple, Cyan, White and their Bright variants, the attributes
// Bold, Dim, Italic, Underline and Reverse, and the truecolours Color and
// RgbColor build. A terminal colour follows the terminal theme, a truecolour is
// fixed, and Color(Red, true) paints a background. An unknown colour draws
// nothing, like an empty field. Each row is cut to the terminal width before a
// style is applied, so a style never moves the cursor, and only SGR sequences
// survive: an escape that would clear a row or move the cursor is dropped when
// the prompt starts. The final transcript line is always plain text.
//
// # Keys
//
// Ctrl+C cancels and returns ErrCanceled. Esc is not a cancel key: ESC only
// introduces an ANSI sequence, so the decoder waits for the rest instead of
// guessing with a timeout.
//
// Input and Password move with the arrow keys, Home and End, edit with
// Backspace, Delete, Ctrl+W and Ctrl+Delete, support paste, and select all with
// Ctrl+A. Select uses Up, Down, Home, End and Enter; MultiSelect adds Space;
// Confirm uses y, n and Enter. PageUp and PageDown are not handled yet.
//
// # Errors
//
// Ctrl+C returns ErrCanceled after leaving the block visible and moving the
// cursor below it. Select and MultiSelect return ErrNoOptions when Options is
// empty, before checking the streams. A stream that is not a terminal returns
// ErrNotTerminal, and a read error is returned wrapped. On any error the
// result is the zero value.
//
// Cleanup is best effort: if restoring the terminal fails, the error is
// ignored, because a cleanup failure must not turn a collected answer into a
// failed prompt.
//
// # Signals
//
// A prompt holds the terminal in raw mode while it runs. Cleanup runs on a
// normal return and while a panic unwinds, but not when the process exits,
// including os.Exit and SIGTERM, SIGINT or SIGKILL. The package installs no
// signal handler and never exits the process: the application owns its signal
// policy. An app that may receive SIGTERM or SIGINT should save the terminal
// state before Run and restore it from its own handler.
//
// There is no context-aware API; Ctrl+C is the only cancellation while a
// prompt runs.
//
// # Concurrency
//
// A prompt owns its terminal while it runs, so run one prompt at a time. The
// package holds no mutable runtime state.
package miniprompt
