package miniprompt

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

// fakeWidget returns a queued action per event.
type fakeWidget struct {
	lines   []string
	footer  string
	row     int
	col     int
	actions []action
	value   string
	verr    error
	done    []string
	g       Glyphs
	seen    []eventKind
	sizes   [][2]int
}

func (f *fakeWidget) view(cols, rows int) frame {
	f.sizes = append(f.sizes, [2]int{cols, rows})
	return frame{lines: f.lines, footer: f.footer, cursorRow: f.row, cursorCol: f.col}
}

func (f *fakeWidget) handle(ev event) action {
	f.seen = append(f.seen, ev.kind)

	if len(f.actions) == 0 {
		return actRedraw
	}

	a := f.actions[0]
	f.actions = f.actions[1:]

	return a
}

// submit returns verr once, so a retry can succeed.
func (f *fakeWidget) submit() (string, error) {
	err := f.verr
	f.verr = nil

	return f.value, err
}

func (f *fakeWidget) final(string) []string { return f.done }

func (f *fakeWidget) glyphs() Glyphs { return f.g }

func (f *fakeWidget) styles() styles { return Theme{}.resolve() }

func TestRunSubmit(t *testing.T) {
	f := &fakeWidget{
		lines:   []string{"? Name"},
		actions: []action{actRedraw, actSubmit},
		value:   "Alice",
		done:    []string{"✓ Name Alice"},
	}

	var out strings.Builder
	got, err := run(f, strings.NewReader("a\r"), &out)
	if err != nil || got != "Alice" {
		t.Fatalf("run = %q, %v; want Alice, nil", got, err)
	}

	if !strings.HasSuffix(out.String(), "\r\x1b[K✓ Name Alice\r\n") {
		t.Fatalf("out = %q; want final block", out.String())
	}
}

// TestRunReadsSizeEachEvent pins that run reads the terminal size before
// every event and passes both dimensions to view. The cancel event reads too,
// because a resize sends no event of its own before Ctrl+C.
func TestRunReadsSizeEachEvent(t *testing.T) {
	sizes := [][2]int{{80, 24}, {20, 3}, {20, 3}}
	calls := 0

	size := func() (int, int) {
		if calls >= len(sizes) {
			t.Fatalf("size called %d times; want %d", calls+1, len(sizes))
		}

		s := sizes[calls]
		calls++
		return s[0], s[1]
	}

	f := &fakeWidget{
		lines:   []string{"?"},
		actions: []action{actRedraw, actCancel},
	}

	_, err := runWithSize(f, strings.NewReader("a\x03"), io.Discard, size)
	if !errors.Is(err, ErrCanceled) {
		t.Fatalf("err = %v; want ErrCanceled", err)
	}

	// view runs for the initial draw and the redraw, not for cancel.
	if !slices.Equal(f.sizes, sizes[:2]) {
		t.Fatalf("view sizes = %v; want %v", f.sizes, sizes[:2])
	}
}

// TestRunHeightShrinkSubmit pins issue #16 on the submit path: a resize right
// before Enter reaches both view and finish, so the final line is still drawn
// without replaying the old block height.
func TestRunHeightShrinkSubmit(t *testing.T) {
	vt := &virtualTerm{cols: 80, height: 10}
	wd := newSelectWidget(Select[string]{
		Label:   "City",
		Options: []string{"HCM", "Ha Noi", "Da Nang", "Hai Phong"},
	})

	got, err := runWithSize(
		wd,
		strings.NewReader("\r"),
		vt,
		sizeSeq(vt, [][2]int{{80, 10}, {30, 3}}),
	)
	if err != nil || got != "HCM" {
		t.Fatalf("runWithSize = %q, %v; want HCM, nil", got, err)
	}

	if vt.scrolls > 1 {
		t.Fatalf("scrolls = %d; want <= 1", vt.scrolls)
	}

	if grid := vt.grid(); !slices.Contains(grid, "✓ City: HCM") {
		t.Fatalf("screen = %q; want the final line", grid)
	}
}

