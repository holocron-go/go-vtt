package vtt_test

import (
	"bytes"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	vtt "github.com/holocron-go/go-vtt"
)

func sampleFile() *vtt.File {
	region := vtt.NewRegion()
	region.ID = "r1"
	region.Width = 40.5
	region.Lines = 2
	region.RegionAnchorX, region.RegionAnchorY = 10, 90
	region.ViewportAnchorX, region.ViewportAnchorY = 0, 100
	region.Scroll = vtt.ScrollUp

	anonymous := vtt.NewRegion()

	inRegion := vtt.NewCue(ms(500), ms(2000), "<v Roger>Hello</v>\nworld")
	inRegion.ID = "intro"
	inRegion.Region = region
	inRegion.Align = vtt.AlignStart
	inRegion.PositionAuto, inRegion.Position, inRegion.PositionAlign = false, 25, vtt.PositionAlignLineLeft

	placed := vtt.NewCue(ms(3_600_000), ms(3_601_250), "placed")
	placed.Vertical = vtt.VerticalGrowingRight
	placed.LineAuto, placed.Line, placed.LineAlign = false, -2, vtt.LineAlignEnd
	placed.Size = 0.125

	percent := vtt.NewCue(100*time.Hour, 100*time.Hour+ms(1), "")
	percent.ID = "NOTE"
	percent.LineAuto, percent.Line, percent.SnapToLines = false, 12.5, false
	percent.PositionAuto, percent.Position = false, 0
	percent.Align = vtt.AlignRight

	return &vtt.File{
		Description: "- a title",
		StyleSheets: []string{"::cue { color: red }\n::cue(b) {}"},
		Regions:     []*vtt.Region{region, anonymous},
		Cues:        []*vtt.Cue{inRegion, placed, percent, vtt.NewCue(0, 0, "a\n<b>b</b>")},
	}
}

func TestFile_MarshalText(t *testing.T) {
	b, err := sampleFile().MarshalText()
	require.NoError(t, err)
	assert.Equal(t, "WEBVTT - a title\n"+
		"\nSTYLE\n::cue { color: red }\n::cue(b) {}\n"+
		"\nREGION\nid:r1 width:40.5% lines:2 regionanchor:10%,90% viewportanchor:0%,100% scroll:up\n"+
		"\nREGION\nwidth:100% lines:3 regionanchor:0%,100% viewportanchor:0%,100%\n"+
		"\nintro\n00:00:00.500 --> 00:00:02.000 region:r1 position:25%,line-left align:start\n<v Roger>Hello</v>\nworld\n"+
		"\n01:00:00.000 --> 01:00:01.250 vertical:lr line:-2,end size:0.125%\nplaced\n"+
		"\nNOTE\n100:00:00.000 --> 100:00:00.001 line:12.5% position:0% align:right\n"+
		"\n00:00:00.000 --> 00:00:00.000\na\n<b>b</b>\n", string(b))
}

func TestFile_RoundTrip(t *testing.T) {
	f := sampleFile()
	b, err := f.MarshalText()
	require.NoError(t, err)

	parsed, err := vtt.ParseBytes(b)
	require.NoError(t, err)
	assert.Equal(t, f, parsed)
	assert.Same(t, parsed.Regions[0], parsed.Cues[0].Region)

	again, err := parsed.MarshalText()
	require.NoError(t, err)
	assert.Equal(t, string(b), string(again))

	empty, err := (&vtt.File{}).MarshalText()
	require.NoError(t, err)
	assert.Equal(t, "WEBVTT\n", string(empty))
}

func TestFile_RoundTrip_Parsed(t *testing.T) {
	input := "WEBVTT\n\nREGION\nid:a\n\n" +
		"00:00.000 --> 00:01.000 region:a line:0 size:-1%\nx\n\n" +
		"00:01.000 --> 00:02.000 line:-0%\ny\n"
	f := mustParse(t, input)
	b, err := f.MarshalText()
	require.NoError(t, err)
	assert.Equal(t, f, mustParse(t, string(b)))
}

