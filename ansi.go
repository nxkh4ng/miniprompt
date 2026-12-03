package miniprompt

const (
	ansiESC = "\x1b"
	ansiCSI = ansiESC + "["
	ansiSS3 = ansiESC + "O"

	csiFinalMin = 0x40
	csiFinalMax = 0x7e

	// ansiClearLine clears from the cursor to the end of the row.
	// Emit it at column 0 before writing a row: after a full-width line the
	// cursor is wrap-pending and EL would erase the last cell.
	ansiClearLine = ansiCSI + "K"

	// ansiCursorHide and ansiCursorShow control the hardware cursor.
	ansiCursorHide = ansiCSI + "?25l"
	ansiCursorShow = ansiCSI + "?25h"
)

// ANSI SGR sequences used by the renderer.
const (
	sgrReset   = ansiCSI + "0m"
	sgrReverse = ansiCSI + "7m"
	sgrDim     = ansiCSI + "2m"
	sgrRed     = ansiCSI + "31m"
)

// isCSIFinal reports whether b may terminate a CSI sequence.
func isCSIFinal(b byte) bool {
	return b >= csiFinalMin && b <= csiFinalMax
}
