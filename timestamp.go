package vtt

import (
	"fmt"
	"math"
	"strconv"
	"time"
)

// ParseTimestamp parses a WebVTT timestamp, [hh:]mm:ss.ttt, the whole of s.
// The hours are of two or more digits, and the minutes and the seconds of two
// from 00 to 59. A timestamp too large for a time.Duration is invalid.
//
// refs: https://w3c.github.io/webvtt/#webvtt-timestamp
func ParseTimestamp(s string) (time.Duration, error) {
	d, pos, ok := collectTimestamp(s, 0)
	if !ok || pos != len(s) {
		return 0, fmt.Errorf("%w: %q", ErrInvalidTimestamp, s)
	}

	return d, nil
}

// FormatTimestamp formats d as a WebVTT timestamp of all its components,
// hh:mm:ss.ttt, as getCueAsHTML gives a timestamp: the hours of two digits or
// more as many as they need. d is truncated to milliseconds; a negative d is
// formatted as 0, which WebVTT has no timestamp before.
func FormatTimestamp(d time.Duration) string {
	var buf [maxTimestampLen]byte
	return string(appendTimestamp(buf[:0], d))
}

// maxTimestampLen is the length of the longest timestamp appendTimestamp
// appends: the hours of a time.Duration are of 7 digits at most.
const maxTimestampLen = len("2562047:00:00.000")

// appendTimestamp appends d formatted as FormatTimestamp does to dst, and is
// the extended slice.
func appendTimestamp(dst []byte, d time.Duration) []byte {
	if d < 0 {
		d = 0
	}

	ms := int64(d / time.Millisecond)
	hours := ms / 3_600_000
	if hours < 10 {
		dst = append(dst, '0')
	}
	dst = strconv.AppendInt(dst, hours, 10)
	dst = append(dst, ':')
	dst = appendDigits(dst, ms/60_000%60, 2)
	dst = append(dst, ':')
	dst = appendDigits(dst, ms/1000%60, 2)
	dst = append(dst, '.')

	return appendDigits(dst, ms%1000, 3)
}

// appendShortTimestamp appends d, from 0 to less than an hour, formatted as
// mm:ss.ttt to dst, and is the extended slice. d is truncated to milliseconds.
func appendShortTimestamp(dst []byte, d time.Duration) []byte {
	ms := int64(d / time.Millisecond)
	dst = appendDigits(dst, ms/60_000, 2)
	dst = append(dst, ':')
	dst = appendDigits(dst, ms/1000%60, 2)
	dst = append(dst, '.')

	return appendDigits(dst, ms%1000, 3)
}

// appendDigits appends the n least significant decimal digits of v, which is
// not negative, to dst.
func appendDigits(dst []byte, v int64, n int) []byte {
	start := len(dst)
	for range n {
		dst = append(dst, 0)
	}
	for i := len(dst) - 1; i >= start; i-- {
		dst[i] = byte('0' + v%10)
		v /= 10
	}

	return dst
}

// collectTimestamp collects a WebVTT timestamp from s at pos, and is the time
// and the position after it.
//
// refs: https://w3c.github.io/webvtt/#collect-a-webvtt-timestamp
func collectTimestamp(s string, pos int) (time.Duration, int, bool) {
	if pos >= len(s) || !isASCIIDigit(s[pos]) {
		return 0, pos, false
	}

	digits, pos := collectDigits(s, pos)
	value1, ok := parseUint(digits)
	if !ok {
		return 0, pos, false
	}
	hours := len(digits) != 2 || value1 > 59

	if pos >= len(s) || s[pos] != ':' {
		return 0, pos, false
	}
	digits, pos = collectDigits(s, pos+1)
	if len(digits) != 2 {
		return 0, pos, false
	}
	value2, _ := parseUint(digits)

	var value3 uint64
	if hours || (pos < len(s) && s[pos] == ':') {
		if pos >= len(s) || s[pos] != ':' {
			return 0, pos, false
		}
		digits, pos = collectDigits(s, pos+1)
		if len(digits) != 2 {
			return 0, pos, false
		}
		value3, _ = parseUint(digits)
	} else {
		value1, value2, value3 = 0, value1, value2
	}

	if pos >= len(s) || s[pos] != '.' {
		return 0, pos, false
	}
	digits, pos = collectDigits(s, pos+1)
	if len(digits) != 3 {
		return 0, pos, false
	}
	value4, _ := parseUint(digits)

	if value2 > 59 || value3 > 59 {
		return 0, pos, false
	}

	const maxHours = uint64(math.MaxInt64 / int64(time.Hour))
	if value1 > maxHours {
		return 0, pos, false
	}
	ms := ((value1*60+value2)*60+value3)*1000 + value4
	if ms > uint64(math.MaxInt64/int64(time.Millisecond)) {
		return 0, pos, false
	}

	return time.Duration(ms) * time.Millisecond, pos, true
}

func collectDigits(s string, pos int) (string, int) {
	start := pos
	for pos < len(s) && isASCIIDigit(s[pos]) {
		pos++
	}

	return s[start:pos], pos
}

func parseUint(digits string) (uint64, bool) {
	n, err := strconv.ParseUint(digits, 10, 64)
	return n, err == nil
}
