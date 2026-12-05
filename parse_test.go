package vtt_test

import (
	"errors"
	"math"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	vtt "github.com/holocron-go/go-vtt"
)

func ms(n int64) time.Duration { return time.Duration(n) * time.Millisecond }

func mustParse(t *testing.T, s string) *vtt.File {
	t.Helper()
	f, err := vtt.ParseString(s)
	require.NoError(t, err)

	return f
}

func TestParse(t *testing.T) {
	f := mustParse(t, "\uFEFFWEBVTT - a title\r\n\r\n"+
		"REGION\nid:r1 width:40% lines:2\nregionanchor:10%,90% viewportanchor:20%,80% scroll:up\n\n"+
		"NOTE a comment\n\n"+
		"intro\n00:00.500 --> 00:02.000 align:start line:10% position:25%,line-left size:50% vertical:rl region:r1\n<v Roger>Hello</v>\nworld\n\n"+
		"01:00:00.000 --> 01:00:01.250 line:-2,end\nlast\n\n"+
		"00:00.000 --> broken\nno\n")

	assert.Equal(t, "- a title", f.Description)

	require.Len(t, f.Regions, 1)
	assert.Equal(t, &vtt.Region{
		ID: "r1", Width: 40, Lines: 2, RegionAnchorX: 10, RegionAnchorY: 90,
		ViewportAnchorX: 20, ViewportAnchorY: 80, Scroll: vtt.ScrollUp,
	}, f.Regions[0])

	require.Len(t, f.Cues, 2)
	first := f.Cues[0]
	want := vtt.NewCue(ms(500), ms(2000), "<v Roger>Hello</v>\nworld")
	want.ID = "intro"
	want.Align = vtt.AlignStart
	want.LineAuto, want.Line, want.SnapToLines = false, 10, false
	want.PositionAuto, want.Position, want.PositionAlign = false, 25, vtt.PositionAlignLineLeft
	want.Size = 50
	want.Vertical = vtt.VerticalGrowingLeft
	// the region is set after vertical, line and size, which drop it.
	want.Region = f.Regions[0]
	assert.Equal(t, want, first)

	last := f.Cues[1]
	assert.Equal(t, ms(3_600_000), last.Start)
	assert.Equal(t, ms(3_601_250), last.End)
	assert.False(t, last.LineAuto)
	assert.Equal(t, -2.0, last.Line)
	assert.True(t, last.SnapToLines)
	assert.Equal(t, vtt.LineAlignEnd, last.LineAlign)
	assert.True(t, last.PositionAuto)
	assert.Equal(t, "last", last.Text)
}

func TestParse_Reader(t *testing.T) {
	f, err := vtt.Parse(strings.NewReader("WEBVTT\n\n00:01.000 --> 00:02.000\nhi"))
	require.NoError(t, err)
	require.Len(t, f.Cues, 1)
	assert.Equal(t, "hi", f.Cues[0].Text)

	readErr := errors.New("read")
	_, err = vtt.Parse(iotest.ErrReader(readErr))
	assert.ErrorIs(t, err, readErr)
}

func TestParse_Signature(t *testing.T) {
	for _, input := range []string{
		"", "WEBVT", "webvtt", "WEBVTTX", "WEBVTT-", " WEBVTT", "\uFEFF\uFEFFWEBVTT",
		"00:00.000 --> 00:01.000\nhi",
	} {
		_, err := vtt.ParseString(input)
		assert.ErrorIs(t, err, vtt.ErrInvalidSignature, "%q", input)
	}

	cases := map[string]string{
		"WEBVTT":             "",
		"WEBVTT\n":           "",
		"WEBVTT\n\n":         "",
		"WEBVTT ":            "",
		"WEBVTT\ttab":        "tab",
		"WEBVTT  two spaces": " two spaces",
		"\uFEFFWEBVTT bom":   "bom",
		"WEBVTT\rcr":         "",
	}
	for input, description := range cases {
		f := mustParse(t, input)
		assert.Equal(t, description, f.Description, "%q", input)
		assert.Empty(t, f.Cues, "%q", input)
	}
}

func TestParse_Newlines(t *testing.T) {
	f := mustParse(t, "WEBVTT\r\r00:00.000 --> 00:01.000\r\na\x00b\rc\r\n\r\nid\r00:01.000 --> 00:02.000\rd")
	require.Len(t, f.Cues, 2)
	assert.Equal(t, "a\uFFFDb\nc", f.Cues[0].Text)
	assert.Equal(t, "id", f.Cues[1].ID)
	assert.Equal(t, "d", f.Cues[1].Text)
}

