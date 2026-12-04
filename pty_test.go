//go:build unix

package miniprompt

import (
	"errors"
	"fmt"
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
	master *os.File // the test writes input here
	slave  *os.File // the terminal the prompt uses
	out    *recorder
	done   chan struct{}
	value  string
	err    error
}

// ptyFiles is the set of files one session uses.
type ptyFiles struct {
	inMaster  *os.File
	inSlave   *os.File
	outMaster *os.File
	outSlave  *os.File
}

// openPTYPair opens one terminal and closes both ends when the test ends, so a
// failure before startSession cannot leak descriptors.
func openPTYPair(t *testing.T) (master, slave *os.File) {
	t.Helper()

	master, slave, err := pty.Open()
	if err != nil {
		t.Skipf("pty unavailable: %v", err)
	}

	t.Cleanup(func() {
		_ = master.Close()
		_ = slave.Close()
	})

	return master, slave
}

// TestTerminalSizePTY pins that terminalSize really reads both dimensions from
// a terminal instead of using the fallback.
func TestTerminalSizePTY(t *testing.T) {
	master, slave := openPTYPair(t)

	if err := pty.Setsize(master, &pty.Winsize{Rows: 7, Cols: 33}); err != nil {
		t.Fatalf("setsize: %v", err)
	}

	cols, rows := terminalSize(slave)
	if cols != 33 || rows != 7 {
		t.Fatalf("terminalSize = %d, %d; want 33, 7", cols, rows)
	}
}

// startInput runs in on one fresh PTY. The prompt owns the slave and the test
// drives the master, the same split a terminal has between a program and the
// user. RunWith only accepts terminals, so this is the smallest harness that
// reaches liveSession and its raw-mode and paste handling.
func startInput(t *testing.T, in Input) *ptySession {
	t.Helper()

	master, slave := openPTYPair(t)
	return startSession(t, in, ptyFiles{
		inMaster:  master,
		inSlave:   slave,
		outMaster: master,
		outSlave:  slave,
	})
}

// startSplitInput runs in with separate input and output terminals, so a test
// can hang up the input side (a read error) while still reading the output
// side. That is the only way to see pasteDisable after a hangup.
func startSplitInput(t *testing.T, in Input) *ptySession {
	t.Helper()

	inMaster, inSlave := openPTYPair(t)
	outMaster, outSlave := openPTYPair(t)
	return startSession(t, in, ptyFiles{
		inMaster:  inMaster,
		inSlave:   inSlave,
		outMaster: outMaster,
		outSlave:  outSlave,
	})
}

