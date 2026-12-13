package keyboard

import (
	"bytes"
	"encoding/hex"
	"unicode/utf8"

	"atomicgo.dev/keyboard/internal"
	"atomicgo.dev/keyboard/keys"
)

// Sequence mappings.
var sequences = map[string]keys.Key{
	// Arrow keys
	"\x1b[A":     {Code: keys.Up},
	"\x1b[B":     {Code: keys.Down},
	"\x1b[C":     {Code: keys.Right},
	"\x1b[D":     {Code: keys.Left},
	"\x1b[1;2A":  {Code: keys.ShiftUp},
	"\x1b[1;2B":  {Code: keys.ShiftDown},
	"\x1b[1;2C":  {Code: keys.ShiftRight},
	"\x1b[1;2D":  {Code: keys.ShiftLeft},
	"\x1b[OA":    {Code: keys.ShiftUp},
	"\x1b[OB":    {Code: keys.ShiftDown},
	"\x1b[OC":    {Code: keys.ShiftRight},
	"\x1b[OD":    {Code: keys.ShiftLeft},
	"\x1b[a":     {Code: keys.ShiftUp},
	"\x1b[b":     {Code: keys.ShiftDown},
	"\x1b[c":     {Code: keys.ShiftRight},
	"\x1b[d":     {Code: keys.ShiftLeft},
	"\x1b[1;3A":  {Code: keys.Up, AltPressed: true},
	"\x1b[1;3B":  {Code: keys.Down, AltPressed: true},
	"\x1b[1;3C":  {Code: keys.Right, AltPressed: true},
	"\x1b[1;3D":  {Code: keys.Left, AltPressed: true},
	"\x1b\x1b[A": {Code: keys.Up, AltPressed: true},
	"\x1b\x1b[B": {Code: keys.Down, AltPressed: true},
	"\x1b\x1b[C": {Code: keys.Right, AltPressed: true},
	"\x1b\x1b[D": {Code: keys.Left, AltPressed: true},
	"\x1b[1;4A":  {Code: keys.ShiftUp, AltPressed: true},
	"\x1b[1;4B":  {Code: keys.ShiftDown, AltPressed: true},
	"\x1b[1;4C":  {Code: keys.ShiftRight, AltPressed: true},
	"\x1b[1;4D":  {Code: keys.ShiftLeft, AltPressed: true},
	"\x1b\x1b[a": {Code: keys.ShiftUp, AltPressed: true},
	"\x1b\x1b[b": {Code: keys.ShiftDown, AltPressed: true},
	"\x1b\x1b[c": {Code: keys.ShiftRight, AltPressed: true},
	"\x1b\x1b[d": {Code: keys.ShiftLeft, AltPressed: true},
	"\x1b[1;5A":  {Code: keys.CtrlUp},
	"\x1b[1;5B":  {Code: keys.CtrlDown},
	"\x1b[1;5C":  {Code: keys.CtrlRight},
	"\x1b[1;5D":  {Code: keys.CtrlLeft},
	"\x1b[Oa":    {Code: keys.CtrlUp, AltPressed: true},
	"\x1b[Ob":    {Code: keys.CtrlDown, AltPressed: true},
	"\x1b[Oc":    {Code: keys.CtrlRight, AltPressed: true},
	"\x1b[Od":    {Code: keys.CtrlLeft, AltPressed: true},
	"\x1b[1;6A":  {Code: keys.CtrlShiftUp},
	"\x1b[1;6B":  {Code: keys.CtrlShiftDown},
	"\x1b[1;6C":  {Code: keys.CtrlShiftRight},
	"\x1b[1;6D":  {Code: keys.CtrlShiftLeft},
	"\x1b[1;7A":  {Code: keys.CtrlUp, AltPressed: true},
	"\x1b[1;7B":  {Code: keys.CtrlDown, AltPressed: true},
	"\x1b[1;7C":  {Code: keys.CtrlRight, AltPressed: true},
	"\x1b[1;7D":  {Code: keys.CtrlLeft, AltPressed: true},
	"\x1b[1;8A":  {Code: keys.CtrlShiftUp, AltPressed: true},
	"\x1b[1;8B":  {Code: keys.CtrlShiftDown, AltPressed: true},
	"\x1b[1;8C":  {Code: keys.CtrlShiftRight, AltPressed: true},
	"\x1b[1;8D":  {Code: keys.CtrlShiftLeft, AltPressed: true},

	// Miscellaneous keys
	"\x1b[Z":      {Code: keys.ShiftTab},
	"\x1b[27u":    {Code: keys.Escape}, // kitty keyboard protocol
	"\x1b[2~":     {Code: keys.Insert},
	"\x1b[2;3~":   {Code: keys.Insert, AltPressed: true},
	"\x1b[3~":     {Code: keys.Delete},
	"\x1b[3;3~":   {Code: keys.Delete, AltPressed: true},
	"\x1b[3;5~":   {Code: keys.CtrlDelete},
	"\x1b[3;7~":   {Code: keys.CtrlDelete, AltPressed: true},
	"\x1b[3^":     {Code: keys.CtrlDelete}, // urxvt
	"\x1b[1~":     {Code: keys.Home},
	"\x1b[1;3H":   {Code: keys.Home, AltPressed: true},
	"\x1b[1;5H":   {Code: keys.CtrlHome},
	"\x1b[1;7H":   {Code: keys.CtrlHome, AltPressed: true},
	"\x1b[7^":     {Code: keys.CtrlHome}, // urxvt
	"\x1b[4~":     {Code: keys.End},
	"\x1b[1;3F":   {Code: keys.End, AltPressed: true},
	"\x1b[1;5F":   {Code: keys.CtrlEnd},
	"\x1b[1;7F":   {Code: keys.CtrlEnd, AltPressed: true},
	"\x1b[8^":     {Code: keys.CtrlEnd}, // urxvt
	"\x1b[5~":     {Code: keys.PgUp},
	"\x1b[5;3~":   {Code: keys.PgUp, AltPressed: true},
	"\x1b[6~":     {Code: keys.PgDown},
	"\x1b[6;3~":   {Code: keys.PgDown, AltPressed: true},
	"\x1b[7~":     {Code: keys.Home},
	"\x1b[8~":     {Code: keys.End},
	"\x1bOH":      {Code: keys.Home},
	"\x1bOF":      {Code: keys.End},
	"\x1bOM":      {Code: keys.Enter},  // keypad in application mode
	"\x1b[P":      {Code: keys.Delete}, // st outside of application keypad mode
	"\x1b\x1b[2~": {Code: keys.Insert, AltPressed: true},
	"\x1b\x1b[3~": {Code: keys.Delete, AltPressed: true},
	"\x1b\x1b[5~": {Code: keys.PgUp, AltPressed: true},
	"\x1b\x1b[6~": {Code: keys.PgDown, AltPressed: true},
	"\x1b\x1b[7~": {Code: keys.Home, AltPressed: true},
	"\x1b\x1b[8~": {Code: keys.End, AltPressed: true},

	// Function keys
	"\x1bOP":     {Code: keys.F1},
	"\x1bOQ":     {Code: keys.F2},
	"\x1bOR":     {Code: keys.F3},
	"\x1bOS":     {Code: keys.F4},
	"\x1b[15~":   {Code: keys.F5},
	"\x1b[17~":   {Code: keys.F6},
	"\x1b[18~":   {Code: keys.F7},
	"\x1b[19~":   {Code: keys.F8},
	"\x1b[20~":   {Code: keys.F9},
	"\x1b[21~":   {Code: keys.F10},
	"\x1b[23~":   {Code: keys.F11},
	"\x1b[24~":   {Code: keys.F12},
	"\x1b[1;2P":  {Code: keys.F13},
	"\x1b[1;2Q":  {Code: keys.F14},
	"\x1b[1;2R":  {Code: keys.F15},
	"\x1b[1;2S":  {Code: keys.F16},
	"\x1b[15;2~": {Code: keys.F17},
	"\x1b[17;2~": {Code: keys.F18},
	"\x1b[18;2~": {Code: keys.F19},
	"\x1b[19;2~": {Code: keys.F20},

	// Function keys with the alt modifier
	"\x1b[1;3P":  {Code: keys.F1, AltPressed: true},
	"\x1b[1;3Q":  {Code: keys.F2, AltPressed: true},
	"\x1b[1;3R":  {Code: keys.F3, AltPressed: true},
	"\x1b[1;3S":  {Code: keys.F4, AltPressed: true},
	"\x1b[15;3~": {Code: keys.F5, AltPressed: true},
	"\x1b[17;3~": {Code: keys.F6, AltPressed: true},
	"\x1b[18;3~": {Code: keys.F7, AltPressed: true},
	"\x1b[19;3~": {Code: keys.F8, AltPressed: true},
	"\x1b[20;3~": {Code: keys.F9, AltPressed: true},
	"\x1b[21;3~": {Code: keys.F10, AltPressed: true},
	"\x1b[23;3~": {Code: keys.F11, AltPressed: true},
	"\x1b[24;3~": {Code: keys.F12, AltPressed: true},

	// Function keys, urxvt
	"\x1b[11~": {Code: keys.F1},
	"\x1b[12~": {Code: keys.F2},
	"\x1b[13~": {Code: keys.F3},
	"\x1b[14~": {Code: keys.F4},
	"\x1b[25~": {Code: keys.F13},
	"\x1b[26~": {Code: keys.F14},
	"\x1b[28~": {Code: keys.F15},
	"\x1b[29~": {Code: keys.F16},
	"\x1b[31~": {Code: keys.F17},
	"\x1b[32~": {Code: keys.F18},
	"\x1b[33~": {Code: keys.F19},
	"\x1b[34~": {Code: keys.F20},

	// Function keys with the alt modifier, urxvt
	"\x1b\x1b[11~": {Code: keys.F1, AltPressed: true},
	"\x1b\x1b[12~": {Code: keys.F2, AltPressed: true},
	"\x1b\x1b[13~": {Code: keys.F3, AltPressed: true},
	"\x1b\x1b[14~": {Code: keys.F4, AltPressed: true},
	"\x1b\x1b[25~": {Code: keys.F13, AltPressed: true},
	"\x1b\x1b[26~": {Code: keys.F14, AltPressed: true},
	"\x1b\x1b[28~": {Code: keys.F15, AltPressed: true},
	"\x1b\x1b[29~": {Code: keys.F16, AltPressed: true},
	"\x1b\x1b[31~": {Code: keys.F17, AltPressed: true},
	"\x1b\x1b[32~": {Code: keys.F18, AltPressed: true},
	"\x1b\x1b[33~": {Code: keys.F19, AltPressed: true},
	"\x1b\x1b[34~": {Code: keys.F20, AltPressed: true},
}

