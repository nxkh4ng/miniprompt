// Package miniprompt renders interactive prompts in a terminal.
//
// A prompt is a block of rows the package owns while it is open. The block
// is repainted in place on every key, replaced by one final line on submit,
// and left visible on cancel, with the cursor moved below it; rows above it,
// the user's earlier output, are never touched, so a session of prompts
// reads like a form printed into the transcript.
//
// The package has two layers. The engine: decoder, editor, width, render,
// screen, driver, terminal - is shared by every prompt and never names one.
// Widgets own the prompt state and live one per file: input.go, select.go,
// multiselect.go and confirm.go. Errors shared by more than one widget, such
// as ErrNoOptions, live in errors.go; an error specific to one widget stays
// next to it.
//
// # The widget contract
//
// run drives a widget through five methods: view, handle, submit, final
// and glyphs. Every widget must hold:
//
//   - view describes the current state and must not mutate the widget.
//     Persistent state changes happen in handle; a paginated widget may derive
//     its viewport from cols and rows.
//
//   - view receives cols and rows, the terminal size in cells. Every element
//     of lines fits cols cells; a widget cuts its own content with cut,
//     because only it knows what to drop.
//
//   - len(lines)+footer must be at most rows-1, so the block never scrolls the
//     terminal. Input is one row and ignores rows; a paginated widget uses
//     rows to keep its block on screen.
//
//   - cursorRow indexes lines, never the footer. The screen clamps it,
//     but a widget that relies on the clamp has a bug.
//
//   - cursorHidden hides the hardware cursor while the block is open. A
//     widget that draws its own pointer, such as Select, sets it; the screen
//     shows the cursor again on submit, cancel and error exit.
//
//   - footer is plain text, drawn on one row below lines. The engine flattens
//     control runes to spaces and cuts it to cols-1, so it cannot trigger a
//     deferred wrap or add a row.
//
//   - final returns the transcript rows left after a submit. They are plain
//     text: the engine flattens control runes and cuts each row to cols-1, so
//     a long value cannot wrap. A transcript may therefore show a cut value,
//     but the value returned to the caller is never cut. The normal form is
//     "✓ Label: value"; an empty label omits the colon.
//
// # Text fields
//
// Label, Placeholder, Glyphs, Select.Pointer and MultiSelect.Pointer are plain
// text drawn on one line, and so are the marks of MultiSelect.Box. A label is
// cut when the terminal is too narrow to show it beside the edit line, so the
// text being typed always has room. The engine replaces control runes such as
// newline, tab and ESC with spaces before drawing them, so a stray byte cannot
// break the block layout or move the cursor; ANSI escapes are not supported and
// show up as ordinary characters. The submitted value on the final line is
// flattened and cut the same way.
//
// # Select
//
// Select renders a header and a scrolling list. Options are displayed with
// fmt.Sprint; implement fmt.Stringer for a custom label. MaxItems limits the
// visible rows, Pointer changes the selected-row prefix, and the hardware
// cursor is hidden. A non-empty Label is followed by a colon, and the final
// line is "✓ Label: value".
//
// # MultiSelect
//
// MultiSelect renders the same header and scrolling list as Select, with a
// checkbox before each option. Space toggles the current option; the result is
// the picked values in Options order, and nil when nothing is picked. Box
// customises the checked and unchecked marks: the zero value draws "[x]" and
// "[ ]", an empty field draws its default, and a single space hides that mark.
// When both marks are hidden the checkbox column disappears. Validate runs on
// submit with the picked values and is never called while toggling. The final
// line is "✓ Label: a, b", or "✓ Label: (none)" when empty.
//
// # Confirm
//
// Confirm asks a yes-or-no question on one row: the pending glyph, the label as
// written, and a hint such as "(y/N)" whose capital letter marks the default.
// y or n submits at once, Enter submits Default, and Ctrl+C cancels; case does
// not matter, and any other key leaves the prompt open. The final line is
// "✓ Label: Yes" or "✓ Label: No". Label is drawn as written, so include the
// question mark yourself.
//
// # Glyphs
//
// Glyphs are the leading symbols of the three states every prompt shares:
// pending, done and fail. An empty field draws the default ("?", "✓",
// "✗"); a single space hides the symbol; anything else is drawn followed
// by one space. Glyphs never covers a widget's own symbols: a select's
// pointer and a multi-select's checkbox are fields of those widgets,
// because they describe content, not prompt state.
//
// # Keys
//
// Ctrl+C cancels a prompt and returns ErrCanceled. A lone Esc is not a key:
// ESC only starts an ANSI sequence, and the decoder waits for the rest rather
// than guessing with a timeout. Widgets that want Esc-to-cancel should use
// Ctrl+C as the cancel key.
//
// Select uses Up/Down, Home/End, Enter and Ctrl+C. MultiSelect adds Space to
// toggle an option. Confirm uses y, n, Enter and Ctrl+C. PageUp/PageDown are
// not handled yet.
//
// # Errors
//
// Ctrl+C keeps the block visible, moves the cursor below it, clears the row
// there and returns ErrCanceled. A Select or MultiSelect with no options
// returns ErrNoOptions
// before checking the streams. If either stream is not a terminal the prompt
// returns ErrNotTerminal: prompts are live and there is no pipe fallback, so
// scripts and CI fail loudly instead of receiving a silent empty value. A read
// error such as a closed stdin is returned wrapped. On any error the returned
// value is the zero value.
//
// Cleanup is best effort: if restoring the terminal or disabling bracketed
// paste fails, the error is ignored. The terminal may already be gone, and a
// cleanup failure must not turn a collected answer into a failed prompt.
//
// # Signals
//
// A prompt owns the terminal in raw mode while it blocks. The deferred
// cleanup runs on a normal return and while a panic unwinds, but not when the
// process exits, including os.Exit, SIGTERM, SIGINT and SIGKILL. The package
// installs no signal handler and never exits the process: the application
// owns its signal policy.
//
// An app that may receive SIGTERM or SIGINT should save the terminal state
// before Run and restore it from its own handler; see the README for an
// example. SIGKILL cannot be caught. There is no context-aware API yet:
// Ctrl+C is the only cancellation while a prompt runs.
//
// # Concurrency
//
// A prompt owns its terminal while it runs, so run one prompt at a time.
// The engine is single-goroutine and holds no global state.
package miniprompt
