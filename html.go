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
		writeEscaped(sb, n.Value, false)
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
		writeEscaped(sb, value, true)
	}
	sb.WriteString(`"`)
}

// writeEscaped writes s escaped as HTML serializes text: "&", U+00A0, "<"
// and ">", and '"' too in an attribute.
func writeEscaped(sb *strings.Builder, s string, attribute bool) {
	last := 0
	for i := 0; i < len(s); i++ {
		var escaped string
		switch s[i] {
		case '&':
			escaped = "&amp;"
		case '<':
			escaped = "&lt;"
		case '>':
			escaped = "&gt;"
		case '"':
			if !attribute {
				continue
			}
			escaped = "&quot;"
		case 0xC2: // U+00A0 is C2 A0 in UTF-8.
			if i+1 >= len(s) || s[i+1] != 0xA0 {
				continue
			}
			escaped = "&nbsp;"
		default:
			continue
		}
		sb.WriteString(s[last:i])
		sb.WriteString(escaped)
		if escaped == "&nbsp;" {
			i++
		}
		last = i + 1
	}
	sb.WriteString(s[last:])
}
