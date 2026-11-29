//go:build unix && !linux

package miniprompt

import "testing"

// The termios checks need Linux's TCGETS; keep the skip visible on the other
// Unix platforms instead of silently running no restore test.
func TestInputPTYRestoresTerminal(t *testing.T) {
	t.Skip("termios comparison is Linux-only")
}

func TestInputPTYWriteErrorRestoresTerminal(t *testing.T) {
	t.Skip("termios comparison is Linux-only")
}