func TestParse_InvalidUTF8(t *testing.T) {
	// each maximal subpart of an ill-formed sequence is one U+FFFD.
	const input = "\xEF\xBB\xBFWEBVTT\n\n00:00.000 --> 00:01.000\n\xE2\x82A\xF0\x9F\x98\xFF\xC0\xE0\x80\xED\xA0\x80\xF4\x90\xE2\x82"
	const want = "\uFFFDA\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD"

	f, err := vtt.ParseBytes([]byte(input))
	require.NoError(t, err)
	require.Len(t, f.Cues, 1)
	assert.Equal(t, want, f.Cues[0].Text)

	f = mustParse(t, input)
	require.Len(t, f.Cues, 1)
	assert.Equal(t, want, f.Cues[0].Text)
}

func TestParseBytes_Copies(t *testing.T) {
	// the file does not change with b after ParseBytes returns.
	b := []byte("WEBVTT title\n\nid\n00:00.000 --> 00:01.000\ntext")
	f, err := vtt.ParseBytes(b)
	require.NoError(t, err)
	for i := range b {
		b[i] = 'x'
	}

	assert.Equal(t, "title", f.Description)
	require.Len(t, f.Cues, 1)
	assert.Equal(t, "id", f.Cues[0].ID)
	assert.Equal(t, "text", f.Cues[0].Text)
}

func TestParse_Header(t *testing.T) {
	// the lines after the signature line are a header, passed over.
	f := mustParse(t, "WEBVTT\nKind: captions\nLanguage: en\n\n00:00.000 --> 00:01.000\nhi")
	require.Len(t, f.Cues, 1)
	assert.Equal(t, "hi", f.Cues[0].Text)

	// a timing line ends the header, and is a cue.
	f = mustParse(t, "WEBVTT\nKind: captions\n00:00.000 --> 00:01.000\nhi")
	require.Len(t, f.Cues, 1)
	assert.Equal(t, "hi", f.Cues[0].Text)
	assert.Empty(t, f.Cues[0].ID)

	f = mustParse(t, "WEBVTT\n00:00.000 --> 00:01.000\nhi")
	require.Len(t, f.Cues, 1)
}

func TestParse_Blocks(t *testing.T) {
	f := mustParse(t, "WEBVTT\n\n"+
		"STYLE\n::cue { color: red }\n::cue(b) {}\n\n"+
		"STYLE \t\nvideo::cue {}\n\n"+
		"STYLEX\n::cue {}\n\n"+
		"NOTE\nREGION\n\n"+
		"REGION\nid:a\n\n"+
		"REGION\n\n"+
		"REGION   \nid:a lines:5\n\n"+
		"1\n00:00.000 --> 00:01.000 region:a\nfirst\n00:01.000 --> 00:02.000\nsecond\n\n"+
		"NOTE\n00:02.000 --> 00:03.000\nthird\n\n"+
		"STYLE\n::cue {}\n\n"+
		"REGION\nid:b\n\n"+
		"00:03.000 --> 00:04.000 region:b\n\n"+
		"no timing\nline\n\n"+
		"00:04.000 --> 00:05.000\n")

	assert.Equal(t, []string{"::cue { color: red }\n::cue(b) {}", "video::cue {}"}, f.StyleSheets)

	require.Len(t, f.Regions, 2)
	assert.Equal(t, "a", f.Regions[0].ID)
	assert.Equal(t, 3, f.Regions[0].Lines)
	assert.Equal(t, 5, f.Regions[1].Lines)

	require.Len(t, f.Cues, 5)
	assert.Equal(t, "1", f.Cues[0].ID)
	assert.Equal(t, "first", f.Cues[0].Text)
	assert.Same(t, f.Regions[1], f.Cues[0].Region, "the last region of the id")
	assert.Equal(t, "second", f.Cues[1].Text, "a timing line in a cue ends it")
	assert.Equal(t, "NOTE", f.Cues[2].ID)
	assert.Equal(t, "third", f.Cues[2].Text)
	assert.Nil(t, f.Cues[3].Region, "no REGION is read after a cue")
	assert.Empty(t, f.Cues[3].Text)
	assert.Empty(t, f.Cues[4].Text)
}