var hexCodes = map[string]keys.Key{
	"1b0d": {Code: keys.Enter, AltPressed: true},
	"1b7f": {Code: keys.Backspace, AltPressed: true},
	// support other backspace variants
	"1b08": {Code: keys.Backspace, AltPressed: true},
	"08":   {Code: keys.Backspace},

	// Powershell
	"1b4f41": {Code: keys.Up, AltPressed: false},
	"1b4f42": {Code: keys.Down, AltPressed: false},
	"1b4f43": {Code: keys.Right, AltPressed: false},
	"1b4f44": {Code: keys.Left, AltPressed: false},
	"1b5b46": {Code: keys.End, AltPressed: false},
	"1b5b48": {Code: keys.Home, AltPressed: false},
}

// escapeSequences holds every input sequence that maps to a single key, keyed
// by its raw bytes. It merges sequences and hexCodes. escapePrefixes holds
// every proper prefix of these sequences and longestSequence the length of the
// longest one.
var escapeSequences, escapePrefixes, longestSequence = buildSequenceTables()

func buildSequenceTables() (map[string]keys.Key, map[string]bool, int) {
	all := make(map[string]keys.Key, len(sequences)+len(hexCodes))
	for seq, key := range sequences {
		all[seq] = key
	}

	for code, key := range hexCodes {
		raw, err := hex.DecodeString(code)
		if err != nil {
			panic("keyboard: invalid hex code " + code)
		}

		all[string(raw)] = key
	}

	prefixes := make(map[string]bool)
	longest := 0

	for seq := range all {
		longest = max(longest, len(seq))

		for i := 1; i < len(seq); i++ {
			prefixes[seq[:i]] = true
		}
	}

	return all, prefixes, longest
}

