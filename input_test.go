package keyboard

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"atomicgo.dev/keyboard/keys"
)

func rk(s string) keys.Key {
	return keys.Key{Code: keys.RuneKey, Runes: []rune(s)}
}

func alt(key keys.Key) keys.Key {
	key.AltPressed = true

	return key
}

// paste returns the key that a bracketed paste of text arrives as.
func paste(text string) keys.Key {
	return keys.Key{Code: keys.RuneKey, Runes: []rune(text), Paste: true}
}

var space = keys.Key{Code: keys.Space, Runes: []rune{' '}}

// parseChunks feeds chunks to a parser the way a listener does: every chunk
// but the last one may end in the middle of a sequence.
func parseChunks(p *parser, chunks []string) []keys.Key {
	var (
		got     []keys.Key
		pending []byte
	)

	for i, c := range chunks {
		mode := flushNone
		if i == len(chunks)-1 {
			mode = flushEOF
		}

		pending = append(pending, c...)
		parsed, n := p.parse(pending, mode)
		got = append(got, parsed...)
		pending = pending[n:]
	}

	return got
}

// chunkings returns ways to split s: whole, byte by byte, and random splits
// from a fixed seed.
func chunkings(s string, seed uint64) map[string][]string {
	result := map[string][]string{"whole": {s}}

	bytewise := make([]string, 0, len(s))
	for i := range len(s) {
		bytewise = append(bytewise, s[i:i+1])
	}

	result["byte by byte"] = bytewise

	rng := rand.New(rand.NewPCG(seed, 0)) //nolint:gosec // reproducible splits, not secrets

	for i := range 8 {
		var parts []string

		rest := s
		for rest != "" {
			n := 1 + rng.IntN(len(rest))
			parts = append(parts, rest[:n])
			rest = rest[n:]
		}

		result[fmt.Sprintf("random %d", i)] = parts
	}

	return result
}

func checkChunkings(t *testing.T, input string, want []keys.Key) {
	t.Helper()

	for name, chunks := range chunkings(input, uint64(len(input))) {
		got := parseChunks(&parser{}, chunks)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("parse(%q split %s as %q) = %v; want %v", input, name, chunks, got, want)
		}
	}
}

func TestParseKnownSequences(t *testing.T) {
	for _, seq := range slices.Sorted(func(yield func(string) bool) {
		for seq := range escapeSequences {
			if !yield(seq) {
				return
			}
		}
	}) {
		key := escapeSequences[seq]

		t.Run(fmt.Sprintf("%q", seq), func(t *testing.T) {
			checkChunkings(t, seq, []keys.Key{key})
			checkChunkings(t, "a"+seq+"b", []keys.Key{rk("a"), key, rk("b")})
			checkChunkings(t, seq+seq, []keys.Key{key, key})
		})
	}
}

