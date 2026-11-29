//go:build unix

package miniprompt

import (
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
)

// ptyWait bounds every wait in the PTY tests, so a stuck prompt fails the
// test instead of hanging the test process.
const ptyWait = 5 * time.Second

// recorder collects the raw master output. notify wakes waitFor without
// polling, so the tests never sleep.
type recorder struct {
	mu     sync.Mutex
	buf    strings.Builder
	notify chan struct{}
}

func newRecorder() *recorder {
	return &recorder{notify: make(chan struct{}, 1)}
}

func (r *recorder) Write(p []byte) (int, error) {
	r.mu.Lock()
	_, _ = r.buf.Write(p)
	r.mu.Unlock()

	select {
	case r.notify <- struct{}{}:
	default:
	}

	return len(p), nil
}

func (r *recorder) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.buf.String()
}

func (r *recorder) waitFor(t *testing.T, sub string) {
	t.Helper()

	timer := time.NewTimer(ptyWait)
	defer timer.Stop()

	for {
		if strings.Contains(r.String(), sub) {
			return
		}

		select {
		case <-r.notify:
		case <-timer.C:
			if !strings.Contains(r.String(), sub) {
				t.Fatalf("timeout waiting for %q; output:\n%s", sub, r.String())
			}
			return
		}
	}
}

// ptySession drives one Input through a real terminal.
type ptySession struct {
	t      *testing.T
	master *os.File
	out    *recorder
	done   chan struct{}
	value  string
	err    error
}

// startInput runs in on a fresh PTY. The prompt owns the slave and the test
// drives the master, the same split a terminal has between a program and the
// user. RunWith only accepts terminals, so this is the smallest harness that
// reaches liveSession and its raw-mode and paste handling.
func startInput(t *testing.T, in Input) *ptySession {
	t.Helper()

	master, slave, err := pty.Open()
	if err != nil {
		t.Skipf("pty unavailable: %v", err)
	}

	// A fixed size makes the render deterministic and exercises the real
	// terminalWidth path instead of the 80-column fallback.
	if err := pty.Setsize(master, &pty.Winsize{Rows: 24, Cols: 80}); err != nil {
		t.Fatalf("setsize: %v", err)
	}

	s := &ptySession{t: t, master: master, out: newRecorder(), done: make(chan struct{})}

	go func() {
		defer close(s.done)
		s.value, s.err = in.RunWith(slave, slave)
	}()

	// Drain the master for the whole test, or the prompt blocks once the
	// terminal output buffer fills.
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		_, _ = io.Copy(s.out, master)
	}()

	t.Cleanup(func() {
		// Close both ends so a blocked read on either side returns: closing
		// the master hangs up the slave, and closing the slave hangs up the
		// master. Without the second close, io.Copy can stay blocked on the
		// master after the prompt already returned.
		_ = master.Close()
		_ = slave.Close()

		select {
		case <-readerDone:
		case <-time.After(ptyWait):
			t.Errorf("pty reader did not stop")
		}

		select {
		case <-s.done:
		case <-time.After(ptyWait):
			t.Errorf("prompt did not stop after closing the pty")
		}
	})

	// The first frame is drawn only after raw mode is on, so waiting for it
	// keeps the test from typing before the line discipline is quiet.
	s.out.waitFor(t, "? Name")
	return s
}

func (s *ptySession) send(in string) {
	s.t.Helper()

	if _, err := io.WriteString(s.master, in); err != nil {
		s.t.Fatalf("write to pty: %v", err)
	}
}

func (s *ptySession) waitDone() {
	s.t.Helper()

	select {
	case <-s.done:
	case <-time.After(ptyWait):
		s.t.Fatalf("prompt did not return; output:\n%s", s.out.String())
	}
}

func TestInputPTYSubmit(t *testing.T) {
	s := startInput(t, Input{Label: "Name"})

	s.send("Alice\r")
	s.waitDone()

	if s.err != nil || s.value != "Alice" {
		t.Fatalf("RunWith = %q, %v; want Alice, nil", s.value, s.err)
	}

	s.out.waitFor(t, "✓ Name Alice")

	// liveSession really enabled and disabled bracketed paste around the run.
	s.out.waitFor(t, pasteEnable)
	s.out.waitFor(t, pasteDisable)
}

func TestInputPTYValidate(t *testing.T) {
	in := Input{
		Label: "Name",
		Validate: func(s string) error {
			if s == "" {
				return errors.New("name cannot be empty")
			}
			return nil
		},
	}

	s := startInput(t, in)

	s.send("\r")
	s.out.waitFor(t, "✗ name cannot be empty")

	s.send("Ab\r")
	s.waitDone()

	if s.err != nil || s.value != "Ab" {
		t.Fatalf("RunWith = %q, %v; want Ab, nil", s.value, s.err)
	}

	s.out.waitFor(t, "✓ Name Ab")
}

func TestInputPTYCancel(t *testing.T) {
	s := startInput(t, Input{Label: "Name"})

	s.send("\x03")
	s.waitDone()

	if !errors.Is(s.err, ErrCanceled) {
		t.Fatalf("err = %v; want ErrCanceled", s.err)
	}
}
