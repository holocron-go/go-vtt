package vtt

import (
	"strings"
)

// cueTextTags are the tag names of the internal nodes.
//
// refs: https://w3c.github.io/webvtt/#webvtt-cue-components
var cueTextTags = map[NodeType]string{
	ClassNode: "c", ItalicNode: "i", BoldNode: "b", UnderlineNode: "u",
	RubyNode: "ruby", RubyTextNode: "rt", VoiceNode: "v", LanguageNode: "lang",
}

/*
CueText is n as cue text, which ParseCueText parses back to n: the root is its
children, an internal node a start tag of its classes, of the voice of a
voice and the language of a lang as its annotation, its children and an end
tag, and a timestamp node a timestamp tag. "&", "<" and ">" of text, and "&"
and ">" of an annotation, are written as character references.

The tree ParseCueText parses back has the adjacent text nodes of n as one, and
none of the empty ones. What cue text cannot hold is not kept: a class empty
or of ASCII whitespace, ".", "&" or ">"; the ASCII whitespace at the ends of an
annotation, and that of it collapsed into a space; a ruby text out of a ruby;
the language of a node other than a lang, which is of the lang it is in; and
a timestamp of less than a millisecond, or negative.

refs: https://w3c.github.io/webvtt/#webvtt-cue-text
*/
func (n *Node) CueText() string {
	var sb strings.Builder
	n.writeCueText(&sb)

	return sb.String()
}

// writeCueText walks n in tree order with a stack of its own rather than by
// recursion, as the depth of a tree is of the input and unbounded, and an
// overflow of the goroutine stack cannot be recovered.
func (n *Node) writeCueText(sb *strings.Builder) {
	stack := []htmlStep{{node: n}}
	for len(stack) > 0 {
		step := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		node := step.node
		if step.close {
			sb.WriteString("</")
			sb.WriteString(cueTextTags[node.Type])
			sb.WriteString(">")
			continue
		}

		tag, internal := cueTextTags[node.Type]
		switch {
		case node.Type == TextNode:
			sb.WriteString(cueTextEscaper.Replace(node.Value))
			continue
		case node.Type == TimestampNode:
			sb.WriteString("<")
			var ts [maxTimestampLen]byte
			sb.Write(appendTimestamp(ts[:0], node.Timestamp))
			sb.WriteString(">")
			continue
		case internal:
			sb.WriteString("<")
			sb.WriteString(tag)
			for _, class := range node.Classes {
				sb.WriteString(".")
				sb.WriteString(class)
			}
			var annotation string
			switch node.Type {
			case VoiceNode:
				annotation = node.Value
			case LanguageNode:
				annotation = node.Language
			}
			if annotation != "" {
				sb.WriteString(" ")
				sb.WriteString(annotationEscaper.Replace(annotation))
			}
			sb.WriteString(">")
			stack = append(stack, htmlStep{node: node, close: true})
		}
		for i := len(node.Children) - 1; i >= 0; i-- {
			stack = append(stack, htmlStep{node: node.Children[i]})
		}
	}
}

var (
	cueTextEscaper    = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	annotationEscaper = strings.NewReplacer("&", "&amp;", ">", "&gt;")
)
