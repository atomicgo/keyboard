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

func pasted(key keys.Key) keys.Key {
	key.Paste = true

	return key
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
		{
			"text",
			"x\x1b[200~y\rz\x1b[201~w",
			[]keys.Key{rk("x"), pasted(rk("y")), pasted(keys.Key{Code: keys.Enter}), pasted(rk("z")), rk("w")},
		},
		{
			"escape sequences are text",
			"\x1b[200~\x1b[Aä\x1b[201~",
			[]keys.Key{pasted(keys.Key{Code: keys.Escape}), pasted(rk("[")), pasted(rk("A")), pasted(rk("ä"))},
		},
		{
			"partial end marker is text",
			"\x1b[200~\x1b[201\x1b[201~",
			[]keys.Key{
				pasted(keys.Key{Code: keys.Escape}), pasted(rk("[")), pasted(rk("2")), pasted(rk("0")), pasted(rk("1")),
			},
		},
		{"empty", "\x1b[200~\x1b[201~\r", []keys.Key{{Code: keys.Enter}}},
		{"unterminated", "\x1b[200~ab", []keys.Key{pasted(rk("a")), pasted(rk("b"))}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkChunkings(t, tt.input, tt.want)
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
		{"a\x1b[200~bc\x1b[201~d", []keys.Key{rk("a"), pasted(rk("bc")), rk("d")}},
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
	input := "a\r\nb\nc\r\rd\x1b[200~\r\n\x1b[201~"
	want := []keys.Key{rk("a"), enter, rk("b"), enter, rk("c"), enter, enter, rk("d"), pasted(enter)}

	for name, chunks := range chunkings(input, 1) {
		got := parseChunks(&parser{lineInput: true}, chunks)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("parse(%q split %s) = %v; want %v", input, name, got, want)
		}
	}
}

func TestParseWaitsForIncompleteInput(t *testing.T) {
	for _, input := range []string{"\x1b", "\x1b[", "\x1b[1;5", "\xc3", "\x1b\xc3", "\x1b]11;rgb:", "\x1b]11;x\x1b", "\x1b\x1b["} {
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
		{"\x1b[200~ab\x1b[20", waitNone, []keys.Key{pasted(rk("a")), pasted(rk("b"))}, 4, []keys.Key{
			pasted(rk("a")), pasted(rk("b")), pasted(escape), pasted(rk("[")), pasted(rk("2")), pasted(rk("0")),
		}},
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
		"a":         rk("a"),
		"alt+a":     alt(rk("a")),
		"enter":     {Code: keys.Enter},
		"ctrl+c":    {Code: keys.CtrlC},
		"alt+up":    alt(keys.Key{Code: keys.Up}),
		"backspace": {Code: keys.Backspace},
		"b":         pasted(rk("b")),
	}

	for want, key := range tests {
		if got := key.String(); got != want {
			t.Errorf("%#v.String() = %q; want %q", key, got, want)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte("a\x1b[1;5C\x1b]11;rgb:0/0/0\x07\x1b[200~x\x1b[201~"), uint8(3))

	f.Fuzz(func(t *testing.T, input []byte, split uint8) {
		var p parser

		cut := min(int(split), len(input))

		_, n := p.parse(input[:cut], flushNone)
		if n > cut {
			t.Fatalf("parse(%q, false) consumed %d bytes of %d", input[:cut], n, cut)
		}

		rest := slices.Concat(input[n:cut], input[cut:])

		_, n = p.parse(rest, flushEOF)
		if n != len(rest) {
			t.Fatalf("parse(%q, true) consumed %d bytes; want %d", rest, n, len(rest))
		}
	})
}
