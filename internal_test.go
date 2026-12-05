package vtt

import (
	"strings"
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

func TestCollapseASCIIWhitespace(t *testing.T) {
	for s, want := range map[string]string{
		"":                 "",
		"Roger Smith":      "Roger Smith",
		"a":                "a",
		" a":               "a",
		"a ":               "a",
		"a  b":             "a b",
		"a\tb":             "a b",
		"\na b":            "a b",
		" \t ":             "",
		"a\u3000b c":       "a\u3000b c",
		" Roger \t Smith ": "Roger Smith",
	} {
		assert.Equal(t, want, collapseASCIIWhitespace(s), "%q", s)
		assert.Equal(t, strings.Join(splitOnASCIIWhitespace(s), " "), collapseASCIIWhitespace(s), "%q", s)
	}
}

// countNodes is the number of the nodes of the tree of root.
func countNodes(root *Node) int {
	n := 1
	for _, child := range root.Children {
		n += countNodes(child)
	}

	return n
}

func TestMaxCueTextNodes(t *testing.T) {
	// the count is exact for the tags that make a node.
	for _, s := range []string{
		"", "a", "<b>", "<b>x</b>", "a<i>b</i>c", "<c.a.b>x</c><v A>y", "&amp;<b>&lt;</b>&",
		"<ruby>漢<rt>kan</rt></ruby>", "a<00:00:01.000>b", "<b", "</", "x</b", "<v a<b>x",
	} {
		assert.Equal(t, countNodes(ParseCueText(s)), maxCueTextNodes(s), "%q", s)
	}
	// and an upper bound for the others.
	for _, s := range []string{"<x>a</x>", "<rt>a", "<>", "<", "<0>a", "</b></b>"} {
		assert.GreaterOrEqual(t, maxCueTextNodes(s), countNodes(ParseCueText(s)), "%q", s)
	}
}

func FuzzMaxCueTextNodes(f *testing.F) {
	for _, s := range []string{"<i>a</i>", "<v.c A&amp;B>x</v>", "<ruby>a<rt>b</ruby>", "<b<c>>", "a<0:0>\xff<"} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, s string) {
		root := ParseCueText(s)
		assert.GreaterOrEqual(t, maxCueTextNodes(decodeUTF8(s)), countNodes(root))
	})
}

func TestTextBuffer(t *testing.T) {
	b := textBuffer{input: "abcdef"}
	b.add(1)
	b.add(2)
	assert.Equal(t, "bc", b.String())
	// a character that is not next to the run is copied.
	b.add(4)
	b.copy().WriteString("!")
	b.add(5)
	assert.Equal(t, "bce!f", b.String())
	assert.Equal(t, 5, b.len())
	b.reset()
	assert.Equal(t, 0, b.len())
	b.add(0)
	assert.Equal(t, "a", b.String())
}