// startSession runs in on opened terminals. For a single PTY the input and
// output pairs are the same files.
func startSession(t *testing.T, in Input, f ptyFiles) *ptySession {
	t.Helper()

	// A fixed size makes the render deterministic and exercises the real
	// terminalSize path instead of the 80x24 fallback.
	if err := pty.Setsize(f.outMaster, &pty.Winsize{Rows: 24, Cols: 80}); err != nil {
		t.Fatalf("setsize: %v", err)
	}

	s := &ptySession{
		t:      t,
		master: f.inMaster,
		slave:  f.inSlave,
		out:    newRecorder(),
		done:   make(chan struct{}),
	}

	go func() {
		defer close(s.done)
		s.value, s.err = in.RunWith(f.inSlave, f.outSlave)
	}()

	// Drain the output for the whole test, or the prompt blocks once the
	// terminal output buffer fills.
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		_, _ = io.Copy(s.out, f.outMaster)
	}()

	t.Cleanup(func() {
		// Close every end so a blocked read on either side returns: closing a
		// master hangs up its slave, and closing a slave hangs up its master.
		// Without both, io.Copy can stay blocked after the prompt returned.
		_ = f.inMaster.Close()
		_ = f.inSlave.Close()
		_ = f.outMaster.Close()
		_ = f.outSlave.Close()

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

	s.out.waitFor(t, "✓ Name: Alice")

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

	s.out.waitFor(t, "✓ Name: Ab")
}

func TestInputPTYCancel(t *testing.T) {
	s := startInput(t, Input{Label: "Name"})

	s.send("\x03")
	s.waitDone()

	if !errors.Is(s.err, ErrCanceled) {
		t.Fatalf("err = %v; want ErrCanceled", s.err)
	}

	s.out.waitFor(t, pasteEnable)
	s.out.waitFor(t, pasteDisable)
}

// TestInputPTYReadError pins the read-error path: hanging up the input
// terminal makes the prompt return the wrapped read error and still disables
// paste. Input and output are separate PTYs so the output side survives the
// hangup.
func TestInputPTYReadError(t *testing.T) {
	s := startSplitInput(t, Input{Label: "Name"})

	// The first frame proves raw mode is on and pasteEnable was sent.
	s.out.waitFor(t, pasteEnable)

	if err := s.master.Close(); err != nil {
		t.Fatalf("close input master: %v", err)
	}

	s.waitDone()

	if s.err == nil || errors.Is(s.err, ErrCanceled) {
		t.Fatalf("err = %v; want a read error", s.err)
	}

	if !strings.Contains(s.err.Error(), "read input") {
		t.Fatalf("err = %v; want the read-input wrapper", s.err)
	}

	s.out.waitFor(t, pasteDisable)
}

// TestTerminalSizeZeroPTY pins the per-dimension fallback: a terminal that
// reports no size still gives the defaults.
func TestTerminalSizeZeroPTY(t *testing.T) {
	master, slave := openPTYPair(t)

	if err := pty.Setsize(master, &pty.Winsize{}); err != nil {
		t.Fatalf("setsize: %v", err)
	}

	cols, rows := terminalSize(slave)
	if cols != defaultCols || rows != defaultRows {
		t.Fatalf("terminalSize = %d, %d; want %d, %d",
			cols, rows, defaultCols, defaultRows)
	}
}

// TestLiveSessionPasteWriteError pins the write-error path of the paste switch:
// a terminal that rejects the write makes liveSession return before the prompt.
func TestLiveSessionPasteWriteError(t *testing.T) {
	full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
	if err != nil {
		t.Skipf("/dev/full unavailable: %v", err)
	}
	defer func() {
		_ = full.Close()
	}()

	_, slave := openPTYPair(t)

	if _, err := liveSession(slave, full, newInputWidget(Input{})); err == nil {
		t.Fatal("liveSession(full) = nil; want a write error")
	}
}

// TestRunOnStdio drives the Run methods, which read os.Stdin and os.Stdout, on
// a real terminal with those files swapped for the duration of the call.
func TestRunOnStdio(t *testing.T) {
	tests := []struct {
		name  string
		frame string
		keys  string
		want  string
		run   func() (string, error)
	}{
		{
			name:  "input",
			frame: "? Name",
			keys:  "Alice\r",
			want:  "Alice",
			run: func() (string, error) {
				return (Input{Label: "Name"}).Run()
			},
		},
		{
			name:  "password",
			frame: "Password",
			keys:  "s3cr3t\r",
			want:  "s3cr3t",
			run: func() (string, error) {
				return (Password{Label: "Password", Mask: '*', Theme: Theme{Pending: Bold}}).Run()
			},
		},
		{
			name:  "confirm",
			frame: "? Continue?",
			keys:  "y",
			want:  "true",
			run: func() (string, error) {
				v, err := (Confirm{Label: "Continue?"}).Run()
				return fmt.Sprint(v), err
			},
		},
		{
			name:  "select",
			frame: "? City:",
			keys:  "\r",
			want:  "HCM",
			run: func() (string, error) {
				return (Select[string]{Label: "City", Options: []string{"HCM"}}).Run()
			},
		},
		{
			name:  "multiselect",
			frame: "? Music:",
			keys:  " \r",
			want:  "Pop",
			run: func() (string, error) {
				v, err := (MultiSelect[string]{Label: "Music", Options: []string{"Pop"}}).Run()
				return strings.Join(v, ","), err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			master, slave := openPTYPair(t)

			if err := pty.Setsize(master, &pty.Winsize{Rows: 24, Cols: 80}); err != nil {
				t.Fatalf("setsize: %v", err)
			}

			out := newRecorder()
			readDone := make(chan struct{})
			go func() {
				defer close(readDone)
				_, _ = io.Copy(out, master)
			}()

			oldIn, oldOut := os.Stdin, os.Stdout
			os.Stdin, os.Stdout = slave, slave
			restore := func() {
				os.Stdin, os.Stdout = oldIn, oldOut
			}
			defer restore()

			done := make(chan struct{})
			var got string
			var runErr error
			go func() {
				defer close(done)
				got, runErr = tt.run()
			}()

			out.waitFor(t, tt.frame)

			if _, err := io.WriteString(master, tt.keys); err != nil {
				t.Fatalf("write to pty: %v", err)
			}

			select {
			case <-done:
			case <-time.After(ptyWait):
				t.Fatalf("prompt did not return; output:\n%s", out.String())
			}

			restore()

			if runErr != nil {
				t.Fatalf("Run = %v; want nil", runErr)
			}
			if got != tt.want {
				t.Fatalf("Run = %q; want %q", got, tt.want)
			}

			out.waitFor(t, "✓")

			_ = master.Close()
			_ = slave.Close()

			select {
			case <-readDone:
			case <-time.After(ptyWait):
				t.Fatal("pty reader did not stop")
			}
		})
	}
}
