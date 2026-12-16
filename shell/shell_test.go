package shell

import (
	"strings"
	"testing"

	"github.com/dmarro89/go-dav-os/agent"
	"github.com/dmarro89/go-dav-os/fs"
	"github.com/dmarro89/go-dav-os/fs/fat16"
	"github.com/dmarro89/go-dav-os/keyboard"
	"github.com/dmarro89/go-dav-os/serial"
	"github.com/dmarro89/go-dav-os/terminal"
)

// Test helper to set lineBuf for testing
func setLineBuf(content string) {
	lineLen = len(content)
	for i := 0; i < maxLine; i++ {
		lineBuf[i] = 0
	}
	for i := 0; i < len(content) && i < maxLine; i++ {
		lineBuf[i] = byte(content[i])
	}
}

// TestIsSpace tests the isSpace helper function
func TestIsSpace(t *testing.T) {
	tests := []struct {
		name     string
		b        byte
		expected bool
	}{
		{"space is space", ' ', true},
		{"tab is space", '\t', true},
		{"newline is not space", '\n', false},
		{"letter is not space", 'a', false},
		{"digit is not space", '0', false},
		{"zero byte is not space", 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isSpace(tt.b)
			if result != tt.expected {
				t.Errorf("isSpace(%q) = %v, expected %v", tt.b, result, tt.expected)
			}
		})
	}
}

// TestTrimLeft tests the trimLeft helper function
func TestTrimLeft(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		start    int
		end      int
		expected int
	}{
		{"no spaces", "hello", 0, 5, 0},
		{"leading spaces", "   hello", 0, 8, 3},
		{"leading tabs", "\t\thello", 0, 7, 2},
		{"mixed spaces and tabs", " \t hello", 0, 8, 3},
		{"only spaces", "     ", 0, 5, 5},
		{"space at end", "hello ", 0, 6, 0},
		{"start in middle", "hello world", 5, 11, 6},
		{"start equals end", "hello", 5, 5, 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setLineBuf(tt.content)
			result := trimLeft(tt.start, tt.end)
			if result != tt.expected {
				t.Errorf("trimLeft(%d, %d) = %d, expected %d", tt.start, tt.end, result, tt.expected)
			}
		})
	}
}

// TestTrimRight tests the trimRight helper function
func TestTrimRight(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		start    int
		end      int
		expected int
	}{
		{"no trailing spaces", "hello", 0, 5, 5},
		{"trailing spaces", "hello   ", 0, 8, 5},
		{"trailing tabs", "hello\t\t", 0, 7, 5},
		{"mixed spaces and tabs at end", "hello \t ", 0, 8, 5},
		{"only spaces", "     ", 0, 5, 0},
		{"space at start", " hello", 0, 6, 6},
		{"start in middle", "hello world   ", 6, 14, 11},
		{"start equals end", "hello", 5, 5, 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setLineBuf(tt.content)
			result := trimRight(tt.start, tt.end)
			if result != tt.expected {
				t.Errorf("trimRight(%d, %d) = %d, expected %d", tt.start, tt.end, result, tt.expected)
			}
		})
	}
}

// TestFirstToken tests the firstToken helper function
func TestFirstToken(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		start    int
		end      int
		expStart int
		expEnd   int
	}{
		{"single word", "hello", 0, 5, 0, 5},
		{"word with spaces after", "hello world", 0, 11, 0, 5},
		{"word with space before and after", " hello world", 1, 12, 1, 6},
		{"empty range", "hello", 0, 0, 0, 0},
		{"space only", "   ", 0, 3, 0, 0},
		{"word starting from middle", "hello world test", 6, 16, 6, 11},
		{"word with tab separator", "hello\tworld", 0, 11, 0, 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setLineBuf(tt.content)
			s, e := firstToken(tt.start, tt.end)
			if s != tt.expStart || e != tt.expEnd {
				t.Errorf("firstToken(%d, %d) = (%d, %d), expected (%d, %d)", tt.start, tt.end, s, e, tt.expStart, tt.expEnd)
			}
		})
	}
}

// TestMatchLiteral tests the matchLiteral helper function
func TestMatchLiteral(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		start    int
		end      int
		literal  string
		expected bool
	}{
		{"exact match", "hello", 0, 5, "hello", true},
		{"word in sentence", "hello world", 0, 5, "hello", true},
		{"partial word no match", "hello world", 0, 3, "hello", false},
		{"case sensitive", "Hello", 0, 5, "hello", false},
		{"empty literal", "hello", 0, 0, "", true},
		{"single char", "a", 0, 1, "a", true},
		{"single char mismatch", "a", 0, 1, "b", false},
		{"longer word match", "history", 0, 7, "history", true},
		{"longer word mismatch", "histori", 0, 7, "history", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setLineBuf(tt.content)
			result := matchLiteral(tt.start, tt.end, tt.literal)
			if result != tt.expected {
				t.Errorf("matchLiteral(%d, %d, %q) = %v, expected %v", tt.start, tt.end, tt.literal, result, tt.expected)
			}
		})
	}
}

// TestParseHex64 tests the parseHex64 helper function
func TestParseHex64(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		start    int
		end      int
		expected uint64
		ok       bool
	}{
		{"hex with 0x prefix", "0x1A", 0, 4, 26, true},
		{"hex with 0X prefix", "0X1A", 0, 4, 26, true},
		{"hex without prefix", "1A", 0, 2, 26, true},
		{"lowercase hex", "0xbeef", 0, 6, 0xBEEF, true},
		{"uppercase hex", "0xBEEF", 0, 6, 0xBEEF, true},
		{"mixed case hex", "0xAbCd", 0, 6, 0xABCD, true},
		{"zero", "0x0", 0, 3, 0, true},
		{"large hex", "0xFFFFFFFFFFFFFFFF", 0, 18, 0xFFFFFFFFFFFFFFFF, true},
		{"single digit", "0xF", 0, 3, 15, true},
		{"decimal digits only", "0x123", 0, 5, 0x123, true},
		{"empty input", "", 0, 0, 0, false},
		{"invalid hex char", "0xZZ", 0, 4, 0, false},
		{"only 0x prefix", "0x", 0, 2, 0, false},
		{"hex at offset", "hello0x1A", 5, 9, 26, true},
		{"hex followed by non-hex requires exact boundary", "0x1Aend", 0, 4, 26, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setLineBuf(tt.content)
			result, ok := parseHex64(tt.start, tt.end)
			if ok != tt.ok {
				t.Errorf("parseHex64(%d, %d) ok = %v, expected %v", tt.start, tt.end, ok, tt.ok)
			}
			if ok && result != tt.expected {
				t.Errorf("parseHex64(%d, %d) = %d, expected %d", tt.start, tt.end, result, tt.expected)
			}
		})
	}
}

// TestParseDec tests the parseDec helper function
func TestParseDec(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		start    int
		end      int
		expected int
		ok       bool
	}{
		{"single digit", "5", 0, 1, 5, true},
		{"multiple digits", "123", 0, 3, 123, true},
		{"zero", "0", 0, 1, 0, true},
		{"large number", "999999", 0, 6, 999999, true},
		{"leading non-digit", "a123", 0, 4, 0, false},
		{"trailing non-digit", "123a", 0, 4, 0, false},
		{"space in number", "12 34", 0, 5, 0, false},
		{"empty input", "", 0, 0, 0, false},
		{"number at offset", "hello64", 5, 7, 64, true},
		{"decimal with leading zeros", "00123", 0, 5, 123, true},
		{"negative sign not supported", "-5", 0, 2, 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setLineBuf(tt.content)
			result, ok := parseDec(tt.start, tt.end)
			if ok != tt.ok {
				t.Errorf("parseDec(%d, %d) ok = %v, expected %v", tt.start, tt.end, ok, tt.ok)
			}
			if ok && result != tt.expected {
				t.Errorf("parseDec(%d, %d) = %d, expected %d", tt.start, tt.end, result, tt.expected)
			}
		})
	}
}

// TestNextArg tests the nextArg helper function
func TestNextArg(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		start    int
		end      int
		expStart int
		expEnd   int
		expOk    bool
	}{
		{"single arg after space", "hello world", 5, 11, 6, 11, true},
		{"arg with leading spaces", "  hello", 0, 7, 2, 7, true},
		{"multiple spaces between", "hello    world", 5, 14, 9, 14, true},
		{"no more args", "hello ", 5, 6, 0, 0, false},
		{"empty input", "", 0, 0, 0, 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setLineBuf(tt.content)
			s, e, ok := nextArg(tt.start, tt.end)
			if ok != tt.expOk || (ok && (s != tt.expStart || e != tt.expEnd)) {
				t.Errorf("nextArg(%d, %d) = (%d, %d, %v), expected (%d, %d, %v)", tt.start, tt.end, s, e, ok, tt.expStart, tt.expEnd, tt.expOk)
			}
		})
	}
}

