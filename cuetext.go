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

The nodes of a tree that ParseCueText returns are made in one block of memory,
which is kept as long as any of them is, and the strings of the nodes may be
parts of the parsed text. The Children of each node have no capacity past
their length, so an append to them does not change the other nodes.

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

// ParseCueText parses text by the WebVTT cue text parsing rules into the
// root of its nodes.
//
// refs: https://w3c.github.io/webvtt/#cue-text-parsing-rules
func ParseCueText(text string) *Node {
	return parseCueText(text, cueTextOptions{})
}

// ParseCueTextLanguage is ParseCueText with a fallback language, the
// applicable language of the root and of the nodes out of a <lang>.
func ParseCueTextLanguage(text, language string) *Node {
	return parseCueText(text, cueTextOptions{language: &language})
}

// cueTextOptions are the options of parseCueText.
type cueTextOptions struct {
	// language is the fallback language, nil for none.
	language *string
}

func parseCueText(text string, opts cueTextOptions) *Node {
	if !utf8.ValidString(text) {
		text = decodeUTF8(text)
	}

	// The nodes are made in one slice, of the most nodes the text can have,
	// and linked by index while they are parsed: the Parent and the Children
	// of each node are set at the end by buildTree.
	nodes := make([]Node, 1, maxCueTextNodes(text))
	// linkBuf is the backing array of the links of a short text, so that they
	// are not allocated.
	var linkBuf [32]nodeLink
	links := linkBuf[:1]
	if cap(nodes) > len(linkBuf) {
		links = make([]nodeLink, 1, cap(nodes))
	}
	add := func(parent int32, node Node) int32 {
		nodes = append(nodes, node)
		links = append(links, nodeLink{parent: parent})
		links[parent].children++

		return int32(len(links) - 1) //nolint:gosec // the nodes are fewer than the bytes of a string.
	}

	nodes[0].Type = RootNode
	current := int32(0)
	var languages []string
	if opts.language != nil {
		nodes[0].Language = *opts.language
		languages = append(languages, *opts.language)
	}

	t := tokenizer{input: text}
	for t.pos < len(t.input) {
		token := t.next()
		switch token.kind {
		case stringToken:
			add(current, Node{Type: TextNode, Value: token.value})
		case startTagToken:
			nodeType, ok := startTagNodes[token.value]
			if !ok || (nodeType == RubyTextNode && nodes[current].Type != RubyNode) {
				continue
			}
			node := Node{Type: nodeType, Classes: nonEmpty(token.classes)}
			if nodeType == VoiceNode {
				node.Value = token.annotation
			}
			if nodeType == LanguageNode {
				languages = append(languages, token.annotation)
			}
			if len(languages) > 0 {
				node.Language = languages[len(languages)-1]
			}
			current = add(current, node)
		case endTagToken:
			nodeType, ok := startTagNodes[token.value]
			currentType := nodes[current].Type
			switch {
			case ok && currentType == nodeType && nodeType != LanguageNode:
				current = links[current].parent
			case ok && currentType == nodeType:
				current = links[current].parent
				languages = languages[:len(languages)-1]
			case nodeType == RubyNode && currentType == RubyTextNode:
				current = links[links[current].parent].parent
			}
		case timestampToken:
			if d, pos, ok := collectTimestamp(token.value, 0); ok && pos == len(token.value) {
				add(current, Node{Type: TimestampNode, Timestamp: d})
			}
		}
	}

	return buildTree(nodes, links)
}

// nodeLink is the parent of a node, by its index, and the number of its
// children.
type nodeLink struct {
	parent, children int32
}

// buildTree sets the Parent and the Children of nodes by their links, and
// returns the root, the first node. The Children of all the nodes are parts of
// one slice, each of no capacity past its length so that an append to it does
// not overwrite the others.
func buildTree(nodes []Node, links []nodeLink) *Node {
	if len(nodes) > 1 {
		children := make([]*Node, len(nodes)-1)
		offset := 0
		for i := range nodes {
			if n := int(links[i].children); n > 0 {
				nodes[i].Children = children[offset : offset : offset+n]
				offset += n
			}
		}
		for i := 1; i < len(nodes); i++ {
			parent := &nodes[links[i].parent]
			nodes[i].Parent = parent
			parent.Children = append(parent.Children, &nodes[i])
		}
	}

	return &nodes[0]
}

