package vtt_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	vtt "github.com/holocron-go/go-vtt"
)

var fileSeeds = []string{
	"",
	"WEBVTT",
	"WEBVTT\n",
	"\uFEFFWEBVTT - a title\r\n\r\n",
	"WEBVTT\n\nSTYLE\n::cue { color: red }\n\n00:00.000 --> 00:01.000\nhello\n",
	"WEBVTT\n\nREGION\nid:r1 width:40% lines:2\nregionanchor:10%,90% viewportanchor:20%,80% scroll:up\n\n" +
		"00:00.000 --> 00:01.000 region:r1\nin a region\n",
	"WEBVTT\n\nNOTE a comment\n\nintro\n00:00.500 --> 00:02.000 align:start line:10% position:25%,line-left size:50% vertical:rl\n" +
		"<v Roger>Hello</v>\nworld\n\n01:00:00.000 --> 01:00:01.250 line:-2,end\nlast\n\n00:00.000 --> broken\nno\n",
	"WEBVTT\n\n00:00.000 --> 00:01.000 line:0 position:0% size:0% align:left\n<c.a.b>x</c><i>y</i><b>z</b><u>w</u>\n",
	"WEBVTT\n\n00:00.000-->00:01.000\n<ruby>漢<rt>kan</rt></ruby><00:00.500>t\n",
	"WEBVTT\r\rid\r00:00.000 --> 00:01.000\rtext\r",
	"WEBVTT\x00\n\n\xff\xfe --> \x00\n",
}

var cueTextSeeds = []string{
	"",
	"plain text",
	"<i>a</i><b>b</b><u>c</u>",
	"<c.a..b.>x</c>",
	"<v.loud  Roger \t Smith >hi",
	"<v A&amp;B&gt;>x",
	"<lang en>a<i>b</i></lang>c<i>d</i>",
	"<ruby>漢<rt>kan</rt>字<rt>ji</ruby>after",
	"<b>a</i>b</b>c",
	"a<00:00:01.000>b<01:02.003>c",
	"&lt;&gt;&amp;&nbsp;&lrm;&rlm;&#x41;&#65;&unknown;&",
	"<i><b><u><c><i><b><u><c>deep",
	"\xff<\x00>",
}

// FuzzParse checks the parser does not panic on any input.
func FuzzParse(f *testing.F) {
	for _, s := range fileSeeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, s string) {
		file, err := vtt.ParseString(s)
		if err != nil {
			return
		}
		for _, cue := range file.Cues {
			_ = cue.Nodes().HTML()
		}
	})
}

// FuzzRoundTrip checks a parsed file that the writer writes is parsed back to
// the same file.
func FuzzRoundTrip(f *testing.F) {
	for _, s := range fileSeeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, s string) {
		file, err := vtt.ParseString(s)
		if err != nil {
			return
		}
		b, err := file.MarshalText()
		if err != nil {
			return
		}
		got, err := vtt.ParseBytes(b)
		require.NoError(t, err, "written:\n%s", b)
		// the writer writes times to the millisecond.
		for _, cue := range file.Cues {
			cue.Start = cue.Start.Truncate(time.Millisecond)
			cue.End = cue.End.Truncate(time.Millisecond)
		}
		assert.Equal(t, file, got, "written:\n%s", b)

		again, err := got.MarshalText()
		require.NoError(t, err)
		assert.Equal(t, string(b), string(again))
	})
}

// FuzzWriteOptions checks a parsed file written with any WriteOptions is
// parsed back to the file written with none, and an encoder writes it alike.
func FuzzWriteOptions(f *testing.F) {
	for _, s := range fileSeeds {
		f.Add(s, false, false, false, uint8(0))
		f.Add(s, true, true, true, uint8(2))
	}

	f.Fuzz(func(t *testing.T, s string, crlf, explicitDefaults, omitZeroHours bool, blankLines uint8) {
		file, err := vtt.ParseString(s)
		if err != nil {
			return
		}
		opts := vtt.WriteOptions{
			CRLF:             crlf,
			ExplicitDefaults: explicitDefaults,
			OmitZeroHours:    omitZeroHours,
			BlankLines:       int(blankLines % 4),
		}
		want, wantErr := file.MarshalText()
		b, err := file.MarshalTextWithOptions(opts)
		require.Equal(t, wantErr, err)
		if wantErr != nil {
			return
		}
		got, err := vtt.ParseBytes(b)
		require.NoError(t, err, "written:\n%q", b)
		again, err := got.MarshalText()
		require.NoError(t, err)
		assert.Equal(t, string(want), string(again), "written:\n%q", b)

		encoded, err := encodeWithOptions(file, opts)
		require.NoError(t, err)
		assert.Equal(t, string(b), string(encoded))
	})
}