// maxPasteLen is the number of bytes of pasted text that one key holds. A
// longer paste arrives as several keys, so a paste that never ends cannot take
// all memory and deliver nothing.
const maxPasteLen = 1 << 20

// maxCSILen is the length after which a CSI sequence that has not ended is
// given up. The longest sequences that terminals send, device attributes with
// many parameters, stay well below it.
const maxCSILen = 128

var (
	pasteStart = []byte("\x1b[200~")
	pasteEnd   = []byte("\x1b[201~")

	// mouseReport starts an X10 mouse report.
	mouseReport = []byte("\x1b[M")
)

// tokenKind says what a token at the start of the input is.
type tokenKind int

const (
	// tokenKey is a key press.
	tokenKey tokenKind = iota
	// tokenIgnored is input that is not a key press: a terminal answer such as
	// a cursor position report, device attributes or an OSC color reply, an
	// unknown or cut off escape sequence, or bytes that are not valid UTF-8.
	tokenIgnored
	// tokenPasteStart and tokenPasteEnd are the bracketed paste markers.
	tokenPasteStart
	tokenPasteEnd
	// tokenStringStart is the first two bytes of a control string.
	tokenStringStart

	// The remaining kinds stand for input that ends in the middle of a token.
	// Such a token has a length of zero.

	// tokenAmbiguous is input that is a key press if nothing follows it, and
	// the start of an escape sequence otherwise: a lone escape, or an escape
	// and the first byte of a sequence, which is also what alt+[ sends.
	tokenAmbiguous
	// tokenCutOff is the start of an escape sequence that is no key press on
	// its own.
	tokenCutOff
	// tokenCutOffRune is the start of a UTF-8 encoded rune.
	tokenCutOffRune
)

