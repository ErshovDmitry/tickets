package domain

import (
	"strings"
	"unicode/utf8"
)

const (
	c0Last, del                   = 0x1f, 0x7f
	c1First, c1Last               = 0x80, 0x9f
	zeroWidthFirst, zeroWidthLast = 0x200b, 0x200f
	bidiFirst, bidiLast           = 0x202a, 0x202e
	joinerFirst, joinerLast       = 0x2060, 0x2064
	isolateFirst, isolateLast     = 0x2066, 0x2069
	byteOrderMark                 = 0xfeff

	hexDigits                     = "0123456789abcdef"
	hexNibbleShift, hexNibbleMask = 4, 0x0f
)

// WHY: a ticket body is untrusted text and the terminal interprets what it
// receives, so C0/DEL, C1, bidi and zero-width format runes and invalid UTF-8
// become visible escapes before they reach a writer; LF and TAB stay.
func EscapeControl(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			writeHexByte(&b, s[i])
		case r == '\n' || r == '\t' || !needsEscape(r):
			b.WriteString(s[i : i+size])
		case r <= del:
			writeHexByte(&b, s[i])
		default:
			writeHexRune(&b, r)
		}
		i += size
	}
	return b.String()
}

func needsEscape(r rune) bool {
	switch {
	case r <= c0Last, r == del:
		return true
	case r >= c1First && r <= c1Last,
		r >= zeroWidthFirst && r <= zeroWidthLast,
		r >= bidiFirst && r <= bidiLast,
		r >= joinerFirst && r <= joinerLast,
		r >= isolateFirst && r <= isolateLast,
		r == byteOrderMark:
		return true
	}
	return false
}

func writeHexByte(b *strings.Builder, v byte) {
	b.WriteString(`\x`)
	b.WriteByte(hexDigits[v>>hexNibbleShift])
	b.WriteByte(hexDigits[v&hexNibbleMask])
}

func writeHexRune(b *strings.Builder, r rune) {
	b.WriteString(`\u`)
	for shift := 3 * hexNibbleShift; shift >= 0; shift -= hexNibbleShift {
		b.WriteByte(hexDigits[(r>>uint(shift))&hexNibbleMask])
	}
}