func TestParse(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []keys.Key
	}{
		{"runes", "ab", []keys.Key{rk("a"), rk("b")}},
		{"multi-byte runes", "äß😀", []keys.Key{rk("ä"), rk("ß"), rk("😀")}},
		{"control keys", "\r\t\x03\x7f", []keys.Key{{Code: keys.Enter}, {Code: keys.Tab}, {Code: keys.CtrlC}, {Code: keys.Backspace}}},
		{"space", " ", []keys.Key{space}},
		{"delete as st sends it", "a\x1b[Pb", []keys.Key{rk("a"), {Code: keys.Delete}, rk("b")}},
		{"lone escape at the end", "\x1b", []keys.Key{{Code: keys.Escape}}},
		{"alt+rune", "\x1bx", []keys.Key{alt(rk("x"))}},
		{"alt+multi-byte rune", "\x1bä", []keys.Key{alt(rk("ä"))}},
		{"alt+escape", "\x1b\x1b", []keys.Key{alt(keys.Key{Code: keys.Escape})}},
		{"alt+unknown modifier sequence", "\x1b\x1b[1;5C", []keys.Key{alt(keys.Key{Code: keys.CtrlRight})}},
		{"alt+[ before a byte that ends no sequence", "\x1b[\x01", []keys.Key{alt(rk("[")), {Code: keys.CtrlA}}},
		{"alt+[ at the end", "\x1b[", []keys.Key{alt(rk("["))}},
		{"alt+alt+[ at the end", "\x1b\x1b[", []keys.Key{alt(rk("["))}},
		{"cut off sequence at the end", "\x1b[1;5", nil},
		{"sequence broken by a control character", "\x1b[1;5\x01", []keys.Key{{Code: keys.CtrlA}}},
		{"sequence broken by a rune", "\x1b[1;5ä", []keys.Key{rk("ä")}},
		{"alt+] at the end", "\x1b]", []keys.Key{alt(rk("]"))}},
		{"unterminated OSC at the end", "\x1b]ab", nil},
		{"escape as the kitty keyboard protocol sends it", "\x1b[27ua", []keys.Key{{Code: keys.Escape}, rk("a")}},
		{"OSC aborted by an escape sequence", "\x1b]11;x\x1b[A", []keys.Key{{Code: keys.Up}}},
		{"alt+] before an arrow key", "\x1b]\x1b[A", []keys.Key{alt(rk("]")), {Code: keys.Up}}},
		{"invalid UTF-8 is skipped", "a\xffb", []keys.Key{rk("a"), rk("b")}},
		{"escape before invalid UTF-8", "\x1b\xff", []keys.Key{{Code: keys.Escape}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkChunkings(t, tt.input, tt.want)
		})
	}
}

func TestParseDropsTerminalAnswers(t *testing.T) {
	answers := map[string]string{
		"cursor position report":     "\x1b[12;40R",
		"primary device attributes":  "\x1b[?62;22c",
		"secondary device attribute": "\x1b[>1;10;0c",
		"OSC 11 ended by BEL":        "\x1b]11;rgb:1e1e/1e1e/1e1e\x07",
		"OSC 11 ended by ST":         "\x1b]11;rgb:ffff/ffff/ffff\x1b\\",
		"DCS":                        "\x1bP1$r0m\x1b\\",
		"APC":                        "\x1b_Gi=1;OK\x1b\\",
		"mode report":                "\x1b[?2026;2$y",
		"keyboard protocol report":   "\x1b[?1u",
		"focus in":                   "\x1b[I",
		"SGR mouse report":           "\x1b[<0;10;5M",
		"stray paste end":            "\x1b[201~",
	}

	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			checkChunkings(t, answer, nil)
			checkChunkings(t, "a"+answer+"b", []keys.Key{rk("a"), rk("b")})
			checkChunkings(t, answer+"\x1b[A", []keys.Key{{Code: keys.Up}})
		})
	}
}

func TestParseBracketedPaste(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []keys.Key
	}{
		{"text", "x\x1b[200~yz\x1b[201~w", []keys.Key{rk("x"), paste("yz"), rk("w")}},
		{"control characters are text", "\x1b[200~a\x03\r\n\tb\x1b[201~\r", []keys.Key{paste("a\x03\r\n\tb"), {Code: keys.Enter}}},
		{"escape sequences are text", "\x1b[200~\x1b[Aä\x1b]0;x\x07\x1b[201~", []keys.Key{paste("\x1b[Aä\x1b]0;x\x07")}},
		{"partial end marker is text", "\x1b[200~\x1b[201\x1b[201~", []keys.Key{paste("\x1b[201")}},
		{"start marker is text", "\x1b[200~\x1b[200~x\x1b[201~y", []keys.Key{paste("\x1b[200~x"), rk("y")}},
		{"a space", "\x1b[200~ \x1b[201~", []keys.Key{paste(" ")}},
		{"invalid UTF-8 is skipped", "\x1b[200~a\xffb\xc3\x1b[201~", []keys.Key{paste("ab")}},
		{"empty", "\x1b[200~\x1b[201~\r", []keys.Key{{Code: keys.Enter}}},
		{"two pastes", "\x1b[200~a\x1b[201~\x1b[200~b\x1b[201~", []keys.Key{paste("a"), paste("b")}},
		{"unterminated", "\x1b[200~ab", []keys.Key{paste("ab")}},
		{"unterminated with a partial end marker", "\x1b[200~ab\x1b[20", []keys.Key{paste("ab\x1b[20")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkChunkings(t, tt.input, tt.want)

			for name, chunks := range chunkings(tt.input, 7) {
				got := parseChunks(&parser{groupRunes: true, lineInput: true}, chunks)
				if !reflect.DeepEqual(got, tt.want) {
					t.Errorf("parse(%q split %s) with grouping = %v; want %v", tt.input, name, got, tt.want)
				}
			}
		})
	}
}

