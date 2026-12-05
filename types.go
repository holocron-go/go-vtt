package vtt

import (
	"errors"
	"time"
)

var (
	// ErrInvalidSignature is returned by the parser for a file that does not
	// start with the WebVTT file signature, "WEBVTT".
	ErrInvalidSignature = errors.New("vtt: the file does not start with the WEBVTT signature")

	// ErrInvalidTimestamp is returned for a string that is not a WebVTT timestamp.
	ErrInvalidTimestamp = errors.New("vtt: invalid timestamp")

	// ErrInvalid is wrapped by the errors of Validate and of the writer for a
	// value that WebVTT cannot hold or that would not be read back as it is,
	// of ValidateStrict for a value that is not valid WebVTT, and by the
	// Diagnostic of a parse with ParseOptions.Strict.
	ErrInvalid = errors.New("vtt: invalid value")
)

// File is a parsed WebVTT file.
type File struct {
	// Description is the text that follows "WEBVTT" and a space or a tab on
	// the signature line.
	Description string

	// StyleSheets are the CSS texts of the STYLE blocks, unparsed, in order.
	StyleSheets []string

	// Regions are the regions of the REGION blocks, in order. A region of an
	// identifier given twice is held twice; a cue refers to the last one.
	Regions []*Region

	// Cues are the cues of the file, in order.
	Cues []*Cue
}

// WritingDirection is the writing direction of a cue. Its values are those of
// the vertical attribute of VTTCue.
//
// refs: https://w3c.github.io/webvtt/#webvtt-cue-writing-direction
type WritingDirection string

// The writing directions.
const (
	Horizontal           WritingDirection = ""
	VerticalGrowingLeft  WritingDirection = "rl"
	VerticalGrowingRight WritingDirection = "lr"
)

// Valid reports whether d is one of the writing directions.
func (d WritingDirection) Valid() bool {
	return d == Horizontal || d == VerticalGrowingLeft || d == VerticalGrowingRight
}

// LineAlign is the line alignment of a cue.
//
// refs: https://w3c.github.io/webvtt/#webvtt-cue-line-alignment
type LineAlign string

// The line alignments.
const (
	LineAlignStart  LineAlign = "start"
	LineAlignCenter LineAlign = "center"
	LineAlignEnd    LineAlign = "end"
)

// Valid reports whether a is one of the line alignments.
func (a LineAlign) Valid() bool {
	return a == LineAlignStart || a == LineAlignCenter || a == LineAlignEnd
}

// PositionAlign is the position alignment of a cue.
//
// refs: https://w3c.github.io/webvtt/#webvtt-cue-position-alignment
type PositionAlign string

// The position alignments.
const (
	PositionAlignLineLeft  PositionAlign = "line-left"
	PositionAlignCenter    PositionAlign = "center"
	PositionAlignLineRight PositionAlign = "line-right"
	PositionAlignAuto      PositionAlign = "auto"
)

// Valid reports whether a is one of the position alignments.
func (a PositionAlign) Valid() bool {
	switch a {
	case PositionAlignLineLeft, PositionAlignCenter, PositionAlignLineRight, PositionAlignAuto:
		return true
	}

	return false
}

// Align is the text alignment of a cue.
//
// refs: https://w3c.github.io/webvtt/#webvtt-cue-text-alignment
type Align string

// The text alignments.
const (
	AlignStart  Align = "start"
	AlignCenter Align = "center"
	AlignEnd    Align = "end"
	AlignLeft   Align = "left"
	AlignRight  Align = "right"
)

// Valid reports whether a is one of the text alignments.
func (a Align) Valid() bool {
	switch a {
	case AlignStart, AlignCenter, AlignEnd, AlignLeft, AlignRight:
		return true
	}

	return false
}

// Scroll is the scroll value of a region.
//
// refs: https://w3c.github.io/webvtt/#webvtt-region-scroll
type Scroll string

// The scroll values.
const (
	ScrollNone Scroll = ""
	ScrollUp   Scroll = "up"
)

// Valid reports whether s is one of the scroll values.
func (s Scroll) Valid() bool {
	return s == ScrollNone || s == ScrollUp
}

/*
Cue is a WebVTT cue. The zero Cue is not the default one of WebVTT; NewCue is.

Line and Position are numbers only when LineAuto and PositionAuto are false:
WebVTT has them auto otherwise. Line is a percentage when SnapToLines is false,
and a number of lines otherwise. Position, Size and the line as a percentage
are from 0 to 100.

refs: https://w3c.github.io/webvtt/#webvtt-cue
*/
type Cue struct {
	ID          string
	Start, End  time.Duration
	PauseOnExit bool

	// Region is the region of the cue, or nil. The parser sets it to a region
	// of File.Regions. The writer resolves it by its identifier: a copy of
	// the region of File.Regions of the same settings does, and the
	// identifier alone is written. See File.Validate.
	Region *Region

	Vertical      WritingDirection
	SnapToLines   bool
	LineAuto      bool
	Line          float64
	LineAlign     LineAlign
	PositionAuto  bool
	Position      float64
	PositionAlign PositionAlign
	Size          float64
	Align         Align

	// Text is the cue text, which ParseCueText parses.
	Text string
}

// NewCue is a cue of the times and the text, its settings the defaults of
// WebVTT.
func NewCue(start, end time.Duration, text string) *Cue {
	return &Cue{
		Start:         start,
		End:           end,
		Vertical:      Horizontal,
		SnapToLines:   true,
		LineAuto:      true,
		LineAlign:     LineAlignStart,
		PositionAuto:  true,
		PositionAlign: PositionAlignAuto,
		Size:          100,
		Align:         AlignCenter,
		Text:          text,
	}
}

// Nodes is the cue text parsed by the cue text parsing rules.
func (c *Cue) Nodes() *Node {
	return ParseCueText(c.Text)
}

/*
Region is a WebVTT region. The zero Region is not the default one of WebVTT;
NewRegion is. Width and the anchors are percentages from 0 to 100.

refs: https://w3c.github.io/webvtt/#webvtt-region
*/
type Region struct {
	ID              string
	Width           float64
	Lines           int
	RegionAnchorX   float64
	RegionAnchorY   float64
	ViewportAnchorX float64
	ViewportAnchorY float64
	Scroll          Scroll
}

// NewRegion is a region of the defaults of WebVTT.
func NewRegion() *Region {
	return &Region{
		Width:           100,
		Lines:           3,
		RegionAnchorX:   0,
		RegionAnchorY:   100,
		ViewportAnchorX: 0,
		ViewportAnchorY: 100,
		Scroll:          ScrollNone,
	}
}
