package vtt_test

import (
	"runtime/debug"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	vtt "github.com/holocron-go/go-vtt"
)

// shape is a node as a test writes it, of no parents.
type shape struct {
	Type     vtt.NodeType
	Classes  []string
	Language string
	Value    string
	Children []shape
	Time     int64
}

func shapeOf(n *vtt.Node) shape {
	s := shape{Type: n.Type, Classes: n.Classes, Language: n.Language, Value: n.Value, Time: n.Timestamp.Milliseconds()}
	for _, child := range n.Children {
		s.Children = append(s.Children, shapeOf(child))
	}

	return s
}

func text(value string) shape { return shape{Type: vtt.TextNode, Value: value} }

func root(children ...shape) shape { return shape{Type: vtt.RootNode, Children: children} }

func checkParents(t *testing.T, n *vtt.Node) {
	t.Helper()
	for _, child := range n.Children {
		assert.Same(t, n, child.Parent)
		checkParents(t, child)
	}
}

func TestParseCueText(t *testing.T) {
	cases := map[string]shape{
		"":           {Type: vtt.RootNode},
		"plain text": root(text("plain text")),
		"<i>a</i><b>b</b><u>c</u>": root(
			shape{Type: vtt.ItalicNode, Children: []shape{text("a")}},
			shape{Type: vtt.BoldNode, Children: []shape{text("b")}},
			shape{Type: vtt.UnderlineNode, Children: []shape{text("c")}},
		),
		"<c.a..b.>x</c>": root(shape{Type: vtt.ClassNode, Classes: []string{"a", "b"}, Children: []shape{text("x")}}),
		"<v.loud  Roger \t Smith >hi": root(
			shape{Type: vtt.VoiceNode, Classes: []string{"loud"}, Value: "Roger Smith", Children: []shape{text("hi")}},
		),
		"<v>x</v>":         root(shape{Type: vtt.VoiceNode, Children: []shape{text("x")}}),
		"<v\nA>x":          root(shape{Type: vtt.VoiceNode, Value: "A", Children: []shape{text("x")}}),
		"<v.c\nA>x":        root(shape{Type: vtt.VoiceNode, Classes: []string{"c"}, Value: "A", Children: []shape{text("x")}}),
		"<v A&amp;B&gt;>x": root(shape{Type: vtt.VoiceNode, Value: "A&B>", Children: []shape{text("x")}}),
		"<lang en>a<i>b</i></lang>c<i>d</i>": root(
			shape{Type: vtt.LanguageNode, Language: "en", Children: []shape{
				text("a"), {Type: vtt.ItalicNode, Language: "en", Children: []shape{text("b")}},
			}},
			text("c"),
			shape{Type: vtt.ItalicNode, Children: []shape{text("d")}},
		),
		"<lang>a</lang>": root(shape{Type: vtt.LanguageNode, Children: []shape{text("a")}}),
		"<ruby>漢<rt>kan</rt>字<rt>ji</ruby>after": root(
			shape{Type: vtt.RubyNode, Children: []shape{
				text("漢"), {Type: vtt.RubyTextNode, Children: []shape{text("kan")}},
				text("字"), {Type: vtt.RubyTextNode, Children: []shape{text("ji")}},
			}},
			text("after"),
		),
		"<rt>a</rt>":        root(text("a")),
		"a<x>b</x>c":        root(text("a"), text("b"), text("c")),
		"<b>a</i>b</b>c":    root(shape{Type: vtt.BoldNode, Children: []shape{text("a"), text("b")}}, text("c")),
		"<b><i>a</b>b":      root(shape{Type: vtt.BoldNode, Children: []shape{{Type: vtt.ItalicNode, Children: []shape{text("a"), text("b")}}}}),
		"</b>a":             root(text("a")),
		"<B>a":              root(text("a")),
		"<>a< >b<.c>d</ >e": root(text("a"), text("b"), text("d"), text("e")),
		"<b":                root(shape{Type: vtt.BoldNode}),
		"<b.c":              root(shape{Type: vtt.BoldNode, Classes: []string{"c"}}),
		"<v a":              root(shape{Type: vtt.VoiceNode, Value: "a"}),
		"<":                 {Type: vtt.RootNode},
		"a<":                root(text("a")),
		"a</b":              root(text("a")),
		"a<1":               root(text("a")),
		"a > b":             root(text("a > b")),
		"<00:01.000>a<1:00:00.000>b": root(
			shape{Type: vtt.TimestampNode, Time: 1000}, text("a"),
			shape{Type: vtt.TimestampNode, Time: 3_600_000}, text("b"),
		),
		"<00:01.000 >a<00:01.000x>b<0>c": root(text("a"), text("b"), text("c")),
		"<i.x\ty>a":                      root(shape{Type: vtt.ItalicNode, Classes: []string{"x"}, Children: []shape{text("a")}}),
	}
	for input, want := range cases {
		n := vtt.ParseCueText(input)
		assert.Equal(t, want, shapeOf(n), "%q", input)
		assert.Nil(t, n.Parent)
		checkParents(t, n)
	}
}