func TestParseLongPaste(t *testing.T) {
	// A paste longer than maxPasteLen arrives in pieces of that size at most,
	// and no rune is lost where it is split.
	tests := map[string]string{
		"ASCII":            strings.Repeat("a", maxPasteLen+10),
		"two byte runes":   "a" + strings.Repeat("ä", maxPasteLen/2+10),
		"four byte runes":  "ab" + strings.Repeat("😀", maxPasteLen/4+10),
		"never ended":      strings.Repeat("a", maxPasteLen+10) + "\x00",
		"several pieces":   strings.Repeat("ab", maxPasteLen),
		"exactly one":      strings.Repeat("a", maxPasteLen),
		"invalid at split": strings.Repeat("a", maxPasteLen-1) + "\xc3(",
	}

	for name, text := range tests {
		t.Run(name, func(t *testing.T) {
			input := "\x1b[200~" + text + "\x1b[201~"
			if strings.HasSuffix(text, "\x00") {
				input = "\x1b[200~" + text
			}

			for _, size := range []int{readBufferSize, 4099, len(input)} {
				var p parser

				got, _ := feed(&p, []byte(input), size)
				more, _ := p.parse(nil, flushEOF)
				got = append(got, more...)

				var joined []rune

				for _, key := range got {
					if key.Code != keys.RuneKey || !key.Paste || len(string(key.Runes)) > maxPasteLen {
						t.Fatalf("parse() in reads of %d returned a key with code %v, paste %v and %d bytes", size, key.Code, key.Paste, len(string(key.Runes)))
					}

					joined = append(joined, key.Runes...)
				}

				want := strings.ToValidUTF8(text, "")
				if string(joined) != want {
					t.Errorf("parse() in reads of %d returned %d runes in %d keys; want %d runes", size, len(joined), len(got), len([]rune(want)))
				}

				if pieces := (len(text) + maxPasteLen - 1) / maxPasteLen; len(got) != pieces {
					t.Errorf("parse() in reads of %d returned %d keys; want %d", size, len(got), pieces)
				}
			}
		})
	}
}

func TestParseGroupsRunes(t *testing.T) {
	tests := []struct {
		input string
		want  []keys.Key
	}{
		{"hello world\x1b[A ", []keys.Key{rk("hello world"), {Code: keys.Up}, space}},
		{"a\x1bbc", []keys.Key{rk("a"), alt(rk("b")), rk("c")}},
		{"a\x1b[200~bc\x1b[201~d", []keys.Key{rk("a"), paste("bc"), rk("d")}},
		{" ", []keys.Key{space}},
	}

	for _, tt := range tests {
		p := parser{groupRunes: true}

		got, n := p.parse([]byte(tt.input), flushEOF)
		if !reflect.DeepEqual(got, tt.want) || n != len(tt.input) {
			t.Errorf("parse(%q) = %v, %d; want %v, %d", tt.input, got, n, tt.want, len(tt.input))
		}
	}
}

