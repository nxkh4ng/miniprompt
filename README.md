[![Go Reference](https://pkg.go.dev/badge/github.com/nxkh4ng/miniprompt.svg)](https://pkg.go.dev/github.com/nxkh4ng/miniprompt)
[![Latest version](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fproxy.golang.org%2Fgithub.com%2Fnxkh4ng%2Fminiprompt%2F%40latest&query=%24.Version&label=version)](https://pkg.go.dev/github.com/nxkh4ng/miniprompt?tab=versions)

# miniprompt

A lightweight Go library for building interactive command-line interfaces.

Prompts are drawn in place and replaced by one final line on submit
(`✓ Name: Alice`), so a prompt session reads like a form printed into the
terminal.

## Install

```bash
go get github.com/nxkh4ng/miniprompt@latest
```

Requires Go 1.26 or later.

## Widgets

### Input

**[Input](examples/input/input.go)** reads one line of text. `Validate` runs on submit;
an error keeps the prompt open and shows the message below it.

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

**[Select](examples/select/select.go)** chooses one value. Options are formatted with
`fmt.Sprint`, so implement `fmt.Stringer` for a custom label.

```go
city, err := miniprompt.Select[string]{
	Label:   "City",
	Options: []string{"HCM", "Ha Noi", "Da Nang"},
}.Run()
```

### MultiSelect

**[MultiSelect](examples/multiselect/multiselect.go)** chooses any number of values, returned
in `Options` order.

```go
genres, err := miniprompt.MultiSelect[string]{
	Label:   "Music genres",
	Options: []string{"Classic", "Pop", "Metal", "Jazz"},
}.Run()
```

### Confirm

**[Confirm](examples/confirm/confirm.go)** asks yes or no. `Default` is the answer Enter
submits.

```go
ok, err := miniprompt.Confirm{Label: "Continue?", Default: true}.Run()
```

## Keys

| Widget      | Keys                                                                        |
| ----------- | --------------------------------------------------------------------------- |
| Input       | Left/Right, Home/End, Backspace, Delete, paste, Ctrl+A, Ctrl+W, Ctrl+Delete |
| Select      | Up/Down, Home/End, Enter                                                    |
| MultiSelect | Up/Down, Home/End, Space, Enter                                             |
| Confirm     | y, n, Enter                                                                 |
| All         | Ctrl+C cancels with `ErrCanceled`                                           |

## Limits

- Both streams must be terminals (`ErrNotTerminal`); there is no pipe fallback.
- Width is measured per rune, so ZWJ emoji and tabs may drift.
- Labels and glyphs are plain one-line text; ANSI escapes are shown literally.
- Long labels and final lines are cut to the terminal width; `Run` returns the
  full value. On any error the result is the zero value.
- No context, signal handler, history, completion, password masking or
  multi-line input. Windows needs a console with VT sequences.