func TestParse_Timings(t *testing.T) {
	cases := map[string][2]time.Duration{
		"00:00.000 --> 00:01.000":         {0, ms(1000)},
		"00:00.000-->00:01.000":           {0, ms(1000)},
		" \t00:00.000\t-->\t00:01.000 ":   {0, ms(1000)},
		"00:02.000 --> 00:01.000":         {ms(2000), ms(1000)},
		"100:00:00.001 --> 100:00:00.002": {ms(360_000_001), ms(360_000_002)},
		"00:59:59.999 --> 01:00:00.000":   {ms(3_599_999), ms(3_600_000)},
		"59:59.999 --> 00:00:00.000extra": {ms(3_599_999), 0},
	}
	for line, want := range cases {
		f := mustParse(t, "WEBVTT\n\n"+line+"\ntext")
		require.Len(t, f.Cues, 1, line)
		assert.Equal(t, want[0], f.Cues[0].Start, line)
		assert.Equal(t, want[1], f.Cues[0].End, line)
	}

	for _, line := range []string{
		"00:00.000 -> 00:01.000",
		"00:00.000 - -> 00:01.000",
		"00:00.000x --> 00:01.000",
		"00:00.000 --> ",
		"--> 00:01.000",
		"0:00.000 --> 00:01.000",
		"00:60.000 --> 00:01.000",
		"60:00.000 --> 00:01.000",
	} {
		f := mustParse(t, "WEBVTT\n\n"+line+"\ntext")
		assert.Empty(t, f.Cues, line)
	}
}

func TestParse_CueSettings(t *testing.T) {
	parse := func(settings string) *vtt.Cue {
		t.Helper()
		f := mustParse(t, "WEBVTT\n\nREGION\nid:r\n\n00:00.000 --> 00:01.000 "+settings)
		require.Len(t, f.Cues, 1)

		return f.Cues[0]
	}

	defaults := vtt.NewCue(0, ms(1000), "")
	for _, settings := range []string{
		"", "align:", ":start", "align", "align:middle", "Align:start", "vertical:", "vertical:RL",
		"line:abc", "line:-", "line:.5", "line:5.", "line:1-2", "line:--1", "line:1..2", "line:1.2.3",
		"line:1e2", "line:+1", "line:101%", "line:-1%", "line:%", "line:1,", "line:1,bogus",
		"line:1%,middle", "position:50", "position:101%", "position:-1%", "position:50%,auto",
		"position:50%,", "position:50%,left", "size:50", "size:101%", "size:.5%", "size:5.%",
		"size:5%%", "region:missing", "region:", "unknown:value", "line: 1",
	} {
		assert.Equal(t, defaults, parse(settings), settings)
	}

	cue := parse("line:0")
	assert.False(t, cue.LineAuto)
	assert.Equal(t, 0.0, cue.Line)
	assert.True(t, cue.SnapToLines)

	cue = parse("line:-0")
	assert.Equal(t, 0.0, cue.Line)
	assert.False(t, math.Signbit(cue.Line), "-0 is 0")

	cue = parse("line:-1.5,center")
	assert.Equal(t, -1.5, cue.Line)
	assert.Equal(t, vtt.LineAlignCenter, cue.LineAlign)

	cue = parse("line:12.5%,end")
	assert.Equal(t, 12.5, cue.Line)
	assert.False(t, cue.SnapToLines)
	assert.Equal(t, vtt.LineAlignEnd, cue.LineAlign)

	cue = parse("line:00099999999999999999999")
	assert.Equal(t, 1e20, cue.Line)
	assert.True(t, parse("line:1"+strings.Repeat("0", 400)).LineAuto, "a line too large is an error")

	cue = parse("position:0%,line-right size:0% align:left")
	assert.False(t, cue.PositionAuto)
	assert.Equal(t, 0.0, cue.Position)
	assert.Equal(t, vtt.PositionAlignLineRight, cue.PositionAlign)
	assert.Equal(t, 0.0, cue.Size)
	assert.Equal(t, vtt.AlignLeft, cue.Align)

	cue = parse("position:100%,center size:100.0% align:right align:bogus vertical:lr vertical:bogus")
	assert.Equal(t, 100.0, cue.Position)
	assert.Equal(t, vtt.PositionAlignCenter, cue.PositionAlign)
	assert.Equal(t, 100.0, cue.Size)
	assert.Equal(t, vtt.AlignRight, cue.Align)
	assert.Equal(t, vtt.VerticalGrowingRight, cue.Vertical)

	assert.Equal(t, vtt.AlignEnd, parse("align:end\talign:end").Align)
	assert.Equal(t, vtt.AlignStart, parse("align:start:x align:start").Align)

	// the region of a cue: dropped by vertical, a line and a size not 100.
	assert.NotNil(t, parse("region:r").Region)
	assert.NotNil(t, parse("region:r size:100% position:10% align:start").Region)
	assert.Nil(t, parse("region:r vertical:rl").Region)
	assert.NotNil(t, parse("region:r vertical:bogus").Region)
	assert.Nil(t, parse("region:r line:0").Region)
	assert.NotNil(t, parse("region:r line:bogus").Region)
	assert.Nil(t, parse("region:r size:50%").Region)
	assert.Nil(t, parse("region:r region:missing").Region)
}

