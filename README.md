[![Go Reference](https://pkg.go.dev/badge/github.com/nxkh4ng/miniprompt.svg)](https://pkg.go.dev/github.com/nxkh4ng/miniprompt)

# miniprompt

A lightweight Go library for building interactive command-line interfaces

## Install

```bash
go get github.com/nxkh4ng/miniprompt
```

Requires Go 1.26 or later.

## Widgets

### Input:

```go
name, err := miniprompt.Input{
  Label:       "Name",
  Placeholder: "nxkh4ng",
  Validate: func(s string) error {
    if strings.TrimSpace(s) == "" {
      return errors.New("name cannot be empty")
    }
    return nil
  },
}.Run()
if err != nil {
  fmt.Fprintln(os.Stderr, err)
  os.Exit(1)
}

fmt.Printf("Name %q\n", name)
```

## Validation

`Validate` runs on submit. Returning an error keeps the prompt open and shows
the message on one row under the block; the message is flattened to a single
line and cut to the terminal width.

```go
Validate: func(s string) error {
	if strings.TrimSpace(s) == "" {
		return errors.New("name cannot be empty")
	}
	return nil
},
```

## Keys

| Key                    | Action                                               |
| ---------------------- | ---------------------------------------------------- |
| Enter                  | submit                                               |
| Ctrl+C                 | cancel, returns `ErrCanceled`                        |
| Left, Right, Home, End | move the cursor                                      |
| Ctrl+Left, Ctrl+Right  | jump word by word                                    |
| Backspace, Delete      | delete one rune                                      |
| Ctrl+W, Ctrl+Delete    | delete the word before or after the cursor           |
| Ctrl+A                 | select all; typing or pasting replaces the selection |
| paste                  | bracketed paste; a pasted newline becomes a space    |

Home and End also decode the `ESC[1~`, `ESC[4~`, `ESC[7~` and `ESC[8~` variants
sent by the Linux console, screen, tmux and rxvt.

## Limits

- Width is measured per rune. A ZWJ emoji such as `👨‍👩‍👧` counts as 6 cells
  while a terminal draws 2, so the cursor can drift on such lines. Tabs are not
  expanded.
- `Label`, `Placeholder` and `Glyphs` are plain text on one line. Control runes
  (newline, tab, ESC) are replaced with spaces before drawing, and ANSI escapes
  are not supported: they show up as literal text.
- The final transcript line is cut to the terminal width, so a long submitted
  value is shown truncated; `Run` still returns the full value.
- The width is read again on every key. Resizing while the prompt is idle
  redraws at the next key; there is no SIGWINCH handler.
- No history, no completion, no password masking, no multi-line input.

## Platform

| OS           | Notes                                                                                          |
| ------------ | ---------------------------------------------------------------------------------------------- |
| Linux, macOS | works as-is                                                                                    |
| Windows      | the console must support VT sequences; the library turns processing on and restores it on exit |
| others       | raw mode and size come from `golang.org/x/term`                                                |