// TestCopyNameFromRange tests the copyNameFromRange helper function
func TestCopyNameFromRange(t *testing.T) {
	tests := []struct {
		name    string
		content string
		start   int
		end     int
		expLen  int
		expOk   bool
	}{
		{"valid name", "hello", 0, 5, 5, true},
		{"short name", "hi", 0, 2, 2, true},
		{"max length name", "abcdefghijklmnop", 0, 16, 16, true},
		{"too long name", "abcdefghijklmnopq", 0, 17, 0, false},
		{"empty name", "", 0, 0, 0, false},
		{"name at offset", "hello world", 6, 11, 5, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setLineBuf(tt.content)
			result, ok := copyNameFromRange(tt.start, tt.end)
			if ok != tt.expOk {
				t.Errorf("copyNameFromRange(%d, %d) ok = %v, expected %v", tt.start, tt.end, ok, tt.expOk)
			}
			if ok && result != tt.expLen {
				t.Errorf("copyNameFromRange(%d, %d) = %d, expected %d", tt.start, tt.end, result, tt.expLen)
			}
		})
	}
}

// TestMinInt tests the minInt helper function
func TestMinInt(t *testing.T) {
	tests := []struct {
		name     string
		a        int
		b        int
		expected int
	}{
		{"a smaller", 5, 10, 5},
		{"b smaller", 10, 5, 5},
		{"equal values", 7, 7, 7},
		{"zero and positive", 0, 5, 0},
		{"negative and positive", -5, 5, -5},
		{"both negative", -5, -10, -10},
		{"large numbers", 1000000, 999999, 999999},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := minInt(tt.a, tt.b)
			if result != tt.expected {
				t.Errorf("minInt(%d, %d) = %d, expected %d", tt.a, tt.b, result, tt.expected)
			}
		})
	}
}

// TestCopyDataFromRange tests the copyDataFromRange helper function
func TestCopyDataFromRange(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		start    int
		end      int
		expected uint32
	}{
		{"single byte", "a", 0, 1, 1},
		{"multiple bytes", "hello", 0, 5, 5},
		{"data at offset", "hello world", 6, 11, 5},
		{"data within line limit", "hello world test data here", 0, 26, 26},
		{"data at max line boundary", "x", 0, 128, 128},
		{"invalid range", "hello", 5, 2, 0},
		{"empty range", "hello", 0, 0, 0},
		{"end equals start", "hello", 2, 2, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setLineBuf(tt.content)
			result := copyDataFromRange(tt.start, tt.end)
			if result != tt.expected {
				t.Errorf("copyDataFromRange(%d, %d) = %d, expected %d", tt.start, tt.end, result, tt.expected)
			}
		})
	}
}

// TestCalculateDistance tests the calculateDistance (Levenshtein distance) function
func TestCalculateDistance(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		start    int
		end      int
		cmd      string
		expected int
	}{
		{"exact match", "help", 0, 4, "help", 0},
		{"one char difference", "herp", 0, 4, "help", 1},
		{"one char deletion", "hel", 0, 3, "help", 1},
		{"one char insertion", "helpp", 0, 5, "help", 1},
		{"complete mismatch", "abc", 0, 3, "xyz", 3},
		{"empty string", "", 0, 0, "help", 4},
		{"one letter match", "h", 0, 1, "help", 3},
		{"case sensitive", "Help", 0, 4, "help", 1},
		{"transposition chars", "ehpl", 0, 4, "help", 3},
		{"similar words", "history", 0, 7, "history", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setLineBuf(tt.content)
			result := calculateDistance(tt.start, tt.end, tt.cmd)
			if result != tt.expected {
				t.Errorf("calculateDistance(%d, %d, %q) = %d, expected %d", tt.start, tt.end, tt.cmd, result, tt.expected)
			}
		})
	}
}

// TestIntegration_ParseHexAndDec tests integration of hex and decimal parsing
func TestIntegration_ParseHexAndDec(t *testing.T) {
	t.Run("hex address followed by decimal length", func(t *testing.T) {
		setLineBuf("0xB8000 160")
		addrStart, addrEnd := firstToken(0, 11)
		addr, addrOk := parseHex64(addrStart, addrEnd)

		if !addrOk || addr != 0xB8000 {
			t.Errorf("address parsing failed: got %x", addr)
		}

		lenStart, lenEnd, lenOk := nextArg(addrEnd, 11)
		if !lenOk {
			t.Errorf("nextArg failed to find length argument")
		}

		length, lengthOk := parseDec(lenStart, lenEnd)
		if !lengthOk || length != 160 {
			t.Errorf("length parsing failed: got %d", length)
		}
	})
}

// TestIntegration_CommandParsing tests integration of command parsing functions
func TestIntegration_CommandParsing(t *testing.T) {
	t.Run("parse 'echo hello world'", func(t *testing.T) {
		setLineBuf("  echo hello world  ")
		start := trimLeft(0, 20)
		end := trimRight(start, 20)

		cmdStart, cmdEnd := firstToken(start, end)
		if !matchLiteral(cmdStart, cmdEnd, "echo") {
			t.Errorf("failed to match 'echo' command")
		}

		msgStart, msgEnd, ok := nextArg(cmdEnd, end)
		if !ok || msgStart != 7 || msgEnd != 12 {
			t.Errorf("failed to parse message argument: got (%d, %d), expected (7, 12)", msgStart, msgEnd)
		}
	})
}

