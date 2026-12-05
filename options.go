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

// ParseOptions are the options of ParseWithOptions, ParseBytesWithOptions and
// NewDecoderWithOptions: limits, for input that is not trusted, and the
// diagnostics of the parse, for authoring and linting. A limit of zero or less
// is no limit; the zero ParseOptions parse as Parse does.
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

	// Warn, if not nil, is called with each Diagnostic of the file as the
	// parser finds them, a block at a time: what it passes over, and what a
	// valid WebVTT file does not have. The parse goes on as it does
	// with no Warn. A Decoder reports the diagnostics of a cue before it
	// returns the cue.
	Warn func(Diagnostic)

	// Strict fails the parse with the first Diagnostic of the file, which
	// wraps ErrInvalid, after it is reported to Warn. It checks what the
	// diagnostics are of and no more: not the CSS of a style sheet or the
	// cue text, for one.
	Strict bool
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

/*
WriteOptions are the options of File.WriteToWithOptions,
File.MarshalTextWithOptions and NewEncoderWithOptions: how a file is written,
not what is written of it. Whatever the options, the file is parsed back to
the same file. The zero WriteOptions write as File.WriteTo does.
*/
type WriteOptions struct {
	// CRLF ends each line with CRLF, "\r\n", instead of LF, "\n": the line
	// breaks within a style sheet and a cue text too.
	CRLF bool

	// BlankLines is the number of blank lines before each block: a style
	// sheet, a region or a cue. Less than 1 is 1.
	BlankLines int

	// ExplicitDefaults writes the cue settings of the default values too, of
	// those that WebVTT has a setting for: "size:100%", "align:center", and
	// the line alignment "start" of a line, as "line:0,start". The writing
	// direction horizontal, an auto line, an auto position, the position
	// alignment auto and the region scroll none have no setting, and are
	// left out still. The settings of a region are written all as they are
	// with no option.
	ExplicitDefaults bool

	// OmitZeroHours writes a time of a cue timing less than an hour as
	// mm:ss.ttt, with no hours, instead of hh:mm:ss.ttt. A time of an hour
	// or more has its hours whatever the option.
	OmitZeroHours bool
}
