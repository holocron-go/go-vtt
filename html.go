package vtt

import (
	"strings"
)

// htmlElements are the HTML elements of the internal nodes.
//
// refs: https://w3c.github.io/webvtt/#webvtt-cue-text-dom-construction-rules
var htmlElements = map[NodeType]string{
	ClassNode: "span", ItalicNode: "i", BoldNode: "b", UnderlineNode: "u",
	RubyNode: "ruby", RubyTextNode: "rt", VoiceNode: "span", LanguageNode: "span",
}

/*
HTML is n as the HTML fragment of the DOM tree the WebVTT cue text DOM
construction rules make of it, serialized as HTML does: the root is the
fragment, a class, a voice and a language span, the voice of a title and the
language of a lang attribute, the classes of a class attribute, and a
timestamp a processing instruction of the target "timestamp".

refs: https://w3c.github.io/webvtt/#webvtt-cue-text-dom-construction-rules
refs: https://html.spec.whatwg.org/multipage/parsing.html#serialising-html-fragments
*/
func (n *Node) HTML() string {
	var sb strings.Builder
	n.writeHTML(&sb)

	return sb.String()
}

func (n *Node) writeHTML(sb *strings.Builder) {
	switch n.Type {
	case RootNode:
		n.writeChildrenHTML(sb)
	case TextNode:
		_, _ = textEscaper.WriteString(sb, n.Value)
	case TimestampNode:
		sb.WriteString("<?timestamp ")
		var timestamp [len("00:00:00.000")]byte
		sb.Write(appendTimestamp(timestamp[:0], n.Timestamp))
		sb.WriteString(">")
	default:
		name := htmlElements[n.Type]
		sb.WriteString("<")
		sb.WriteString(name)
		if len(n.Classes) > 0 {
			writeAttribute(sb, "class", n.Classes...)
		}
		switch n.Type {
		case VoiceNode:
			writeAttribute(sb, "title", n.Value)
		case LanguageNode:
			writeAttribute(sb, "lang", n.Language)
		}
		sb.WriteString(">")
		n.writeChildrenHTML(sb)
		sb.WriteString("</")
		sb.WriteString(name)
		sb.WriteString(">")
	}
}

func (n *Node) writeChildrenHTML(sb *strings.Builder) {
	for _, child := range n.Children {
		child.writeHTML(sb)
	}
}

// writeAttribute writes the attribute of name, its values apart by spaces.
func writeAttribute(sb *strings.Builder, name string, values ...string) {
	sb.WriteString(" ")
	sb.WriteString(name)
	sb.WriteString(`="`)
	for i, value := range values {
		if i > 0 {
			sb.WriteString(" ")
		}
		_, _ = attributeEscaper.WriteString(sb, value)
	}
	sb.WriteString(`"`)
}

var (
	textEscaper = strings.NewReplacer(
		"&", "&amp;", "\u00a0", "&nbsp;", "<", "&lt;", ">", "&gt;",
	)
	attributeEscaper = strings.NewReplacer(
		"&", "&amp;", "\u00a0", "&nbsp;", `"`, "&quot;", "<", "&lt;", ">", "&gt;",
	)
)
