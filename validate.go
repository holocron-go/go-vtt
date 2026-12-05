package vtt

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

/*
Validate reports whether f is a value that WebVTT can hold and that would be
parsed back as it is, which is what WriteTo and MarshalText write. The error
wraps ErrInvalid for:

  - a line break, a NULL or "-->" in the description, or a description that
    is not UTF-8,
  - an empty style sheet, or a blank line or "-->" in a style sheet,
  - a region that is not valid, by Region.Validate,
  - a cue that is not valid, by Cue.Validate,
  - a region of a cue whose identifier is of no region of f.Regions, or
    whose settings are not those of the last region of its identifier in
    f.Regions, as the parser refers a cue to that one.

The region of a cue is resolved by its identifier: it need not be the same
pointer as the region of f.Regions, so a copy of the region does. The
writer writes the identifier alone, and the parser refers the cue to the
region of f.Regions.

The error tells the first value found not valid, as "region 1: ..." or
"cue 2: ...".
*/
func (f *File) Validate() error {
	if err := f.validateHeader(); err != nil {
		return err
	}

	regions := lastRegions(f.Regions)
	for i, cue := range f.Cues {
		if err := validateCueIn(i, cue, regions); err != nil {
			return err
		}
	}

	return nil
}

// validateHeader is Validate of all of f but its cues.
func (f *File) validateHeader() error {
	if err := checkLine("description", f.Description); err != nil {
		return err
	}

	for i, css := range f.StyleSheets {
		if css == "" {
			return invalid("style sheet %d is empty", i)
		}
		if err := checkLines(fmt.Sprintf("style sheet %d", i), css); err != nil {
			return err
		}
	}

	for i, region := range f.Regions {
		if err := region.Validate(); err != nil {
			return fmt.Errorf("region %d: %w", i, err)
		}
	}

	return nil
}

// validateCueIn is Validate of cue i of a file whose regions, by lastRegions,
// are regions.
func validateCueIn(i int, cue *Cue, regions map[string]*Region) error {
	if err := cue.Validate(); err != nil {
		return fmt.Errorf("cue %d: %w", i, err)
	}
	if err := checkCueRegion(cue.Region, regions); err != nil {
		return fmt.Errorf("cue %d: %w", i, err)
	}

	return nil
}

// checkCueRegion checks r, the region of a cue valid by Cue.Validate, is nil
// or of the settings of the region of its identifier in regions, by
// lastRegions.
func checkCueRegion(r *Region, regions map[string]*Region) error {
	if r == nil {
		return nil
	}
	last, ok := regions[r.ID]
	if !ok {
		return invalid("region %q is not in the file", r.ID)
	}
	if last != r && *last != *r {
		return invalid("region %q is not of the settings of the last region of its id in the file", r.ID)
	}

	return nil
}

/*
Validate reports whether r is a region that WebVTT can hold and that would be
parsed back as it is. The error wraps ErrInvalid for a nil region, ASCII
whitespace, a line break, a NULL or "-->" in the identifier, a negative number
of lines, a width or an anchor that is not a percentage from 0 to 100, or a
scroll value of none of the constants of Scroll.
*/
func (r *Region) Validate() error {
	if r == nil {
		return invalid("nil region")
	}
	if strings.ContainsFunc(r.ID, isASCIIWhitespace[rune]) {
		return invalid("id %q has ASCII whitespace", r.ID)
	}
	if err := checkLine("id", r.ID); err != nil {
		return err
	}
	if r.Lines < 0 {
		return invalid("lines %d is negative", r.Lines)
	}
	for _, p := range []struct {
		name string
		n    float64
	}{
		{"width", r.Width},
		{"regionanchor", r.RegionAnchorX},
		{"regionanchor", r.RegionAnchorY},
		{"viewportanchor", r.ViewportAnchorX},
		{"viewportanchor", r.ViewportAnchorY},
	} {
		if err := checkPercentage(p.name, p.n); err != nil {
			return err
		}
	}
	if !r.Scroll.Valid() {
		return invalid("scroll %q", r.Scroll)
	}

	return nil
}

