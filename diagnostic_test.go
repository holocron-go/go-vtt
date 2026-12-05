package vtt_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	vtt "github.com/holocron-go/go-vtt"
)

// diagnosticsOf parses s with a Warn, and is the diagnostics of it.
func diagnosticsOf(t *testing.T, s string) []vtt.Diagnostic {
	t.Helper()
	var got []vtt.Diagnostic
	_, err := vtt.ParseBytesWithOptions([]byte(s), vtt.ParseOptions{Warn: func(d vtt.Diagnostic) {
		got = append(got, d)
	}})
	require.NoError(t, err)

	return got
}

func TestParseOptions_Warn(t *testing.T) {
	tests := map[string]struct {
		input string
		want  []vtt.Diagnostic
	}{
		"valid": {
			input: "WEBVTT - title\n\nSTYLE\n::cue {}\n\nREGION\nid:r width:40% lines:2\nregionanchor:0%,100% viewportanchor:10%,90% scroll:up\n\n" +
				"NOTE a comment\n\nNOTE\n\nNOTE\tx\n\n" +
				"id\n00:00.000 --> 00:01.000 region:r align:start position:10%,line-left\nhi\n\n" +
				"00:00.000 --> 00:00.001 vertical:rl line:-1,end size:50%\n",
		},
		"header": {
			input: "WEBVTT\nX-TIMESTAMP-MAP=MPEGTS:0,LOCAL:00:00.000\nmore\n\n00:00.000 --> 00:01.000\n",
			want:  []vtt.Diagnostic{{Line: 2, Message: "the text after the signature line, up to a blank line, is ignored"}},
		},
		"timings": {
			input: "WEBVTT\n\nid\n00:00.000 --> broken\ntext\n\n00:01 --> 00:02.000\n",
			want: []vtt.Diagnostic{
				{Line: 4, Message: "the cue timings are not valid, so the block is ignored"},
				{Line: 7, Message: "the cue timings are not valid, so the block is ignored"},
			},
		},
		"block": {
			input: "WEBVTT\n\nnot a cue\nat all\n\nNOTES\n\nSTYLE\n\n00:00.000 --> 00:01.000\n\nSTYLE\n::cue {}\n\nREGION \nid:r\n",
			want: []vtt.Diagnostic{
				{Line: 3, Message: "the block is not a cue, a style sheet, a region or a comment, so it is ignored"},
				{Line: 6, Message: "the block is not a cue, a style sheet, a region or a comment, so it is ignored"},
				{Line: 8, Message: "the block is not a cue, a style sheet, a region or a comment, so it is ignored"},
				{Line: 12, Message: "a STYLE block after a cue is ignored"},
				{Line: 15, Message: "a REGION block after a cue is ignored"},
			},
		},
		"region": {
			input: "WEBVTT\n\nREGION\nwidth:10%\n\nREGION\nid:r\n\nREGION\nid:r foo:1 bare\n" +
				"width:200% lines:x regionanchor:1% viewportanchor:a,b scroll:down :x\n",
			want: []vtt.Diagnostic{
				{Line: 3, Message: "the region has no id, so no cue can refer to it"},
				{Line: 10, Message: `the region setting "foo:1" is not of WebVTT, so it is ignored`},
				{Line: 10, Message: `the region setting "bare" is not name:value, so it is ignored`},
				{Line: 11, Message: `the value of the region setting "width:200%" is not valid, so it is ignored`},
				{Line: 11, Message: `the value of the region setting "lines:x" is not valid, so it is ignored`},
				{Line: 11, Message: `the value of the region setting "regionanchor:1%" is not valid, so it is ignored`},
				{Line: 11, Message: `the value of the region setting "viewportanchor:a,b" is not valid, so it is ignored`},
				{Line: 11, Message: `the value of the region setting "scroll:down" is not valid, so it is ignored`},
				{Line: 11, Message: `the region setting ":x" is not name:value, so it is ignored`},
				{Line: 9, Message: `the region id "r" is of a region before it too; cues refer to this one`},
			},
		},
		"cue settings": {
			input: "WEBVTT\n\n00:00.000 --> 00:01.000 foo:bar align: region:none vertical:x line:x position:200% size:-1% align:middle\n",
			want: []vtt.Diagnostic{
				{Line: 3, Message: `the cue setting "foo:bar" is not of WebVTT, so it is ignored`},
				{Line: 3, Message: `the cue setting "align:" is not name:value, so it is ignored`},
				{Line: 3, Message: `the cue setting "region:none" is of no region before it, so the cue has no region`},
				{Line: 3, Message: `the value of the cue setting "vertical:x" is not valid, so it is ignored`},
				{Line: 3, Message: `the value of the cue setting "line:x" is not valid, so it is ignored`},
				{Line: 3, Message: `the value of the cue setting "position:200%" is not valid, so it is ignored`},
				{Line: 3, Message: `the value of the cue setting "size:-1%" is not valid, so it is ignored`},
				{Line: 3, Message: `the value of the cue setting "align:middle" is not valid, so it is ignored`},
			},
		},
		"region dropped": {
			input: "WEBVTT\n\nREGION\nid:r\n\n" +
				"00:00.000 --> 00:01.000 region:r vertical:rl\n\n" +
				"00:01.000 --> 00:02.000 region:r line:1\n\n" +
				"00:02.000 --> 00:03.000 region:r size:50%\n\n" +
				"00:03.000 --> 00:04.000 region:r size:100% line:x\n",
			want: []vtt.Diagnostic{
				{Line: 6, Message: `the cue setting "vertical:rl" drops the region of the cue, as a cue that is vertical, of a line or of a size other than 100% has no region`},
				{Line: 8, Message: `the cue setting "line:1" drops the region of the cue, as a cue that is vertical, of a line or of a size other than 100% has no region`},
				{Line: 10, Message: `the cue setting "size:50%" drops the region of the cue, as a cue that is vertical, of a line or of a size other than 100% has no region`},
				{Line: 12, Message: `the value of the cue setting "line:x" is not valid, so it is ignored`},
			},
		},
		"cue times": {
			input: "WEBVTT\n\n00:02.000 --> 00:02.000\n\n00:01.000 --> 00:00.500\n\n00:01.000 --> 00:03.000\n",
			want: []vtt.Diagnostic{
				{Line: 3, Message: "the cue ends at 00:00:02.000, not after it starts at 00:00:02.000"},
				{Line: 5, Message: "the cue ends at 00:00:00.500, not after it starts at 00:00:01.000"},
				{Line: 5, Message: "the cue starts at 00:00:01.000, before the cue before it at 00:00:02.000"},
			},
		},
		"line breaks": {
			input: "WEBVTT\r\n\r\nx\r\r00:00.000 --> 00:01.000 foo:1\n",
			want: []vtt.Diagnostic{
				{Line: 3, Message: "the block is not a cue, a style sheet, a region or a comment, so it is ignored"},
				{Line: 5, Message: `the cue setting "foo:1" is not of WebVTT, so it is ignored`},
			},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tt.want, diagnosticsOf(t, tt.input))

			// the decoder reports the same.
			var got []vtt.Diagnostic
			d := vtt.NewDecoderWithOptions(strings.NewReader(tt.input), vtt.ParseOptions{Warn: func(d vtt.Diagnostic) {
				got = append(got, d)
			}})
			for _, err := range d.Cues() {
				require.NoError(t, err)
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseOptions_Warn_SameFile(t *testing.T) {
	// Warn does not change what is parsed.
	for _, s := range fileSeeds {
		want, wantErr := vtt.ParseString(s)
		got, err := vtt.ParseBytesWithOptions([]byte(s), vtt.ParseOptions{Warn: func(vtt.Diagnostic) {}})
		assert.Equal(t, wantErr, err, s)
		assert.Equal(t, want, got, s)
	}
}

func TestParseOptions_Strict(t *testing.T) {
	input := "WEBVTT\n\n00:00.000 --> 00:01.000\na\n\n00:01.000 --> 00:02.000 foo:1 bar:2\nb\n\n00:02.000 --> 00:03.000\nc\n"

	var warned []vtt.Diagnostic
	_, err := vtt.ParseBytesWithOptions([]byte(input), vtt.ParseOptions{
		Strict: true,
		Warn:   func(d vtt.Diagnostic) { warned = append(warned, d) },
	})
	require.ErrorIs(t, err, vtt.ErrInvalid)
	var d vtt.Diagnostic
	require.ErrorAs(t, err, &d)
	assert.Equal(t, vtt.Diagnostic{Line: 6, Message: `the cue setting "foo:1" is not of WebVTT, so it is ignored`}, d)
	assert.EqualError(t, err, `vtt: line 6: the cue setting "foo:1" is not of WebVTT, so it is ignored`)
	// reported to Warn, and no more after it.
	assert.Equal(t, []vtt.Diagnostic{d}, warned)

	// the decoder returns the cues before it.
	dec := vtt.NewDecoderWithOptions(strings.NewReader(input), vtt.ParseOptions{Strict: true})
	cue, err := dec.Next()
	require.NoError(t, err)
	assert.Equal(t, "a", cue.Text)
	_, err = dec.Next()
	assert.Equal(t, d, err)
	_, err = dec.Next()
	assert.Equal(t, d, err)

	// in the header
	_, err = vtt.ParseWithOptions(strings.NewReader("WEBVTT\nheader\n"), vtt.ParseOptions{Strict: true})
	require.ErrorAs(t, err, &d)
	assert.Equal(t, 2, d.Line)
	_, err = vtt.NewDecoderWithOptions(strings.NewReader("WEBVTT\n\nREGION\nfoo:1\n"), vtt.ParseOptions{Strict: true}).Header()
	require.ErrorAs(t, err, &d)
	assert.Equal(t, 4, d.Line)

	// a file of no diagnostic
	f, err := vtt.ParseWithOptions(strings.NewReader(cueFile("a", "b")), vtt.ParseOptions{Strict: true})
	require.NoError(t, err)
	assert.Len(t, f.Cues, 2)
}

func TestFile_ValidateStrict(t *testing.T) {
	cue := func(start, end int64) *vtt.Cue { return vtt.NewCue(ms(start), ms(end), "") }

	require.NoError(t, (&vtt.File{}).ValidateStrict())
	require.NoError(t, (&vtt.File{Cues: []*vtt.Cue{cue(0, 1), cue(0, 2), cue(5, 6)}}).ValidateStrict())

	// Validate comes first.
	f := sampleFile()
	f.Cues[2].Align = "middle"
	assert.Equal(t, f.Validate(), f.ValidateStrict())

	f = &vtt.File{Cues: []*vtt.Cue{cue(0, 1), cue(2, 2)}}
	require.NoError(t, f.Validate())
	assert.EqualError(t, f.ValidateStrict(), "cue 1: vtt: invalid value: end 00:00:00.002 is not after start 00:00:00.002")
	require.ErrorIs(t, f.ValidateStrict(), vtt.ErrInvalid)

	f = &vtt.File{Cues: []*vtt.Cue{cue(5, 6), cue(4, 6)}}
	assert.EqualError(t, f.ValidateStrict(), "cue 1: vtt: invalid value: start 00:00:00.004 is before the start 00:00:00.005 of the cue before it")

	// times are compared as they are written, to the millisecond.
	c := cue(1, 1)
	c.End += 999_999
	assert.Error(t, c.ValidateStrict())
	f = &vtt.File{Cues: []*vtt.Cue{cue(1, 3), cue(1, 3)}}
	f.Cues[0].Start += 999_999
	require.NoError(t, f.ValidateStrict())
}

func TestCue_ValidateStrict(t *testing.T) {
	require.NoError(t, vtt.NewCue(0, ms(1), "").ValidateStrict())
	assert.Equal(t, (*vtt.Cue)(nil).Validate(), (*vtt.Cue)(nil).ValidateStrict())
	assert.EqualError(t, vtt.NewCue(ms(2), ms(1), "").ValidateStrict(),
		"vtt: invalid value: end 00:00:00.001 is not after start 00:00:00.002")
}
