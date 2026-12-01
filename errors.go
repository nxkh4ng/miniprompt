package miniprompt

import "errors"

var (
	// ErrCanceled is returned when the user cancels a prompt with Ctrl+C.
	ErrCanceled = errors.New("miniprompt: canceled")

	// ErrNotTerminal is returned when the input or output is not a terminal,
	// because a live prompt cannot be drawn on a pipe or a file.
	ErrNotTerminal = errors.New("miniprompt: not a terminal")

	// ErrNoOptions is returned when Select/MultiSelect has no options.
	ErrNoOptions = errors.New("miniprompt: no options")
)