// flush says what a parser does with a token that the end of the input cuts off.
type flush int

const (
	// flushNone keeps the token, because more input may follow.
	flushNone flush = iota
	// flushTimeout is for input that nothing has followed for a while. An
	// ambiguous token becomes its key press and a cut off escape sequence is
	// dropped. The start of a rune and a paste that has not ended are kept,
	// because nothing but their rest can follow them.
	flushTimeout
	// flushEOF is for the end of the input. It resolves like flushTimeout and
	// drops what flushTimeout keeps.
	flushEOF
)

// wait says how long the input that a parser has not consumed waits for its
// rest before the parser is asked to flush it.
type wait int

const (
	// waitNone is for no pending input, and for input that waits for as long
	// as it takes.
	waitNone wait = iota
	// waitEscape is for a tokenAmbiguous.
	waitEscape
	// waitSequence is for a tokenCutOff.
	waitSequence
)

// parser splits raw input into key presses. It carries the state that spans
// reads, so input can be fed to it in chunks of any size.
type parser struct {
	// groupRunes combines consecutive printable runes into one RuneKey, which
	// is how fast typing and pasted text arrive from a terminal. Otherwise every
	// rune becomes its own key.
	groupRunes bool
	// lineInput delivers "\n" and "\r\n" as one keys.Enter each, as input from
	// a file or a pipe uses them to end lines.
	lineInput bool

	// wait is set by parse.
	wait wait

	inPaste bool
	// paste collects the text of a bracketed paste until its end marker arrives.
	paste []byte
	// inString is set inside a control string. Its content is skipped as it
	// arrives, so a string of any length takes no memory.
	inString  bool
	lastWasCR bool
	keys      []keys.Key
	group     []rune
}

// parse returns the key presses in input and the number of bytes it consumed.
//
// If input ends in the middle of an escape sequence, a UTF-8 encoded rune or a
// paste, parse stops before the token that is cut off, unless mode says to
// flush it. The caller passes the rest again together with more input, or
// alone with another mode once p.wait has passed.
func (p *parser) parse(input []byte, mode flush) ([]keys.Key, int) {
	p.keys = nil
	p.wait = waitNone
	pos := 0

	for pos < len(input) {
		if p.inPaste {
			n := p.pasted(input[pos:], mode == flushEOF)
			if n == 0 {
				break
			}

			pos += n

			continue
		}

		if p.inString {
			n, ended := skipString(input[pos:], mode)
			pos += n
			p.inString = !ended

			if !ended {
				break
			}

			continue
		}

		key, kind, n := nextToken(input[pos:], mode)
		if n == 0 {
			switch kind {
			case tokenAmbiguous:
				p.wait = waitEscape
			case tokenCutOff:
				p.wait = waitSequence
			default:
			}

			break
		}

		pos += n

		switch kind {
		case tokenKey:
			p.add(key)
		case tokenPasteStart:
			p.inPaste = true
		case tokenStringStart:
			p.inString = true
		default:
		}
	}

	// The end of the input ends a paste, also when no input was left to parse.
	if p.inPaste && mode == flushEOF {
		p.addPaste(true)
		p.inPaste = false
	}

	// A string that the input cut off is dropped like a cut off sequence.
	if p.inString && mode == flushNone {
		p.wait = waitSequence
	} else {
		p.inString = false
	}

	p.flush()

	return p.keys, pos
}

