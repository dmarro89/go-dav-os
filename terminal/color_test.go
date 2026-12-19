package terminal

import "testing"

func TestPrintForeground(t *testing.T) {
	for _, tt := range []struct {
		input string
		text  string
		attr  byte
	}{
		{"\x1b[30mblack", "black", 0xa0},
		{"\x1b[31mred", "red", 0xa4},
		{"\x1b[32mgreen", "green", 0xa2},
		{"\x1b[33myellow", "yellow", 0xae},
		{"\x1b[34mblue", "blue", 0xa1},
		{"\x1b[35mmagenta", "magenta", 0xa5},
		{"\x1b[36mcyan", "cyan", 0xa3},
		{"\x1b[37mwhite", "white", 0xa7},
		{"a\x1b[31m\x1b[36mb", "ab", 0xa3},
		{"\x1b[0mreset", "reset", 0xa7},
		{"\x1b[39mdefault", "default", 0xa7},
		{"plain", "plain", 0xab},
		{"\x1b", "\x1b", 0xab},
		{"end\x1b[31", "end\x1b[31", 0xab},
		{"\x1b[38mtext", "\x1b[38mtext", 0xab},
		{"\x1b[31x\x1b[32mok", "\x1b[31xok", 0xa2},
	} {
		Init()
		color = 0xab
		Print(tt.input)
		if got := OutputForTesting(); got != tt.text || color != tt.attr {
			t.Errorf("Print(%q) = (%q, %#x), want (%q, %#x)", tt.input, got, color, tt.text, tt.attr)
		}
	}
}

func TestPrintColorAcrossCalls(t *testing.T) {
	Init()
	Print("\x1b[36m")
	PutRune('n')
	Print("otes")
	if color != 3 {
		t.Errorf("filename attribute = %#x, want cyan", color)
	}
	Print("\x1b[0m  size=5")
	if got := OutputForTesting(); got != "notes  size=5" || color != 7 {
		t.Errorf("listing = %q, attribute = %#x, want plain listing in light grey after reset", got, color)
	}
}
