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
the fallback language of the root; and a timestamp of less than a
millisecond, or negative.

refs: https://w3c.github.io/webvtt/#webvtt-cue-text
*/
func (n *Node) CueText() string {
	var sb strings.Builder
	n.writeCueText(&sb)

	return sb.String()
}

func (n *Node) writeCueText(sb *strings.Builder) {
	n.walk(func(node *Node) bool {
		switch tag, internal := cueTextTags[node.Type]; {
		case node.Type == TextNode:
			sb.WriteString(cueTextEscaper.Replace(node.Value))
			return false
		case node.Type == TimestampNode:
			sb.WriteString("<")
			var ts [maxTimestampLen]byte
			sb.Write(appendTimestamp(ts[:0], node.Timestamp))
			sb.WriteString(">")
			return false
		case internal:
			sb.WriteString("<")
			sb.WriteString(tag)
			if node.Classes != "" {
				sb.WriteString(".")
				sb.WriteString(node.Classes)
			}
			if node.Value != "" && (node.Type == VoiceNode || node.Type == LanguageNode) {
				sb.WriteString(" ")
				sb.WriteString(annotationEscaper.Replace(node.Value))
			}
			sb.WriteString(">")
		}

		return true
	}, func(node *Node) {
		if tag, internal := cueTextTags[node.Type]; internal {
			sb.WriteString("</")
			sb.WriteString(tag)
			sb.WriteString(">")
		}
	})
}

var (
	cueTextEscaper    = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	annotationEscaper = strings.NewReplacer("&", "&amp;", ">", "&gt;")
)
