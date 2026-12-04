package miniprompt

import (
	"io"
	"runtime"
	"strings"
	"testing"
)

// These benchmarks measure the engine without a terminal: the driver runs on
// strings.Reader and io.Discard, so the numbers cover decoding, the widget, the
// frame preparation and one Write per key, but no syscall. BenchmarkPTYKeystroke
// in bench_pty_test.go measures the same path over a real terminal.

// benchDrive runs one whole prompt session: one rune per key, then Enter.
// keys is returned so a caller can turn the totals into a per-key figure.
func benchDrive(script string) error {
	w := newInputWidget(Input{Label: "Name"})
	size := func() (int, int) { return defaultCols, defaultRows }

	_, err := runWithSize(w, strings.NewReader(script), io.Discard, size)
	return err
}

// benchScript is the input of one measured session: benchKeys runes plus Enter.
func benchScript(keys int) string {
	return strings.Repeat("a", keys) + "\r"
}

// BenchmarkDriverKeystroke measures a full session of benchKeys typed runes.
// Divide every column by benchKeys+1 for the cost of one keystroke; ns/key is
// already reported that way.
func BenchmarkDriverKeystroke(b *testing.B) {
	const benchKeys = 1000

	script := benchScript(benchKeys)

	b.ReportAllocs()

	for b.Loop() {
		if err := benchDrive(script); err != nil {
			b.Fatal(err)
		}
	}

	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*(benchKeys+1)), "ns/key")
}

// BenchmarkDriverSession measures the fixed cost around the keys: the first
// frame, the submit and the final line, with no rune typed.
func BenchmarkDriverSession(b *testing.B) {
	b.ReportAllocs()

	for b.Loop() {
		if err := benchDrive("\r"); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkDriverPaste measures one 4 KiB bracketed paste inside a session: the
// decoder copies the chunk once and the driver repaints once.
func BenchmarkDriverPaste(b *testing.B) {
	script := pasteStart + strings.Repeat("x", 4096) + pasteEnd + "\r"

	b.SetBytes(4096)
	b.ReportAllocs()

	for b.Loop() {
		if err := benchDrive(script); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkSessionHeap reports how many bytes one session keeps alive after it
// returns, per key. Bounded memory means this stays near zero: the library must
// not retain per-key state. B/op is the transient cost, this is the retained one.
func BenchmarkSessionHeap(b *testing.B) {
	const benchKeys = 100

	script := benchScript(benchKeys)

	// Warm up so caches and arena spans exist before the baseline.
	if err := benchDrive(script); err != nil {
		b.Fatal(err)
	}

	runtime.GC()

	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	b.ReportAllocs()

	for b.Loop() {
		if err := benchDrive(script); err != nil {
			b.Fatal(err)
		}
	}

	runtime.GC()

	var after runtime.MemStats
	runtime.ReadMemStats(&after)

	retained := float64(int64(after.HeapAlloc)-int64(before.HeapAlloc)) / float64(b.N*(benchKeys+1))
	b.ReportMetric(retained, "B/live/key")
}

// BenchmarkScreenDraw measures one repaint of a two-row block. That is the
// rendering half of a keystroke, without the widget and without the syscall.
func BenchmarkScreenDraw(b *testing.B) {
	f := prepareFrame(frame{
		lines:     []string{"? Name abc", "> second row"},
		cursorRow: 0,
		cursorCol: 8,
	}, defaultCols)

	s := &screen{w: io.Discard}

	b.ReportAllocs()

	for b.Loop() {
		if err := s.draw(f, defaultRows); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkScreenDrawTall measures the same repaint for a ten-row block, which
// is what Select and MultiSelect draw: the cost grows with the block height
// because every row is rewritten.
func BenchmarkScreenDrawTall(b *testing.B) {
	lines := make([]string, 10)
	for i := range lines {
		lines[i] = "  item"
	}

	f := prepareFrame(frame{lines: lines, cursorRow: 9, cursorCol: 2}, defaultCols)
	s := &screen{w: io.Discard}

	b.ReportAllocs()

	for b.Loop() {
		if err := s.draw(f, defaultRows); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkDecoderRune measures one ASCII key arriving as its own chunk.
func BenchmarkDecoderRune(b *testing.B) {
	chunk := []byte("a")

	b.ReportAllocs()

	for b.Loop() {
		d := &decoder{}
		if evs := d.decode(chunk); len(evs) != 1 {
			b.Fatalf("events = %d; want 1", len(evs))
		}
	}
}

// BenchmarkDecoderArrow measures one arrow key, the path that looks the
// sequence up in keySeqs.
func BenchmarkDecoderArrow(b *testing.B) {
	chunk := []byte(ansiCSI + "A")

	b.ReportAllocs()

	for b.Loop() {
		d := &decoder{}
		if evs := d.decode(chunk); len(evs) != 1 {
			b.Fatalf("events = %d; want 1", len(evs))
		}
	}
}

// BenchmarkDecoderPaste measures a 4 KiB bracketed paste, the only path that
// copies a whole chunk at once.
func BenchmarkDecoderPaste(b *testing.B) {
	chunk := []byte(pasteStart + strings.Repeat("x", 4096) + pasteEnd)

	b.SetBytes(int64(len(chunk)))
	b.ReportAllocs()

	for b.Loop() {
		d := &decoder{}
		if evs := d.decode(chunk); len(evs) != 1 {
			b.Fatalf("events = %d; want 1", len(evs))
		}
	}
}

// BenchmarkDisplayWidthASCII measures the width of one full 80-cell row of
// narrow runes: the whole length is walked and the wide table is searched.
func BenchmarkDisplayWidthASCII(b *testing.B) {
	s := strings.Repeat("a", 80)

	b.ReportAllocs()

	for b.Loop() {
		if displayWidth(s) != 80 {
			b.Fatal("width is not 80")
		}
	}
}

// BenchmarkDisplayWidthWide measures the same row made of two-cell runes, so
// every rune hits the wide table instead of the fast path.
func BenchmarkDisplayWidthWide(b *testing.B) {
	s := strings.Repeat("世界", 40)

	b.ReportAllocs()

	for b.Loop() {
		if displayWidth(s) != 160 {
			b.Fatal("width is not 160")
		}
	}
}