func TestParseLineInput(t *testing.T) {
	enter := keys.Key{Code: keys.Enter}
	// A paste keeps its line breaks as they are, and the line feed after a
	// paste that ends in a carriage return is a line break of its own.
	input := "a\r\nb\nc\r\rd\x1b[200~\r\n\x1b[201~e\x1b[200~\r\x1b[201~\n"
	want := []keys.Key{rk("a"), enter, rk("b"), enter, rk("c"), enter, enter, rk("d"), paste("\r\n"), rk("e"), paste("\r"), enter}

	for name, chunks := range chunkings(input, 1) {
		got := parseChunks(&parser{lineInput: true}, chunks)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("parse(%q split %s) = %v; want %v", input, name, got, want)
		}
	}
}

func TestParseWaitsForIncompleteInput(t *testing.T) {
	for _, input := range []string{"\x1b", "\x1b[", "\x1b[1;5", "\xc3", "\x1b\xc3", "\x1b]", "\x1b]\x1b", "\x1b\x1b["} {
		var p parser

		got, n := p.parse([]byte("a"+input), flushNone)
		if want := []keys.Key{rk("a")}; n != 1 || !reflect.DeepEqual(got, want) {
			t.Errorf("parse(%q) = %v, %d; want %v, 1", "a"+input, got, n, want)
		}
	}
}

func TestParseFlush(t *testing.T) {
	escape := keys.Key{Code: keys.Escape}

	// What the parser makes of input that is cut off, when a timeout flushes
	// it and when the input ends. kept is the number of bytes that a timeout
	// leaves for later.
	tests := []struct {
		input     string
		wait      wait
		onTimeout []keys.Key
		kept      int
		atEOF     []keys.Key
	}{
		{"\x1b", waitEscape, []keys.Key{escape}, 0, []keys.Key{escape}},
		{"\x1b\x1b", waitEscape, []keys.Key{alt(escape)}, 0, []keys.Key{alt(escape)}},
		{"\x1b[", waitEscape, []keys.Key{alt(rk("["))}, 0, []keys.Key{alt(rk("["))}},
		{"\x1bO", waitEscape, []keys.Key{alt(rk("O"))}, 0, []keys.Key{alt(rk("O"))}},
		{"\x1b\x1b[", waitEscape, []keys.Key{alt(rk("["))}, 0, []keys.Key{alt(rk("["))}},
		{"\x1b]", waitEscape, []keys.Key{alt(rk("]"))}, 0, []keys.Key{alt(rk("]"))}},
		{"\x1b]\x1b", waitEscape, []keys.Key{alt(rk("]")), escape}, 0, []keys.Key{alt(rk("]")), escape}},
		{"\x1b[1;5", waitSequence, nil, 0, nil},
		{"\x1b[?", waitSequence, nil, 0, nil},
		{"\x1b\x1b[1", waitSequence, nil, 0, nil},
		{"\x1b[O", waitSequence, nil, 0, nil},
		{"\x1b]11;rgb:", waitSequence, nil, 0, nil},
		{"\x1b]11;x\x1b", waitSequence, []keys.Key{escape}, 0, []keys.Key{escape}},
		{"\xc3", waitNone, nil, 1, nil},
		{"\xf0\x9f\x98", waitNone, nil, 3, nil},
		{"\x1b\xc3", waitNone, nil, 2, []keys.Key{escape}},
		{"\x1b[200~ab\x1b[20", waitNone, nil, 4, []keys.Key{paste("ab\x1b[20")}},
		{"\x1b[200~ab\xc3", waitNone, nil, 0, []keys.Key{paste("ab")}},
	}

	for _, tt := range tests {
		var p parser

		got, n := p.parse([]byte(tt.input), flushNone)
		if len(got) != 0 && n == 0 || p.wait != tt.wait {
			t.Errorf("parse(%q, flushNone) = %v, %d and waits %d; want wait %d", tt.input, got, n, p.wait, tt.wait)
		}

		rest := tt.input[n:]

		more, n := p.parse([]byte(rest), flushTimeout)
		if got = append(got, more...); !reflect.DeepEqual(got, tt.onTimeout) || len(rest)-n != tt.kept || p.wait != waitNone {
			t.Errorf("parse(%q, flushTimeout) = %v and keeps %d bytes; want %v and %d bytes", tt.input, got, len(rest)-n, tt.onTimeout, tt.kept)
		}

		p = parser{}

		got, n = p.parse([]byte(tt.input), flushEOF)
		if !reflect.DeepEqual(got, tt.atEOF) || n != len(tt.input) {
			t.Errorf("parse(%q, flushEOF) = %v, %d; want %v, %d", tt.input, got, n, tt.atEOF, len(tt.input))
		}
	}
}

