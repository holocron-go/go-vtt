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

// htmlStep is a step of the serialization of a tree: a node to open, or the
// end tag of a node to close.
type htmlStep struct {
	node  *Node
	close bool
}

// writeHTML walks n in tree order with a stack of its own rather than by
// recursion, as the depth of a tree is of the input and unbounded, and an
// overflow of the goroutine stack cannot be recovered.
func (n *Node) writeHTML(sb *strings.Builder) {
	stack := []htmlStep{{node: n}}
	for len(stack) > 0 {
		step := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		node := step.node
		if step.close {
			sb.WriteString("</")
			sb.WriteString(htmlElements[node.Type])
			sb.WriteString(">")
			continue
		}

		switch node.Type {
		case RootNode:
		case TextNode:
			sb.WriteString(textEscaper.Replace(node.Value))
			continue
		case TimestampNode:
			sb.WriteString("<?timestamp ")
			sb.WriteString(FormatTimestamp(node.Timestamp))
			sb.WriteString(">")
			continue
		default:
			sb.WriteString("<")
			sb.WriteString(htmlElements[node.Type])
			if len(node.Classes) > 0 {
				writeAttribute(sb, "class", strings.Join(node.Classes, " "))
			}
			switch node.Type {
			case VoiceNode:
				writeAttribute(sb, "title", node.Value)
			case LanguageNode:
				writeAttribute(sb, "lang", node.Language)
			}
			sb.WriteString(">")
			stack = append(stack, htmlStep{node: node, close: true})
		}
		for i := len(node.Children) - 1; i >= 0; i-- {
			stack = append(stack, htmlStep{node: node.Children[i]})
		}
	}
}

func writeAttribute(sb *strings.Builder, name, value string) {
	sb.WriteString(" ")
	sb.WriteString(name)
	sb.WriteString(`="`)
	sb.WriteString(attributeEscaper.Replace(value))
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