// pasted consumes text inside a bracketed paste up to and including the end
// marker, and returns the number of bytes it consumed. The text is collected
// and added as one key when the paste ends.
func (p *parser) pasted(input []byte, atEOF bool) int {
	text, ended := input, atEOF
	n := len(input)

	if end := bytes.Index(input, pasteEnd); end >= 0 {
		text, ended = input[:end], true
		n = end + len(pasteEnd)
	} else if !atEOF {
		// Keep back a possible start of the end marker.
		for i := max(0, len(input)-len(pasteEnd)+1); i < len(input); i++ {
			if bytes.HasPrefix(pasteEnd, input[i:]) {
				text = input[:i]
				n = i

				break
			}
		}
	}

	for len(text) > 0 {
		take := min(len(text), maxPasteLen-len(p.paste))
		p.paste = append(p.paste, text[:take]...)
		text = text[take:]

		if len(p.paste) == maxPasteLen {
			p.addPaste(false)
		}
	}

	if ended {
		p.addPaste(true)
		p.inPaste = false
	}

	return n
}

// addPaste adds the collected text of a paste as one key. Unless the paste
// has ended, the start of a rune at the end of the text stays collected,
// because the rest of the rune follows.
func (p *parser) addPaste(ended bool) {
	text := p.paste
	p.paste = nil

	if !ended {
		for i := len(text) - 1; i >= max(0, len(text)-utf8.UTFMax+1); i-- {
			if utf8.RuneStart(text[i]) {
				if !utf8.FullRune(text[i:]) {
					p.paste = append(p.paste, text[i:]...)
					text = text[:i]
				}

				break
			}
		}
	}

	runes := make([]rune, 0, len(text))

	for len(text) > 0 {
		r, size := utf8.DecodeRune(text)
		text = text[size:]

		if r != utf8.RuneError || size > 1 {
			runes = append(runes, r)
		}
	}

	if len(runes) == 0 {
		return
	}

	p.flush()
	p.keys = append(p.keys, keys.Key{Code: keys.RuneKey, Runes: runes, Paste: true})
	p.lastWasCR = false
}

// add appends a key to the result, grouping runes if the parser does that.
func (p *parser) add(key keys.Key) {
	if p.lineInput {
		cr, lf := key.Code == keys.Enter, key.Code == keys.CtrlJ
		if lf && p.lastWasCR {
			p.lastWasCR = false

			return
		}

		p.lastWasCR = cr

		if lf {
			key.Code = keys.Enter
		}
	}

	groupable := (key.Code == keys.RuneKey || key.Code == keys.Space) && !key.AltPressed
	if p.groupRunes && groupable {
		p.group = append(p.group, key.Runes...)

		return
	}

	p.flush()
	p.keys = append(p.keys, key)
}

// flush appends the grouped runes as one key.
func (p *parser) flush() {
	if len(p.group) == 0 {
		return
	}

	key := keys.Key{Code: keys.RuneKey, Runes: p.group}
	if len(p.group) == 1 && p.group[0] == ' ' {
		key.Code = keys.Space
	}

	p.keys = append(p.keys, key)
	p.group = nil
}

// nextToken parses the token at the start of input and returns its length. A
// length of zero means that input ends in the middle of the token and mode
// keeps such a token. The kind then says what the token starts.
func nextToken(input []byte, mode flush) (keys.Key, tokenKind, int) {
	if key, n, ok := matchSequence(input); ok {
		return key, tokenKey, n
	}

	if input[0] != internal.KeyEscape {
		return decodeRune(input, mode)
	}

	key, kind, n := escapeToken(input, mode)

	// Input that is a token by itself can still be the start of a known
	// sequence: "\x1bO" is alt+O and starts "\x1bOP", which is F1.
	if n > 0 && mode == flushNone && len(input) < longestSequence && escapePrefixes[string(input)] {
		if kind == tokenKey {
			return keys.Key{}, tokenAmbiguous, 0
		}

		return keys.Key{}, tokenCutOff, 0
	}

	return key, kind, n
}

