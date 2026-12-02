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
	if err := f.write(&buf); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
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

	regions := lastRegions(f.Regions)
	for i, cue := range f.Cues {
		if err := writeCue(buf, regions, cue); err != nil {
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

	var settings []string
	if r.ID != "" {
		settings = append(settings, "id:"+r.ID)
	}
	width, err := formatPercentage("width", r.Width)
	if err != nil {
		return err
	}
	settings = append(settings, "width:"+width, "lines:"+strconv.Itoa(r.Lines))
	for _, anchor := range []struct {
		name string
		x, y float64
	}{
		{"regionanchor", r.RegionAnchorX, r.RegionAnchorY},
		{"viewportanchor", r.ViewportAnchorX, r.ViewportAnchorY},
	} {
		x, err := formatPercentage(anchor.name, anchor.x)
		if err != nil {
			return err
		}
		y, err := formatPercentage(anchor.name, anchor.y)
		if err != nil {
			return err
		}
		settings = append(settings, anchor.name+":"+x+","+y)
	}
	if r.Scroll != ScrollNone {
		settings = append(settings, "scroll:"+string(r.Scroll))
	}

	buf.WriteString("\nREGION\n")
	buf.WriteString(strings.Join(settings, " "))
	buf.WriteString("\n")

	return nil
}

func writeCue(buf *bytes.Buffer, regions map[string]*Region, c *Cue) error {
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

	settings, err := cueSettings(regions, c)
	if err != nil {
		return err
	}

	buf.WriteString("\n")
	if c.ID != "" {
		buf.WriteString(c.ID)
		buf.WriteString("\n")
	}
	buf.WriteString(FormatTimestamp(c.Start))
	buf.WriteString(" --> ")
	buf.WriteString(FormatTimestamp(c.End))
	for _, setting := range settings {
		buf.WriteString(" ")
		buf.WriteString(setting)
	}
	buf.WriteString("\n")
	if c.Text != "" {
		buf.WriteString(c.Text)
		buf.WriteString("\n")
	}

	return nil
}

// cueSettings are the settings of c, the defaults left out. regions maps the
// identifier of each region of the file to the last region of the identifier.
func cueSettings(regions map[string]*Region, c *Cue) ([]string, error) {
	var settings []string
	if c.Region != nil {
		if c.Region.ID == "" || regions[c.Region.ID] != c.Region {
			return nil, invalid("the region is not the last region of its id in the file")
		}
		if c.Vertical != Horizontal || !c.LineAuto || c.Size != 100 {
			return nil, invalid("a region of a vertical cue, or of a cue of a line or a size")
		}
		settings = append(settings, "region:"+c.Region.ID)
	}

	if !c.Vertical.Valid() {
		return nil, invalid("vertical %q", c.Vertical)
	}
	if c.Vertical != Horizontal {
		settings = append(settings, "vertical:"+string(c.Vertical))
	}

	line, err := lineSetting(c)
	if err != nil {
		return nil, err
	}
	if line != "" {
		settings = append(settings, "line:"+line)
	}

	position, err := positionSetting(c)
	if err != nil {
		return nil, err
	}
	if position != "" {
		settings = append(settings, "position:"+position)
	}

	if c.Size != 100 {
		size, err := formatPercentage("size", c.Size)
		if err != nil {
			return nil, err
		}
		settings = append(settings, "size:"+size)
	}

	if !c.Align.Valid() {
		return nil, invalid("align %q", c.Align)
	}
	if c.Align != AlignCenter {
		settings = append(settings, "align:"+string(c.Align))
	}

	return settings, nil
}

func lineSetting(c *Cue) (string, error) {
	if !c.LineAlign.Valid() {
		return "", invalid("line alignment %q", c.LineAlign)
	}
	if c.LineAuto {
		if c.LineAlign != LineAlignStart || !c.SnapToLines {
			return "", invalid("a line alignment or a snap-to-lines false of an auto line")
		}
		return "", nil
	}

	var line string
	if c.SnapToLines {
		if math.IsNaN(c.Line) || math.IsInf(c.Line, 0) {
			return "", invalid("line %v", c.Line)
		}
		line = strconv.FormatFloat(c.Line, 'f', -1, 64)
	} else {
		percentage, err := formatPercentage("line", c.Line)
		if err != nil {
			return "", err
		}
		line = percentage
	}
	if c.LineAlign != LineAlignStart {
		line += "," + string(c.LineAlign)
	}

	return line, nil
}

func positionSetting(c *Cue) (string, error) {
	if !c.PositionAlign.Valid() {
		return "", invalid("position alignment %q", c.PositionAlign)
	}
	if c.PositionAuto {
		if c.PositionAlign != PositionAlignAuto {
			return "", invalid("a position alignment of an auto position")
		}
		return "", nil
	}

	position, err := formatPercentage("position", c.Position)
	if err != nil {
		return "", err
	}
	if c.PositionAlign != PositionAlignAuto {
		position += "," + string(c.PositionAlign)
	}

	return position, nil
}

func formatPercentage(name string, n float64) (string, error) {
	if math.IsNaN(n) || n < 0 || n > 100 {
		return "", invalid("%s %v is not a percentage from 0 to 100", name, n)
	}
	if n == 0 {
		n = 0 // -0 is written as 0, as "-0%" is no percentage.
	}

	return strconv.FormatFloat(n, 'f', -1, 64) + "%", nil
}
