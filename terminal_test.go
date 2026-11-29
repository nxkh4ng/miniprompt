package miniprompt

import (
	"bytes"
	"strings"
	"testing"
)

func TestTerminalWidthNotATerminal(t *testing.T) {
	var buf bytes.Buffer

	if got := terminalWidth(&buf); got != defaultCols {
		t.Fatalf("terminalWidth(buffer) = %d; want %d", got, defaultCols)
	}
}

func TestTerminalFilesNotTerminals(t *testing.T) {
	var out bytes.Buffer

	if _, _, ok := terminalFiles(strings.NewReader("a"), &out); ok {
		t.Fatal("terminalFiles(reader, buffer) = true; want false")
	}
}
