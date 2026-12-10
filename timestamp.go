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
	return string(appendTimestamp(make([]byte, 0, len("00:00:00.000")), d))
}

// appendTimestamp appends d formatted as FormatTimestamp does to b.
func appendTimestamp(b []byte, d time.Duration) []byte {
	if d < 0 {
		d = 0
	}

	ms := int64(d / time.Millisecond)
	if hours := ms / 3_600_000; hours < 10 {
		b = append(b, '0', byte('0'+hours))
	} else {
		b = strconv.AppendInt(b, hours, 10)
	}
	minutes, seconds, millis := ms/60_000%60, ms/1000%60, ms%1000

	return append(b,
		':', byte('0'+minutes/10), byte('0'+minutes%10),
		':', byte('0'+seconds/10), byte('0'+seconds%10),
		'.', byte('0'+millis/100), byte('0'+millis/10%10), byte('0'+millis%10),
	)
}

// collectTimestamp collects a WebVTT timestamp from s at pos, and is the time
// and the position after it.
//
// refs: https://w3c.github.io/webvtt/#collect-a-webvtt-timestamp
func collectTimestamp(s string, pos int) (time.Duration, int, bool) {
	if pos >= len(s) || !isASCIIDigit(s[pos]) {
		return 0, pos, false
	}

	value1, count, pos := collectDigits(s, pos)
	hours := count != 2 || value1 > 59

	if pos >= len(s) || s[pos] != ':' {
		return 0, pos, false
	}
	value2, count, pos := collectDigits(s, pos+1)
	if count != 2 {
		return 0, pos, false
	}

	var value3 uint64
	if hours || (pos < len(s) && s[pos] == ':') {
		if pos >= len(s) || s[pos] != ':' {
			return 0, pos, false
		}
		value3, count, pos = collectDigits(s, pos+1)
		if count != 2 {
			return 0, pos, false
		}
	} else {
		value1, value2, value3 = 0, value1, value2
	}

	if pos >= len(s) || s[pos] != '.' {
		return 0, pos, false
	}
	value4, count, pos := collectDigits(s, pos+1)
	if count != 3 {
		return 0, pos, false
	}

	if value2 > 59 || value3 > 59 || value1 > maxHours {
		return 0, pos, false
	}
	ms := ((value1*60+value2)*60+value3)*1000 + value4
	if ms > uint64(math.MaxInt64/int64(time.Millisecond)) {
		return 0, pos, false
	}

	return time.Duration(ms) * time.Millisecond, pos, true
}

// maxHours are the most hours a time.Duration holds.
const maxHours = uint64(math.MaxInt64 / int64(time.Hour))

// collectDigits collects the ASCII digits of s at pos: their value, which
// stops growing once it is more than maxHours, their count and the position
// after them.
func collectDigits(s string, pos int) (uint64, int, int) {
	start := pos
	var value uint64
	for ; pos < len(s) && isASCIIDigit(s[pos]); pos++ {
		if value <= maxHours {
			value = value*10 + uint64(s[pos]-'0')
		}
	}

	return value, pos - start, pos
}
