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
	"\x1b[3~":     {Code: keys.Delete},
	"\x1b[3;3~":   {Code: keys.Delete, AltPressed: true},
	"\x1b[1~":     {Code: keys.Home},
	"\x1b[1;3H":   {Code: keys.Home, AltPressed: true},
	"\x1b[4~":     {Code: keys.End},
	"\x1b[1;3F":   {Code: keys.End, AltPressed: true},
	"\x1b[5~":     {Code: keys.PgUp},
	"\x1b[5;3~":   {Code: keys.PgUp, AltPressed: true},
	"\x1b[6~":     {Code: keys.PgDown},
	"\x1b[6;3~":   {Code: keys.PgDown, AltPressed: true},
	"\x1b[7~":     {Code: keys.Home},
	"\x1b[8~":     {Code: keys.End},
	"\x1bOH":      {Code: keys.Home},
	"\x1bOF":      {Code: keys.End},
	"\x1b[P":      {Code: keys.Delete}, // st outside of application keypad mode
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

// escapeSequences holds every multi-byte input sequence that maps to a single key,
// keyed by its raw bytes. It merges sequences and hexCodes.
var escapeSequences, escapePrefixes, maxSequenceLen = buildSequenceTables()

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

var (
	pasteStart = []byte("\x1b[200~")
	pasteEnd   = []byte("\x1b[201~")
)

// tokenKind says what a token at the start of the input is.
type tokenKind int

const (
	// tokenKey is a key press.
	tokenKey tokenKind = iota
	// tokenIgnored is input that is not a key press: a terminal answer such as
	// a cursor position report, device attributes or an OSC color reply, an
	// unknown escape sequence, or bytes that are not valid UTF-8.
	tokenIgnored
	// tokenPasteStart and tokenPasteEnd are the bracketed paste markers.
	tokenPasteStart
	tokenPasteEnd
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

	inPaste    bool
	lastWasCR  bool
	keys       []keys.Key
	group      []rune
	groupPaste bool
}

// parse returns the key presses in input and the number of bytes it consumed.
//
// If atEOF is false and input ends in the middle of an escape sequence or a
// UTF-8 encoded rune, parse stops before it, and the caller passes the rest
// again together with more input. If atEOF is true, parse consumes all input
// and treats a cut off sequence as the keys it starts with: a lone "\x1b" is
// the Escape key.
func (p *parser) parse(input []byte, atEOF bool) ([]keys.Key, int) {
	p.keys = nil
	pos := 0

	for pos < len(input) {
		if p.inPaste {
			n := p.pasted(input[pos:], atEOF)
			if n == 0 {
				break
			}

			pos += n

			continue
		}

		key, kind, n := nextToken(input[pos:], atEOF)
		if n == 0 {
			break
		}

		pos += n

		switch kind {
		case tokenKey:
			p.add(key)
		case tokenPasteStart:
			p.inPaste = true
		case tokenIgnored, tokenPasteEnd:
		}
	}

	p.flush()

	return p.keys, pos
}

// pasted consumes text inside a bracketed paste up to and including the end
// marker. Every key it adds is flagged as pasted.
func (p *parser) pasted(input []byte, atEOF bool) int {
	text := input
	end := bytes.Index(input, pasteEnd)

	switch {
	case end >= 0:
		text = input[:end]
	case !atEOF:
		// Keep back a possible start of the end marker.
		for i := max(0, len(input)-len(pasteEnd)+1); i < len(input); i++ {
			if bytes.HasPrefix(pasteEnd, input[i:]) {
				text = input[:i]

				break
			}
		}
	}

	pos := 0

	for pos < len(text) {
		rest := text[pos:]
		if !atEOF && end < 0 && !utf8.FullRune(rest) {
			break
		}

		r, size := utf8.DecodeRune(rest)
		pos += size

		if r == utf8.RuneError && size <= 1 {
			continue
		}

		key := runeKey(r)
		key.Paste = true
		p.add(key)
	}

	if end >= 0 && pos == len(text) {
		p.inPaste = false

		return pos + len(pasteEnd)
	}

	return pos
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
		if len(p.group) > 0 && p.groupPaste != key.Paste {
			p.flush()
		}

		p.group = append(p.group, key.Runes...)
		p.groupPaste = key.Paste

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

	key := keys.Key{Code: keys.RuneKey, Runes: p.group, Paste: p.groupPaste}
	if len(p.group) == 1 && p.group[0] == ' ' {
		key.Code = keys.Space
	}

	p.keys = append(p.keys, key)
	p.group = nil
}

