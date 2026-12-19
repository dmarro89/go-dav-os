package terminal

const (
	ColorBlack     = 0
	ColorLightGrey = 7
	defaultColor   = ColorLightGrey | ColorBlack<<4
)

var color byte = defaultColor

// ANSI orders the primary colors differently from VGA. Use bright yellow
// because VGA's low-intensity yellow (6) is brown.
var ansiForeground = [...]byte{0, 4, 2, 14, 1, 5, 3, 7}

// consumeSGR returns zero for unsupported or incomplete sequences so Print
// can keep the original text intact.
func consumeSGR(s string) int {
	if len(s) < 4 || s[0] != '\x1b' || s[1] != '[' {
		return 0
	}
	if s[2] == '0' && s[3] == 'm' {
		color = color&0xf0 | ColorLightGrey
		return 4
	}
	if len(s) < 5 || s[2] != '3' || s[4] != 'm' {
		return 0
	}
	switch {
	case s[3] >= '0' && s[3] <= '7':
		color = color&0xf0 | ansiForeground[s[3]-'0']
	case s[3] == '9':
		color = color&0xf0 | ColorLightGrey
	default:
		return 0
	}
	return 5
}

func Print(s string) {
	for len(s) > 0 {
		if s[0] == '\x1b' {
			if n := consumeSGR(s); n != 0 {
				s = s[n:]
				continue
			}
		}
		n := 1
		for n < len(s) && s[n] != '\x1b' {
			n++
		}
		printText(s[:n])
		s = s[n:]
	}
}
