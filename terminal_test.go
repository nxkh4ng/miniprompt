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

// TestTerminalFilesWriterNotFile pins the writer half of the check: a real file
// on the input side is not enough when the output is a buffer.
func TestTerminalFilesWriterNotFile(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = f.Close()
	}()

	var out bytes.Buffer
	if _, _, ok := terminalFiles(f, &out); ok {
		t.Fatal("terminalFiles(file, buffer) = true; want false")
	}
}

// TestTerminalFilesNotTTYFiles pins the second half of the check: two real
// files that are not terminals are still rejected.
func TestTerminalFilesNotTTYFiles(t *testing.T) {
	r, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = r.Close()
	}()

	w, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = w.Close()
	}()

	if _, _, ok := terminalFiles(r, w); ok {
		t.Fatal("terminalFiles(devnull, devnull) = true; want false")
	}
}

// TestLiveSessionMakeRawError pins that a prompt refuses a file that is not a
// terminal before it touches the screen.
func TestLiveSessionMakeRawError(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = f.Close()
	}()

	if _, err := liveSession(f, f, newInputWidget(Input{})); err == nil {
		t.Fatal("liveSession(devnull) = nil; want an error")
	}
}