func TestExecuteAgentCommand(t *testing.T) {
	fs.Init()
	SetTickProvider(func() uint64 { return 123 })
	runtime := agent.NewDeterministicAgent(NewAgentExecutor())
	SetAgentRuntime(&runtime)
	t.Cleanup(func() {
		SetAgentRuntime(nil)
		SetTickProvider(nil)
	})
	historyBuf = [32][maxLine]byte{}
	historyLen = [32]int{}
	historyHead = 0
	historyCount = 0

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "show history",
			input: "agent show history",
			want:  "1 agent show history\nagent: history listed\n",
		},
		{
			name:  "missing command",
			input: "agent",
			want:  "Usage: agent <show|read|stat|delete|mode|ask|transport|context|help> [arg]\n",
		},
		{
			name:  "missing show argument",
			input: "agent show",
			want:  "Usage: agent show <files|history|version|ticks|memorymap>\n",
		},
		{
			name:  "show version",
			input: "agent show version",
			want:  "DavOS 0.6.0 (64bit)\nagent: version shown\n",
		},
		{
			name:  "show ticks",
			input: "agent show ticks",
			want:  "123\nagent: ticks shown\n",
		},
		{
			name:  "show memory map",
			input: "agent show memorymap",
			want:  "agent: memory map shown\n",
		},
		{
			name:  "missing read argument",
			input: "agent read",
			want:  "Usage: agent read <name>\n",
		},
		{
			name:  "read notes",
			input: "agent read notes",
			want:  "agent: file not found\n",
		},
		{
			name:  "missing delete argument",
			input: "agent delete",
			want:  "Usage: agent delete <name>\n",
		},
		{
			name:  "delete notes",
			input: "agent delete notes",
			want:  "Agent understood: delete file \"notes\"\nThis action may remove data.\nConfirm? type: yes (or 'no' to cancel)\n",
		},
		{
			name:  "missing stat argument",
			input: "agent stat",
			want:  "Usage: agent stat <name>\n",
		},
		{
			name:  "stat notes",
			input: "agent stat notes",
			want:  "agent: file not found\n",
		},
		{
			name:  "mode",
			input: "agent mode",
			want:  "Current planner: deterministic\n",
		},
		{
			name:  "switch deterministic mode",
			input: "agent mode deterministic",
			want:  "Planner switched to: deterministic\n",
		},
		{
			name:  "reject unavailable llm mode",
			input: "agent mode llm",
			want:  "agent: llm bridge unavailable (try: agent show files)\n",
		},
		{
			name:  "failed switch keeps deterministic mode",
			input: "agent mode",
			want:  "Current planner: deterministic\n",
		},
		{
			name:  "transport unavailable",
			input: "agent transport ping",
			want:  "agent: transport unavailable\n",
		},
		{
			name:  "transport rejects extra arguments",
			input: "agent transport ping extra",
			want:  "Usage: agent transport ping\n",
		},
		{
			name:  "help",
			input: "agent help",
			want:  "Agent commands:\n  agent show files    - Show files managed by the agent\n  agent show history  - Show command history stored by the agent\n  agent show version  - Show OS version through the agent\n  agent show ticks    - Show PIT ticks through the agent\n  agent show memorymap - Show memory map through the agent\n  agent read <name>   - Read a file through the agent\n  agent stat <name>   - Show file metadata through the agent\n  agent delete <name> - Delete a file after confirmation\n  agent mode [mode]   - Show or switch agent mode\n  agent ask <request> - Plan a request through the host bridge\n  agent llm status   - Show bridge availability and provider\n  agent llm fallback <on|off> - Set deterministic fallback\n  agent transport ping - Probe the guest-host transport\n  agent context       - Show current agent context\n  agent help          - Show agent commands\n",
		},
	}

	terminal.Init()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			serial.ResetForTesting()
			terminal.ResetOutputForTesting()
			agentContext = agent.Context{}
			setLineBuf(tt.input)

			execute()

			if got := terminal.OutputForTesting(); got != tt.want {
				t.Fatalf("execute(%q) output = %q, expected %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestExecuteAgentTransportRoundTripAndRecovery(t *testing.T) {
	var payload [serial.MaxPayload]byte
	payload[0] = 'p'
	payload[1] = 'o'
	payload[2] = 'n'
	payload[3] = 'g'
	var response [serial.MaxFrameSize]byte
	responseLen, result := serial.Encode(serial.FrameResponse, &payload, 4, &response)
	if result != serial.ResultOK {
		t.Fatalf("Encode() result = %d", result)
	}

	serial.ConfigureResponseForTesting(&response, responseLen)
	t.Cleanup(serial.ResetForTesting)
	terminal.Init()
	terminal.ResetOutputForTesting()
	setLineBuf("agent transport ping")
	execute()
	if got := terminal.OutputForTesting(); got != "Agent transport: connected\n" {
		t.Fatalf("successful transport output = %q", got)
	}

	response[responseLen-1] ^= 0xFF
	serial.ConfigureResponseForTesting(&response, responseLen)
	terminal.ResetOutputForTesting()
	setLineBuf("agent transport ping")
	execute()
	if got := terminal.OutputForTesting(); got != "agent: transport malformed response\n" {
		t.Fatalf("malformed transport output = %q", got)
	}

	terminal.ResetOutputForTesting()
	setLineBuf("version")
	execute()
	if got := terminal.OutputForTesting(); got != "DavOS 0.6.0 (64bit)\n" {
		t.Fatalf("shell output after transport failure = %q", got)
	}
}

func TestExecuteAgentBridgeHandshakeAndPlan(t *testing.T) {
	fs.Init()
	ConfigureAgentRuntime()
	previousID := bridgeExchangeID
	bridgeExchangeID = 40
	t.Cleanup(func() {
		bridgeExchangeID = previousID
		SetAgentRuntime(nil)
		serial.ResetForTesting()
	})
	terminal.Init()

	configureBridgeResponse(t, `{"exchangeId":41,"health":"ok","provider":"fake"}`)
	terminal.ResetOutputForTesting()
	setLineBuf("agent mode llm")
	execute()
	if got := terminal.OutputForTesting(); got != "Planner switched to: llm\n" {
		t.Fatalf("LLM handshake output = %q", got)
	}

	configureBridgeResponse(t, `{"action":"list_files","args":[],"exchangeId":42,"explanation":"Matched request.","intent":"list_files","risk":"safe"}`)
	terminal.ResetOutputForTesting()
	setLineBuf("agent ask show me the files")
	execute()
	if got := terminal.OutputForTesting(); got != "agent: no files\n" {
		t.Fatalf("LLM plan output = %q", got)
	}
	if agentContext.RequestCount != 2 || agentContext.LastIntent != agent.IntentListFiles || agentContext.LastAction != agent.ActionListFiles || agentContext.PlannerMode != agent.PlannerModeLLM {
		t.Fatalf("unexpected LLM context: %+v", agentContext)
	}
}

func TestExecuteAgentLLMStatus(t *testing.T) {
	previousID := bridgeExchangeID
	bridgeExchangeID = 41
	t.Cleanup(func() {
		bridgeExchangeID = previousID
		serial.ResetForTesting()
	})
	terminal.Init()
	const stale = `{"action":"list_files","args":[],"exchangeId":41,"intent":"list_files","risk":"safe"}`
	configureBridgeResponse(t, stale, `{"exchangeId":42,"health":"ok","provider":"fake"}`)
	terminal.ResetOutputForTesting()
	setLineBuf("agent llm status")
	execute()
	if got := terminal.OutputForTesting(); got != "LLM bridge: available\nProvider: fake\n" {
		t.Fatalf("bridge status = %q", got)
	}
	configureBridgeResponse(t, `{"exchangeId":43,"health":"ok","provider":"untrusted"}`)
	terminal.ResetOutputForTesting()
	execute()
	if got := terminal.OutputForTesting(); got != "LLM bridge: unavailable\n" {
		t.Fatalf("unknown provider status = %q", got)
	}
}

func TestExecuteAgentBridgeFallbackIsExplicit(t *testing.T) {
	fs.Init()
	ConfigureAgentRuntime()
	previousID := bridgeExchangeID
	bridgeExchangeID = 40
	t.Cleanup(func() {
		bridgeExchangeID = previousID
		SetAgentRuntime(nil)
		serial.ResetForTesting()
	})
	terminal.Init()
	for _, test := range []struct {
		command string
		reply   string
		want    string
	}{
		{"agent mode llm", `{"exchangeId":41,"health":"ok","provider":"fake"}`, "Planner switched to: llm\n"},
		{"agent ask show me the files", `{"error":{"code":"provider_timeout","message":"timed out"},"exchangeId":42}`, "agent: bridge timeout\n"},
		{"agent llm fallback on", "", "Deterministic fallback: on\n"},
		{"agent ask show me the files", `{"error":{"code":"provider_unavailable","message":"connection lost"},"exchangeId":43}`, "Agent trace: deterministic fallback\nagent: no files\n"},
		{"agent ask show me the files", `{"action":true}`, "agent: malformed bridge response\n"},
		{"agent ask read abcdefghijklmnopQ", `{"error":{"code":"provider_unavailable","message":"connection lost"},"exchangeId":45}`, "agent: action target is invalid\n"},
		{"agent mode", "", "Current planner: llm\n"},
		{"agent llm fallback off", "", "Deterministic fallback: off\n"},
		{"agent ask show me the files", `{"error":{"code":"provider_timeout","message":"timed out"},"exchangeId":46}`, "agent: bridge timeout\n"},
	} {
		if test.reply != "" {
			configureBridgeResponse(t, test.reply)
		}
		terminal.ResetOutputForTesting()
		setLineBuf(test.command)
		execute()
		if got := terminal.OutputForTesting(); got != test.want {
			t.Fatalf("%s with %q returned %q, want %q", test.command, test.reply, got, test.want)
		}
	}
}

func TestSerialBridgePlanReportsIncompleteFrameAsTimeout(t *testing.T) {
	previousID, previousTicks := bridgeExchangeID, getTicks
	bridgeExchangeID = 41
	t.Cleanup(func() {
		bridgeExchangeID = previousID
		SetTickProvider(previousTicks)
		serial.ResetForTesting()
	})
	var ticks uint64
	SetTickProvider(func() uint64 {
		ticks++
		return ticks
	})

	const payload = `{"action":"list_files","args":[],"exchangeId":42,"intent":"list_files","risk":"safe"}`
	var raw [serial.MaxPayload]byte
	copy(raw[:], payload)
	var frame [serial.MaxFrameSize]byte
	length, result := serial.Encode(serial.FrameResponse, &raw, len(payload), &frame)
	if result != serial.ResultOK {
		t.Fatalf("encoding bridge response: %v", result)
	}
	serial.ConfigureResponseForTesting(&frame, length-1)
	if got := serialBridgePlan(agent.BridgeRequest{}); got.OK || got.Reason != agent.MessageBridgeTimeout {
		t.Fatalf("incomplete response: %+v", got)
	}
}

func TestSerialBridgePlanRejectsStaleResponse(t *testing.T) {
	previousID := bridgeExchangeID
	bridgeExchangeID = 41
	t.Cleanup(func() {
		bridgeExchangeID = previousID
		serial.ResetForTesting()
	})
	payload := `{"action":"list_files","args":[],"exchangeId":42,"intent":"list_files","risk":"safe"}`
	configureBridgeResponse(t, payload)
	if result := serialBridgePlan(agent.BridgeRequest{}); !result.OK {
		t.Fatalf("matching response failed: %+v", result)
	}
	configureBridgeResponse(t, payload)
	if result := serialBridgePlan(agent.BridgeRequest{}); result.OK || result.Reason != agent.MessageBridgeTimeout {
		t.Fatalf("stale response result: %+v", result)
	}
	if bridgeExchangeID != 43 {
		t.Fatalf("exchange ID = %d, want 43", bridgeExchangeID)
	}
	bridgeExchangeID = ^uint64(0)
	if result := serialBridgePlan(agent.BridgeRequest{}); result.OK || bridgeExchangeID != ^uint64(0) {
		t.Fatalf("exhausted exchange ID was reused: %+v", result)
	}
}

func TestSerialBridgePlanContinuesAfterStaleReplies(t *testing.T) {
	previousID := bridgeExchangeID
	t.Cleanup(func() {
		bridgeExchangeID = previousID
		serial.ResetForTesting()
	})
	const stalePlan = `{"action":"read_file","args":["line\nbreak"],"exchangeId":41,"intent":"read_file","risk":"safe"}`
	const staleError = `{"error":{"code":"provider_error","message":"old failure"},"exchangeId":41}`
	const plan = `{"action":"read_file","args":["notes"],"exchangeId":42,"intent":"read_file","risk":"safe"}`
	for _, tc := range []struct {
		name  string
		reply string
		want  agent.MessageKind
	}{
		{"matching plan", plan, agent.MessageNone},
		{"matching error", `{"error":{"code":"provider_error","message":"failed"},"exchangeId":42}`, agent.MessageLLMBridgeFailed},
		{"legacy error", `{"error":{"code":"provider_error","message":"failed"}}`, agent.MessageLLMBridgeFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bridgeExchangeID = 41
			configureBridgeResponse(t, staleError, stalePlan, tc.reply)
			result := serialBridgePlan(agent.BridgeRequest{})
			if tc.want == agent.MessageNone {
				if !result.OK || result.Response.Action != agent.ActionReadFile {
					t.Fatalf("matching plan after stale replies: %+v", result)
				}
			} else if result.OK || result.Reason != tc.want {
				t.Fatalf("error after stale replies: %+v", result)
			}
		})
	}
}