// FuzzParseOptionsWarn checks Warn does not change what is parsed, and Strict
// fails with the first diagnostic, the decoder alike.
func FuzzParseOptionsWarn(f *testing.F) {
	for _, s := range fileSeeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, s string) {
		want, wantErr := vtt.ParseString(s)
		var diagnostics []vtt.Diagnostic
		got, err := vtt.ParseBytesWithOptions([]byte(s), vtt.ParseOptions{Warn: func(d vtt.Diagnostic) {
			require.GreaterOrEqual(t, d.Line, 2) // the signature line has none
			diagnostics = append(diagnostics, d)
		}})
		require.Equal(t, wantErr, err)
		require.Equal(t, want, got)

		_, strictErr := vtt.ParseBytesWithOptions([]byte(s), vtt.ParseOptions{Strict: true})
		var d vtt.Diagnostic
		switch {
		case err != nil:
			require.Equal(t, err, strictErr)
		case len(diagnostics) == 0:
			require.NoError(t, strictErr)
		default:
			require.ErrorAs(t, strictErr, &d)
			require.Equal(t, diagnostics[0], d)
		}

		var decoded []vtt.Diagnostic
		dec := vtt.NewDecoderWithOptions(strings.NewReader(s), vtt.ParseOptions{Warn: func(d vtt.Diagnostic) {
			decoded = append(decoded, d)
		}})
		for _, err := range dec.Cues() {
			if err != nil {
				break
			}
		}
		require.Equal(t, diagnostics, decoded)
	})
}

// FuzzParseCueText checks the cue text parser does not panic on any input and
// its nodes are made into HTML and text.
func FuzzParseCueText(f *testing.F) {
	for _, s := range cueTextSeeds {
		f.Add(s, "")
		f.Add(s, "en")
	}

	f.Fuzz(func(t *testing.T, s, language string) {
		for _, root := range []*vtt.Node{vtt.ParseCueText(s), vtt.ParseCueTextLanguage(s, language)} {
			require.Equal(t, vtt.RootNode, root.Type)
			checkParents(t, root)
			_ = root.HTML()
			assert.Equal(t, recursiveText(root, false), root.Text())
			assert.Equal(t, recursiveText(root, true), root.ChapterTitle())
		}
	})
}

// FuzzCueTextRoundTrip checks the cue text of parsed nodes is parsed back to
// the same nodes, and is the same cue text again.
func FuzzCueTextRoundTrip(f *testing.F) {
	for _, s := range cueTextSeeds {
		f.Add(s, "")
		f.Add(s, "en")
	}

	f.Fuzz(func(t *testing.T, s, language string) {
		root := vtt.ParseCueText(s)
		text := root.CueText()
		back := vtt.ParseCueText(text)
		require.Equal(t, normalizedShapeOf(root), normalizedShapeOf(back), "cue text %q", text)
		assert.Equal(t, text, back.CueText())

		root = vtt.ParseCueTextLanguage(s, language)
		text = root.CueText()
		back = vtt.ParseCueTextLanguage(text, language)
		require.Equal(t, normalizedShapeOf(root), normalizedShapeOf(back), "cue text %q", text)
	})
}

// FuzzParseTimestamp checks a parsed timestamp is formatted to one parsed back
// to the same time, and a formatted time is parsed back to it to the
// millisecond.
func FuzzParseTimestamp(f *testing.F) {
	for _, s := range []string{"00:00.000", "01:02.003", "00:00:00.000", "123:59:59.999", "2562047:47:16.854", "1:00.000", "00:60.000", "x"} {
		f.Add(s, int64(0))
	}
	f.Add("", int64(1_234_567_890))
	f.Add("", int64(-1))
	f.Add("", int64(1<<63-1))

	f.Fuzz(func(t *testing.T, s string, n int64) {
		if d, err := vtt.ParseTimestamp(s); err == nil {
			require.GreaterOrEqual(t, d, time.Duration(0))
			formatted := vtt.FormatTimestamp(d)
			back, err := vtt.ParseTimestamp(formatted)
			require.NoError(t, err, "formatted %q", formatted)
			assert.Equal(t, d, back, "formatted %q", formatted)
		}

		d := time.Duration(n)
		formatted := vtt.FormatTimestamp(d)
		back, err := vtt.ParseTimestamp(formatted)
		require.NoError(t, err, "formatted %q", formatted)
		want := max(d, 0).Truncate(time.Millisecond)
		assert.Equal(t, want, back, "formatted %q", formatted)
	})
}

// FuzzDecoder checks a decoder of any input, read in the ways readers read,
// has the file and the error of Parse.
func FuzzDecoder(f *testing.F) {
	for _, s := range fileSeeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, s string) {
		requireDecodesAsParse(t, s)
	})
}

// FuzzEncoder checks an encoder writes a parsed file as MarshalText does.
func FuzzEncoder(f *testing.F) {
	for _, s := range fileSeeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, s string) {
		file, err := vtt.ParseString(s)
		if err != nil {
			return
		}
		want, wantErr := file.MarshalText()
		got, err := encode(file)
		require.Equal(t, wantErr, err)
		if wantErr == nil {
			assert.Equal(t, string(want), string(got))
		}
	})
}