func TestParseCueText_CharacterReferences(t *testing.T) {
	cases := map[string]string{
		"&amp;&lt;&gt;&nbsp;&lrm;&rlm;": "&<>\u00a0\u200e\u200f",
		"&amp &lt":                      "& <",
		"&notit;":                       "¬it;",
		"&notin;":                       "∉",
		"&bogus; &":                     "&bogus; &",
		"& b &<i>x</i>":                 "& b &x",
		"&&amp;":                        "&&",
		"&#65;&#x42;&#X43;&#68":         "ABCD",
		"&#; &#x; &#xg":                 "&#; &#x; &#xg",
		"&#0;&#xD800;&#x110000;":        "\uFFFD\uFFFD\uFFFD",
		"&#99999999999999999999999;":    "\uFFFD",
		"&#x80;&#x9F;&#x81;":            "\u20AC\u0178\u0081",
		"&#128512;&#x1F600":             "😀😀",
		"&frac12;&sup2":                 "½²",
		"&NotEqualTilde;":               "\u2242\u0338",
	}
	for input, want := range cases {
		assert.Equal(t, want, vtt.ParseCueText(input).Text(), "%q", input)
	}
}

func TestParseCueText_InvalidUTF8(t *testing.T) {
	assert.Equal(t, "a\uFFFDb", vtt.ParseCueText("a\xE2\x82b").Text())
}

func TestParseCueTextLanguage(t *testing.T) {
	n := vtt.ParseCueTextLanguage("<i>a</i><lang fr>b</lang><lang de>c", "en")
	assert.Equal(t, shape{Type: vtt.RootNode, Language: "en", Children: []shape{
		{Type: vtt.ItalicNode, Language: "en", Children: []shape{text("a")}},
		{Type: vtt.LanguageNode, Language: "fr", Children: []shape{text("b")}},
		{Type: vtt.LanguageNode, Language: "de", Children: []shape{text("c")}},
	}}, shapeOf(n))

	assert.Empty(t, vtt.ParseCueText("<i>a</i>").Children[0].Language)
}

func TestNode_Text(t *testing.T) {
	n := vtt.ParseCueText("<v.loud Roger>Hello</v> &lt;you&gt; &amp; <00:00:01.000><i>me</i>")
	assert.Equal(t, "Hello <you> & me", n.Text())
	assert.Equal(t, "Hello", n.Children[0].Text())

	ruby := vtt.ParseCueText("<ruby>漢<rt>kan</rt>字<rt>ji</rt></ruby>!")
	assert.Equal(t, "漢kan字ji!", ruby.Text())
	assert.Equal(t, "漢字!", ruby.ChapterTitle())

	cue := vtt.NewCue(0, 0, "<b>x</b>")
	assert.Equal(t, "x", cue.Nodes().Text())
}

func TestNode_HTML(t *testing.T) {
	n := vtt.ParseCueText("<c.x.y>a</c><v Ro&quot;ger>b</v><lang en-US>c</lang>" +
		"<ruby>d<rt>e</rt></ruby><i>f</i><b>g</b><u>h</u><01:02:03.004>&nbsp;&lt;&amp;&gt;")
	assert.Equal(t, `<span class="x y">a</span><span title="Ro&quot;ger">b</span><span lang="en-US">c</span>`+
		`<ruby>d<rt>e</rt></ruby><i>f</i><b>g</b><u>h</u><?timestamp 01:02:03.004>&nbsp;&lt;&amp;&gt;`, n.HTML())

	assert.Equal(t, `<span class="a" title="&lt;&amp;&nbsp;">&gt;</span>`, vtt.ParseCueText("<v.a <&amp;&nbsp;>>").HTML())
	assert.Equal(t, "a", vtt.ParseCueText("a").Children[0].HTML())
}

func TestNodeType_String(t *testing.T) {
	assert.Equal(t, "Root", vtt.RootNode.String())
	assert.Equal(t, "RubyText", vtt.RubyTextNode.String())
	assert.Equal(t, "Timestamp", vtt.TimestampNode.String())
	assert.Equal(t, "NodeType(42)", vtt.NodeType(42).String())
}

func TestParseCueText_Text(t *testing.T) {
	require.Equal(t, "a\nb", vtt.ParseCueText("a\nb").Text())
}

// TestNode_DeepNesting is of a tree deeper than the goroutine stack would
// allow a recursive walk of, which would overflow it beyond recovery.
func TestNode_DeepNesting(t *testing.T) {
	defer debug.SetMaxStack(debug.SetMaxStack(4 << 20))

	const depth = 200_000
	n := vtt.ParseCueText(strings.Repeat("<b>", depth) + "x" + strings.Repeat("</b>", depth) + "<ruby><rt>y")
	assert.Equal(t, "xy", n.Text())
	assert.Equal(t, "x", n.ChapterTitle())
	assert.Equal(t, strings.Repeat("<b>", depth)+"x"+strings.Repeat("</b>", depth)+"<ruby><rt>y</rt></ruby>", n.HTML())

	unclosed := vtt.ParseCueText(strings.Repeat("<b>", depth))
	assert.Empty(t, unclosed.Text())
	assert.Equal(t, strings.Repeat("<b>", depth)+strings.Repeat("</b>", depth), unclosed.HTML())
}

// recursiveText is Text as a recursive walk, which FuzzParseCueText checks
// Text against.
func recursiveText(n *vtt.Node, skipRubyText bool) string {
	switch {
	case n.Type == vtt.TextNode:
		return n.Value
	case skipRubyText && n.Type == vtt.RubyTextNode:
		return ""
	}
	var sb strings.Builder
	for _, child := range n.Children {
		sb.WriteString(recursiveText(child, skipRubyText))
	}

	return sb.String()
}
