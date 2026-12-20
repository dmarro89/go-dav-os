//go:build testing

package terminal

var vgaBuffer *[25][80]uint16
var cursorRow int
var cursorCol int
var output string

// attrs holds the color attribute active for each byte of output.
var attrs []byte

func outb(port uint16, value byte) {}

func debugChar(c byte) {}

func Init() {
	color = defaultColor
	vgaBuffer = new([25][80]uint16)
	cursorRow = 0
	cursorCol = 0
	output = ""
	attrs = nil
}

func Clear() {
	if vgaBuffer != nil {
		for row := 0; row < 25; row++ {
			for col := 0; col < 80; col++ {
				vgaBuffer[row][col] = 0
			}
		}
	}
	cursorRow = 0
	cursorCol = 0
	output = ""
	attrs = nil
}

func PutRune(ch rune) {
	printText(string(ch))
}

func printText(s string) {
	output += s
	for i := 0; i < len(s); i++ {
		attrs = append(attrs, color)
	}
}

func PrintAt(col, row int, s string) {}

func Backspace() {
	if len(output) > 0 {
		output = output[:len(output)-1]
		attrs = attrs[:len(attrs)-1]
	}
}

func PrintInt(v int) {}

func ResetOutputForTesting() {
	output = ""
	attrs = nil
}

func OutputForTesting() string {
	return output
}

// AttrsForTesting returns the color attribute of each byte of OutputForTesting.
func AttrsForTesting() []byte {
	return attrs
}
