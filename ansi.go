package miniprompt

const (
	ansiESC = "\x1b"
	ansiCSI = ansiESC + "["
	ansiSS3 = ansiESC + "O"

	csiFinalMin = 0x40
	csiFinalMax = 0x7e

	// ansiClearLine clears from the cursor to the end of the row.
	ansiClearLine = ansiCSI + "K"
)

// ANSI SGR sequences used by the renderer.
const (
	sgrReset   = ansiCSI + "0m"
	sgrReverse = ansiCSI + "7m"
	sgrDim     = ansiCSI + "2m"
)

// isCSIFinal reports whether b may terminate a CSI sequence.
func isCSIFinal(b byte) bool {
	return b >= csiFinalMin && b <= csiFinalMax
}