func configureBridgeResponse(t *testing.T, payloads ...string) {
	t.Helper()
	var stream [serial.MaxFrameSize]byte
	offset := 0
	for _, responsePayload := range payloads {
		var payload [serial.MaxPayload]byte
		copy(payload[:], responsePayload)
		var response [serial.MaxFrameSize]byte
		responseLen, result := serial.Encode(serial.FrameResponse, &payload, len(responsePayload), &response)
		if result != serial.ResultOK {
			t.Fatalf("serial.Encode() result = %d", result)
		}
		if copy(stream[offset:], response[:responseLen]) != responseLen {
			t.Fatal("response stream exceeded the test buffer")
		}
		offset += responseLen
	}
	serial.ConfigureResponseForTesting(&stream, offset)
}

func TestExecuteAgentSwitchesConfiguredPlannerModes(t *testing.T) {
	runtime := agent.NewDeterministicAgent(NewAgentExecutor())
	runtime.ConfigureLLMPlanner(agent.LLMPlanner{Bridge: shellBridge{}})
	SetAgentRuntime(&runtime)
	t.Cleanup(func() {
		SetAgentRuntime(nil)
	})
	terminal.Init()

	tests := []struct {
		input string
		want  string
	}{
		{input: "agent mode llm", want: "Planner switched to: llm\n"},
		{input: "agent mode", want: "Current planner: llm\n"},
		{input: "agent mode other", want: "agent: unsupported mode\n"},
		{input: "agent mode", want: "Current planner: llm\n"},
		{input: "agent mode deterministic", want: "Planner switched to: deterministic\n"},
		{input: "agent mode", want: "Current planner: deterministic\n"},
	}

	for _, tt := range tests {
		terminal.ResetOutputForTesting()
		setLineBuf(tt.input)
		execute()
		if got := terminal.OutputForTesting(); got != tt.want {
			t.Fatalf("execute(%q) output = %q, expected %q", tt.input, got, tt.want)
		}
	}
}

type shellBridge struct{}

func (shellBridge) Available() bool { return true }

func (shellBridge) Plan(agent.BridgeRequest) agent.BridgeResult {
	return agent.BridgeResult{OK: false, Reason: agent.MessageLLMBridgeFailed}
}

func TestBridgeRequestEncodingIncludesInputContextAndAllowlist(t *testing.T) {
	var input [agent.MaxContextInput]byte
	copy(input[:], `show "notes"`)
	context := agent.Context{
		LastIntent:        agent.IntentReadFile,
		LastAction:        agent.ActionReadFile,
		LastResultSummary: agent.MessageFileRead,
		RequestCount:      3,
	}
	request := agent.NewBridgeRequest(&input, len(`show "notes"`), &context)
	var output [serial.MaxPayload]byte

	length, ok := encodeBridgeRequest(request, 42, &output)

	if !ok {
		t.Fatalf("encodeBridgeRequest() failed")
	}
	got := string(output[:length])
	want := `{"exchangeId":42,"input":"show \"notes\"","context":{"lastIntent":"read_file","lastAction":"read_file","lastSummary":"file_read","requestCount":3},"allowedActions":["list_files","read_file","stat_file","delete_file","show_history","show_version","show_ticks","show_memory_map"]}`
	if got != want {
		t.Fatalf("encoded request = %q, expected %q", got, want)
	}
}

