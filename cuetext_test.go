package vtt_test

import (
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	vtt "github.com/holocron-go/go-vtt"
)

// shape is a node as a test writes it, of no parents.
type shape struct {
	Type     vtt.NodeType
	Classes  string
	Language string
	Value    string
	Children []shape
	Time     int64
}

func shapeOf(n *vtt.Node) shape {
	s := shapeOfNode(n)
	for child := range n.Children() {
		s.Children = append(s.Children, shapeOf(child))
	}

	return s
}

// shapeOfNode is the shape of n without its children: the Language of an
// internal node or the root.
func shapeOfNode(n *vtt.Node) shape {
	s := shape{Type: n.Type, Classes: n.Classes, Value: n.Value, Time: n.Timestamp.Milliseconds()}
	if n.Type != vtt.TextNode && n.Type != vtt.TimestampNode {
		s.Language = n.Language()
	}

	return s
}

func text(value string) shape { return shape{Type: vtt.TextNode, Value: value} }

func root(children ...shape) shape { return shape{Type: vtt.RootNode, Children: children} }

func checkParents(t *testing.T, n *vtt.Node) {
	t.Helper()
	for child := range n.Children() {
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
		"<c.a..b.>x</c>": root(shape{Type: vtt.ClassNode, Classes: "a.b", Children: []shape{text("x")}}),
		"<v.loud  Roger \t Smith >hi": root(
			shape{Type: vtt.VoiceNode, Classes: "loud", Value: "Roger Smith", Children: []shape{text("hi")}},
		),
		"<v>x</v>":         root(shape{Type: vtt.VoiceNode, Children: []shape{text("x")}}),
		"<v\nA>x":          root(shape{Type: vtt.VoiceNode, Value: "A", Children: []shape{text("x")}}),
		"<v.c\nA>x":        root(shape{Type: vtt.VoiceNode, Classes: "c", Value: "A", Children: []shape{text("x")}}),
		"<v A&amp;B&gt;>x": root(shape{Type: vtt.VoiceNode, Value: "A&B>", Children: []shape{text("x")}}),
		"<lang en>a<i>b</i></lang>c<i>d</i>": root(
			shape{Type: vtt.LanguageNode, Language: "en", Value: "en", Children: []shape{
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
		"<b.c":              root(shape{Type: vtt.BoldNode, Classes: "c"}),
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
		"<i.x\ty>a":                      root(shape{Type: vtt.ItalicNode, Classes: "x", Children: []shape{text("a")}}),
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

func TestNode_Children(t *testing.T) {
	n := vtt.ParseCueText("<i>a</i><b>b</b><u>c</u>")
	var types []vtt.NodeType
	for child := range n.Children() {
		types = append(types, child.Type)
		if child.Type == vtt.BoldNode {
			break
		}
	}
	assert.Equal(t, []vtt.NodeType{vtt.ItalicNode, vtt.BoldNode}, types)

	italic, bold := n.FirstChild, n.FirstChild.NextSibling
	italic.AppendChild(&vtt.Node{Type: vtt.TextNode, Value: "x"})
	n.AppendChild(&vtt.Node{Type: vtt.TextNode, Value: "y"})
	assert.Equal(t, "ax", italic.Text())
	assert.Equal(t, "axbcy", n.Text())
	checkParents(t, n)

	n.RemoveChild(bold)
	assert.Nil(t, bold.Parent)
	assert.Nil(t, bold.NextSibling)
	assert.Equal(t, "b", bold.Text())
	assert.Equal(t, "axcy", n.Text())
	n.RemoveChild(n.FirstChild.NextSibling.NextSibling)
	assert.Equal(t, "axc", n.Text())
	n.RemoveChild(italic)
	assert.Equal(t, "c", n.Text())
	checkParents(t, n)

	empty := &vtt.Node{}
	empty.AppendChild(bold)
	assert.Same(t, bold, empty.FirstChild)

	assert.Panics(t, func() { n.AppendChild(bold) })
	assert.Panics(t, func() { n.RemoveChild(bold) })
}

func TestNode_ClassList(t *testing.T) {
	assert.Nil(t, (&vtt.Node{}).ClassList())
	assert.Equal(t, []string{"a", "b"}, (&vtt.Node{Classes: ".a..b."}).ClassList())
	assert.Equal(t, []string{"yellow", "bg_blue"}, vtt.ParseCueText("<c.yellow.bg_blue>x").FirstChild.ClassList())
}

func TestNode_Language(t *testing.T) {
	n := vtt.ParseCueTextLanguage("<i>a</i><lang fr><b>b</b></lang>", "en")
	assert.Equal(t, "en", n.FirstChild.FirstChild.Language())
	assert.Equal(t, "fr", n.FirstChild.NextSibling.FirstChild.FirstChild.Language())
	assert.Empty(t, (&vtt.Node{Type: vtt.ItalicNode}).Language())
}

func TestParseCueText_Allocs(t *testing.T) {
	// the nodes, of tags of classes not empty, annotations not to collapse
	// and no character references.
	for _, s := range []string{
		strings.Repeat("<b>x</b> ", 100),
		strings.Repeat("<i><b>", 1000) + "x",
		strings.Repeat("<v.loud.x Roger Smith>hi</v><ruby>漢<rt>kan</rt></ruby>", 50),
	} {
		allocs := testing.AllocsPerRun(10, func() { vtt.ParseCueText(s) })
		assert.LessOrEqual(t, allocs, 1.0, "%.20q", s)
	}
}

func TestParseCueText_InvalidUTF8(t *testing.T) {
	assert.Equal(t, "a\uFFFDb", vtt.ParseCueText("a\xE2\x82b").Text())
}

func TestParseCueTextLanguage(t *testing.T) {
	n := vtt.ParseCueTextLanguage("<i>a</i><lang fr>b</lang><lang de>c", "en")
	assert.Equal(t, shape{Type: vtt.RootNode, Language: "en", Value: "en", Children: []shape{
		{Type: vtt.ItalicNode, Language: "en", Children: []shape{text("a")}},
		{Type: vtt.LanguageNode, Language: "fr", Value: "fr", Children: []shape{text("b")}},
		{Type: vtt.LanguageNode, Language: "de", Value: "de", Children: []shape{text("c")}},
	}}, shapeOf(n))

	assert.Empty(t, vtt.ParseCueText("<i>a</i>").FirstChild.Language())
}

func TestNode_Text(t *testing.T) {
	n := vtt.ParseCueText("<v.loud Roger>Hello</v> &lt;you&gt; &amp; <00:00:01.000><i>me</i>")
	assert.Equal(t, "Hello <you> & me", n.Text())
	assert.Equal(t, "Hello", n.FirstChild.Text())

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
	assert.Equal(t, "a", vtt.ParseCueText("a").FirstChild.HTML())

	// a node of an unknown type is its children, as the root is.
	assert.Equal(t, "<i>x</i>", unknownNode().HTML())
}

func TestNode_CueText(t *testing.T) {
	cases := map[string]string{
		"":           "",
		"plain text": "plain text",
		"<c.x.y>a</c><v Ro&quot;ger>b</v><lang en-US>c</lang><ruby>d<rt>e</rt></ruby><i>f</i><b>g</b><u>h</u>": "<c.x.y>a</c><v Ro\"ger>b</v><lang en-US>c</lang><ruby>d<rt>e</rt></ruby><i>f</i><b>g</b><u>h</u>",
		"<01:02.004>&nbsp;&lt;&amp;&gt;": "<00:01:02.004>\u00a0&lt;&amp;&gt;",
		"<v.loud  Roger \t Smith >hi":    "<v.loud Roger Smith>hi</v>",
		"<v A&amp;B&gt;<>x":              "<v A&amp;B&gt;<>x</v>",
		"<c.a..b.>x":                     "<c.a.b>x</c>",
		"<v>x</v><lang>y":                "<v>x</v><lang>y</lang>",
		"<b><i>a</b>b":                   "<b><i>ab</i></b>",
		"<ruby>漢<rt>kan</ruby>after":     "<ruby>漢<rt>kan</rt></ruby>after",
		"a<x>b</x>c-->d":                 "abc--&gt;d",
	}
	for in, want := range cases {
		root := vtt.ParseCueText(in)
		got := root.CueText()
		assert.Equal(t, want, got, "cue text %q", in)
		assert.Equal(t, normalizedShapeOf(root), normalizedShapeOf(vtt.ParseCueText(got)), "cue text %q", in)
	}

	n := vtt.ParseCueTextLanguage("<lang ja><i>a</i></lang><b>b</b>", "en")
	assert.Equal(t, "<lang ja><i>a</i></lang><b>b</b>", n.CueText())
	assert.Equal(t, "<i>a</i>", n.FirstChild.FirstChild.CueText())
	assert.Equal(t, "b", n.FirstChild.NextSibling.FirstChild.CueText())
}

func TestNode_CueText_Edited(t *testing.T) {
	root := vtt.ParseCueText("<v Roger>Hello <b>you</b></v>")
	voice := root.FirstChild
	voice.Classes = "loud"
	voice.Value = "Roger & <Smith>"
	voice.RemoveChild(voice.FirstChild.NextSibling)
	voice.FirstChild.Value = "1 < 2 & 3 > 2"
	root.AppendChild(&vtt.Node{Type: vtt.TimestampNode, Timestamp: 1500 * time.Millisecond})
	assert.Equal(t, "<v.loud Roger &amp; <Smith&gt;>1 &lt; 2 &amp; 3 &gt; 2</v><00:00:01.500>", root.CueText())

	back := vtt.ParseCueText(root.CueText())
	assert.Equal(t, "Roger & <Smith>", back.FirstChild.Value)
	assert.Equal(t, "loud", back.FirstChild.Classes)
	assert.Equal(t, "1 < 2 & 3 > 2", back.Text())

	// a node of an unknown type is its children, as the root is.
	assert.Equal(t, "<i>x</i>", unknownNode().CueText())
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

	assert.Equal(t, strings.Repeat("<b>", depth)+"x"+strings.Repeat("</b>", depth)+"<ruby><rt>y</rt></ruby>", n.CueText())

	unclosed := vtt.ParseCueText(strings.Repeat("<b>", depth))
	assert.Empty(t, unclosed.Text())
	assert.Equal(t, strings.Repeat("<b>", depth)+strings.Repeat("</b>", depth), unclosed.HTML())
}

// unknownNode is a tree of a node of an unknown type, which is its children as
// the root is: <i>x</i>. Its nodes are not of a Parent.
func unknownNode() *vtt.Node {
	return &vtt.Node{Type: vtt.NodeType(42), FirstChild: &vtt.Node{
		Type: vtt.ItalicNode, FirstChild: &vtt.Node{Type: vtt.TextNode, Value: "x"},
	}}
}

// normalizedShapeOf is shapeOf of the adjacent text nodes as one and of none
// of the empty ones, as the cue text of a tree is parsed back.
func normalizedShapeOf(n *vtt.Node) shape {
	s := shapeOfNode(n)
	for child := range n.Children() {
		c := normalizedShapeOf(child)
		last := len(s.Children) - 1
		switch {
		case c.Type == vtt.TextNode && c.Value == "":
		case c.Type == vtt.TextNode && last >= 0 && s.Children[last].Type == vtt.TextNode:
			s.Children[last].Value += c.Value
		default:
			s.Children = append(s.Children, c)
		}
	}

	return s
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
	for child := range n.Children() {
		sb.WriteString(recursiveText(child, skipRubyText))
	}

	return sb.String()
}
