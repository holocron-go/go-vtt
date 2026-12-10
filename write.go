package vtt

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

/*
WriteTo writes f to w as a WebVTT file: the signature line with the
description, the style sheets, the regions and the cues, each block apart by a
blank line. Nothing is written when f has a value that WebVTT cannot hold or
that would not be parsed back as it is, for which the error wraps ErrInvalid:

  - a line break, a NULL or "-->" in the description or the identifier of a
    cue, or ASCII whitespace or "-->" in the identifier of a region,
  - an empty style sheet, or a blank line or "-->" in a style sheet or the
    text of a cue,
  - a negative time, a percentage out of 0 to 100, a number not finite, or a
    value of none of the constants of its type,
  - a line alignment other than start, or SnapToLines false, of an auto line,
    and a position alignment other than auto of an auto position,
  - a region of a cue that is not the last region of its identifier in
    f.Regions, or a region of a cue that is vertical, of a line or of a size
    other than 100, as the parser drops the region of these.

Times are written to the millisecond, the rest truncated. PauseOnExit is not
written: a WebVTT file has no such setting.
*/
func (f *File) WriteTo(w io.Writer) (int64, error) {
	b, err := f.MarshalText()
	if err != nil {
		return 0, err
	}

	n, err := w.Write(b)
	return int64(n), err
}

// MarshalText is f as a WebVTT file. See WriteTo.
func (f *File) MarshalText() ([]byte, error) {
	var buf bytes.Buffer
	buf.Grow(f.sizeHint())
	if err := f.write(&buf); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// sizeHint is about the size f is written at.
func (f *File) sizeHint() int {
	size := len(signature) + len(f.Description) + len(f.Regions)*128
	for _, css := range f.StyleSheets {
		size += len(css) + len("\nSTYLE\n\n")
	}
	for _, c := range f.Cues {
		if c != nil {
			size += len(c.ID) + len(c.Text) + 64
		}
	}

	return size
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, args...)...)
}

func (f *File) write(buf *bytes.Buffer) error {
	if err := checkLine("description", f.Description); err != nil {
		return err
	}
	buf.WriteString(signature)
	if f.Description != "" {
		buf.WriteString(" ")
		buf.WriteString(f.Description)
	}
	buf.WriteString("\n")

	for i, css := range f.StyleSheets {
		if err := checkLines(fmt.Sprintf("style sheet %d", i), css); err != nil {
			return err
		}
		if css == "" {
			return invalid("style sheet %d is empty", i)
		}
		buf.WriteString("\nSTYLE\n")
		buf.WriteString(css)
		buf.WriteString("\n")
	}

	for i, region := range f.Regions {
		if err := writeRegion(buf, region); err != nil {
			return fmt.Errorf("region %d: %w", i, err)
		}
	}

	for i, cue := range f.Cues {
		if err := f.writeCue(buf, cue); err != nil {
			return fmt.Errorf("cue %d: %w", i, err)
		}
	}

	return nil
}

// checkLine checks s is a line that is read back as it is.
func checkLine(name, s string) error {
	if !utf8.ValidString(s) {
		return invalid("%s is not UTF-8", name)
	}
	if strings.ContainsAny(s, "\n\r\x00") {
		return invalid("%s has a line break or a NULL", name)
	}
	if strings.Contains(s, "-->") {
		return invalid(`%s has "-->"`, name)
	}

	return nil
}

// checkLines checks s is lines, none blank, that are read back as they are.
func checkLines(name, s string) error {
	if s == "" {
		return nil
	}
	for line := range strings.SplitSeq(s, "\n") {
		if line == "" {
			return invalid("%s has a blank line", name)
		}
		if err := checkLine(name, line); err != nil {
			return err
		}
	}

	return nil
}

func writeRegion(buf *bytes.Buffer, r *Region) error {
	if r == nil {
		return invalid("nil region")
	}
	if strings.ContainsFunc(r.ID, isASCIIWhitespace) {
		return invalid("id %q has ASCII whitespace", r.ID)
	}
	if err := checkLine("id", r.ID); err != nil {
		return err
	}
	if r.Lines < 0 {
		return invalid("lines %d is negative", r.Lines)
	}
	if !r.Scroll.Valid() {
		return invalid("scroll %q", r.Scroll)
	}

	buf.WriteString("\nREGION\n")
	if r.ID != "" {
		buf.WriteString("id:")
		buf.WriteString(r.ID)
		buf.WriteString(" ")
	}
	buf.WriteString("width:")
	if err := writePercentage(buf, "width", r.Width); err != nil {
		return err
	}
	buf.WriteString(" lines:")
	buf.Write(strconv.AppendInt(buf.AvailableBuffer(), int64(r.Lines), 10))
	for _, anchor := range [...]struct {
		name string
		x, y float64
	}{
		{"regionanchor", r.RegionAnchorX, r.RegionAnchorY},
		{"viewportanchor", r.ViewportAnchorX, r.ViewportAnchorY},
	} {
		buf.WriteString(" ")
		buf.WriteString(anchor.name)
		buf.WriteString(":")
		if err := writePercentage(buf, anchor.name, anchor.x); err != nil {
			return err
		}
		buf.WriteString(",")
		if err := writePercentage(buf, anchor.name, anchor.y); err != nil {
			return err
		}
	}
	if r.Scroll != ScrollNone {
		buf.WriteString(" scroll:")
		buf.WriteString(string(r.Scroll))
	}
	buf.WriteString("\n")

	return nil
}

