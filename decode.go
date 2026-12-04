package vtt

import (
	"strings"
	"unicode/utf8"
)

/*
decode is the input of the WebVTT parser algorithm from a string of bytes: the
bytes decoded by the UTF-8 decode of the Encoding Standard, then each NULL
replaced by U+FFFD and each CRLF pair and each remaining CR replaced by LF.

decode takes a string rather than a []byte so that ParseString parses s with no
copy of it, and ParseBytes with the one copy of string(b).

refs: https://w3c.github.io/webvtt/#webvtt-parser-algorithm
refs: https://encoding.spec.whatwg.org/#utf-8-decode
*/
func decode(text string) string {
	return decodeText(trimBOM(text))
}

// decodeText is decode of text, with no byte order mark to remove: text past
// its start, as a line of a stream.
func decodeText(text string) string {
	if !utf8.ValidString(text) {
		text = decodeUTF8(text)
	}

	if !strings.ContainsAny(text, "\x00\r") {
		return text
	}

	var sb strings.Builder
	sb.Grow(len(text))
	for i := 0; i < len(text); i++ {
		switch c := text[i]; c {
		case 0:
			sb.WriteRune(utf8.RuneError)
		case '\r':
			sb.WriteByte('\n')
			if i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
		default:
			sb.WriteByte(c)
		}
	}

	return sb.String()
}

// trimBOM removes the UTF-8 byte order mark, EF BB BF, at the start of s.
func trimBOM(s string) string {
	return strings.TrimPrefix(s, "\uFEFF")
}

// decodeUTF8 is the UTF-8 decoder of the Encoding Standard, which makes one
// U+FFFD of each maximal subpart of an ill-formed sequence, where the decoder
// of Go makes one of each byte.
//
// refs: https://encoding.spec.whatwg.org/#utf-8-decoder
func decodeUTF8(b string) string {
	var sb strings.Builder
	sb.Grow(len(b))

	var (
		codePoint    rune
		needed, seen int
		lower, upper byte = 0x80, 0xBF
	)
	for i := 0; i < len(b); i++ {
		c := b[i]
		if needed == 0 {
			switch {
			case c <= 0x7F:
				sb.WriteByte(c)
			case 0xC2 <= c && c <= 0xDF:
				needed, codePoint = 1, rune(c&0x1F)
			case 0xE0 <= c && c <= 0xEF:
				if c == 0xE0 {
					lower = 0xA0
				}
				if c == 0xED {
					upper = 0x9F
				}
				needed, codePoint = 2, rune(c&0x0F)
			case 0xF0 <= c && c <= 0xF4:
				if c == 0xF0 {
					lower = 0x90
				}
				if c == 0xF4 {
					upper = 0x8F
				}
				needed, codePoint = 3, rune(c&0x07)
			default:
				sb.WriteRune(utf8.RuneError)
			}

			continue
		}

		if c < lower || c > upper {
			// the byte starts what comes next, so it is read again.
			codePoint, needed, seen, lower, upper = 0, 0, 0, 0x80, 0xBF
			sb.WriteRune(utf8.RuneError)
			i--

			continue
		}

		lower, upper = 0x80, 0xBF
		codePoint = codePoint<<6 | rune(c&0x3F)
		seen++
		if seen == needed {
			sb.WriteRune(codePoint)
			codePoint, needed, seen = 0, 0, 0
		}
	}
	if needed != 0 {
		sb.WriteRune(utf8.RuneError)
	}

	return sb.String()
}