// escapeToken parses a token that starts with an escape and is no known sequence.
func escapeToken(input []byte, mode flush) (keys.Key, tokenKind, int) {
	if len(input) == 1 {
		if mode == flushNone {
			return keys.Key{}, tokenAmbiguous, 0
		}

		return keys.Key{Code: keys.Escape}, tokenKey, 1
	}

	switch input[1] {
	case '[':
		return controlSequence(input, mode)
	case 'O':
		return singleShift(input, mode)
	case ']', 'P', 'X', '^', '_':
		return controlString(input, mode)
	case internal.KeyEscape:
		if len(input) == 2 && mode == flushNone {
			return keys.Key{}, tokenAmbiguous, 0
		}

		if len(input) > 2 && startsSequence(input[2]) {
			// Escape followed by an escape sequence is the key typed with alt.
			key, kind, n := nextToken(input[1:], mode)
			if n == 0 {
				return key, kind, 0
			}

			if kind == tokenKey {
				key.AltPressed = true
			}

			return key, kind, n + 1
		}
	}

	// An escape followed by another key means the key was typed with alt held down.
	key, kind, n := decodeRune(input[1:], mode)
	if n == 0 {
		return key, kind, 0
	}

	if kind != tokenKey {
		return keys.Key{Code: keys.Escape}, tokenKey, 1
	}

	key.AltPressed = true

	return key, tokenKey, n + 1
}

// startsSequence reports whether an escape followed by b starts an escape
// sequence or a control string.
func startsSequence(b byte) bool {
	switch b {
	case '[', 'O', ']', 'P', 'X', '^', '_':
		return true
	default:
		return false
	}
}

// decodeRune parses the UTF-8 encoded rune at the start of input.
func decodeRune(input []byte, mode flush) (keys.Key, tokenKind, int) {
	if mode != flushEOF && !utf8.FullRune(input) {
		return keys.Key{}, tokenCutOffRune, 0
	}

	r, size := utf8.DecodeRune(input)
	if r == utf8.RuneError && size <= 1 {
		return keys.Key{}, tokenIgnored, 1
	}

	return runeKey(r), tokenKey, size
}

// altKey returns the key for an escape followed by b and nothing that would
// make the two an escape sequence. It is the key b typed with alt.
func altKey(b byte) keys.Key {
	return keys.Key{Code: keys.RuneKey, Runes: []rune{rune(b)}, AltPressed: true}
}

// controlSequence parses a CSI sequence: "\x1b[", parameter bytes, intermediate
// bytes and a final byte. Known sequences were matched before, so a complete
// sequence here is a paste marker or something to ignore, such as a cursor
// position report or a device attributes answer. A sequence that is cut off,
// longer than maxCSILen or broken by a byte that cannot be part of it is ignored
// up to that point, unless it is nothing but its first two bytes: those are
// alt+[.
func controlSequence(input []byte, mode flush) (keys.Key, tokenKind, int) {
	end := min(len(input), maxCSILen)
	i := 2

	for i < end && input[i] >= 0x30 && input[i] <= 0x3f {
		i++
	}

	for i < end && input[i] >= 0x20 && input[i] <= 0x2f {
		i++
	}

	if i == maxCSILen {
		return keys.Key{}, tokenIgnored, i
	}

	if i == len(input) || input[i] < 0x40 || input[i] > 0x7e {
		return cutOff(input, i, mode)
	}

	switch seq := input[:i+1]; {
	case bytes.Equal(seq, pasteStart):
		return keys.Key{}, tokenPasteStart, len(seq)
	case bytes.Equal(seq, pasteEnd):
		return keys.Key{}, tokenPasteEnd, len(seq)
	case bytes.Equal(seq, mouseReport):
		return mouseReportArgs(input, mode)
	default:
		return keys.Key{}, tokenIgnored, len(seq)
	}
}

// mouseReportArgs parses the rest of an X10 mouse report: three bytes for the
// button, the column and the row follow "\x1b[M". Each is a value plus 32, so
// a control character is not part of the report.
func mouseReportArgs(input []byte, mode flush) (keys.Key, tokenKind, int) {
	const end = len("\x1b[M") + 3

	i := len(mouseReport)

	for i < min(len(input), end) && !isControl(input[i]) {
		i++
	}

	if i == end {
		return keys.Key{}, tokenIgnored, i
	}

	return cutOff(input, i, mode)
}