// nextToken parses the token at the start of input and returns its length. A
// length of zero means that input ends in the middle of the token and atEOF is
// false. If atEOF is true, the length is never zero for non-empty input.
func nextToken(input []byte, atEOF bool) (keys.Key, tokenKind, int) {
	if key, n, ok := matchSequence(input); ok {
		return key, tokenKey, n
	}

	if !atEOF && escapePrefixes[string(input)] {
		return keys.Key{}, tokenKey, 0
	}

	if input[0] != internal.KeyEscape {
		return decodeRune(input, atEOF)
	}

	if len(input) == 1 {
		if !atEOF {
			return keys.Key{}, tokenKey, 0
		}

		return keys.Key{Code: keys.Escape}, tokenKey, 1
	}

	switch input[1] {
	case '[':
		return controlSequence(input, atEOF)
	case ']', 'P', 'X', '^', '_':
		return controlString(input, atEOF)
	case internal.KeyEscape:
		if len(input) > 2 && (input[2] == '[' || input[2] == 'O') {
			// Escape followed by an escape sequence is the key typed with alt.
			key, kind, n := nextToken(input[1:], atEOF)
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
	key, kind, n := decodeRune(input[1:], atEOF)
	if n == 0 {
		return key, kind, 0
	}

	if kind != tokenKey {
		return keys.Key{Code: keys.Escape}, tokenKey, 1
	}

	key.AltPressed = true

	return key, tokenKey, n + 1
}

// decodeRune parses the UTF-8 encoded rune at the start of input.
func decodeRune(input []byte, atEOF bool) (keys.Key, tokenKind, int) {
	if !atEOF && !utf8.FullRune(input) {
		return keys.Key{}, tokenKey, 0
	}

	r, size := utf8.DecodeRune(input)
	if r == utf8.RuneError && size <= 1 {
		return keys.Key{}, tokenIgnored, 1
	}

	return runeKey(r), tokenKey, size
}

// controlSequence parses a CSI sequence: "\x1b[", parameter bytes, intermediate
// bytes and a final byte. Known sequences were matched before, so a complete
// sequence here is a paste marker or something to ignore, such as a cursor
// position report or a device attributes answer. Input that breaks the syntax
// is alt+[ followed by the rest as typed keys.
func controlSequence(input []byte, atEOF bool) (keys.Key, tokenKind, int) {
	altBracket := keys.Key{Code: keys.RuneKey, Runes: []rune{'['}, AltPressed: true}
	i := 2

	for i < len(input) && input[i] >= 0x30 && input[i] <= 0x3f {
		i++
	}

	for i < len(input) && input[i] >= 0x20 && input[i] <= 0x2f {
		i++
	}

	switch {
	case i == len(input) && !atEOF:
		return keys.Key{}, tokenKey, 0
	case i == len(input) || input[i] < 0x40 || input[i] > 0x7e:
		return altBracket, tokenKey, 2
	}

	switch seq := input[:i+1]; {
	case bytes.Equal(seq, pasteStart):
		return keys.Key{}, tokenPasteStart, len(seq)
	case bytes.Equal(seq, pasteEnd):
		return keys.Key{}, tokenPasteEnd, len(seq)
	default:
		return keys.Key{}, tokenIgnored, len(seq)
	}
}

// controlString parses an OSC, DCS, SOS, PM or APC string, which terminals use
// to answer queries such as the OSC 11 background color. A string ends with BEL
// or with ST ("\x1b\\"). An escape that does not start ST aborts the string. A
// string that never ends is alt plus its introducer followed by the rest as
// typed keys.
func controlString(input []byte, atEOF bool) (keys.Key, tokenKind, int) {
	altIntroducer := keys.Key{Code: keys.RuneKey, Runes: []rune{rune(input[1])}, AltPressed: true}

	for i := 2; i < len(input); i++ {
		switch input[i] {
		case internal.KeyBELL:
			return keys.Key{}, tokenIgnored, i + 1
		case internal.KeyEscape:
			switch {
			case i+1 < len(input) && input[i+1] == '\\':
				return keys.Key{}, tokenIgnored, i + 2
			case i+1 == len(input) && !atEOF:
				return keys.Key{}, tokenKey, 0
			case i == 2:
				return altIntroducer, tokenKey, 2
			default:
				return keys.Key{}, tokenIgnored, i
			}
		}
	}

	if !atEOF {
		return keys.Key{}, tokenKey, 0
	}

	return altIntroducer, tokenKey, 2
}

// matchSequence returns the key for the longest known escape sequence at the
// start of input.
func matchSequence(input []byte) (keys.Key, int, bool) {
	for n := min(len(input), maxSequenceLen); n >= 1; n-- {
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