func (f *File) writeCue(buf *bytes.Buffer, c *Cue) error {
	if c == nil {
		return invalid("nil cue")
	}
	if err := checkLine("id", c.ID); err != nil {
		return err
	}
	if err := checkLines("text", c.Text); err != nil {
		return err
	}
	if c.Start < 0 || c.End < 0 {
		return invalid("negative time")
	}

	buf.WriteString("\n")
	if c.ID != "" {
		buf.WriteString(c.ID)
		buf.WriteString("\n")
	}
	buf.Write(appendTimestamp(buf.AvailableBuffer(), c.Start))
	buf.WriteString(" --> ")
	buf.Write(appendTimestamp(buf.AvailableBuffer(), c.End))
	if err := f.writeCueSettings(buf, c); err != nil {
		return err
	}
	buf.WriteString("\n")
	if c.Text != "" {
		buf.WriteString(c.Text)
		buf.WriteString("\n")
	}

	return nil
}

// writeCueSettings writes the settings of c, each after a space, the defaults
// left out.
func (f *File) writeCueSettings(buf *bytes.Buffer, c *Cue) error {
	if c.Region != nil {
		if c.Region.ID == "" || lastRegion(f.Regions, c.Region.ID) != c.Region {
			return invalid("the region is not the last region of its id in the file")
		}
		if c.Vertical != Horizontal || !c.LineAuto || c.Size != 100 {
			return invalid("a region of a vertical cue, or of a cue of a line or a size")
		}
		buf.WriteString(" region:")
		buf.WriteString(c.Region.ID)
	}

	if !c.Vertical.Valid() {
		return invalid("vertical %q", c.Vertical)
	}
	if c.Vertical != Horizontal {
		buf.WriteString(" vertical:")
		buf.WriteString(string(c.Vertical))
	}

	if err := writeLineSetting(buf, c); err != nil {
		return err
	}
	if err := writePositionSetting(buf, c); err != nil {
		return err
	}

	if c.Size != 100 {
		buf.WriteString(" size:")
		if err := writePercentage(buf, "size", c.Size); err != nil {
			return err
		}
	}

	if !c.Align.Valid() {
		return invalid("align %q", c.Align)
	}
	if c.Align != AlignCenter {
		buf.WriteString(" align:")
		buf.WriteString(string(c.Align))
	}

	return nil
}

func writeLineSetting(buf *bytes.Buffer, c *Cue) error {
	if !c.LineAlign.Valid() {
		return invalid("line alignment %q", c.LineAlign)
	}
	if c.LineAuto {
		if c.LineAlign != LineAlignStart || !c.SnapToLines {
			return invalid("a line alignment or a snap-to-lines false of an auto line")
		}
		return nil
	}

	buf.WriteString(" line:")
	if c.SnapToLines {
		if math.IsNaN(c.Line) || math.IsInf(c.Line, 0) {
			return invalid("line %v", c.Line)
		}
		buf.Write(strconv.AppendFloat(buf.AvailableBuffer(), c.Line, 'f', -1, 64))
	} else if err := writePercentage(buf, "line", c.Line); err != nil {
		return err
	}
	if c.LineAlign != LineAlignStart {
		buf.WriteString(",")
		buf.WriteString(string(c.LineAlign))
	}

	return nil
}

func writePositionSetting(buf *bytes.Buffer, c *Cue) error {
	if !c.PositionAlign.Valid() {
		return invalid("position alignment %q", c.PositionAlign)
	}
	if c.PositionAuto {
		if c.PositionAlign != PositionAlignAuto {
			return invalid("a position alignment of an auto position")
		}
		return nil
	}

	buf.WriteString(" position:")
	if err := writePercentage(buf, "position", c.Position); err != nil {
		return err
	}
	if c.PositionAlign != PositionAlignAuto {
		buf.WriteString(",")
		buf.WriteString(string(c.PositionAlign))
	}

	return nil
}

func writePercentage(buf *bytes.Buffer, name string, n float64) error {
	if math.IsNaN(n) || n < 0 || n > 100 {
		return invalid("%s %v is not a percentage from 0 to 100", name, n)
	}
	if n == 0 {
		n = 0 // -0 is written as 0, as "-0%" is no percentage.
	}
	buf.Write(strconv.AppendFloat(buf.AvailableBuffer(), n, 'f', -1, 64))
	buf.WriteString("%")

	return nil
}
