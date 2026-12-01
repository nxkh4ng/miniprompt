[![Go Reference](https://pkg.go.dev/badge/github.com/nxkh4ng/miniprompt.svg)](https://pkg.go.dev/github.com/nxkh4ng/miniprompt)

# miniprompt

A lightweight Go library for building interactive command-line interfaces

## Install

```bash
go get github.com/nxkh4ng/miniprompt
```

Requires Go 1.26 or later.

## Widgets

### Input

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
```

### Select

```go
city, err := miniprompt.Select[string]{
	Label: "City",
	Options: []string{
		"HCM",
		"Ha Noi",
		"Da Nang",
	},
	MaxItems: 5,
	Pointer:  ">",
}.Run()
```

### MultiSelect

```go
genres, err := miniprompt.MultiSelect[string]{
  Label:    "Music genres",
  MaxItems: 5,
  Options:  []string{
    "Classic", "Pop", "Metal",
    "Hi-tech", "Midtempo", "Jazz",
  },
  Validate: func(s []string) error {
    if len(s) == 0 {
      return errors.New("choose at least 1 genre")
    }
    if len(s) > 3 {
      return errors.New("choose at most 3 genres")
    }
    return nil
  },
}.Run()
```

### Confirm

```go
ok, err := miniprompt.Confirm{
  Label:   "Continue?",
  Default: true, // Enter means yes; the hint shows "(Y/n)"
}.Run()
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

## Signals

Deferred cleanup restores terminal mode on a normal return and while a panic
unwinds. It does not run when the process exits, including `os.Exit`, SIGTERM,
SIGINT and SIGKILL. The library installs no signal handler and never exits the
process: the application owns its signal policy.

If your app may receive SIGTERM or SIGINT, save the terminal state before `Run`
and restore it from your own handler. Use the same reader file you pass to
`RunWith`. SIGKILL cannot be caught.

```go
state, err := term.GetState(int(os.Stdin.Fd()))
if err != nil {
	panic(err)
}

sig := make(chan os.Signal, 1)
done := make(chan struct{})
signal.Notify(sig, syscall.SIGTERM, os.Interrupt)
defer func() {
	signal.Stop(sig)
	close(done)
}()

go func() {
	select {
	case <-sig:
		_ = term.Restore(int(os.Stdin.Fd()), state)
		_, _ = os.Stdout.WriteString("\x1b[?2004l") // disable bracketed paste
		os.Exit(1)
	case <-done:
	}
}()

name, err := miniprompt.Input{Label: "Name"}.Run()
if err != nil {
	panic(err)
}

fmt.Printf("Name %q\n", name)
```

Ctrl+C inside a running prompt is read as a key and returns `ErrCanceled`; it
is not a process signal. There is no context-aware API yet.

## Limits

- Width is measured per rune. A ZWJ emoji such as `👨‍👩‍👧` counts as 6 cells
  while a terminal draws 2, so the cursor can drift on such lines. Tabs are not
  expanded.
- `Label`, `Placeholder` and `Glyphs` are plain text on one line. Control runes
  (newline, tab, ESC) are replaced with spaces before drawing, and ANSI escapes
  are not supported: they show up as literal text.
- A label is cut when the terminal is too narrow to show it beside the
  edit line, so the typed text stays visible.
- The final transcript line is `✓ Label: value` and is cut to the terminal
  width, so a long submitted value is shown truncated; `Run` still returns the
  full value.
- Select options are formatted with `fmt.Sprint`; implement `fmt.Stringer` for
  custom labels. PageUp/PageDown are not handled yet, and Select hides the
  hardware cursor while it is open.
- The terminal size is read again on every key. Resizing while the prompt is
  idle redraws at the next key; there is no SIGWINCH handler.
- No SIGTERM or SIGINT handler; the app must restore the terminal itself, as
  described in [Signals](#signals).
- No context; Ctrl+C is the only cancellation while a prompt runs.
- No history, no completion, no password masking, no multi-line input.

## Platform

| OS           | Notes                                                                                          |
| ------------ | ---------------------------------------------------------------------------------------------- |
| Linux, macOS | works as-is                                                                                    |
| Windows      | the console must support VT sequences; the library turns processing on and restores it on exit |
| others       | raw mode and size come from `golang.org/x/term`                                                |