// TestRunHeightShrinkCancel pins that cancel after a shrink still keeps the
// visible block and moves below it without replaying the old block height.
func TestRunHeightShrinkCancel(t *testing.T) {
	vt := &virtualTerm{cols: 80, height: 10}
	wd := newSelectWidget(Select[string]{
		Label:   "City",
		Options: []string{"HCM", "Ha Noi", "Da Nang", "Hai Phong"},
	})

	_, err := runWithSize(
		wd,
		strings.NewReader("\x03"),
		vt,
		sizeSeq(vt, [][2]int{{80, 10}, {30, 3}}),
	)
	if !errors.Is(err, ErrCanceled) {
		t.Fatalf("err = %v; want ErrCanceled", err)
	}

	if vt.scrolls != 1 {
		t.Fatalf("scrolls = %d; want 1", vt.scrolls)
	}

	grid := vt.grid()
	if len(grid) == 0 || grid[0] == "" {
		t.Fatalf("screen = %q; want the block still visible", grid)
	}
}

func TestRunRetryThenSubmit(t *testing.T) {
	f := &fakeWidget{
		lines:   []string{"? Name"},
		actions: []action{actSubmit, actSubmit},
		value:   "x",
		verr:    errors.New("too short"),
		done:    []string{"✓ x"},
	}

	var out strings.Builder
	got, err := run(f, strings.NewReader("\r\r"), &out)
	if err != nil || got != "x" {
		t.Fatalf("run = %q, %v; want x, nil", got, err)
	}

	// The engine builds the footer from glyphs, so the default is a red "✗ ".
	if !strings.Contains(out.String(), "\r\x1b[K? Name\r\n\x1b[K\x1b[31m✗ too short\x1b[0m\x1b[1A\x1b[1G") {
		t.Fatalf("out = %q; want the error row", out.String())
	}

	if !strings.HasSuffix(out.String(), "\r\x1b[K✓ x\r\n\x1b[K") {
		t.Fatalf("out = %q; want the error row erased", out.String())
	}
}

// TestRunFailFooterUsesGlyphs pins that a widget's glyphs reach the footer.
func TestRunFailFooterUsesGlyphs(t *testing.T) {
	f := &fakeWidget{
		lines:   []string{"? Name"},
		actions: []action{actSubmit, actCancel},
		verr:    errors.New("no"),
		g:       Glyphs{Fail: "!"},
	}

	var out strings.Builder
	_, err := run(f, strings.NewReader("\r\x03"), &out)
	if !errors.Is(err, ErrCanceled) {
		t.Fatalf("err = %v; want ErrCanceled", err)
	}

	if !strings.Contains(out.String(), "\r\n\x1b[K\x1b[31m! no\x1b[0m") {
		t.Fatalf("out = %q; want red footer \"! no\"", out.String())
	}
}

// TestRunFailFooterReset pins that the red footer is reset before the cursor
// moves, so the color cannot leak onto the next row.
func TestRunFailFooterReset(t *testing.T) {
	f := &fakeWidget{
		lines:   []string{"? Name"},
		actions: []action{actSubmit, actCancel},
		verr:    errors.New("no"),
	}

	var out strings.Builder
	if _, err := run(f, strings.NewReader("\r\x03"), &out); !errors.Is(err, ErrCanceled) {
		t.Fatalf("err = %v; want ErrCanceled", err)
	}

	if want := sgrRed + "✗ no" + sgrReset + "\x1b[1A"; !strings.Contains(out.String(), want) {
		t.Fatalf("out = %q; want %q", out.String(), want)
	}
}

