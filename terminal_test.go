package miniprompt

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestTerminalSizeNotATerminal(t *testing.T) {
	var buf bytes.Buffer

	cols, rows := terminalSize(&buf)
	if cols != defaultCols || rows != defaultRows {
		t.Fatalf("terminalSize(buffer) = %d, %d; want %d, %d",
			cols, rows, defaultCols, defaultRows)
	}
}

func TestTerminalSizeNotTTYFile(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = f.Close()
	}()

	cols, rows := terminalSize(f)
	if cols != defaultCols || rows != defaultRows {
		t.Fatalf("terminalSize(devnull) = %d, %d; want %d, %d",
			cols, rows, defaultCols, defaultRows)
	}
}

func TestTerminalFilesNotTerminals(t *testing.T) {
	var out bytes.Buffer

	if _, _, ok := terminalFiles(strings.NewReader("a"), &out); ok {
		t.Fatal("terminalFiles(reader, buffer) = true; want false")
	}
}