// singleShift parses an SS3 sequence, which function keys and the keypad in
// application mode send: "\x1bO", sometimes a modifier as parameter bytes, and
// a final byte. Known sequences were matched before, so a complete sequence
// here is ignored. A sequence that is cut off or broken is handled as in
// controlSequence, where its first two bytes alone are alt+O.
func singleShift(input []byte, mode flush) (keys.Key, tokenKind, int) {
	end := min(len(input), maxCSILen)
	i := 2

	for i < end && input[i] >= 0x30 && input[i] <= 0x3f {
		i++
	}

	if i == maxCSILen {
		return keys.Key{}, tokenIgnored, i
	}

	if i == len(input) || input[i] < 0x40 || input[i] > 0x7e {
		return cutOff(input, i, mode)
	}

	return keys.Key{}, tokenIgnored, i + 1
}

// cutOff returns the token for an escape sequence that does not continue at
// input[n], because input ends there or because the byte there cannot be part
// of the sequence.
func cutOff(input []byte, n int, mode flush) (keys.Key, tokenKind, int) {
	switch {
	case n == len(input) && mode == flushNone && n == 2:
		return keys.Key{}, tokenAmbiguous, 0
	case n == len(input) && mode == flushNone:
		return keys.Key{}, tokenCutOff, 0
	case n == 2:
		return altKey(input[1]), tokenKey, 2
	default:
		return keys.Key{}, tokenIgnored, n
	}
}

// controlString parses the start of an OSC, DCS, SOS, PM or APC string, which
// terminals use to answer queries such as the OSC 11 background color. The
// parser skips the rest of the string with skipString. The first two bytes
// alone, or before something that cannot be inside a string, are alt plus the
// second byte.
func controlString(input []byte, mode flush) (keys.Key, tokenKind, int) {
	if len(input) == 2 {
		return cutOff(input, 2, mode)
	}

	switch next := input[2]; {
	case next == internal.KeyBELL:
		return keys.Key{}, tokenStringStart, 2
	case next == internal.KeyEscape && len(input) == 3 && mode == flushNone:
		return keys.Key{}, tokenAmbiguous, 0
	case next == internal.KeyEscape && len(input) > 3 && input[3] == '\\':
		return keys.Key{}, tokenStringStart, 2
	case isControl(next):
		return altKey(input[1]), tokenKey, 2
	default:
		return keys.Key{}, tokenStringStart, 2
	}
}

// skipString returns the length of the rest of a control string at the start
// of input, and whether the string ends there. A string ends with BEL or with
// ST ("\x1b\\"), which belong to it. Any other control character aborts it and
// is parsed as input, so a string that was cut off cannot swallow Ctrl+C.
func skipString(input []byte, mode flush) (int, bool) {
	for i, b := range input {
		switch {
		case b == internal.KeyBELL:
			return i + 1, true
		case b == internal.KeyEscape && i+1 == len(input):
			// The next byte tells whether this escape starts ST.
			return i, mode != flushNone
		case b == internal.KeyEscape && input[i+1] == '\\':
			return i + 2, true
		case isControl(b):
			return i, true
		}
	}

	return len(input), false
}

// isControl reports whether b is a C0 control character or DEL.
func isControl(b byte) bool {
	return b < 0x20 || b == internal.KeyDelete
}

// matchSequence returns the key for the longest known escape sequence at the
// start of input.
func matchSequence(input []byte) (keys.Key, int, bool) {
	// Every known sequence starts with an escape, except the backspace that
	// some terminals send as "\x08".
	if input[0] != internal.KeyEscape && input[0] != internal.KeyBackspace {
		return keys.Key{}, 0, false
	}

	for n := min(len(input), longestSequence); n >= 1; n-- {
		if key, ok := escapeSequences[string(input[:n])]; ok {
			return key, n, true
		}
	}

	return keys.Key{}, 0, false
}

// runeKey returns the key for a single rune.
func runeKey(r rune) keys.Key {
	switch {
	case r == ' ':
		return keys.Key{Code: keys.Space, Runes: []rune{r}}
	case r <= internal.KeyUnitSeparator || r == internal.KeyDelete:
		return keys.Key{Code: keys.KeyCode(r)}
	default:
		return keys.Key{Code: keys.RuneKey, Runes: []rune{r}}
	}
}