// TestRunPreparesWidgetFooter pins that a footer a widget sets in view is
// flattened to one line and cut to cols-1 before drawing, so a long or
// multi-line footer cannot wrap and shift the block.
func TestRunPreparesWidgetFooter(t *testing.T) {
	tests := []struct {
		name   string
		footer string
	}{
		{"long footer", strings.Repeat("x", 200)},
		{"multiline footer", "a\nb\nc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeWidget{
				lines:   []string{"? Name"},
				footer:  tt.footer,
				actions: []action{actCancel},
			}

			vt := &virtualTerm{}
			_, err := run(f, strings.NewReader("\x03"), vt)
			if !errors.Is(err, ErrCanceled) {
				t.Fatalf("err = %v; want ErrCanceled", err)
			}

			grid := vt.grid()

			// One body row plus one footer row: the footer never adds a row.
			if len(grid) != 2 {
				t.Fatalf("grid = %q; want 2 rows", grid)
			}

			// cols is defaultCols for a non-terminal writer. The footer leaves
			// the last cell empty so it cannot trigger a deferred wrap.
			if w := displayWidth(grid[1]); w > defaultCols-1 {
				t.Fatalf("footer width = %d; want <= %d", w, defaultCols-1)
			}
		})
	}
}

// TestRunFailFooterCut pins that a long validation message is still cut to
// cols-1 now that failText leaves the cut to prepareFrame.
func TestRunFailFooterCut(t *testing.T) {
	f := &fakeWidget{
		lines:   []string{"? Name"},
		actions: []action{actSubmit, actCancel},
		verr:    errors.New(strings.Repeat("e", 200)),
	}

	vt := &virtualTerm{}
	_, err := run(f, strings.NewReader("\r\x03"), vt)
	if !errors.Is(err, ErrCanceled) {
		t.Fatalf("err = %v; want ErrCanceled", err)
	}

	grid := vt.grid()
	if len(grid) != 2 {
		t.Fatalf("grid = %q; want 2 rows", grid)
	}

	if w := displayWidth(grid[1]); w > defaultCols-1 {
		t.Fatalf("footer width = %d; want <= %d", w, defaultCols-1)
	}
}

// TestRunFailFooterShrink pins that a redraw after a rejected submit shrinks
// the block back to the body. The cleared footer row must not stay in the
// block, or cancel leaves a blank line under the prompt.
func TestRunFailFooterShrink(t *testing.T) {
	f := &fakeWidget{
		lines:   []string{"? Name"},
		actions: []action{actSubmit, actRedraw, actCancel},
		verr:    errors.New("no"),
	}

	vt := &virtualTerm{}
	_, err := run(f, strings.NewReader("\ra\x03"), vt)
	if !errors.Is(err, ErrCanceled) {
		t.Fatalf("err = %v; want ErrCanceled", err)
	}

	if grid := vt.grid(); slices.Contains(grid, "✗ no") {
		t.Fatalf("grid = %q; want the footer erased", grid)
	}

	// Cancel parks the cursor directly below the body, not below the cleared
	// footer row, so the next output starts with no blank line between them.
	if vt.row != 1 || vt.col != 0 {
		t.Fatalf("cursor = %d,%d; want 1,0", vt.row, vt.col)
	}
}

// TestRunCancelDropsFailFooter pins that cancelling right after a rejected
// submit removes the error row instead of leaving it under the prompt.
func TestRunCancelDropsFailFooter(t *testing.T) {
	f := &fakeWidget{
		lines:   []string{"? Name"},
		actions: []action{actSubmit, actCancel},
		verr:    errors.New("no"),
	}

	vt := &virtualTerm{}
	_, err := run(f, strings.NewReader("\r\x03"), vt)
	if !errors.Is(err, ErrCanceled) {
		t.Fatalf("err = %v; want ErrCanceled", err)
	}

	if grid := vt.grid(); slices.Contains(grid, "✗ no") {
		t.Fatalf("grid = %q; want the footer erased", grid)
	}

	if vt.row != 1 || vt.col != 0 {
		t.Fatalf("cursor = %d,%d; want 1,0", vt.row, vt.col)
	}
}