func TestBridgeResponseDecodingIsFailClosed(t *testing.T) {
	tests := []struct {
		name    string
		payload string
		status  bridgeResponseStatus
		action  agent.ActionKind
		target  string
	}{
		{
			name:    "valid target action",
			payload: `{"action":"read_file","args":["notes"],"exchangeId":42,"explanation":"Read notes.","intent":"read_file","risk":"safe"}`,
			status:  bridgeResponsePlan,
			action:  agent.ActionReadFile,
			target:  "notes",
		},
		{
			name:    "valid targetless action",
			payload: `{"action":"list_files","args":[],"exchangeId":42,"intent":"list_files","risk":"safe"}`,
			status:  bridgeResponsePlan,
			action:  agent.ActionListFiles,
		},
		{
			name:    "valid escaped unicode target",
			payload: `{"action":"read_file","args":["\ud83d\udd25"],"exchangeId":42,"intent":"read_file","risk":"safe"}`,
			status:  bridgeResponsePlan,
			action:  agent.ActionReadFile,
			target:  "🔥",
		},
		{name: "mismatched ID", status: bridgeResponseStale, payload: `{"action":"list_files","args":[],"exchangeId":41,"intent":"list_files","risk":"safe"}`},
		{name: "string ID", payload: `{"action":"list_files","args":[],"exchangeId":"42","intent":"list_files","risk":"safe"}`},
		{name: "negative ID", payload: `{"action":"list_files","args":[],"exchangeId":-42,"intent":"list_files","risk":"safe"}`},
		{name: "overflow ID", payload: `{"action":"list_files","args":[],"exchangeId":18446744073709551616,"intent":"list_files","risk":"safe"}`},
		{name: "leading zero ID", payload: `{"action":"list_files","args":[],"exchangeId":042,"intent":"list_files","risk":"safe"}`},
		{name: "fractional ID", payload: `{"action":"list_files","args":[],"exchangeId":42.0,"intent":"list_files","risk":"safe"}`},
		{name: "duplicate ID", payload: `{"action":"list_files","args":[],"exchangeId":42,"exchangeId":42,"intent":"list_files","risk":"safe"}`},
		{name: "missing ID", payload: `{"action":"list_files","args":[],"intent":"list_files","risk":"safe"}`},
		{name: "structured bridge error", status: bridgeResponseError, payload: `{"error":{"code":"planner_error","message":"invalid"}}`},
		{name: "invalid unicode target", payload: `{"action":"read_file","args":["\ud800"],"exchangeId":42,"intent":"read_file","risk":"safe"}`},
		{name: "extra argument", payload: `{"action":"read_file","args":["notes","other"],"exchangeId":42,"intent":"read_file","risk":"safe"}`},
		{name: "unknown action", payload: `{"action":"shell","args":[],"exchangeId":42,"intent":"shell","risk":"safe"}`},
		{name: "no matching action", status: bridgeResponseNoMatch, payload: `{"action":"unknown","args":[],"exchangeId":42,"intent":"unknown","risk":"safe"}`},
		{name: "stale no match", status: bridgeResponseStale, payload: `{"action":"unknown","args":[],"exchangeId":41,"intent":"unknown","risk":"safe"}`},
		{name: "no match with target", payload: `{"action":"unknown","args":["notes"],"exchangeId":42,"intent":"unknown","risk":"safe"}`},
		{name: "no match with known intent", payload: `{"action":"unknown","args":[],"exchangeId":42,"intent":"list_files","risk":"safe"}`},
		{name: "no match with unsafe risk", payload: `{"action":"unknown","args":[],"exchangeId":42,"intent":"unknown","risk":"risky"}`},
		{name: "extra field", payload: `{"action":"list_files","args":[],"exchangeId":42,"intent":"list_files","risk":"safe","command":"ls"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var payload [serial.MaxPayload]byte
			copy(payload[:], tt.payload)
			response, status := decodeBridgeResponse(&payload, len(tt.payload), 42)
			if status != tt.status {
				t.Fatalf("decodeBridgeResponse() status = %v, expected %v", status, tt.status)
			}
			if status != bridgeResponsePlan {
				return
			}
			if response.Action != tt.action {
				t.Fatalf("action = %v, expected %v", response.Action, tt.action)
			}
			if got := string(response.Target[:response.TargetLen]); got != tt.target {
				t.Fatalf("target = %q, expected %q", got, tt.target)
			}
		})
	}
}

// TestExecuteHelpListsImplementedCommands covers issue #238: help groups
// every implemented command by user intent, keeps each command's syntax,
// points at a runnable example and the agent, and fits the 80-column console.
func TestExecuteHelpListsImplementedCommands(t *testing.T) {
	terminal.Init()
	terminal.ResetOutputForTesting()
	setLineBuf("help")

	execute()

	got := terminal.OutputForTesting()

	groups := []string{
		"Work with temporary files (RAM, lost on reboot):",
		"Save files across reboots (FAT16 disk):",
		"Use the shell and check system status:",
		"Inspect memory and disk:",
	}
	for _, group := range groups {
		if !strings.Contains(got, group+"\n") {
			t.Errorf("help output missing group %q", group)
		}
	}

	commands := []string{
		"help", "history", "clear", "echo", "ticks", "uptime",
		"mem", "mmap", "mmapmax", "pfa", "alloc", "free",
		"ls", "write", "cat", "rm", "stat", "disk",
		"fatinit", "fatformat", "fatinfo", "fatls", "fatcreate", "fatread",
		"layout", "version", "run", "agent",
	}
	for _, cmd := range commands {
		// Commands appear either at the start of an indented line or
		// after " / " when two related commands share one line.
		if !strings.Contains(got, "  "+cmd) && !strings.Contains(got, " / "+cmd) {
			t.Errorf("help output missing command %q", cmd)
		}
	}

	for _, pointer := range []string{"run hello", "agent help"} {
		if !strings.Contains(got, pointer) {
			t.Errorf("help output missing pointer %q", pointer)
		}
	}

	lines := strings.Split(got, "\n")
	for _, line := range lines {
		if len(line) > 80 {
			t.Errorf("help line wider than 80 columns (%d): %q", len(line), line)
		}
	}
	// The VGA console shows 25 rows; leave room for the echoed command
	// and the next prompt so the first group does not scroll away.
	// Count physical rows: the console wraps after column 80 and the
	// trailing newline then advances one more row, so an 80-column
	// line uses two rows, not one.
	rows := 0
	for _, line := range lines[:len(lines)-1] {
		rows += len(line)/80 + 1
	}
	if rows > 22 {
		t.Errorf("help output uses %d console rows, must fit the 25-row console with prompt", rows)
	}
}

func TestExecuteAgentShowFilesUsesDefaultRuntime(t *testing.T) {
	fs.Init()
	runtime := agent.NewDeterministicAgent(NewAgentExecutor())
	SetAgentRuntime(&runtime)
	t.Cleanup(func() {
		SetAgentRuntime(nil)
	})

	terminal.Init()
	terminal.ResetOutputForTesting()
	setLineBuf("agent show files")

	execute()

	if got := terminal.OutputForTesting(); got != "agent: no files\n" {
		t.Fatalf("execute(%q) output = %q, expected %q", "agent show files", got, "agent: no files\n")
	}
}

func TestExecuteAgentContextShowsSessionState(t *testing.T) {
	fs.Init()
	runtime := agent.NewDeterministicAgent(NewAgentExecutor())
	SetAgentRuntime(&runtime)
	t.Cleanup(func() {
		SetAgentRuntime(nil)
	})

	terminal.Init()
	terminal.ResetOutputForTesting()
	setLineBuf("agent show files")
	execute()

	terminal.ResetOutputForTesting()
	setLineBuf("agent context")
	execute()

	want := "Agent context:\n" +
		"  current task: none\n" +
		"  last input: agent show files\n" +
		"  last intent: list_files\n" +
		"  last action: list_files\n" +
		"  last result: agent: no files\n" +
		"  request count: 1\n" +
		"  planner mode: deterministic\n"
	if got := terminal.OutputForTesting(); got != want {
		t.Fatalf("agent context output = %q, expected %q", got, want)
	}
}

func TestExecuteAgentShowFilesRunsConfiguredRuntime(t *testing.T) {
	calls := 0
	runtime := agent.NewDeterministicAgent(
		agent.AllowedActionExecutor{
			ListFiles: func(action agent.Action, context *agent.Context) agent.ActionResult {
				calls++
				if action.Kind != agent.ActionListFiles {
					t.Fatalf("unexpected action kind: %v", action.Kind)
				}
				return agent.ActionResult{OK: true, Message: agent.MessageFilesListed}
			},
		},
	)
	SetAgentRuntime(&runtime)
	t.Cleanup(func() {
		SetAgentRuntime(nil)
	})

	terminal.Init()
	terminal.ResetOutputForTesting()
	setLineBuf("agent show files")

	execute()

	if calls != 1 {
		t.Fatalf("expected list files action to run once, got %d", calls)
	}
	if got := terminal.OutputForTesting(); got != "agent: files listed\n" {
		t.Fatalf("execute(%q) output = %q, expected %q", "agent show files", got, "agent: files listed\n")
	}
}

func TestExecuteAgentDeleteConfirmationRunsConfiguredRuntime(t *testing.T) {
	calls := 0
	runtime := agent.NewDeterministicAgent(
		agent.AllowedActionExecutor{
			DeleteFile: func(action agent.Action, context *agent.Context) agent.ActionResult {
				calls++
				if action.Kind != agent.ActionDeleteFile {
					t.Fatalf("unexpected action kind: %v", action.Kind)
				}
				if action.Risk != agent.RiskRisky {
					t.Fatalf("expected confirmed delete to remain risky, got %v", action.Risk)
				}
				return agent.ActionResult{OK: true, Message: agent.MessageOK}
			},
		},
	)
	SetAgentRuntime(&runtime)
	t.Cleanup(func() {
		SetAgentRuntime(nil)
	})

	terminal.Init()
	terminal.ResetOutputForTesting()
	setLineBuf("agent delete notes")

	execute()

	if calls != 0 {
		t.Fatalf("delete action ran before confirmation")
	}

	terminal.ResetOutputForTesting()
	setLineBuf("yes")
	execute()

	if calls != 1 {
		t.Fatalf("expected delete action to run once, got %d", calls)
	}
	if got := terminal.OutputForTesting(); got != "ok\n" {
		t.Fatalf("confirmation output = %q, expected %q", got, "ok\n")
	}
}

func TestExecuteAgentDeleteCancellationKeepsShellUsable(t *testing.T) {
	deleteCalls := 0
	listCalls := 0
	runtime := agent.NewDeterministicAgent(agent.AllowedActionExecutor{
		DeleteFile: func(action agent.Action, context *agent.Context) agent.ActionResult {
			deleteCalls++
			return agent.ActionResult{OK: true, Message: agent.MessageOK}
		},
		ListFiles: func(action agent.Action, context *agent.Context) agent.ActionResult {
			listCalls++
			return agent.ActionResult{OK: true, Message: agent.MessageFilesListed}
		},
	})
	SetAgentRuntime(&runtime)
	t.Cleanup(func() {
		SetAgentRuntime(nil)
	})

	terminal.Init()
	terminal.ResetOutputForTesting()
	setLineBuf("agent delete notes")
	execute()

	terminal.ResetOutputForTesting()
	setLineBuf("no")
	execute()
	if got := terminal.OutputForTesting(); got != "agent: action cancelled\n" || deleteCalls != 0 {
		t.Fatalf("cancellation output = %q, delete calls = %d", got, deleteCalls)
	}

	terminal.ResetOutputForTesting()
	setLineBuf("agent show files")
	execute()
	if got := terminal.OutputForTesting(); got != "agent: files listed\n" || listCalls != 1 {
		t.Fatalf("shell did not resume after cancellation: output=%q calls=%d", got, listCalls)
	}
}

// TestEdgeCases tests edge cases and boundary conditions
func TestEdgeCases(t *testing.T) {
	t.Run("trimLeft and trimRight with only spaces", func(t *testing.T) {
		setLineBuf("     ")
		start := trimLeft(0, 5)
		end := trimRight(start, 5)
		if start != 5 || end != 5 {
			t.Errorf("expected both to be 5, got start=%d, end=%d", start, end)
		}
	})

	t.Run("parseHex64 with all F's", func(t *testing.T) {
		setLineBuf("0xffffffffffffffff")
		val, ok := parseHex64(0, 18)
		if !ok || val != 0xffffffffffffffff {
			t.Errorf("parseHex64 failed for all F's")
		}
	})

	t.Run("parseDec overflow behavior", func(t *testing.T) {
		setLineBuf("999999999999999999")
		_, ok := parseDec(0, 18)
		// Should parse successfully but may overflow - just verify it doesn't crash
		if !ok {
			t.Errorf("parseDec should handle large numbers")
		}
	})
}

func TestExecuteAgentCommandSuccessPaths(t *testing.T) {
	fs.Init()
	fs.SetupMockPFA()
	SetTickProvider(func() uint64 { return 123 })
	runtime := agent.NewDeterministicAgent(NewAgentExecutor())
	SetAgentRuntime(&runtime)
	t.Cleanup(func() {
		SetAgentRuntime(nil)
		SetTickProvider(nil)
	})
	historyBuf = [32][maxLine]byte{}
	historyLen = [32]int{}
	historyHead = 0
	historyCount = 0

	// 1. Write the file test.txt using fs.Write
	fileName := "test.txt"
	name := [16]byte{}
	copy(name[:], fileName)
	fileContent := "hello from the agent executor test!"
	data := []byte(fileContent)
	if !fs.Write(&name, len(fileName), &data[0], uint32(len(data))) {
		t.Fatalf("failed to write test file")
	}

	// 2. Test reading the file
	t.Run("read test.txt success", func(t *testing.T) {
		terminal.Init()
		terminal.ResetOutputForTesting()
		setLineBuf("agent read test.txt")

		execute()

		want := fileContent + "\nagent: file read\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("execute(%q) output = %q, expected %q", "agent read test.txt", got, want)
		}
	})

	// 3. Test stat file
	t.Run("stat test.txt success", func(t *testing.T) {
		terminal.Init()
		terminal.ResetOutputForTesting()
		setLineBuf("agent stat test.txt")

		execute()

		// The stat output lists: page=0x<something> size=<len>
		// Let's verify it contains size=35
		got := terminal.OutputForTesting()
		wantSuffix := "size=35\nagent: file stat\n"
		if !strings.HasSuffix(got, wantSuffix) || !strings.HasPrefix(got, "page=0x") {
			t.Fatalf("execute(%q) output = %q, expected size=35 and agent: file stat", "agent stat test.txt", got)
		}
	})

	// 4. Test delete without confirmation (should prompt)
	t.Run("delete test.txt requires confirmation", func(t *testing.T) {
		terminal.Init()
		terminal.ResetOutputForTesting()
		setLineBuf("agent delete test.txt")

		execute()

		want := "Agent understood: delete file \"test.txt\"\nThis action may remove data.\nConfirm? type: yes (or 'no' to cancel)\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("execute(%q) output = %q, expected %q", "agent delete test.txt", got, want)
		}
	})

	// 5. Confirm the pending delete
	t.Run("delete test.txt with confirmation succeeds", func(t *testing.T) {
		terminal.Init()
		terminal.ResetOutputForTesting()
		setLineBuf("yes")

		execute()

		want := "ok\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("execute(%q) output = %q, expected %q", "yes", got, want)
		}

		// Verify file is actually deleted in fs
		_, _, ok := fs.Lookup(&name, len(fileName))
		if ok {
			t.Fatalf("expected file test.txt to be deleted from fs")
		}
	})

	// 6. Test reading deleted file
	t.Run("read deleted test.txt fails", func(t *testing.T) {
		terminal.Init()
		terminal.ResetOutputForTesting()
		setLineBuf("agent read test.txt")

		execute()

		want := "agent: file not found\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("execute(%q) output = %q, expected %q", "agent read test.txt after delete", got, want)
		}
	})
}

func TestStandardizedUsageMessages(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"mem missing args", "mem", "Usage: mem <hex_addr> [len]\n"},
		{"free missing args", "free", "Usage: free <hex_addr>\n"},
		{"write missing args", "write", "Usage: write <name> <text...>\n"},
		{"cat missing args", "cat", "Usage: cat <name>\n"},
		{"rm missing args", "rm", "Usage: rm <name>\n"},
		{"stat missing args", "stat", "Usage: stat <name>\n"},
		{"disk missing args", "disk", "Usage: disk <read|write> <lba> [text]\n"},
		{"disk invalid subcommand", "disk foo", "Usage: disk <read|write> <lba> [text]\n"},
		{"fatcreate missing args", "fatcreate", "Usage: fatcreate <filename> <content>\n"},
		{"fatread missing args", "fatread", "Usage: fatread <filename>\n"},
		{"layout invalid arg", "layout fr", "Usage: layout [us|it]\n"},
		{"run missing args", "run", "Usage: run <program> (Try: run hello)\n"},
		{"agent missing args", "agent", "Usage: agent <show|read|stat|delete|mode|ask|transport|context|help> [arg]\n"},
		{"agent show missing args", "agent show", "Usage: agent show <files|history|version|ticks|memorymap>\n"},
		{"agent show invalid arg", "agent show invalid", "Usage: agent show <files|history|version|ticks|memorymap>\n"},
		{"agent read missing args", "agent read", "Usage: agent read <name>\n"},
		{"agent delete missing args", "agent delete", "Usage: agent delete <name>\n"},
		{"agent stat missing args", "agent stat", "Usage: agent stat <name>\n"},
		{"agent transport missing args", "agent transport", "Usage: agent transport ping\n"},
		{"agent transport invalid subcmd", "agent transport pong", "Usage: agent transport ping\n"},
	}

	terminal.Init()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			terminal.ResetOutputForTesting()
			setLineBuf(tt.input)
			execute()
			if got := terminal.OutputForTesting(); got != tt.want {
				t.Fatalf("execute(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestFatOperationsErrorCodes(t *testing.T) {
	terminal.Init()

	t.Run("fatcreate success", func(t *testing.T) {
		fat16.ResetForTesting()
		fat16.SetMockCreateFileErr(fat16.StatusOK)
		terminal.ResetOutputForTesting()
		setLineBuf("fatcreate file1 hello")
		execute()
		if got := terminal.OutputForTesting(); got != "File created\n" {
			t.Fatalf("execute got %q, want %q", got, "File created\n")
		}
	})

	t.Run("fatcreate not initialized", func(t *testing.T) {
		fat16.ResetForTesting()
		fat16.SetInitializedForTesting(false)
		terminal.ResetOutputForTesting()
		setLineBuf("fatcreate file1 hello")
		execute()
		if got := terminal.OutputForTesting(); got != "FAT16: Not initialized\n" {
			t.Fatalf("execute got %q, want %q", got, "FAT16: Not initialized\n")
		}
	})

	t.Run("fatcreate file already exists", func(t *testing.T) {
		fat16.ResetForTesting()
		fat16.SetMockCreateFileErr(fat16.ErrFileExists)
		terminal.ResetOutputForTesting()
		setLineBuf("fatcreate file1 hello")
		execute()
		if got := terminal.OutputForTesting(); got != "FAT16: File already exists\n" {
			t.Fatalf("execute got %q, want %q", got, "FAT16: File already exists\n")
		}
	})

	t.Run("fatcreate no free clusters", func(t *testing.T) {
		fat16.ResetForTesting()
		fat16.SetMockCreateFileErr(fat16.ErrNoFreeClusters)
		terminal.ResetOutputForTesting()
		setLineBuf("fatcreate file1 hello")
		execute()
		if got := terminal.OutputForTesting(); got != "FAT16: No free clusters\n" {
			t.Fatalf("execute got %q, want %q", got, "FAT16: No free clusters\n")
		}
	})

	t.Run("fatcreate root directory full", func(t *testing.T) {
		fat16.ResetForTesting()
		fat16.SetMockCreateFileErr(fat16.ErrDirectoryFull)
		terminal.ResetOutputForTesting()
		setLineBuf("fatcreate file1 hello")
		execute()
		if got := terminal.OutputForTesting(); got != "FAT16: Root directory full\n" {
			t.Fatalf("execute got %q, want %q", got, "FAT16: Root directory full\n")
		}
	})

	t.Run("fatcreate disk io failure", func(t *testing.T) {
		fat16.ResetForTesting()
		fat16.SetMockCreateFileErr(fat16.ErrDiskIO)
		terminal.ResetOutputForTesting()
		setLineBuf("fatcreate file1 hello")
		execute()
		if got := terminal.OutputForTesting(); got != "FAT16: Disk I/O error\n" {
			t.Fatalf("execute got %q, want %q", got, "FAT16: Disk I/O error\n")
		}
	})

	t.Run("fatcreate generic failure", func(t *testing.T) {
		fat16.ResetForTesting()
		fat16.SetMockCreateFileErr(99)
		terminal.ResetOutputForTesting()
		setLineBuf("fatcreate file1 hello")
		execute()
		if got := terminal.OutputForTesting(); got != "Failed to create file\n" {
			t.Fatalf("execute got %q, want %q", got, "Failed to create file\n")
		}
	})

	t.Run("fatread not found", func(t *testing.T) {
		fat16.ResetForTesting()
		fat16.SetMockReadFile(0, fat16.ErrFileNotFound)
		terminal.ResetOutputForTesting()
		setLineBuf("fatread notfound")
		execute()
		if got := terminal.OutputForTesting(); got != "File not found\n" {
			t.Fatalf("execute got %q, want %q", got, "File not found\n")
		}
	})

	t.Run("fatread disk io failure", func(t *testing.T) {
		fat16.ResetForTesting()
		fat16.SetMockReadFile(0, fat16.ErrDiskIO)
		terminal.ResetOutputForTesting()
		setLineBuf("fatread somefile")
		execute()
		if got := terminal.OutputForTesting(); got != "FAT16: Disk I/O error\n" {
			t.Fatalf("execute got %q, want %q", got, "FAT16: Disk I/O error\n")
		}
	})

	t.Run("fatread not initialized", func(t *testing.T) {
		fat16.ResetForTesting()
		fat16.SetInitializedForTesting(false)
		terminal.ResetOutputForTesting()
		setLineBuf("fatread myfile")
		execute()
		if got := terminal.OutputForTesting(); got != "FAT16: Not initialized\n" {
			t.Fatalf("execute got %q, want %q", got, "FAT16: Not initialized\n")
		}
	})
}

func feedString(s string) {
	for _, r := range s {
		FeedRune(r)
	}
}

func getLineBuf() string {
	return string(lineBuf[:lineLen])
}

func TestShellHistoryNavigation(t *testing.T) {
	terminal.Init()
	Init()
	resetHistory()

	// Initial state
	if historyCount != 0 {
		t.Fatalf("expected initial historyCount == 0, got %d", historyCount)
	}

	// Pressing KeyUp with empty history does nothing
	FeedRune(keyboard.KeyUp)
	if getLineBuf() != "" {
		t.Fatalf("expected empty lineBuf, got %q", getLineBuf())
	}

	// Feed first command
	feedString("echo hello\n")
	if historyCount != 1 {
		t.Fatalf("expected historyCount == 1, got %d", historyCount)
	}

	// Feed second command
	feedString("version\n")
	if historyCount != 2 {
		t.Fatalf("expected historyCount == 2, got %d", historyCount)
	}

	// Now navigate history with KeyUp:
	// 1st KeyUp -> should retrieve newest command ("version")
	FeedRune(keyboard.KeyUp)
	if got := getLineBuf(); got != "version" {
		t.Fatalf("expected lineBuf %q after 1st KeyUp, got %q", "version", got)
	}

	// 2nd KeyUp -> should retrieve older command ("echo hello")
	FeedRune(keyboard.KeyUp)
	if got := getLineBuf(); got != "echo hello" {
		t.Fatalf("expected lineBuf %q after 2nd KeyUp, got %q", "echo hello", got)
	}

	// 3rd KeyUp -> already at oldest command, remains "echo hello"
	FeedRune(keyboard.KeyUp)
	if got := getLineBuf(); got != "echo hello" {
		t.Fatalf("expected lineBuf %q after 3rd KeyUp, got %q", "echo hello", got)
	}

	// KeyDown -> should go back to newer command ("version")
	FeedRune(keyboard.KeyDown)
	if got := getLineBuf(); got != "version" {
		t.Fatalf("expected lineBuf %q after KeyDown, got %q", "version", got)
	}

	// KeyDown again -> should return to original unsubmitted line (empty)
	FeedRune(keyboard.KeyDown)
	if got := getLineBuf(); got != "" {
		t.Fatalf("expected lineBuf empty after returning with KeyDown, got %q", got)
	}

	// KeyDown when already at newest draft does nothing
	FeedRune(keyboard.KeyDown)
	if got := getLineBuf(); got != "" {
		t.Fatalf("expected lineBuf empty, got %q", got)
	}

	// Test preserving in-progress line before navigating
	feedString("cat some_draft")
	FeedRune(keyboard.KeyUp)
	if got := getLineBuf(); got != "version" {
		t.Fatalf("expected lineBuf %q after KeyUp, got %q", "version", got)
	}

	// Down arrow back to draft
	FeedRune(keyboard.KeyDown)
	if got := getLineBuf(); got != "cat some_draft" {
		t.Fatalf("expected draft restored as %q, got %q", "cat some_draft", got)
	}

	// Test editing a recalled command with backspace and runes
	FeedRune(keyboard.KeyUp) // recalls "version"
	FeedRune(rune(0x08))     // test backspace -> "versio"
	FeedRune('s')            // "versios"
	if got := getLineBuf(); got != "versios" {
		t.Fatalf("expected edited line %q, got %q", "versios", got)
	}
}

func TestExecute_BuiltinCommands(t *testing.T) {
	terminal.Init()
	fs.Init()
	fs.SetupMockPFA()

	t.Run("empty input does nothing", func(t *testing.T) {
		terminal.ResetOutputForTesting()
		setLineBuf("   ")
		execute()
		if got := terminal.OutputForTesting(); got != "" {
			t.Fatalf("expected empty output, got %q", got)
		}
	})

	t.Run("help command", func(t *testing.T) {
		terminal.ResetOutputForTesting()
		setLineBuf("help")
		execute()
		wantPrefix := "Try it now:\n"
		if got := terminal.OutputForTesting(); !strings.HasPrefix(got, wantPrefix) {
			t.Fatalf("expected help output to start with %q, got %q", wantPrefix, got)
		}
	})

	t.Run("version command", func(t *testing.T) {
		terminal.ResetOutputForTesting()
		setLineBuf("version")
		execute()
		want := "DavOS 0.6.0 (64bit)\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("version output = %q, expected %q", got, want)
		}
	})

	t.Run("clear command", func(t *testing.T) {
		terminal.ResetOutputForTesting()
		terminal.Print("some text")
		setLineBuf("clear")
		execute()
		// terminal.Clear resets terminal buffer
		if got := terminal.OutputForTesting(); got != "" {
			t.Fatalf("expected clear to leave empty output, got %q", got)
		}
	})

	t.Run("echo command with message", func(t *testing.T) {
		terminal.ResetOutputForTesting()
		setLineBuf("echo hello world from dav-os")
		execute()
		want := "hello world from dav-os\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("echo output = %q, expected %q", got, want)
		}
	})

	t.Run("echo command without message", func(t *testing.T) {
		terminal.ResetOutputForTesting()
		setLineBuf("echo")
		execute()
		want := "\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("echo output = %q, expected %q", got, want)
		}
	})

	t.Run("echo command with leading trailing and repeated whitespace", func(t *testing.T) {
		terminal.ResetOutputForTesting()
		setLineBuf("   echo    message   with   spaces   ")
		execute()
		want := "message   with   spaces\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("echo output = %q, expected %q", got, want)
		}
	})

	t.Run("echo command with quoted arguments", func(t *testing.T) {
		terminal.ResetOutputForTesting()
		setLineBuf("echo \"quoted argument\" 'single quote'")
		execute()
		want := "\"quoted argument\" 'single quote'\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("echo output = %q, expected %q", got, want)
		}
	})

	t.Run("ticks command when not wired", func(t *testing.T) {
		SetTickProvider(nil)
		terminal.ResetOutputForTesting()
		setLineBuf("ticks")
		execute()
		want := "ticks: not wired yet\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("ticks output = %q, expected %q", got, want)
		}
	})

	t.Run("ticks command when wired", func(t *testing.T) {
		SetTickProvider(func() uint64 { return 98765 })
		t.Cleanup(func() { SetTickProvider(nil) })
		terminal.ResetOutputForTesting()
		setLineBuf("ticks")
		execute()
		want := "98765\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("ticks output = %q, expected %q", got, want)
		}
	})

	t.Run("uptime command when not wired", func(t *testing.T) {
		getSyscallTicks = nil
		terminal.ResetOutputForTesting()
		setLineBuf("uptime")
		execute()
		want := "uptime: not wired yet\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("uptime output = %q, expected %q", got, want)
		}
	})

	t.Run("uptime command when wired", func(t *testing.T) {
		getSyscallTicks = func() uint64 { return 12550 } // 125.5s = 2m 5s
		t.Cleanup(func() { getSyscallTicks = nil })
		terminal.ResetOutputForTesting()
		setLineBuf("uptime")
		execute()
		want := "up 2m 5s (12550 ticks via SYS_GETTICKS)\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("uptime output = %q, expected %q", got, want)
		}
	})

	t.Run("layout command without args prints current layout", func(t *testing.T) {
		terminal.ResetOutputForTesting()
		setLineBuf("layout")
		execute()
		want := "current layout: " + currentLayout + "\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("layout output = %q, expected %q", got, want)
		}
	})

	t.Run("layout command invalid layout argument", func(t *testing.T) {
		terminal.ResetOutputForTesting()
		setLineBuf("layout fr")
		execute()
		want := "Usage: layout [us|it]\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("layout invalid output = %q, expected %q", got, want)
		}
	})

	t.Run("layout command switcher not wired", func(t *testing.T) {
		switchLayoutFn = nil
		terminal.ResetOutputForTesting()
		setLineBuf("layout us")
		execute()
		want := "layout: switcher not wired\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("layout output = %q, expected %q", got, want)
		}
	})

	t.Run("layout command switcher wired and succeeds", func(t *testing.T) {
		switchLayoutFn = func(layout string) bool { return true }
		t.Cleanup(func() { switchLayoutFn = nil })
		terminal.ResetOutputForTesting()
		setLineBuf("layout us")
		execute()
		want := "layout: switched to us\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("layout output = %q, expected %q", got, want)
		}
		if currentLayout != "us" {
			t.Fatalf("currentLayout = %q, expected %q", currentLayout, "us")
		}
	})

	t.Run("fs write cat stat and rm lifecycle", func(t *testing.T) {
		fs.Init()

		// Write missing args
		terminal.ResetOutputForTesting()
		setLineBuf("write")
		execute()
		if got := terminal.OutputForTesting(); got != "Usage: write <name> <text...>\n" {
			t.Fatalf("write usage output = %q", got)
		}

		// Write invalid name (> 16 chars)
		terminal.ResetOutputForTesting()
		setLineBuf("write name_is_way_too_long_for_buffer content")
		execute()
		if got := terminal.OutputForTesting(); got != "write: invalid name\n" {
			t.Fatalf("write invalid name output = %q", got)
		}

		// Write file
		terminal.ResetOutputForTesting()
		setLineBuf("write notes.txt hello filesystem")
		execute()
		if got := terminal.OutputForTesting(); got != "warning: file saved in memory and will be lost on reboot.\n" {
			t.Fatalf("write output = %q, expected `warning: file saved in memory and will be lost on reboot.`", got)
		}

		// Stat file
		terminal.ResetOutputForTesting()
		setLineBuf("stat notes.txt")
		execute()
		gotStat := terminal.OutputForTesting()
		if !strings.HasPrefix(gotStat, "page=0x") || !strings.Contains(gotStat, "size=16") {
			t.Fatalf("stat output = %q, expected size=16 and page address", gotStat)
		}

		// Cat file
		terminal.ResetOutputForTesting()
		setLineBuf("cat notes.txt")
		execute()
		if got := terminal.OutputForTesting(); got != "hello filesystem\n" {
			t.Fatalf("cat output = %q, expected hello filesystem", got)
		}

		// Cat non-existent file
		terminal.ResetOutputForTesting()
		setLineBuf("cat notfound.txt")
		execute()
		if got := terminal.OutputForTesting(); got != "cat: not found\n" {
			t.Fatalf("cat output = %q, expected not found", got)
		}

		// Ls command
		terminal.ResetOutputForTesting()
		setLineBuf("ls")
		execute()
		if got := terminal.OutputForTesting(); !strings.Contains(got, "notes.txt") || !strings.Contains(got, "size=16") {
			t.Fatalf("ls output = %q, expected to list notes.txt", got)
		}

		// Rm file
		terminal.ResetOutputForTesting()
		setLineBuf("rm notes.txt")
		execute()
		if got := terminal.OutputForTesting(); got != "ok\n" {
			t.Fatalf("rm output = %q, expected ok", got)
		}

		// Rm again (not found)
		terminal.ResetOutputForTesting()
		setLineBuf("rm notes.txt")
		execute()
		if got := terminal.OutputForTesting(); got != "rm: not found\n" {
			t.Fatalf("rm non-existent output = %q", got)
		}

		// Ls when empty prints hint
		terminal.ResetOutputForTesting()
		setLineBuf("ls")
		execute()
		if got := terminal.OutputForTesting(); got != "(empty) Try: write notes hello\n" {
			t.Fatalf("empty ls output = %q, expected empty-state hint", got)
		}
	})

	t.Run("mem command missing and invalid arguments", func(t *testing.T) {
		terminal.ResetOutputForTesting()
		setLineBuf("mem")
		execute()
		if got := terminal.OutputForTesting(); got != "Usage: mem <hex_addr> [len]\n" {
			t.Fatalf("mem missing arg output = %q", got)
		}

		terminal.ResetOutputForTesting()
		setLineBuf("mem invalid_addr")
		execute()
		if got := terminal.OutputForTesting(); got != "mem: invalid hex address\n" {
			t.Fatalf("mem invalid addr output = %q", got)
		}

		terminal.ResetOutputForTesting()
		setLineBuf("mem 0x1000 bad_len")
		execute()
		if got := terminal.OutputForTesting(); got != "mem: invalid length\n" {
			t.Fatalf("mem invalid length output = %q", got)
		}
	})

	t.Run("run command missing arg or not wired", func(t *testing.T) {
		terminal.ResetOutputForTesting()
		setLineBuf("run")
		execute()
		if got := terminal.OutputForTesting(); got != "Usage: run <program> (Try: run hello)\n" {
			t.Fatalf("run missing arg output = %q", got)
		}

		runProgram = nil
		terminal.ResetOutputForTesting()
		setLineBuf("run myprog")
		execute()
		if got := terminal.OutputForTesting(); got != "run: runner not wired\n" {
			t.Fatalf("run not wired output = %q", got)
		}

		runProgram = func(name *[16]byte, nameLen int) (int, bool) {
			return 42, true
		}
		t.Cleanup(func() { runProgram = nil })
		terminal.ResetOutputForTesting()
		setLineBuf("run myprog")
		execute()
		if got := terminal.OutputForTesting(); got != "started pid=42\n" {
			t.Fatalf("run output = %q, expected started pid=42", got)
		}
	})
}

func TestExecute_SuggestionsAndUnknown(t *testing.T) {
	terminal.Init()

	t.Run("suggests similar command when distance is within threshold", func(t *testing.T) {
		terminal.ResetOutputForTesting()
		setLineBuf("hlp") // Levenshtein distance 1 from "help", 2 from "ls"
		execute()
		want := "Did you mean 'help ls'?\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("suggestion output = %q, expected %q", got, want)
		}
	})

	t.Run("unknown command when distance exceeds threshold", func(t *testing.T) {
		terminal.ResetOutputForTesting()
		setLineBuf("completelyunknowncommand")
		execute()
		want := "Unknown command: completelyunknowncommand\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("unknown output = %q, expected %q", got, want)
		}
	})
}

func TestHistory_RingBufferAndDeduplication(t *testing.T) {
	terminal.Init()

	// Reset history buffer
	historyBuf = [32][maxLine]byte{}
	historyLen = [32]int{}
	historyHead = 0
	historyCount = 0

	t.Run("commands added to history in order", func(t *testing.T) {
		setLineBuf("echo first")
		execute()
		setLineBuf("echo second")
		execute()

		terminal.ResetOutputForTesting()
		setLineBuf("history")
		execute()

		want := "1 echo first\n2 echo second\n3 history\n"
		if got := terminal.OutputForTesting(); got != want {
			t.Fatalf("history output = %q, expected %q", got, want)
		}
	})

	t.Run("consecutive duplicate commands are ignored", func(t *testing.T) {
		setLineBuf("echo third")
		execute()
		setLineBuf("echo third") // duplicate
		execute()
		setLineBuf("echo third") // duplicate
		execute()

		terminal.ResetOutputForTesting()
		setLineBuf("history")
		execute()

		// Output should contain only one "echo third"
		got := terminal.OutputForTesting()
		if strings.Count(got, "echo third") != 1 {
			t.Fatalf("expected exactly one 'echo third' in history, got %q", got)
		}
	})

	t.Run("history wraps around when exceeding maxHistory", func(t *testing.T) {
		// Reset history state
		historyBuf = [32][maxLine]byte{}
		historyLen = [32]int{}
		historyHead = 0
		historyCount = 0

		// Add 35 distinct commands (maxHistory is 32)
		for i := 0; i < 35; i++ {
			setLineBuf("cmd " + string(rune('A'+i)))
			execute()
		}

		if historyCount != maxHistory {
			t.Fatalf("historyCount = %d, expected capped at maxHistory (%d)", historyCount, maxHistory)
		}

		terminal.ResetOutputForTesting()
		setLineBuf("history")
		execute()

		got := terminal.OutputForTesting()
		// Oldest commands cmd A, cmd B, cmd C should have been evicted
		if strings.Contains(got, "cmd A") || strings.Contains(got, "cmd B") {
			t.Fatalf("expected oldest commands to be evicted from history, got %q", got)
		}
		// Recent command cmd Z should still be present
		if !strings.Contains(got, "cmd Z") {
			t.Fatalf("expected recent commands to remain in history, got %q", got)
		}
	})

	t.Run("fatformat requires confirmation and can be cancelled", func(t *testing.T) {
		Init()
		terminal.ResetOutputForTesting()
		setLineBuf("fatformat")
		execute()
		wantPrompt := "Warning: fatformat removes all existing files on the disk.\nConfirm? type: yes (or 'no' to cancel)\n"
		if got := terminal.OutputForTesting(); got != wantPrompt {
			t.Fatalf("fatformat prompt = %q, want %q", got, wantPrompt)
		}

		terminal.ResetOutputForTesting()
		setLineBuf("no")
		execute()
		if got := terminal.OutputForTesting(); got != "fatformat: cancelled\n" {
			t.Fatalf("fatformat cancel output = %q, want %q", got, "fatformat: cancelled\n")
		}
	})
}
