package vtt

import (
	"html"
	"strings"
	"unicode/utf8"
)

// ParseCueText parses text by the WebVTT cue text parsing rules into the
// root of its nodes.
//
// refs: https://w3c.github.io/webvtt/#cue-text-parsing-rules
func ParseCueText(text string) *Node {
	return parseCueText(text, cueTextOptions{})
}

// ParseCueTextLanguage is ParseCueText with a fallback language, the Value of
// the root, which is the applicable language of the nodes out of a <lang>.
func ParseCueTextLanguage(text, language string) *Node {
	return parseCueText(text, cueTextOptions{language: language})
}

// cueTextOptions are the options of parseCueText.
type cueTextOptions struct {
	// language is the fallback language, empty for none.
	language string
}

func parseCueText(text string, opts cueTextOptions) *Node {
	if !utf8.ValidString(text) {
		text = decodeUTF8(text)
	}

	// The nodes are made in one slice of the most nodes the text can have.
	// Were the count short, append would move the slice, and the nodes made so
	// far would stay where they are, linked, in the old one.
	nodes := make([]Node, 1, maxCueTextNodes(text))
	result := &nodes[0]
	result.Type, result.Value = RootNode, opts.language
	// current is the node the next nodes are children of, and last its last
	// child, nil when it has none.
	current := result
	var last *Node
	add := func(node Node) *Node {
		nodes = append(nodes, node)
		child := &nodes[len(nodes)-1]
		child.Parent = current
		if last == nil {
			current.FirstChild = child
		} else {
			last.NextSibling = child
		}
		last = child

		return child
	}

	t := tokenizer{input: text}
	for t.pos < len(t.input) {
		token := t.next()
		switch token.kind {
		case stringToken:
			add(Node{Type: TextNode, Value: token.value})
		case startTagToken:
			nodeType, ok := startTagNodes[token.value]
			if !ok || (nodeType == RubyTextNode && current.Type != RubyNode) {
				continue
			}
			node := Node{Type: nodeType, Classes: nonEmptyClasses(token.classes)}
			if nodeType == VoiceNode || nodeType == LanguageNode {
				node.Value = token.annotation
			}
			current, last = add(node), nil
		case endTagToken:
			nodeType, ok := startTagNodes[token.value]
			switch {
			case ok && current.Type == nodeType:
				current, last = current.Parent, current
			case nodeType == RubyNode && current.Type == RubyTextNode:
				current, last = current.Parent.Parent, current.Parent
			}
		case timestampToken:
			if d, pos, ok := collectTimestamp(token.value, 0); ok && pos == len(token.value) {
				add(Node{Type: TimestampNode, Timestamp: d})
			}
		}
	}

	return result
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

// nonEmptyClasses is classes, each after a "." but the first, without the
// empty ones. It is classes itself, not copied, when none is empty.
func nonEmptyClasses(classes string) string {
	if classes == "" || (classes[0] != '.' && classes[len(classes)-1] != '.' && !strings.Contains(classes, "..")) {
		return classes
	}

	return strings.Join((&Node{Classes: classes}).ClassList(), ".")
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
	classes    string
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
	// classes are the classes of a start tag, as nonEmptyClasses takes them.
	var classes string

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
				classes = buffer.String()
				buffer.reset()
				state = startTagAnnotationState
			case '\n':
				classes = buffer.String()
				buffer.reset()
				buffer.add(t.pos)
				state = startTagAnnotationState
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
func emit(state tokenizerState, result *textBuffer, classes string, buffer *textBuffer) token {
	switch state {
	case tagState, startTagState:
		return token{kind: startTagToken, value: result.String()}
	case startTagClassState:
		return token{kind: startTagToken, value: result.String(), classes: buffer.String()}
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
func startTag(name, classes, annotation string) token {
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
