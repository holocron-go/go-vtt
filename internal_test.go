package vtt

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsASCIIWhitespace(t *testing.T) {
	for _, c := range []byte("\t\n\f\r ") {
		assert.True(t, isASCIIWhitespace(c), "%q", c)
		assert.True(t, isASCIIWhitespace(rune(c)), "%q", c)
	}
	for _, c := range []byte("\v\x00a0\x85\xa0") {
		assert.False(t, isASCIIWhitespace(c), "%q", c)
	}
	// runes past ASCII are not truncated to a byte.
	for _, r := range []rune{'\v', '\u0085', '\u00a0', '\u0109', '\u0120', '\u3000', 0x10020} {
		assert.False(t, isASCIIWhitespace(r), "%U", r)
	}
	assert.True(t, isASCIIDigit('7') && isASCIIDigit(rune('7')))
	assert.False(t, isASCIIDigit(rune(0x137)) || isASCIIAlphanumeric(rune(0x161)))
	assert.Equal(t, []string{"a\u0120b", "c"}, splitOnASCIIWhitespace(" a\u0120b\tc "))
}

func TestParseLineNumber(t *testing.T) {
	for _, s := range []string{"", "-", ".", "1.", ".1", "1-", "1..2", "a"} {
		_, ok := parseLineNumber(s)
		assert.False(t, ok, "%q", s)
	}
	n, ok := parseLineNumber("-1.5")
	assert.True(t, ok)
	assert.Equal(t, -1.5, n)
}