func TestRunCancel(t *testing.T) {
	f := &fakeWidget{
		lines:   []string{"a", "b"},
		actions: []action{actCancel},
	}

	var out strings.Builder
	_, err := run(f, strings.NewReader("\x03"), &out)
	if !errors.Is(err, ErrCanceled) {
		t.Fatalf("err = %v; want ErrCanceled", err)
	}

	if !strings.HasSuffix(out.String(), "\r\n\r\n\x1b[K") {
		t.Fatalf("out = %q; want cancel below the block", out.String())
	}
}

func TestRunWriteError(t *testing.T) {
	boom := errors.New("boom")
	f := &fakeWidget{lines: []string{"?"}}

	_, err := run(f, strings.NewReader(""), errWriter{err: boom})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v; want boom", err)
	}
}

func TestRunReadError(t *testing.T) {
	boom := errors.New("boom")
	f := &fakeWidget{lines: []string{"?"}}

	_, err := run(f, iotest.ErrReader(boom), io.Discard)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v; want boom", err)
	}
}

// TestRunWriteErrorInsideLoop pins that a write failure on any redraw,
// clear or finish exits with that error instead of continuing or dropping it.
func TestRunWriteErrorInsideLoop(t *testing.T) {
	tests := []struct {
		name    string
		actions []action
		verr    error
	}{
		{"cancel clear fails", []action{actCancel}, nil},
		{"rejected submit draw fails", []action{actSubmit}, errors.New("no")},
		{"submit finish fails", []action{actSubmit}, nil},
		{"redraw fails", []action{actRedraw}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			boom := errors.New("boom")
			f := &fakeWidget{
				lines:   []string{"?"},
				actions: tt.actions,
				value:   "x",
				verr:    tt.verr,
			}

			_, err := run(f, strings.NewReader("\r"), failAfter(1, boom))
			if !errors.Is(err, boom) {
				t.Fatalf("err = %v; want boom", err)
			}
		})
	}
}

func TestRunFlushesPasteAtEOF(t *testing.T) {
	f := &fakeWidget{lines: []string{"?"}, actions: []action{actRedraw}}

	_, err := run(f, strings.NewReader(pasteStart+"ab"), io.Discard)
	if !errors.Is(err, io.EOF) {
		t.Fatalf("err = %v; want EOF", err)
	}

	if !slices.Contains(f.seen, evPaste) {
		t.Fatalf("events = %v; want evPaste", f.seen)
	}
}

// writeFunc adapts a function to io.Writer, for writers whose behavior
// changes from call to call.
type writeFunc func([]byte) (int, error)

func (f writeFunc) Write(p []byte) (int, error) { return f(p) }

// failAfter returns a writer that succeeds n times, then fails with boom.
func failAfter(n int, boom error) io.Writer {
	calls := 0

	return writeFunc(func(p []byte) (int, error) {
		calls++
		if calls > n {
			return 0, boom
		}

		return len(p), nil
	})
}

// sizeSeq returns a size function that resizes vt before reporting a new
// height, so the terminal model matches what the driver is told.
func sizeSeq(vt *virtualTerm, sizes [][2]int) func() (int, int) {
	calls := 0

	return func() (int, int) {
		s := sizes[min(calls, len(sizes)-1)]
		calls++

		if s[1] != vt.height {
			vt.resize(s[1])
		}

		return s[0], s[1]
	}
}

// TestRunCancelFooterDrawError pins that a write failure while redrawing the
// body after a rejected submit returns the error instead of dropping it.
func TestRunCancelFooterDrawError(t *testing.T) {
	boom := errors.New("boom")
	f := &fakeWidget{
		lines:   []string{"? Name"},
		actions: []action{actSubmit, actCancel},
		verr:    errors.New("no"),
	}

	// The initial draw and the footer draw succeed; the cancel redraw fails.
	_, err := run(f, strings.NewReader("\r\x03"), failAfter(2, boom))
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v; want boom", err)
	}
}