// feed passes input to p in reads of size bytes, the way a Reader does, and
// returns the keys and the largest number of bytes that a read left undecoded.
func feed(p *parser, input []byte, size int) (got []keys.Key, maxPending int) {
	var pending []byte

	for len(input) > 0 {
		n := min(size, len(input))
		pending = append(pending, input[:n]...)
		input = input[n:]

		parsed, consumed := p.parse(pending, flushNone)
		got = append(got, parsed...)
		pending = append(pending[:0], pending[consumed:]...)
		maxPending = max(maxPending, len(pending))
	}

	return got, maxPending
}

func TestParseBoundsPendingInput(t *testing.T) {
	const size = 1 << 18

	// Sequences that never end must not pile up: every read would scan the
	// pile again.
	tests := map[string]string{
		"CSI parameters":    "\x1b[" + strings.Repeat("1", size),
		"CSI intermediates": "\x1b[" + strings.Repeat(" ", size),
		"OSC":               "\x1b]" + strings.Repeat("1", size),
		"DCS":               "\x1bP" + strings.Repeat("1", size),
		"APC with runes":    "\x1b_" + strings.Repeat("ä", size/2),
		"paste":             "\x1b[200~" + strings.Repeat("\x1b[20", size/5),
		"alt+escape":        strings.Repeat("\x1b", size),
		"cut off runes":     strings.Repeat("\xf0\x9f\x98", size/3),
	}

	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			var p parser

			if _, pending := feed(&p, []byte(input), readBufferSize); pending > maxCSILen {
				t.Errorf("parse() left %d bytes undecoded; want %d at most", pending, maxCSILen)
			}
		})
	}
}

func TestParseControlStrings(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []keys.Key
	}{
		{"ended by BEL", "\x1b]0;title\x07a", []keys.Key{rk("a")}},
		{"ended by ST", "\x1bPdata\x1b\\a", []keys.Key{rk("a")}},
		{"empty", "\x1b]\x07a\x1b]\x1b\\b", []keys.Key{rk("a"), rk("b")}},
		{"runes", "\x1b]0;täst€\x07a", []keys.Key{rk("a")}},
		{"long", "\x1b]52;c;" + strings.Repeat("QUJD", 10_000) + "\x07a", []keys.Key{rk("a")}},
		{"aborted by a control character", "\x1b]0;title\x03a", []keys.Key{{Code: keys.CtrlC}, rk("a")}},
		{"aborted by enter", "\x1b^pm\ra", []keys.Key{{Code: keys.Enter}, rk("a")}},
		{"aborted by an escape sequence", "\x1b_apc\x1b[Aa", []keys.Key{{Code: keys.Up}, rk("a")}},
		{"alt+P before a control character", "\x1bP\x03", []keys.Key{alt(rk("P")), {Code: keys.CtrlC}}},
		{"never ended", "\x1bXsos", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkChunkings(t, tt.input, tt.want)
		})
	}
}