func TestParse_RegionSettings(t *testing.T) {
	parse := func(settings string) *vtt.Region {
		t.Helper()
		f := mustParse(t, "WEBVTT\n\nREGION\n"+settings)
		require.Len(t, f.Regions, 1)

		return f.Regions[0]
	}

	defaults := vtt.NewRegion()
	for _, settings := range []string{
		"x", "id:", ":x", "width:50", "width:101%", "lines:-1", "lines:1.5", "lines:a", "lines:",
		"regionanchor:10%", "regionanchor:10%,", "regionanchor:10%,101%", "viewportanchor:a,b",
		"scroll:down", "scroll:UP", "unknown:x",
	} {
		assert.Equal(t, defaults, parse(settings), settings)
	}

	r := parse("id:a:b width:0.5% lines:0 regionanchor:0%,0% viewportanchor:100%,100% scroll:up")
	assert.Equal(t, &vtt.Region{ID: "a:b", Width: 0.5, Lines: 0, ViewportAnchorX: 100, ViewportAnchorY: 100, Scroll: vtt.ScrollUp}, r)

	assert.Equal(t, 1<<62, parse("lines:4611686018427387904").Lines)
	assert.Greater(t, parse("lines:99999999999999999999999").Lines, 1<<62, "a number too large is the largest int")
	assert.Equal(t, "x", parse("id:x\nid:-->").ID, "a REGION block ends at a line of an arrow")

	f := mustParse(t, "WEBVTT\n\nREGION\nid:-->\nid:x")
	assert.Empty(t, f.Regions, "an arrow on the second line makes no region")
}

func TestParseTimestamp(t *testing.T) {
	cases := map[string]time.Duration{
		"00:00.000":         0,
		"00:01.000":         ms(1000),
		"01:02.003":         ms(62_003),
		"59:59.999":         ms(3_599_999),
		"00:00:00.000":      0,
		"1:00:00.500":       ms(3_600_500),
		"123:04:05.678":     ms(123*3_600_000 + 4*60_000 + 5678),
		"0000:00:00.001":    ms(1),
		"2562047:00:00.000": 2562047 * time.Hour,
	}
	for text, want := range cases {
		got, err := vtt.ParseTimestamp(text)
		require.NoError(t, err, text)
		assert.Equal(t, want, got, text)
	}

	for _, text := range []string{
		"", "00:60.000", "00:00:60.000", "00:60:00.000", "0:01.000", "60:00.000", "00:01.00",
		"00:01.0000", "00:01", "a:01.000", "00:1.000", "00:01:000", "00:01.000 ", " 00:01.000",
		"-00:01.000", "00:00:01:00.000", "00:01,000", "１0:01.000",
		"2562048:00:00.000", "99999999999999999999:00:00.000",
	} {
		_, err := vtt.ParseTimestamp(text)
		assert.ErrorIs(t, err, vtt.ErrInvalidTimestamp, text)
	}
}

func TestFormatTimestamp(t *testing.T) {
	cases := map[time.Duration]string{
		0:                       "00:00:00.000",
		ms(1):                   "00:00:00.001",
		ms(62_003):              "00:01:02.003",
		ms(3_600_000):           "01:00:00.000",
		ms(35_999_999):          "09:59:59.999",
		10 * time.Hour:          "10:00:00.000",
		100 * time.Hour:         "100:00:00.000",
		math.MaxInt64:           "2562047:47:16.854",
		ms(1) + time.Nanosecond: "00:00:00.001",
		-time.Second:            "00:00:00.000",
	}
	for d, want := range cases {
		assert.Equal(t, want, vtt.FormatTimestamp(d), d)
	}
}

func TestFile_UnmarshalText(t *testing.T) {
	var f vtt.File
	require.NoError(t, f.UnmarshalText([]byte("WEBVTT\n\n00:00.000 --> 00:01.000\nhi")))
	require.Len(t, f.Cues, 1)

	assert.ErrorIs(t, f.UnmarshalText([]byte("nope")), vtt.ErrInvalidSignature)
	assert.Len(t, f.Cues, 1, "a failure leaves f")
}

func TestEnums(t *testing.T) {
	assert.True(t, vtt.Horizontal.Valid())
	assert.False(t, vtt.WritingDirection("x").Valid())
	assert.True(t, vtt.LineAlignCenter.Valid())
	assert.False(t, vtt.LineAlign("").Valid())
	assert.True(t, vtt.PositionAlignAuto.Valid())
	assert.False(t, vtt.PositionAlign("left").Valid())
	assert.True(t, vtt.AlignRight.Valid())
	assert.False(t, vtt.Align("").Valid())
	assert.True(t, vtt.ScrollNone.Valid())
	assert.False(t, vtt.Scroll("down").Valid())
}
