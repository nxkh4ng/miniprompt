package miniprompt

import (
	"fmt"
	"io"
)

// action is what one event asks the driver to do next.
type action uint8

const (
	// actRedraw is the zero value, so a widget that only changed state
	// can return from handle without naming an action.
	actRedraw action = iota

	// actSubmit asks the driver to call submit.
	actSubmit

	// actCancel asks the driver to keep the block visible, move the cursor
	// below it and return ErrCanceled.
	actCancel
)

// widget is the per-prompt state machine that run drives.
//
// A widget owns the prompt state:
// the line being typed, the highlighted option, and so on.
// Everything else, reading keys, moving the cursor, restoring the terminal
// is shared by the driver.
//
// The interface is defined here, on the consumer side, because only run calls it;
// widgets never refer to each other's type.
type widget[T any] interface {
	// view returns the rows to draw.
	// cols and rows are the terminal size in cells, so a widget can fit long
	// content and keep its block on screen.
	view(cols, rows int) frame

	// handle applies one event and reports what run should do next.
	handle(ev event) action

	// submit validates the current state and returns the value.
	// A non-nil error is drawn as a footer and the prompt continues.
	submit() (T, error)

	// final returns the lines left in the transcript after a submit.
	final(v T) []string

	// glyphs returns the leading symbols drawn in each prompt state.
	glyphs() Glyphs

	// styles returns the resolved theme the widget draws with.
	styles() styles
}

// run reads keys, applies them to wd and redraws until submit or cancel.
// It only needs io.Reader and io.Writer, so it is testable without a TTY.
//
// run is the live path: the caller (liveSession) has already put the terminal
// in raw mode, which makes Read() return as soon as a key is pressed.
func run[T any](wd widget[T], r io.Reader, w io.Writer) (T, error) {
	return runWithSize(wd, r, w, func() (int, int) {
		return terminalSize(w)
	})
}

// runWithSize is run with the terminal size injected, so tests can simulate a
// resize between events without a real terminal.
func runWithSize[T any](wd widget[T], r io.Reader, w io.Writer, size func() (int, int)) (T, error) {
	var zero T

	// 256 covers any key sequence a terminal sends in one read
	buf := make([]byte, 256)
	scr := &screen{w: w}
	dec := &decoder{}

	cols, rows := size()
	if err := scr.draw(prepareFrame(wd.view(cols, rows), cols), rows); err != nil {
		return zero, err
	}

	// footerShown reports whether the block currently ends with the red
	// validation footer the engine adds after a rejected submit. Cancel drops
	// it, so an abandoned prompt leaves only its body.
	footerShown := false

	for {
		n, readErr := r.Read(buf)
		events := dec.decode(buf[:n])

		if readErr != nil {
			events = append(events, dec.flush()...)
		}

		for _, ev := range events {
			cols, rows = size()

			switch wd.handle(ev) {
			case actCancel:
				if footerShown {
					if err := scr.draw(prepareFrame(wd.view(cols, rows), cols), rows); err != nil {
						return zero, err
					}
				}

				if err := scr.clear(rows); err != nil {
					return zero, err
				}
				return zero, ErrCanceled

			case actSubmit:
				v, verr := wd.submit()
				if verr != nil {
					f := wd.view(cols, rows)
					f.footer = failText(wd.glyphs(), verr)
					f.footerSGR = wd.styles().err

					// prepareFrame flattens and cuts the footer to cols-1,
					// leaving the last cell empty so it cannot trigger a
					// deferred wrap. The prompt stays open after a rejected
					// submit. screen.draw adds the color after the cut, so it
					// cannot change the footer width.
					if err := scr.draw(prepareFrame(f, cols), rows); err != nil {
						return zero, err
					}

					footerShown = true
					continue
				}

				if err := scr.finish(prepareFinal(wd.final(v), cols), rows); err != nil {
					return zero, err
				}
				return v, nil
			}

			if err := scr.draw(prepareFrame(wd.view(cols, rows), cols), rows); err != nil {
				return zero, err
			}
			footerShown = false
		}

		if readErr != nil {
			return zero, fmt.Errorf("miniprompt: read input - %w", readErr)
		}
	}
}
