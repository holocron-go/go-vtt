package vtt

import (
	"bytes"
	"io"
	"strconv"
	"strings"
)

/*
WriteTo writes f to w as a WebVTT file: the signature line with the
description, the style sheets, the regions and the cues, each block apart by a
blank line. Nothing is written when f is not valid by File.Validate, a value
that WebVTT cannot hold or that would not be parsed back as it is, for which
the error is the one of Validate and wraps ErrInvalid.

Times are written to the millisecond, the rest truncated. PauseOnExit is not
written: a WebVTT file has no such setting.

WriteTo holds the whole file in memory before it writes it. Encoder writes a
file a cue at a time instead, with no such guarantee for the whole file.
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
	if err := f.Validate(); err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	f.write(&buf)

	return buf.Bytes(), nil
}

// write writes f, valid by Validate, to buf.
func (f *File) write(buf *bytes.Buffer) {
	f.writeHeader(buf)
	for _, cue := range f.Cues {
		writeCue(buf, cue)
	}
}

// writeHeader writes all of f but its cues to buf.
func (f *File) writeHeader(buf *bytes.Buffer) {
	buf.WriteString(signature)
	if f.Description != "" {
		buf.WriteString(" ")
		buf.WriteString(f.Description)
	}
	buf.WriteString("\n")

	for _, css := range f.StyleSheets {
		buf.WriteString("\nSTYLE\n")
		buf.WriteString(css)
		buf.WriteString("\n")
	}

	for _, region := range f.Regions {
		writeRegion(buf, region)
	}
}

func writeRegion(buf *bytes.Buffer, r *Region) {
	var settings []string
	if r.ID != "" {
		settings = append(settings, "id:"+r.ID)
	}
	settings = append(settings,
		"width:"+formatPercentage(r.Width),
		"lines:"+strconv.Itoa(r.Lines),
		"regionanchor:"+formatPercentage(r.RegionAnchorX)+","+formatPercentage(r.RegionAnchorY),
		"viewportanchor:"+formatPercentage(r.ViewportAnchorX)+","+formatPercentage(r.ViewportAnchorY),
	)
	if r.Scroll != ScrollNone {
		settings = append(settings, "scroll:"+string(r.Scroll))
	}

	buf.WriteString("\nREGION\n")
	buf.WriteString(strings.Join(settings, " "))
	buf.WriteString("\n")
}

func writeCue(buf *bytes.Buffer, c *Cue) {
	buf.WriteString("\n")
	if c.ID != "" {
		buf.WriteString(c.ID)
		buf.WriteString("\n")
	}
	buf.Write(appendTimestamp(buf.AvailableBuffer(), c.Start))
	buf.WriteString(" --> ")
	buf.Write(appendTimestamp(buf.AvailableBuffer(), c.End))
	for _, setting := range cueSettings(c) {
		buf.WriteString(" ")
		buf.WriteString(setting)
	}
	buf.WriteString("\n")
	if c.Text != "" {
		buf.WriteString(c.Text)
		buf.WriteString("\n")
	}
}

// cueSettings are the settings of c, the defaults left out.
func cueSettings(c *Cue) []string {
	var settings []string
	if c.Region != nil {
		settings = append(settings, "region:"+c.Region.ID)
	}
	if c.Vertical != Horizontal {
		settings = append(settings, "vertical:"+string(c.Vertical))
	}
	if !c.LineAuto {
		settings = append(settings, "line:"+lineSetting(c))
	}
	if !c.PositionAuto {
		settings = append(settings, "position:"+positionSetting(c))
	}
	if c.Size != 100 {
		settings = append(settings, "size:"+formatPercentage(c.Size))
	}
	if c.Align != AlignCenter {
		settings = append(settings, "align:"+string(c.Align))
	}

	return settings
}

func lineSetting(c *Cue) string {
	var line string
	if c.SnapToLines {
		line = strconv.FormatFloat(c.Line, 'f', -1, 64)
	} else {
		line = formatPercentage(c.Line)
	}
	if c.LineAlign != LineAlignStart {
		line += "," + string(c.LineAlign)
	}

	return line
}

func positionSetting(c *Cue) string {
	position := formatPercentage(c.Position)
	if c.PositionAlign != PositionAlignAuto {
		position += "," + string(c.PositionAlign)
	}

	return position
}

// formatPercentage is n, a percentage from 0 to 100, as a WebVTT percentage.
func formatPercentage(n float64) string {
	if n == 0 {
		n = 0 // -0 is written as 0, as "-0%" is no percentage.
	}

	return strconv.FormatFloat(n, 'f', -1, 64) + "%"
}
