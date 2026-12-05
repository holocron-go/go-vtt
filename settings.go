package vtt

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

// collectTimingsAndSettings collects the timings and settings of line into
// cue, a cue region looked up in regions, false if line has no timings.
//
// refs: https://w3c.github.io/webvtt/#collect-webvtt-cue-timings-and-settings
func collectTimingsAndSettings(line string, regions map[string]*Region, cue *Cue) bool {
	pos := skipWhitespace(line, 0)
	start, pos, ok := collectTimestamp(line, pos)
	if !ok {
		return false
	}

	pos = skipWhitespace(line, pos)
	if !strings.HasPrefix(line[pos:], "-->") {
		return false
	}
	pos = skipWhitespace(line, pos+len("-->"))

	end, pos, ok := collectTimestamp(line, pos)
	if !ok {
		return false
	}

	cue.Start, cue.End = start, end
	parseCueSettings(line[pos:], regions, cue)

	return true
}

func skipWhitespace(s string, pos int) int {
	for pos < len(s) && isASCIIWhitespace(s[pos]) {
		pos++
	}

	return pos
}

// settingNameValue is the name and the value of a setting name:value, false
// if setting has no colon, or one first or last.
func settingNameValue(setting string) (string, string, bool) {
	name, value, ok := strings.Cut(setting, ":")
	return name, value, ok && name != "" && value != ""
}

// parseCueSettings parses the settings of input into cue, a cue region
// looked up in regions, the last region of each identifier.
//
// refs: https://w3c.github.io/webvtt/#parse-the-webvtt-cue-settings
func parseCueSettings(input string, regions map[string]*Region, cue *Cue) {
	for _, setting := range splitOnASCIIWhitespace(input) {
		name, value, ok := settingNameValue(setting)
		if !ok {
			continue
		}

		switch name {
		case "region":
			cue.Region = regions[value]
		case "vertical":
			switch WritingDirection(value) {
			case VerticalGrowingLeft, VerticalGrowingRight:
				cue.Vertical = WritingDirection(value)
			}
			if cue.Vertical != Horizontal {
				cue.Region = nil
			}
		case "line":
			parseLineSetting(value, cue)
		case "position":
			parsePositionSetting(value, cue)
		case "size":
			if size, ok := parsePercentage(value); ok {
				cue.Size = size
				if size != 100 {
					cue.Region = nil
				}
			}
		case "align":
			if Align(value).Valid() {
				cue.Align = Align(value)
			}
		}
	}
}

// lastRegions maps the identifier of each of regions to the last of them of
// the identifier, nil regions left out.
func lastRegions(regions []*Region) map[string]*Region {
	m := make(map[string]*Region, len(regions))
	for _, region := range regions {
		if region != nil {
			m[region.ID] = region
		}
	}

	return m
}

func parseLineSetting(value string, cue *Cue) {
	linePos, lineAlign, hasAlign := strings.Cut(value, ",")
	if !strings.ContainsAny(linePos, "0123456789") {
		return
	}

	percent := strings.HasSuffix(linePos, "%")
	var number float64
	if percent {
		n, ok := parsePercentage(linePos)
		if !ok {
			return
		}
		number = n
	} else {
		n, ok := parseLineNumber(linePos)
		if !ok {
			return
		}
		number = n
	}

	if hasAlign {
		if !LineAlign(lineAlign).Valid() {
			return
		}
		cue.LineAlign = LineAlign(lineAlign)
	}

	cue.LineAuto, cue.Line = false, number
	cue.SnapToLines = !percent
	cue.Region = nil
}

// parseLineNumber is the number of a line setting not a percentage: an
// optional "-", then digits with at most one "." between two of them.
func parseLineNumber(s string) (float64, bool) {
	if s == "" {
		return 0, false
	}
	if strings.Trim(s, "-.0123456789") != "" || strings.Contains(s[1:], "-") || strings.Count(s, ".") > 1 {
		return 0, false
	}
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		if dot == 0 || dot == len(s)-1 || !isASCIIDigit(s[dot-1]) || !isASCIIDigit(s[dot+1]) {
			return 0, false
		}
	}

	return parseFloat(s)
}

func parsePositionSetting(value string, cue *Cue) {
	colPos, colAlign, hasAlign := strings.Cut(value, ",")
	number, ok := parsePercentage(colPos)
	if !ok {
		return
	}

	if hasAlign {
		if colAlign == string(PositionAlignAuto) || !PositionAlign(colAlign).Valid() {
			return
		}
		cue.PositionAlign = PositionAlign(colAlign)
	}

	cue.PositionAuto, cue.Position = false, number
}

// collectRegionSettings parses the settings of input into region.
//
// refs: https://w3c.github.io/webvtt/#collect-webvtt-region-settings
func collectRegionSettings(input string, region *Region) {
	for _, setting := range splitOnASCIIWhitespace(input) {
		name, value, ok := settingNameValue(setting)
		if !ok {
			continue
		}

		switch name {
		case "id":
			region.ID = value
		case "width":
			if width, ok := parsePercentage(value); ok {
				region.Width = width
			}
		case "lines":
			if lines, ok := parseDigits(value); ok {
				region.Lines = lines
			}
		case "regionanchor":
			if x, y, ok := parsePercentagePair(value); ok {
				region.RegionAnchorX, region.RegionAnchorY = x, y
			}
		case "viewportanchor":
			if x, y, ok := parsePercentagePair(value); ok {
				region.ViewportAnchorX, region.ViewportAnchorY = x, y
			}
		case "scroll":
			if value == string(ScrollUp) {
				region.Scroll = ScrollUp
			}
		}
	}
}

// parseDigits is the integer of s of ASCII digits only. A number too large
// for an int is math.MaxInt.
func parseDigits(s string) (int, bool) {
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return 0, false
	}

	n, err := strconv.ParseInt(s, 10, 0)
	if err != nil {
		return math.MaxInt, true
	}

	return int(n), true
}

func parsePercentagePair(value string) (float64, float64, bool) {
	first, second, ok := strings.Cut(value, ",")
	if !ok {
		return 0, 0, false
	}
	x, okX := parsePercentage(first)
	y, okY := parsePercentage(second)

	return x, y, okX && okY
}

// parsePercentage parses a WebVTT percentage, digits with an optional
// fraction then "%", from 0 to 100.
//
// refs: https://w3c.github.io/webvtt/#parse-a-percentage-string
func parsePercentage(s string) (float64, bool) {
	number, ok := strings.CutSuffix(s, "%")
	if !ok || !isPercentageNumber(number) {
		return 0, false
	}

	n, ok := parseFloat(number)
	if !ok || n < 0 || n > 100 {
		return 0, false
	}

	return n, true
}

// isPercentageNumber reports whether s is one or more ASCII digits,
// optionally followed by "." and one or more ASCII digits.
func isPercentageNumber(s string) bool {
	integer, fraction, hasFraction := strings.Cut(s, ".")
	return isDigits(integer) && (!hasFraction || isDigits(fraction))
}

func isDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// parseFloat parses a number the syntax of which is checked, as the rules for
// parsing floating-point number values of HTML do: a number too large is an
// error, and -0 is 0.
//
// refs: https://html.spec.whatwg.org/multipage/common-microsyntaxes.html#rules-for-parsing-floating-point-number-values
func parseFloat(s string) (float64, bool) {
	n, err := strconv.ParseFloat(s, 64)
	if err != nil && (!errors.Is(err, strconv.ErrRange) || math.IsInf(n, 0)) {
		return 0, false
	}
	if n == 0 {
		n = 0
	}

	return n, true
}