/*
Validate reports whether c is a cue that WebVTT can hold and that would be
parsed back as it is. The error wraps ErrInvalid for:

  - a nil cue,
  - a line break, a NULL or "-->" in the identifier, or a blank line or "-->"
    in the text,
  - a negative time, a percentage out of 0 to 100, a number not finite, or a
    value of none of the constants of its type,
  - a line alignment other than start, or SnapToLines false, of an auto line,
    and a position alignment other than auto of an auto position,
  - a region of no identifier or not valid by Region.Validate, or a region of
    a cue that is vertical, of a line or of a size other than 100, as the
    parser drops the region of these.

Whether the region is the one of its identifier in a file is left to
File.Validate.
*/
func (c *Cue) Validate() error {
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

	if c.Region != nil {
		if c.Region.ID == "" {
			return invalid("the region has no id")
		}
		if err := c.Region.Validate(); err != nil {
			return fmt.Errorf("region: %w", err)
		}
		if c.Vertical != Horizontal || !c.LineAuto || c.Size != 100 {
			return invalid("a region of a vertical cue, or of a cue of a line or a size")
		}
	}

	if !c.Vertical.Valid() {
		return invalid("vertical %q", c.Vertical)
	}
	if err := c.validateLine(); err != nil {
		return err
	}
	if err := c.validatePosition(); err != nil {
		return err
	}
	if err := checkPercentage("size", c.Size); err != nil {
		return err
	}
	if !c.Align.Valid() {
		return invalid("align %q", c.Align)
	}

	return nil
}

func (c *Cue) validateLine() error {
	if !c.LineAlign.Valid() {
		return invalid("line alignment %q", c.LineAlign)
	}
	if c.LineAuto {
		if c.LineAlign != LineAlignStart || !c.SnapToLines {
			return invalid("a line alignment or a snap-to-lines false of an auto line")
		}
		return nil
	}
	if !c.SnapToLines {
		return checkPercentage("line", c.Line)
	}
	if math.IsNaN(c.Line) || math.IsInf(c.Line, 0) {
		return invalid("line %v", c.Line)
	}

	return nil
}

func (c *Cue) validatePosition() error {
	if !c.PositionAlign.Valid() {
		return invalid("position alignment %q", c.PositionAlign)
	}
	if c.PositionAuto {
		if c.PositionAlign != PositionAlignAuto {
			return invalid("a position alignment of an auto position")
		}
		return nil
	}

	return checkPercentage("position", c.Position)
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, args...)...)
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

func checkPercentage(name string, n float64) error {
	if math.IsNaN(n) || n < 0 || n > 100 {
		return invalid("%s %v is not a percentage from 0 to 100", name, n)
	}

	return nil
}

/*
ValidateStrict is Validate, and also checks what a valid WebVTT file has, which
the parser does not need: each cue ends after it starts, and starts no earlier
than the cue before it. The times are compared as they are written, to the
millisecond. The error wraps ErrInvalid.

The writer does not check these, so that a file parsed is written back as it
is; call ValidateStrict before writing to write a valid WebVTT file only.
*/
func (f *File) ValidateStrict() error {
	if err := f.Validate(); err != nil {
		return err
	}

	for i, cue := range f.Cues {
		if err := cue.checkTimes(); err != nil {
			return fmt.Errorf("cue %d: %w", i, err)
		}
		if i > 0 && writtenTime(cue.Start) < writtenTime(f.Cues[i-1].Start) {
			return fmt.Errorf("cue %d: %w", i, invalid("start %s is before the start %s of the cue before it",
				FormatTimestamp(cue.Start), FormatTimestamp(f.Cues[i-1].Start)))
		}
	}

	return nil
}

// ValidateStrict is Validate, and also checks c ends after it starts, as a
// valid WebVTT file has it, the times compared to the millisecond as they are
// written. See File.ValidateStrict.
func (c *Cue) ValidateStrict() error {
	if err := c.Validate(); err != nil {
		return err
	}

	return c.checkTimes()
}

// checkTimes checks c ends after it starts, to the millisecond.
func (c *Cue) checkTimes() error {
	if writtenTime(c.End) <= writtenTime(c.Start) {
		return invalid("end %s is not after start %s", FormatTimestamp(c.End), FormatTimestamp(c.Start))
	}

	return nil
}

// writtenTime is d as it is written: to the millisecond.
func writtenTime(d time.Duration) time.Duration {
	return d.Truncate(time.Millisecond)
}