/*
maxCueTextNodes is the most nodes parseCueText can make of text, the root and
a node of each string token and of each start tag or timestamp tag. It follows
the tokenizer where a tag starts and ends, as a "<" is a character of the tag
before its ">", and a character reference does not consume a "<" or a ">". The
count is exact but for the tags that make no node: of an unknown name, a <rt>
out of a <ruby>, or a timestamp that is not valid.
*/
func maxCueTextNodes(text string) int {
	n := 1
	for i := 0; i < len(text); {
		if text[i] != '<' {
			// a string token, up to the next tag.
			n++
			end := strings.IndexByte(text[i:], '<')
			if end < 0 {
				break
			}
			i += end
			continue
		}
		if i+1 >= len(text) || text[i+1] != '/' {
			n++
		}
		end := strings.IndexByte(text[i+1:], '>')
		if end < 0 {
			break
		}
		i += end + 2
	}

	return n
}

// nonEmpty is classes without the empty ones, in place, and nil when none is
// left.
func nonEmpty(classes []string) []string {
	result := classes[:0]
	for _, class := range classes {
		if class != "" {
			result = append(result, class)
		}
	}
	if len(result) == 0 {
		return nil
	}

	return result
}

// startTagNodes are the nodes of the tags, by their name.
var startTagNodes = map[string]NodeType{
	"c": ClassNode, "i": ItalicNode, "b": BoldNode, "u": UnderlineNode,
	"ruby": RubyNode, "rt": RubyTextNode, "v": VoiceNode, "lang": LanguageNode,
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
// timestamp tag.
type token struct {
	kind       tokenKind
	value      string
	classes    []string
	annotation string
}

type tokenizerState uint8

const (
	dataState tokenizerState = iota
	tagState
	startTagState
	startTagClassState
	startTagAnnotationState
	endTagState
	timestampTagState
)

type tokenizer struct {
	input string
	pos   int
}

// next is the next token of the WebVTT cue text tokenizer. The character
// reference states consume a reference where they meet "&", in the data and
// the start tag annotation states.
//
// refs: https://w3c.github.io/webvtt/#webvtt-cue-text-tokenizer
func (t *tokenizer) next() token {
	state := dataState
	result := textBuffer{input: t.input}
	buffer := textBuffer{input: t.input}
	var classes []string

	for ; ; t.pos++ {
		if t.pos >= len(t.input) {
			break
		}
		c := t.input[t.pos]

		switch state {
		case dataState:
			switch c {
			case '&':
				t.characterReference(&result)
			case '<':
				if result.len() > 0 {
					return token{kind: stringToken, value: result.String()}
				}
				state = tagState
			default:
				result.add(t.pos)
			}
		case tagState:
			switch c {
			case '\t', '\n', '\f', ' ':
				state = startTagAnnotationState
			case '.':
				state = startTagClassState
			case '/':
				state = endTagState
			case '>':
				t.pos++
				return emit(state, &result, classes, &buffer)
			default:
				result.add(t.pos)
				if isASCIIDigit(c) {
					state = timestampTagState
				} else {
					state = startTagState
				}
			}
		case startTagState:
			switch c {
			case '\t', '\f', ' ':
				state = startTagAnnotationState
			case '\n':
				buffer.add(t.pos)
				state = startTagAnnotationState
			case '.':
				state = startTagClassState
			case '>':
				t.pos++
				return emit(state, &result, classes, &buffer)
			default:
				result.add(t.pos)
			}
		case startTagClassState:
			switch c {
			case '\t', '\f', ' ':
				classes = append(classes, buffer.String())
				buffer.reset()
				state = startTagAnnotationState
			case '\n':
				classes = append(classes, buffer.String())
				buffer.reset()
				buffer.add(t.pos)
				state = startTagAnnotationState
			case '.':
				classes = append(classes, buffer.String())
				buffer.reset()
			case '>':
				t.pos++
				return emit(state, &result, classes, &buffer)
			default:
				buffer.add(t.pos)
			}
		case startTagAnnotationState:
			switch c {
			case '&':
				t.characterReference(&buffer)
			case '>':
				t.pos++
				return emit(state, &result, classes, &buffer)
			default:
				buffer.add(t.pos)
			}
		case endTagState, timestampTagState:
			if c == '>' {
				t.pos++
				return emit(state, &result, classes, &buffer)
			}
			result.add(t.pos)
		}
	}

	return emit(state, &result, classes, &buffer)
}

/*
textBuffer collects the characters of a token. While they are a run of the
input, it is the substring input[start:end], which is not copied; it copies
them into a builder only when they are not, at a character reference.
*/
type textBuffer struct {
	input      string
	start, end int
	// copied is whether the characters are in builder rather than the input.
	copied  bool
	builder strings.Builder
}

// add adds the character of the input at pos.
func (b *textBuffer) add(pos int) {
	switch {
	case b.copied:
		b.builder.WriteByte(b.input[pos])
	case b.start == b.end:
		b.start, b.end = pos, pos+1
	case b.end == pos:
		b.end++
	default:
		b.copy().WriteByte(b.input[pos])
	}
}

// copy moves the characters into the builder, and returns it to add the
// characters that are not of the input.
func (b *textBuffer) copy() *strings.Builder {
	if !b.copied {
		b.builder.WriteString(b.input[b.start:b.end])
		b.copied = true
	}

	return &b.builder
}

func (b *textBuffer) len() int {
	if b.copied {
		return b.builder.Len()
	}

	return b.end - b.start
}

func (b *textBuffer) String() string {
	if b.copied {
		return b.builder.String()
	}

	return b.input[b.start:b.end]
}

func (b *textBuffer) reset() {
	b.start, b.end, b.copied = 0, 0, false
	b.builder.Reset()
}

// emit is the token the tokenizer gives in state, at a ">" or at the end of
// the input, of the result, the classes and the buffer collected so far.
func emit(state tokenizerState, result *textBuffer, classes []string, buffer *textBuffer) token {
	switch state {
	case tagState, startTagState:
		return token{kind: startTagToken, value: result.String()}
	case startTagClassState:
		return token{kind: startTagToken, value: result.String(), classes: append(classes, buffer.String())}
	case startTagAnnotationState:
		return startTag(result.String(), classes, buffer.String())
	case endTagState:
		return token{kind: endTagToken, value: result.String()}
	case timestampTagState:
		return token{kind: timestampToken, value: result.String()}
	default:
		return token{kind: stringToken, value: result.String()}
	}
}

// startTag is a start tag of an annotation, its ASCII whitespace stripped and
// collapsed into a space.
func startTag(name string, classes []string, annotation string) token {
	return token{
		kind:       startTagToken,
		value:      name,
		classes:    classes,
		annotation: collapseASCIIWhitespace(annotation),
	}
}

// collapseASCIIWhitespace is s with its ASCII whitespace stripped and
// collapsed into a space. It is s itself, not copied, when s has no
// whitespace to strip or to collapse.
func collapseASCIIWhitespace(s string) string {
	collapsed := true
	for i := 0; i < len(s) && collapsed; i++ {
		if isASCIIWhitespace(s[i]) {
			collapsed = s[i] == ' ' && i > 0 && i < len(s)-1 && !isASCIIWhitespace(s[i+1])
		}
	}
	if collapsed {
		return s
	}

	return strings.Join(splitOnASCIIWhitespace(s), " ")
}

/*
characterReference consumes a character reference at the "&" at the position
into to, as HTML does out of an attribute, and leaves the position at the last
character it consumed: "&" alone when there is no reference.

A named reference is resolved by the html package, which has the table of HTML
and matches the longest name, of a semicolon or of none, as HTML does. The
characters after it are of the name and left as they are. A numeric reference
is resolved here, as the html package does not bound its number.

refs: https://html.spec.whatwg.org/multipage/parsing.html#character-reference-state
*/
func (t *tokenizer) characterReference(to *textBuffer) {
	start := t.pos + 1
	if start < len(t.input) && t.input[start] == '#' {
		t.numericCharacterReference(to)
		return
	}

	end := start
	for end < len(t.input) && isASCIIAlphanumeric(t.input[end]) {
		end++
	}
	if end == start {
		to.add(t.pos)
		return
	}
	if end < len(t.input) && t.input[end] == ';' {
		end++
	}

	to.copy().WriteString(html.UnescapeString(t.input[t.pos:end]))
	t.pos = end - 1
}

func (t *tokenizer) numericCharacterReference(to *textBuffer) {
	pos := t.pos + 2
	hex := pos < len(t.input) && (t.input[pos] == 'x' || t.input[pos] == 'X')
	if hex {
		pos++
	}

	const limit = 0x110000
	var code rune
	digits := pos
	for ; pos < len(t.input); pos++ {
		d, ok := digitValue(t.input[pos], hex)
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
		to.add(t.pos)
		return
	}
	if pos < len(t.input) && t.input[pos] == ';' {
		pos++
	}

	to.copy().WriteRune(numericReference(code))
	t.pos = pos - 1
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

// writeText walks n in tree order with a stack of its own rather than by
// recursion, as the depth of a tree is of the input and unbounded, and an
// overflow of the goroutine stack cannot be recovered.
func (n *Node) writeText(sb *strings.Builder, skipRubyText bool) {
	stack := []*Node{n}
	for len(stack) > 0 {
		node := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		switch {
		case node.Type == TextNode:
			sb.WriteString(node.Value)
		case skipRubyText && node.Type == RubyTextNode:
		default:
			for i := len(node.Children) - 1; i >= 0; i-- {
				stack = append(stack, node.Children[i])
			}
		}
	}
}