func TestFile_WriteTo(t *testing.T) {
	var buf bytes.Buffer
	n, err := sampleFile().WriteTo(&buf)
	require.NoError(t, err)
	assert.Equal(t, int64(buf.Len()), n)
	assert.True(t, strings.HasPrefix(buf.String(), "WEBVTT - a title\n"))

	writeErr := errors.New("write")
	_, err = sampleFile().WriteTo(failingWriter{writeErr})
	assert.ErrorIs(t, err, writeErr)

	buf.Reset()
	n, err = (&vtt.File{Description: "a\nb"}).WriteTo(&buf)
	assert.ErrorIs(t, err, vtt.ErrInvalid)
	assert.Zero(t, n)
	assert.Zero(t, buf.Len())
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func invalidFileCases() map[string]func(f *vtt.File) {
	return map[string]func(f *vtt.File){
		"description LF":       func(f *vtt.File) { f.Description = "a\nb" },
		"description CR":       func(f *vtt.File) { f.Description = "a\rb" },
		"description NULL":     func(f *vtt.File) { f.Description = "a\x00b" },
		"description arrow":    func(f *vtt.File) { f.Description = "a-->b" },
		"description UTF-8":    func(f *vtt.File) { f.Description = "\xff" },
		"style empty":          func(f *vtt.File) { f.StyleSheets = []string{""} },
		"style blank line":     func(f *vtt.File) { f.StyleSheets = []string{"a\n\nb"} },
		"style trailing LF":    func(f *vtt.File) { f.StyleSheets = []string{"a\n"} },
		"style arrow":          func(f *vtt.File) { f.StyleSheets = []string{"a-->b"} },
		"region nil":           func(f *vtt.File) { f.Regions[1] = nil },
		"region id whitespace": func(f *vtt.File) { f.Regions[1].ID = "a b" },
		"region id arrow":      func(f *vtt.File) { f.Regions[1].ID = "a-->" },
		"region width":         func(f *vtt.File) { f.Regions[1].Width = 100.5 },
		"region width NaN":     func(f *vtt.File) { f.Regions[1].Width = math.NaN() },
		"region lines":         func(f *vtt.File) { f.Regions[1].Lines = -1 },
		"region anchor x":      func(f *vtt.File) { f.Regions[1].RegionAnchorX = -1 },
		"region anchor y":      func(f *vtt.File) { f.Regions[1].RegionAnchorY = 101 },
		"region viewport":      func(f *vtt.File) { f.Regions[1].ViewportAnchorY = 101 },
		"region scroll":        func(f *vtt.File) { f.Regions[1].Scroll = "down" },
		"cue nil":              func(f *vtt.File) { f.Cues[0] = nil },
		"cue id LF":            func(f *vtt.File) { f.Cues[0].ID = "a\nb" },
		"cue id arrow":         func(f *vtt.File) { f.Cues[0].ID = "-->" },
		"cue text arrow":       func(f *vtt.File) { f.Cues[0].Text = "a-->b" },
		"cue text blank line":  func(f *vtt.File) { f.Cues[0].Text = "a\n\nb" },
		"cue text leading LF":  func(f *vtt.File) { f.Cues[0].Text = "\na" },
		"cue text CR":          func(f *vtt.File) { f.Cues[0].Text = "a\rb" },
		"cue start":            func(f *vtt.File) { f.Cues[0].Start = -1 },
		"cue end":              func(f *vtt.File) { f.Cues[0].End = -time.Second },
		"cue region outside":   func(f *vtt.File) { f.Cues[0].Region = vtt.NewRegion() },
		"cue region anonymous": func(f *vtt.File) { f.Cues[0].Region = f.Regions[1] },
		"cue region shadowed":  func(f *vtt.File) { f.Regions[1].ID = "r1" },
		"cue region vertical":  func(f *vtt.File) { f.Cues[0].Vertical = vtt.VerticalGrowingLeft },
		"cue region line":      func(f *vtt.File) { f.Cues[0].LineAuto = false },
		"cue region size":      func(f *vtt.File) { f.Cues[0].Size = 50 },
		"cue vertical":         func(f *vtt.File) { f.Cues[1].Vertical = "up" },
		"cue line NaN":         func(f *vtt.File) { f.Cues[1].Line = math.NaN() },
		"cue line Inf":         func(f *vtt.File) { f.Cues[1].Line = math.Inf(-1) },
		"cue line percentage":  func(f *vtt.File) { f.Cues[2].Line = 101 },
		"cue line align":       func(f *vtt.File) { f.Cues[1].LineAlign = "" },
		"cue auto line align":  func(f *vtt.File) { f.Cues[3].LineAlign = vtt.LineAlignEnd },
		"cue auto line snap":   func(f *vtt.File) { f.Cues[3].SnapToLines = false },
		"cue position":         func(f *vtt.File) { f.Cues[2].Position = -0.5 },
		"cue position align":   func(f *vtt.File) { f.Cues[2].PositionAlign = "left" },
		"cue auto position align": func(f *vtt.File) {
			f.Cues[3].PositionAlign = vtt.PositionAlignCenter
		},
		"cue size":  func(f *vtt.File) { f.Cues[1].Size = 100.0001 },
		"cue align": func(f *vtt.File) { f.Cues[1].Align = "middle" },
	}
}

func TestFile_MarshalText_Invalid(t *testing.T) {
	for name, mutate := range invalidFileCases() {
		f := sampleFile()
		mutate(f)
		b, err := f.MarshalText()
		assert.ErrorIs(t, err, vtt.ErrInvalid, name)
		assert.Nil(t, b, name)
	}
}

func TestFile_MarshalText_NotWritten(t *testing.T) {
	cue := vtt.NewCue(ms(1), ms(2)+time.Microsecond, "x")
	cue.PauseOnExit = true
	b, err := (&vtt.File{Cues: []*vtt.Cue{cue}}).MarshalText()
	require.NoError(t, err)
	assert.Equal(t, "WEBVTT\n\n00:00:00.001 --> 00:00:00.002\nx\n", string(b))
}

func TestFile_MarshalTextWithOptions(t *testing.T) {
	zero, err := sampleFile().MarshalTextWithOptions(vtt.WriteOptions{})
	require.NoError(t, err)
	want, err := sampleFile().MarshalText()
	require.NoError(t, err)
	assert.Equal(t, string(want), string(zero))

	negative, err := sampleFile().MarshalTextWithOptions(vtt.WriteOptions{BlankLines: -1})
	require.NoError(t, err)
	assert.Equal(t, string(want), string(negative))

	cases := map[string]struct {
		opts vtt.WriteOptions
		want string
	}{
		"CRLF": {
			opts: vtt.WriteOptions{CRLF: true},
			want: "WEBVTT - a title\r\n" +
				"\r\nSTYLE\r\n::cue { color: red }\r\n::cue(b) {}\r\n" +
				"\r\nREGION\r\nid:r1 width:40.5% lines:2 regionanchor:10%,90% viewportanchor:0%,100% scroll:up\r\n" +
				"\r\nREGION\r\nwidth:100% lines:3 regionanchor:0%,100% viewportanchor:0%,100%\r\n" +
				"\r\nintro\r\n00:00:00.500 --> 00:00:02.000 region:r1 position:25%,line-left align:start\r\n<v Roger>Hello</v>\r\nworld\r\n" +
				"\r\n01:00:00.000 --> 01:00:01.250 vertical:lr line:-2,end size:0.125%\r\nplaced\r\n" +
				"\r\nNOTE\r\n100:00:00.000 --> 100:00:00.001 line:12.5% position:0% align:right\r\n" +
				"\r\n00:00:00.000 --> 00:00:00.000\r\na\r\n<b>b</b>\r\n",
		},
		"BlankLines": {
			opts: vtt.WriteOptions{BlankLines: 2},
			want: "WEBVTT - a title\n" +
				"\n\nSTYLE\n::cue { color: red }\n::cue(b) {}\n" +
				"\n\nREGION\nid:r1 width:40.5% lines:2 regionanchor:10%,90% viewportanchor:0%,100% scroll:up\n" +
				"\n\nREGION\nwidth:100% lines:3 regionanchor:0%,100% viewportanchor:0%,100%\n" +
				"\n\nintro\n00:00:00.500 --> 00:00:02.000 region:r1 position:25%,line-left align:start\n<v Roger>Hello</v>\nworld\n" +
				"\n\n01:00:00.000 --> 01:00:01.250 vertical:lr line:-2,end size:0.125%\nplaced\n" +
				"\n\nNOTE\n100:00:00.000 --> 100:00:00.001 line:12.5% position:0% align:right\n" +
				"\n\n00:00:00.000 --> 00:00:00.000\na\n<b>b</b>\n",
		},
		"ExplicitDefaults": {
			opts: vtt.WriteOptions{ExplicitDefaults: true},
			want: "WEBVTT - a title\n" +
				"\nSTYLE\n::cue { color: red }\n::cue(b) {}\n" +
				"\nREGION\nid:r1 width:40.5% lines:2 regionanchor:10%,90% viewportanchor:0%,100% scroll:up\n" +
				"\nREGION\nwidth:100% lines:3 regionanchor:0%,100% viewportanchor:0%,100%\n" +
				"\nintro\n00:00:00.500 --> 00:00:02.000 region:r1 position:25%,line-left size:100% align:start\n<v Roger>Hello</v>\nworld\n" +
				"\n01:00:00.000 --> 01:00:01.250 vertical:lr line:-2,end size:0.125% align:center\nplaced\n" +
				"\nNOTE\n100:00:00.000 --> 100:00:00.001 line:12.5%,start position:0% size:100% align:right\n" +
				"\n00:00:00.000 --> 00:00:00.000 size:100% align:center\na\n<b>b</b>\n",
		},
		"OmitZeroHours": {
			opts: vtt.WriteOptions{OmitZeroHours: true},
			want: "WEBVTT - a title\n" +
				"\nSTYLE\n::cue { color: red }\n::cue(b) {}\n" +
				"\nREGION\nid:r1 width:40.5% lines:2 regionanchor:10%,90% viewportanchor:0%,100% scroll:up\n" +
				"\nREGION\nwidth:100% lines:3 regionanchor:0%,100% viewportanchor:0%,100%\n" +
				"\nintro\n00:00.500 --> 00:02.000 region:r1 position:25%,line-left align:start\n<v Roger>Hello</v>\nworld\n" +
				"\n01:00:00.000 --> 01:00:01.250 vertical:lr line:-2,end size:0.125%\nplaced\n" +
				"\nNOTE\n100:00:00.000 --> 100:00:00.001 line:12.5% position:0% align:right\n" +
				"\n00:00.000 --> 00:00.000\na\n<b>b</b>\n",
		},
	}
	for name, tc := range cases {
		b, err := sampleFile().MarshalTextWithOptions(tc.opts)
		require.NoError(t, err, name)
		assert.Equal(t, tc.want, string(b), name)
	}
}

func TestFile_MarshalTextWithOptions_OmitZeroHours(t *testing.T) {
	cue := vtt.NewCue(time.Hour-time.Microsecond, time.Hour, "x")
	b, err := (&vtt.File{Cues: []*vtt.Cue{cue}}).MarshalTextWithOptions(vtt.WriteOptions{OmitZeroHours: true})
	require.NoError(t, err)
	assert.Equal(t, "WEBVTT\n\n59:59.999 --> 01:00:00.000\nx\n", string(b))
}

func allWriteOptions() []vtt.WriteOptions {
	var all []vtt.WriteOptions
	for i := range 32 {
		all = append(all, vtt.WriteOptions{
			CRLF:             i&1 != 0,
			ExplicitDefaults: i&2 != 0,
			OmitZeroHours:    i&4 != 0,
			BlankLines:       i >> 3,
		})
	}

	return all
}

func TestFile_RoundTripWithOptions(t *testing.T) {
	for _, opts := range allWriteOptions() {
		f := sampleFile()
		b, err := f.MarshalTextWithOptions(opts)
		require.NoError(t, err, "%+v", opts)

		parsed, err := vtt.ParseBytes(b)
		require.NoError(t, err, "%+v", opts)
		assert.Equal(t, f, parsed, "%+v", opts)

		again, err := parsed.MarshalTextWithOptions(opts)
		require.NoError(t, err)
		assert.Equal(t, string(b), string(again), "%+v", opts)
	}
}

func TestFile_WriteToWithOptions(t *testing.T) {
	opts := vtt.WriteOptions{CRLF: true}
	want, err := sampleFile().MarshalTextWithOptions(opts)
	require.NoError(t, err)

	var buf bytes.Buffer
	n, err := sampleFile().WriteToWithOptions(&buf, opts)
	require.NoError(t, err)
	assert.Equal(t, int64(buf.Len()), n)
	assert.Equal(t, string(want), buf.String())

	buf.Reset()
	n, err = (&vtt.File{Description: "a\nb"}).WriteToWithOptions(&buf, opts)
	assert.ErrorIs(t, err, vtt.ErrInvalid)
	assert.Zero(t, n)
	assert.Zero(t, buf.Len())
}
