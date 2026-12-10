package vtt

import (
	"html"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// NodeType is the kind of a WebVTT node object.
//
// refs: https://w3c.github.io/webvtt/#webvtt-node-object
type NodeType uint8

// The kinds of node: RootNode is the list of nodes the cue text parsing rules
// return, TextNode and TimestampNode are leaves, and the others are internal
// nodes of the tags of cue text.
const (
	RootNode      NodeType = iota // the list of nodes, the root
	ClassNode                     // <c>
	ItalicNode                    // <i>
	BoldNode                      // <b>
	UnderlineNode                 // <u>
	RubyNode                      // <ruby>
	RubyTextNode                  // <rt>
	VoiceNode                     // <v>
	LanguageNode                  // <lang>
	TextNode                      // text
	TimestampNode                 // <hh:mm:ss.ttt>
)

var nodeTypeNames = [...]string{
	RootNode: "Root", ClassNode: "Class", ItalicNode: "Italic", BoldNode: "Bold",
	UnderlineNode: "Underline", RubyNode: "Ruby", RubyTextNode: "RubyText", VoiceNode: "Voice",
	LanguageNode: "Language", TextNode: "Text", TimestampNode: "Timestamp",
}

func (t NodeType) String() string {
	if int(t) < len(nodeTypeNames) {
		return nodeTypeNames[t]
	}

	return "NodeType(" + strconv.Itoa(int(t)) + ")"
}

/*
Node is a WebVTT node object of a parsed cue text.

Classes and Language are of the internal nodes: the applicable classes, and the
applicable language, empty when there is none. Value is the text of a
TextNode, and the voice name of a VoiceNode. Timestamp is the time of a
TimestampNode.

refs: https://w3c.github.io/webvtt/#webvtt-node-object
*/
type Node struct {
	Type      NodeType
	Parent    *Node
	Children  []*Node
	Classes   []string
	Language  string
	Value     string
	Timestamp time.Duration
}

func (n *Node) append(child *Node) {
	child.Parent = n
	n.Children = append(n.Children, child)
}

// ParseCueText parses text by the WebVTT cue text parsing rules into the
// root of its nodes.
//
// refs: https://w3c.github.io/webvtt/#cue-text-parsing-rules
func ParseCueText(text string) *Node {
	return parseCueText(text, "", false)
}

// ParseCueTextLanguage is ParseCueText with a fallback language, the
// applicable language of the root and of the nodes out of a <lang>.
func ParseCueTextLanguage(text, language string) *Node {
	return parseCueText(text, language, true)
}

func parseCueText(text, language string, hasLanguage bool) *Node {
	if !utf8.ValidString(text) {
		text = decodeUTF8(text)
	}

	result := &Node{Type: RootNode}
	current := result
	var languages []string
	if hasLanguage {
		result.Language = language
		languages = append(languages, language)
	}

	t := tokenizer{input: text}
	for t.pos < len(t.input) {
		token := t.next()
		switch token.kind {
		case stringToken:
			current.append(&Node{Type: TextNode, Value: token.value})
		case startTagToken:
			nodeType, ok := tagNodeType(token.value)
			if !ok || (nodeType == RubyTextNode && current.Type != RubyNode) {
				continue
			}
			node := &Node{Type: nodeType}
			if nodeType == VoiceNode {
				node.Value = token.annotation
			}
			if nodeType == LanguageNode {
				languages = append(languages, token.annotation)
			}
			node.Classes = token.classes
			if len(languages) > 0 {
				node.Language = languages[len(languages)-1]
			}
			current.append(node)
			current = node
		case endTagToken:
			nodeType, ok := tagNodeType(token.value)
			switch {
			case ok && current.Type == nodeType && nodeType != LanguageNode:
				current = current.Parent
			case ok && current.Type == nodeType:
				current = current.Parent
				languages = languages[:len(languages)-1]
			case nodeType == RubyNode && current.Type == RubyTextNode:
				current = current.Parent.Parent
			}
		case timestampToken:
			if d, pos, ok := collectTimestamp(token.value, 0); ok && pos == len(token.value) {
				current.append(&Node{Type: TimestampNode, Timestamp: d})
			}
		}
	}

	return result
}

// tagNodeType is the type of the nodes of the tag of name.
func tagNodeType(name string) (NodeType, bool) {
	switch name {
	case "c":
		return ClassNode, true
	case "i":
		return ItalicNode, true
	case "b":
		return BoldNode, true
	case "u":
		return UnderlineNode, true
	case "ruby":
		return RubyNode, true
	case "rt":
		return RubyTextNode, true
	case "v":
		return VoiceNode, true
	case "lang":
		return LanguageNode, true
	default:
		return RootNode, false
	}
}

type tokenKind uint8

const (
	stringToken tokenKind = iota
	startTagToken
	endTagToken
	timestampToken
)

// token is a token of the cue text tokenizer: value is the string of a
// string token, the tag name of a start or an end tag, and the tag value of a
// timestamp tag. classes are the classes of a start tag, the empty ones left
// out.
type token struct {
	kind       tokenKind
	value      string
	classes    []string
	annotation string
}

type tokenizer struct {
	input string
	pos   int
}

/*
next is the next token of the WebVTT cue text tokenizer. Its states are not
walked one character at a time: a string token runs to the next "<", and each
of the tag states ends its tag at the next ">", so a tag is the text up to it,
cut where the states change. The character reference states, of the data and
the start tag annotation states, never consume a "<" or a ">".

refs: https://w3c.github.io/webvtt/#webvtt-cue-text-tokenizer
*/
func (t *tokenizer) next() token {
	rest := t.input[t.pos:]
	if rest[0] != '<' {
		end := strings.IndexByte(rest, '<')
		if end < 0 {
			end = len(rest)
		}
		t.pos += end

		return token{kind: stringToken, value: unescape(rest[:end])}
	}

	tag, _, closed := strings.Cut(rest[1:], ">")
	t.pos += 1 + len(tag)
	if closed {
		t.pos++
	}

	return parseTag(tag)
}

// parseTag is the token of the text of a tag between "<" and ">".
func parseTag(tag string) token {
	switch {
	case tag == "":
		return token{kind: startTagToken}
	case tag[0] == '/':
		return token{kind: endTagToken, value: tag[1:]}
	case isASCIIDigit(tag[0]):
		return token{kind: timestampToken, value: tag}
	}

	head, annotation := tag, ""
	if i := strings.IndexAny(tag, "\t\n\f "); i >= 0 {
		head, annotation = tag[:i], tag[i+1:]
	}
	name, classes, _ := strings.Cut(head, ".")
	result := token{kind: startTagToken, value: name}
	if annotation != "" {
		result.annotation = strings.Join(strings.FieldsFunc(unescape(annotation), isASCIIWhitespace), " ")
	}
	for class := range strings.SplitSeq(classes, ".") {
		if class != "" {
			result.classes = append(result.classes, class)
		}
	}

	return result
}

// unescape is s with its character references resolved.
func unescape(s string) string {
	amp := strings.IndexByte(s, '&')
	if amp < 0 {
		return s
	}

	var sb strings.Builder
	sb.Grow(len(s))
	for ; amp >= 0; amp = strings.IndexByte(s, '&') {
		sb.WriteString(s[:amp])
		s = s[amp+characterReference(&sb, s[amp:]):]
	}
	sb.WriteString(s)

	return sb.String()
}

/*
characterReference consumes a character reference of s, which starts with
"&", into to, as HTML does out of an attribute, and is the count of bytes it
consumed: 1 for an "&" alone when there is no reference.

A named reference is resolved by the html package, which has the table of HTML
and matches the longest name, of a semicolon or of none, as HTML does. The
characters after it are of the name and left as they are. A numeric reference
is resolved here, as the html package does not bound its number.

refs: https://html.spec.whatwg.org/multipage/parsing.html#character-reference-state
*/
func characterReference(to *strings.Builder, s string) int {
	if len(s) > 1 && s[1] == '#' {
		return numericCharacterReference(to, s)
	}

	end := 1
	for end < len(s) && isASCIIAlphanumeric(s[end]) {
		end++
	}
	if end == 1 {
		to.WriteByte('&')
		return 1
	}
	if end < len(s) && s[end] == ';' {
		end++
	}
	to.WriteString(html.UnescapeString(s[:end]))

	return end
}

func numericCharacterReference(to *strings.Builder, s string) int {
	pos := 2
	hex := pos < len(s) && (s[pos] == 'x' || s[pos] == 'X')
	if hex {
		pos++
	}

	const limit = 0x110000
	var code rune
	digits := pos
	for ; pos < len(s); pos++ {
		d, ok := digitValue(s[pos], hex)
		if !ok {
			break
		}
		if code < limit {
			if hex {
				code = code*16 + d
			} else {
				code = code*10 + d
			}
		}
	}
	if pos == digits {
		to.WriteByte('&')
		return 1
	}
	if pos < len(s) && s[pos] == ';' {
		pos++
	}
	to.WriteRune(numericReference(code))

	return pos
}

// numericReference is the character of a numeric character reference of code.
//
// refs: https://html.spec.whatwg.org/multipage/parsing.html#numeric-character-reference-end-state
func numericReference(code rune) rune {
	switch {
	case code == 0, code > utf8.MaxRune, 0xD800 <= code && code <= 0xDFFF:
		return utf8.RuneError
	case 0x80 <= code && code <= 0x9F:
		return windows1252[code-0x80]
	default:
		return code
	}
}

// windows1252 are the characters of the references of 0x80 to 0x9F.
var windows1252 = [32]rune{
	'\u20AC', '\u0081', '\u201A', '\u0192', '\u201E', '\u2026', '\u2020', '\u2021',
	'\u02C6', '\u2030', '\u0160', '\u2039', '\u0152', '\u008D', '\u017D', '\u008F',
	'\u0090', '\u2018', '\u2019', '\u201C', '\u201D', '\u2022', '\u2013', '\u2014',
	'\u02DC', '\u2122', '\u0161', '\u203A', '\u0153', '\u009D', '\u017E', '\u0178',
}

func digitValue(c byte, hex bool) (rune, bool) {
	switch {
	case isASCIIDigit(c):
		return rune(c - '0'), true
	case hex && 'a' <= c && c <= 'f':
		return rune(c-'a') + 10, true
	case hex && 'A' <= c && c <= 'F':
		return rune(c-'A') + 10, true
	default:
		return 0, false
	}
}

func isASCIIAlphanumeric(c byte) bool {
	return isASCIIDigit(c) || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// Text is the concatenation of the values of the text nodes of n, in tree
// order, n itself if it is one.
func (n *Node) Text() string {
	var sb strings.Builder
	n.writeText(&sb, false)

	return sb.String()
}

// ChapterTitle is Text without the text of ruby text nodes, as the WebVTT
// rules for extracting the chapter title give.
//
// refs: https://w3c.github.io/webvtt/#webvtt-rules-for-extracting-the-chapter-title
func (n *Node) ChapterTitle() string {
	var sb strings.Builder
	n.writeText(&sb, true)

	return sb.String()
}

func (n *Node) writeText(sb *strings.Builder, skipRubyText bool) {
	switch {
	case n.Type == TextNode:
		sb.WriteString(n.Value)
	case skipRubyText && n.Type == RubyTextNode:
	default:
		for _, child := range n.Children {
			child.writeText(sb, skipRubyText)
		}
	}
}