func TestParseSingleShift(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []keys.Key
	}{
		{"known", "\x1bOPa", []keys.Key{{Code: keys.F1}, rk("a")}},
		{"keypad enter", "\x1bOMa", []keys.Key{{Code: keys.Enter}, rk("a")}},
		{"unknown", "\x1bOxa", []keys.Key{rk("a")}},
		{"unknown with a modifier", "\x1bO5Aa", []keys.Key{rk("a")}},
		{"cut off after a modifier", "\x1bO5", nil},
		{"alt+O at the end", "\x1bO", []keys.Key{alt(rk("O"))}},
		{"alt+O before a control character", "\x1bO\ra", []keys.Key{alt(rk("O")), {Code: keys.Enter}, rk("a")}},
		{"alt+O before a rune", "\x1bOä", []keys.Key{alt(rk("O")), rk("ä")}},
		{"alt+alt+O", "\x1b\x1bO", []keys.Key{alt(rk("O"))}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkChunkings(t, tt.input, tt.want)
		})
	}
}

func TestParseDropsX10MouseReports(t *testing.T) {
	tests := map[string][]keys.Key{
		"\x1b[M !!":           nil,
		"a\x1b[M !!b":         {rk("a"), rk("b")},
		"\x1b[M\x20\xff\xf0b": {rk("b")},
		"\x1b[M#\x1b[A\x1b[A": {{Code: keys.Up}, {Code: keys.Up}},
		"\x1b[M !":            nil,
	}

	for input, want := range tests {
		checkChunkings(t, input, want)
	}

	// A report that is complete does not wait for more input.
	var p parser

	if got, n := p.parse([]byte("\x1b[M !!"), flushNone); len(got) != 0 || n != 6 {
		t.Errorf("parse(%q, flushNone) = %v, %d; want no keys, 6", "\x1b[M !!", got, n)
	}
}

func TestParseLongControlSequence(t *testing.T) {
	// A sequence is given up after maxCSILen bytes, and what follows is
	// input again.
	input := "\x1b[" + strings.Repeat("1", maxCSILen-2) + "23~a"

	checkChunkings(t, input, []keys.Key{rk("2"), rk("3"), rk("~"), rk("a")})
	checkChunkings(t, "\x1b["+strings.Repeat("1", maxCSILen-3)+"~a", []keys.Key{rk("a")})
}

func BenchmarkParse(b *testing.B) {
	inputs := map[string]string{
		"text":             strings.Repeat("hello world ", 1<<12),
		"arrow keys":       strings.Repeat("\x1b[A\x1b[1;5C", 1<<12),
		"unterminated OSC": "\x1b]" + strings.Repeat("1", 1<<16),
		"unterminated CSI": "\x1b[" + strings.Repeat("1", 1<<16),
		"paste":            "\x1b[200~" + strings.Repeat("pasted text ", 1<<12),
	}

	for name, input := range inputs {
		b.Run(name, func(b *testing.B) {
			b.SetBytes(int64(len(input)))

			for b.Loop() {
				p := parser{groupRunes: true}

				feed(&p, []byte(input), readBufferSize)
			}
		})
	}
}

func TestParseEditingKeys(t *testing.T) {
	tests := map[string]keys.Key{
		"\x1b[2~":     {Code: keys.Insert},
		"\x1b[2;3~":   {Code: keys.Insert, AltPressed: true},
		"\x1b\x1b[2~": {Code: keys.Insert, AltPressed: true},
		"\x1b[3;5~":   {Code: keys.CtrlDelete},
		"\x1b[3^":     {Code: keys.CtrlDelete},
		"\x1b[3;7~":   {Code: keys.CtrlDelete, AltPressed: true},
		"\x1b[1;5H":   {Code: keys.CtrlHome},
		"\x1b[7^":     {Code: keys.CtrlHome},
		"\x1b[1;7H":   {Code: keys.CtrlHome, AltPressed: true},
		"\x1b[1;5F":   {Code: keys.CtrlEnd},
		"\x1b[8^":     {Code: keys.CtrlEnd},
		"\x1b[1;7F":   {Code: keys.CtrlEnd, AltPressed: true},
	}

	for input, want := range tests {
		checkChunkings(t, input, []keys.Key{want})
	}
}

func TestKnownSequencesAreUnambiguous(t *testing.T) {
	for seq := range escapeSequences {
		for other := range escapeSequences {
			if seq != other && strings.HasPrefix(other, seq) {
				t.Errorf("sequence %q is a prefix of %q", seq, other)
			}
		}
	}
}

