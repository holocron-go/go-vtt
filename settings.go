package vtt

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

// collectTimingsAndSettings collects the timings and settings of line, the
// line lineNo of the file, into cue, a cue region looked up in regions, false
// if line has no timings. The settings passed over are reported to diag.
//
// refs: https://w3c.github.io/webvtt/#collect-webvtt-cue-timings-and-settings
func collectTimingsAndSettings(line string, regions map[string]*Region, cue *Cue, diag diagnoseFunc, lineNo int) bool {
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
	parseCueSettings(line[pos:], regions, cue, diag, lineNo)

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

// parseCueSettings parses the settings of input, of the line lineNo of the
// file, into cue, a cue region looked up in regions, the last region of each
// identifier. The settings passed over, and a region dropped, are reported to
// diag.
//
// refs: https://w3c.github.io/webvtt/#parse-the-webvtt-cue-settings
func parseCueSettings(input string, regions map[string]*Region, cue *Cue, diag diagnoseFunc, lineNo int) {
	for _, setting := range splitOnASCIIWhitespace(input) {
		name, value, ok := settingNameValue(setting)
		if !ok {
			diag.report(lineNo, "the cue setting %q is not name:value, so it is ignored", setting)
			continue
		}

		region := cue.Region
		valid := true
		switch name {
		case "region":
			cue.Region = regions[value]
			valid = cue.Region != nil
		case "vertical":
			switch WritingDirection(value) {
			case VerticalGrowingLeft, VerticalGrowingRight:
				cue.Vertical = WritingDirection(value)
			default:
				valid = false
			}
			if cue.Vertical != Horizontal {
				cue.Region = nil
			}
		case "line":
			valid = parseLineSetting(value, cue)
		case "position":
			valid = parsePositionSetting(value, cue)
		case "size":
			var size float64
			if size, valid = parsePercentage(value); valid {
				cue.Size = size
				if size != 100 {
					cue.Region = nil
				}
			}
		case "align":
			valid = Align(value).Valid()
			if valid {
				cue.Align = Align(value)
			}
		default:
			diag.report(lineNo, "the cue setting %q is not of WebVTT, so it is ignored", setting)
			continue
		}

		if diag != nil {
			diagnoseCueSetting(diag, lineNo, setting, name, valid, region, cue.Region)
		}
	}
}

// diagnoseCueSetting reports setting, of name, of the line lineNo, if it is not
// valid, or if it drops the region before it of the cue: before is the region
// of the cue before setting, and after the one after it.
func diagnoseCueSetting(diag diagnoseFunc, lineNo int, setting, name string, valid bool, before, after *Region) {
	switch {
	case !valid && name == "region":
		diag(lineNo, "the cue setting %q is of no region before it, so the cue has no region", setting)
	case !valid:
		diag(lineNo, "the value of the cue setting %q is not valid, so it is ignored", setting)
	}
	if name != "region" && before != nil && after == nil {
		diag(lineNo, "the cue setting %q drops the region of the cue, as a cue that is vertical, of a line or of a size other than 100%% has no region", setting)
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

// parseLineSetting parses the value of a line setting into cue, false if it
// is not valid.
func parseLineSetting(value string, cue *Cue) bool {
	linePos, lineAlign, hasAlign := strings.Cut(value, ",")
	if !strings.ContainsAny(linePos, "0123456789") {
		return false
	}

	percent := strings.HasSuffix(linePos, "%")
	var number float64
	if percent {
		n, ok := parsePercentage(linePos)
		if !ok {
			return false
		}
		number = n
	} else {
		n, ok := parseLineNumber(linePos)
		if !ok {
			return false
		}
		number = n
	}

	if hasAlign {
		if !LineAlign(lineAlign).Valid() {
			return false
		}
		cue.LineAlign = LineAlign(lineAlign)
	}

	cue.LineAuto, cue.Line = false, number
	cue.SnapToLines = !percent
	cue.Region = nil

	return true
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

// parsePositionSetting parses the value of a position setting into cue, false
// if it is not valid.
func parsePositionSetting(value string, cue *Cue) bool {
	colPos, colAlign, hasAlign := strings.Cut(value, ",")
	number, ok := parsePercentage(colPos)
	if !ok {
		return false
	}

	if hasAlign {
		if colAlign == string(PositionAlignAuto) || !PositionAlign(colAlign).Valid() {
			return false
		}
		cue.PositionAlign = PositionAlign(colAlign)
	}

	cue.PositionAuto, cue.Position = false, number

	return true
}

// collectRegionSettings parses the settings of input, lines of the file from
// the line lineNo, into region. The settings passed over are reported to diag.
//
// refs: https://w3c.github.io/webvtt/#collect-webvtt-region-settings
func collectRegionSettings(input string, region *Region, diag diagnoseFunc, lineNo int) {
	if diag == nil {
		for _, setting := range splitOnASCIIWhitespace(input) {
			collectRegionSetting(setting, region)
		}
		return
	}

	// the lines are apart by a line feed, which is ASCII whitespace, so
	// splitting them line by line splits input as a whole.
	for line := range strings.SplitSeq(input, "\n") {
		for _, setting := range splitOnASCIIWhitespace(line) {
			switch collectRegionSetting(setting, region) {
			case settingNotNameValue:
				diag(lineNo, "the region setting %q is not name:value, so it is ignored", setting)
			case settingUnknown:
				diag(lineNo, "the region setting %q is not of WebVTT, so it is ignored", setting)
			case settingNotValid:
				diag(lineNo, "the value of the region setting %q is not valid, so it is ignored", setting)
			}
		}
		lineNo++
	}
}

// settingResult is what is made of a setting.
type settingResult int

const (
	settingCollected settingResult = iota
	settingNotNameValue
	settingUnknown
	settingNotValid
)

// collectRegionSetting parses setting into region.
func collectRegionSetting(setting string, region *Region) settingResult {
	name, value, ok := settingNameValue(setting)
	if !ok {
		return settingNotNameValue
	}

	switch name {
	case "id":
		region.ID = value
	case "width":
		width, ok := parsePercentage(value)
		if !ok {
			return settingNotValid
		}
		region.Width = width
	case "lines":
		lines, ok := parseDigits(value)
		if !ok {
			return settingNotValid
		}
		region.Lines = lines
	case "regionanchor":
		x, y, ok := parsePercentagePair(value)
		if !ok {
			return settingNotValid
		}
		region.RegionAnchorX, region.RegionAnchorY = x, y
	case "viewportanchor":
		x, y, ok := parsePercentagePair(value)
		if !ok {
			return settingNotValid
		}
		region.ViewportAnchorX, region.ViewportAnchorY = x, y
	case "scroll":
		if value != string(ScrollUp) {
			return settingNotValid
		}
		region.Scroll = ScrollUp
	default:
		return settingUnknown
	}

	return settingCollected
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
