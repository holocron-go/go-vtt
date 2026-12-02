package vtt

import "errors"

var (
	// ErrTooLarge is returned by the parser for a file larger than
	// ParseOptions.MaxBytes.
	ErrTooLarge = errors.New("vtt: the file is too large")

	// ErrTooManyCues is returned by the parser for a file of more cues than
	// ParseOptions.MaxCues.
	ErrTooManyCues = errors.New("vtt: the file has too many cues")

	// ErrTooDeep is returned by the parser for a file of a cue whose text nests
	// deeper than ParseOptions.MaxNestingDepth.
	ErrTooDeep = errors.New("vtt: the cue text nests too deep")
)

// ParseOptions are the limits of ParseWithOptions and ParseBytesWithOptions,
// for input that is not trusted. A limit of zero or less is no limit; the zero
// ParseOptions parse as Parse does.
type ParseOptions struct {
	// MaxBytes is the largest size of a file in bytes, before it is decoded.
	// The parse fails with ErrTooLarge for a larger file.
	MaxBytes int64

	// MaxCues is the most cues of a file. The parse fails with ErrTooManyCues
	// for a file of more cues.
	MaxCues int

	// MaxNestingDepth is the deepest nesting of the nodes of a cue text, as
	// ParseCueText would parse it: the depth of a node is the number of nodes
	// above it but the root, plus one. The parse fails with ErrTooDeep for a
	// file of a cue that nests deeper.
	MaxNestingDepth int
}

// cueTextDepthExceeds reports whether the nodes of text, as parseCueText
// would parse them, nest deeper than limit. It follows the start and end tags
// of parseCueText without making the nodes.
func cueTextDepthExceeds(text string, limit int) bool {
	var open []NodeType
	t := tokenizer{input: text}
	for t.pos < len(t.input) {
		token := t.next()
		switch token.kind {
		case startTagToken:
			nodeType, ok := startTagNodes[token.value]
			if !ok || (nodeType == RubyTextNode && (len(open) == 0 || open[len(open)-1] != RubyNode)) {
				continue
			}
			if len(open) >= limit {
				return true
			}
			open = append(open, nodeType)
		case endTagToken:
			if len(open) == 0 {
				continue
			}
			nodeType, ok := startTagNodes[token.value]
			current := open[len(open)-1]
			switch {
			case ok && current == nodeType:
				open = open[:len(open)-1]
			case nodeType == RubyNode && current == RubyTextNode:
				open = open[:len(open)-2]
			}
		}
	}

	return false
}