func TestKeyString(t *testing.T) {
	tests := map[string]keys.Key{
		"a":            rk("a"),
		"alt+a":        alt(rk("a")),
		"enter":        {Code: keys.Enter},
		"ctrl+c":       {Code: keys.CtrlC},
		"alt+up":       alt(keys.Key{Code: keys.Up}),
		"backspace":    {Code: keys.Backspace},
		"insert":       {Code: keys.Insert},
		"ctrl+delete":  {Code: keys.CtrlDelete},
		"ctrl+home":    {Code: keys.CtrlHome},
		"alt+ctrl+end": alt(keys.Key{Code: keys.CtrlEnd}),
		"b\rc":         paste("b\rc"),
	}

	for want, key := range tests {
		if got := key.String(); got != want {
			t.Errorf("%#v.String() = %q; want %q", key, got, want)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte("a\x1b[1;5C\x1b]11;rgb:0/0/0\x07\x1b[200~x\x1b[201~"), uint8(3))
	f.Add([]byte("\x1bO5A\x1b[M !!\x1bPq\x1b\\\xf0\x9f\x98\x80\x1b\x1b["), uint8(9))

	// A parser never consumes more than it was given, makes progress with
	// every flush, and consumes everything at the end of the input.
	f.Fuzz(func(t *testing.T, input []byte, split uint8) {
		var p parser

		cut := min(int(split), len(input))

		_, n := p.parse(input[:cut], flushNone)
		if n > cut {
			t.Fatalf("parse(%q, flushNone) consumed %d bytes of %d", input[:cut], n, cut)
		}

		rest := input[n:cut]

		_, n = p.parse(rest, flushTimeout)
		if n > len(rest) || p.wait != waitNone {
			t.Fatalf("parse(%q, flushTimeout) consumed %d bytes of %d and waits %d", rest, n, len(rest), p.wait)
		}

		rest = slices.Concat(rest[n:], input[cut:])

		_, n = p.parse(rest, flushEOF)
		if n != len(rest) || p.inPaste || p.inString || len(p.paste) != 0 {
			t.Fatalf("parse(%q, flushEOF) consumed %d bytes; want %d and no state left", rest, n, len(rest))
		}
	})
}

func FuzzParseSplit(f *testing.F) {
	f.Add([]byte("a\x1b[1;5C\x1b]11;rgb:0/0/0\x07\x1b[200~x\x1b[201~\x1bOP\xc3\xa4\x1b\x1b[A\r\n"), uint8(3), uint8(9), false)
	f.Add([]byte("\x1bO5A\x1b[M !!\x1bPq\x1b\\\xf0\x9f\x98\x80\x1b[200~\x1b[20\r\n"), uint8(1), uint8(20), true)

	// The keys that input decodes to do not depend on how the reads split it.
	// Runes are not grouped here: a group is the runes of one read.
	f.Fuzz(func(t *testing.T, input []byte, first, second uint8, lineInput bool) {
		a := min(int(first), len(input))
		b := min(a+int(second), len(input))
		chunks := []string{string(input[:a]), string(input[a:b]), string(input[b:])}

		want := parseChunks(&parser{lineInput: lineInput}, []string{string(input)})
		got := parseChunks(&parser{lineInput: lineInput}, chunks)

		if len(got) != len(want) || len(got) > 0 && !reflect.DeepEqual(got, want) {
			t.Fatalf("parse(%q) = %v; split as %q it is %v", input, want, chunks, got)
		}

		bytewise := make([]string, 0, len(input))
		for i := range input {
			bytewise = append(bytewise, string(input[i:i+1]))
		}

		got = parseChunks(&parser{lineInput: lineInput}, bytewise)

		if len(got) != len(want) || len(got) > 0 && !reflect.DeepEqual(got, want) {
			t.Fatalf("parse(%q) = %v; byte by byte it is %v", input, want, got)
		}
	})
}
