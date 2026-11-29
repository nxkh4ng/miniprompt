//go:build linux

package miniprompt

import (
	"errors"
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

// tcget reads the terminal settings, so tests can prove liveSession put the
// terminal into raw mode and restored it afterwards.
func tcget(t *testing.T, f *os.File) *unix.Termios {
	t.Helper()

	tio, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	if err != nil {
		t.Fatalf("tcgetattr: %v", err)
	}

	return tio
}

// assertRaw checks the flags term.MakeRaw clears.
func assertRaw(t *testing.T, tio *unix.Termios) {
	t.Helper()

	if tio.Lflag&unix.ICANON != 0 || tio.Lflag&unix.ECHO != 0 || tio.Lflag&unix.ISIG != 0 {
		t.Fatalf("terminal is not raw: Lflag=%#x", tio.Lflag)
	}
}

// assertRestored checks the fields term.MakeRaw changes came back. It compares
// the flags and the two control bytes rather than the whole struct, which can
// carry kernel padding.
func assertRestored(t *testing.T, before, after *unix.Termios) {
	t.Helper()

	if after.Iflag != before.Iflag ||
		after.Oflag != before.Oflag ||
		after.Cflag != before.Cflag ||
		after.Lflag != before.Lflag ||
		after.Ispeed != before.Ispeed ||
		after.Ospeed != before.Ospeed ||
		after.Cc[unix.VMIN] != before.Cc[unix.VMIN] ||
		after.Cc[unix.VTIME] != before.Cc[unix.VTIME] {
		t.Fatalf("termios not restored:\nbefore=%+v\nafter =%+v", before, after)
	}
}

// TestInputPTYRestoresTerminal pins that submit and cancel both restore the
// terminal. It fails if liveSession loses its defer term.Restore: the
// terminal stays raw after RunWith returns.
func TestInputPTYRestoresTerminal(t *testing.T) {
	tests := []struct {
		name   string
		keys   string
		cancel bool
	}{
		{"submit", "Ab\r", false},
		{"cancel", "\x03", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			master, slave := openPTYPair(t)
			before := tcget(t, slave)

			s := startSession(t, Input{Label: "Name"}, ptyFiles{
				inMaster:  master,
				inSlave:   slave,
				outMaster: master,
				outSlave:  slave,
			})

			// startSession waits for the first frame, which is drawn only
			// after MakeRaw, so the terminal must be raw now.
			assertRaw(t, tcget(t, s.slave))

			s.send(tt.keys)
			s.waitDone()

			if tt.cancel {
				if !errors.Is(s.err, ErrCanceled) {
					t.Fatalf("err = %v; want ErrCanceled", s.err)
				}
			} else if s.err != nil {
				t.Fatalf("err = %v; want nil", s.err)
			}

			assertRestored(t, before, tcget(t, s.slave))
		})
	}
}

// TestInputPTYWriteErrorRestoresTerminal repeats the restore check on an error
// path. Closing the output slave makes the next draw fail immediately while
// the input terminal stays alive, so its termios is still readable afterwards.
// A read error from hanging up the input would make tcgetattr fail with EIO;
// the read-error path itself is covered by TestInputPTYReadError.
func TestInputPTYWriteErrorRestoresTerminal(t *testing.T) {
	inMaster, inSlave := openPTYPair(t)
	outMaster, outSlave := openPTYPair(t)

	before := tcget(t, inSlave)

	s := startSession(t, Input{Label: "Name"}, ptyFiles{
		inMaster:  inMaster,
		inSlave:   inSlave,
		outMaster: outMaster,
		outSlave:  outSlave,
	})

	assertRaw(t, tcget(t, s.slave))

	if err := outSlave.Close(); err != nil {
		t.Fatalf("close output slave: %v", err)
	}

	// A key wakes the read loop, whose next draw writes to the closed output.
	s.send("a")
	s.waitDone()

	if s.err == nil || errors.Is(s.err, ErrCanceled) {
		t.Fatalf("err = %v; want a write error", s.err)
	}

	assertRestored(t, before, tcget(t, s.slave))
}
