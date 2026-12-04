//go:build unix

package miniprompt

import (
	"io"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
)

// ptyLatencyWait bounds each wait in BenchmarkPTYKeystroke, so a stuck prompt
// fails the benchmark instead of hanging it.
const ptyLatencyWait = 5 * time.Second

// frameWriter throws the output away and reports after every Write, so a
// keystroke can be timed from the write on the master to the end of the
// repaint it caused.
type frameWriter struct {
	mu     sync.Mutex
	writes int
	notify chan struct{}
}

func newFrameWriter() *frameWriter {
	return &frameWriter{notify: make(chan struct{}, 1)}
}

func (f *frameWriter) Write(p []byte) (int, error) {
	f.mu.Lock()
	f.writes++
	f.mu.Unlock()

	select {
	case f.notify <- struct{}{}:
	default:
	}

	return len(p), nil
}

func (f *frameWriter) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.writes
}

// BenchmarkPTYKeystroke measures the interactive round trip over a real
// terminal: one byte written to the master until the repaint for that key has
// been read back. Unlike the other benchmarks it includes the pty, the raw-mode
// Read and the write syscall, so it is the latency a user feels.
//
// It is also the only benchmark that can fail for timing reasons: every wait is
// bounded by ptyLatencyWait.
func BenchmarkPTYKeystroke(b *testing.B) {
	master, slave, err := pty.Open()
	if err != nil {
		b.Skipf("pty unavailable: %v", err)
	}

	// A fixed size exercises the real terminalSize path with a known layout.
	if err := pty.Setsize(master, &pty.Winsize{Cols: defaultCols, Rows: defaultRows}); err != nil {
		_ = master.Close()
		_ = slave.Close()
		b.Fatalf("setsize: %v", err)
	}

	out := newFrameWriter()
	done := make(chan struct{})
	readerDone := make(chan struct{})

	go func() {
		defer close(readerDone)
		_, _ = io.Copy(out, master)
	}()

	go func() {
		defer close(done)
		_, _ = (Input{Label: "Name"}).RunWith(slave, slave)
	}()

	defer func() {
		// Close every end so both goroutines return: closing a master hangs up
		// its slave and the other way round.
		_ = master.Close()
		_ = slave.Close()

		<-readerDone
		<-done
	}()

	waitFrame := func() {
		select {
		case <-out.notify:
		case <-time.After(ptyLatencyWait):
			b.Fatalf("no frame after %s (writes=%d)", ptyLatencyWait, out.count())
		}
	}

	// The first frame is drawn only after raw mode is on, so waiting for it
	// keeps the benchmark from typing before the line discipline is quiet.
	waitFrame()

	b.ReportAllocs()

	for b.Loop() {
		if _, werr := io.WriteString(master, "a"); werr != nil {
			b.Fatalf("write to pty: %v", werr)
		}

		waitFrame()
	}

	if _, werr := io.WriteString(master, "\r"); werr != nil {
		b.Fatalf("write enter: %v", werr)
	}

	select {
	case <-done:
	case <-time.After(ptyLatencyWait):
		b.Fatalf("prompt did not return")
	}
}
