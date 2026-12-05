package vtt

import (
	"bytes"
	"io"
	"strconv"
	"strings"
	"time"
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

WriteTo writes as WriteToWithOptions does with the zero WriteOptions.
*/
func (f *File) WriteTo(w io.Writer) (int64, error) {
	return f.WriteToWithOptions(w, WriteOptions{})
}

// WriteToWithOptions is WriteTo, written as opts tell. See WriteOptions.
func (f *File) WriteToWithOptions(w io.Writer, opts WriteOptions) (int64, error) {
	b, err := f.MarshalTextWithOptions(opts)
	if err != nil {
		return 0, err
	}

	n, err := w.Write(b)
	return int64(n), err
}

// MarshalText is f as a WebVTT file. See WriteTo.
func (f *File) MarshalText() ([]byte, error) {
	return f.MarshalTextWithOptions(WriteOptions{})
}

// MarshalTextWithOptions is MarshalText, written as opts tell. See
// WriteOptions.
func (f *File) MarshalTextWithOptions(opts WriteOptions) ([]byte, error) {
	if err := f.Validate(); err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	opts.write(&buf, f)

	return buf.Bytes(), nil
}

// write writes f, valid by Validate, to buf.
func (o *WriteOptions) write(buf *bytes.Buffer, f *File) {
	o.writeHeader(buf, f)
	for _, cue := range f.Cues {
		o.writeCue(buf, cue)
	}
}

// writeHeader writes all of f but its cues to buf.
func (o *WriteOptions) writeHeader(buf *bytes.Buffer, f *File) {
	buf.WriteString(signature)
	if f.Description != "" {
		buf.WriteString(" ")
		buf.WriteString(f.Description)
	}
	o.writeLineBreak(buf)

	for _, css := range f.StyleSheets {
		o.writeBlankLines(buf)
		buf.WriteString("STYLE")
		o.writeLineBreak(buf)
		o.writeLines(buf, css)
		o.writeLineBreak(buf)
	}

	for _, region := range f.Regions {
		o.writeRegion(buf, region)
	}
}

func (o *WriteOptions) writeRegion(buf *bytes.Buffer, r *Region) {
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

	o.writeBlankLines(buf)
	buf.WriteString("REGION")
	o.writeLineBreak(buf)
	buf.WriteString(strings.Join(settings, " "))
	o.writeLineBreak(buf)
}

func (o *WriteOptions) writeCue(buf *bytes.Buffer, c *Cue) {
	o.writeBlankLines(buf)
	if c.ID != "" {
		buf.WriteString(c.ID)
		o.writeLineBreak(buf)
	}
	o.writeTimestamp(buf, c.Start)
	buf.WriteString(" --> ")
	o.writeTimestamp(buf, c.End)
	for _, setting := range o.cueSettings(c) {
		buf.WriteString(" ")
		buf.WriteString(setting)
	}
	o.writeLineBreak(buf)
	if c.Text != "" {
		o.writeLines(buf, c.Text)
		o.writeLineBreak(buf)
	}
}

// writeTimestamp writes d, a time of a cue valid by Validate, so not negative,
// as a timestamp of a cue timing.
func (o *WriteOptions) writeTimestamp(buf *bytes.Buffer, d time.Duration) {
	if o.OmitZeroHours && d < time.Hour {
		buf.Write(appendShortTimestamp(buf.AvailableBuffer(), d))
		return
	}
	buf.Write(appendTimestamp(buf.AvailableBuffer(), d))
}

// writeLineBreak writes a line break.
func (o *WriteOptions) writeLineBreak(buf *bytes.Buffer) {
	if o.CRLF {
		buf.WriteString("\r\n")
		return
	}
	buf.WriteByte('\n')
}

// writeBlankLines writes the blank lines before a block.
func (o *WriteOptions) writeBlankLines(buf *bytes.Buffer) {
	for range max(o.BlankLines, 1) {
		o.writeLineBreak(buf)
	}
}

// writeLines writes s, lines apart by a line feed, with the line breaks of o.
func (o *WriteOptions) writeLines(buf *bytes.Buffer, s string) {
	if !o.CRLF {
		buf.WriteString(s)
		return
	}
	for {
		line, rest, found := strings.Cut(s, "\n")
		buf.WriteString(line)
		if !found {
			return
		}
		o.writeLineBreak(buf)
		s = rest
	}
}

// cueSettings are the settings of c, the defaults left out unless
// ExplicitDefaults.
func (o *WriteOptions) cueSettings(c *Cue) []string {
	var settings []string
	if c.Region != nil {
		settings = append(settings, "region:"+c.Region.ID)
	}
	if c.Vertical != Horizontal {
		settings = append(settings, "vertical:"+string(c.Vertical))
	}
	if !c.LineAuto {
		settings = append(settings, "line:"+o.lineSetting(c))
	}
	if !c.PositionAuto {
		settings = append(settings, "position:"+positionSetting(c))
	}
	if c.Size != 100 || o.ExplicitDefaults {
		settings = append(settings, "size:"+formatPercentage(c.Size))
	}
	if c.Align != AlignCenter || o.ExplicitDefaults {
		settings = append(settings, "align:"+string(c.Align))
	}

	return settings
}

func (o *WriteOptions) lineSetting(c *Cue) string {
	var line string
	if c.SnapToLines {
		line = strconv.FormatFloat(c.Line, 'f', -1, 64)
	} else {
		line = formatPercentage(c.Line)
	}
	if c.LineAlign != LineAlignStart || o.ExplicitDefaults {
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
