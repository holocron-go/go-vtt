package vtt_test

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	vtt "github.com/holocron-go/go-vtt"
)

// typicalFile is a file of n cues of the usual settings and cue texts.
func typicalFile(n int) string {
	var sb strings.Builder
	sb.WriteString("WEBVTT - a benchmark\n\nSTYLE\n::cue { color: white }\n\nNOTE generated\n")
	for i := range n {
		start := vtt.FormatTimestamp(ms(int64(i) * 2000))
		end := vtt.FormatTimestamp(ms(int64(i)*2000 + 1500))
		fmt.Fprintf(&sb, "\ncue-%d\n%s --> %s align:start line:90%% position:10%%,line-left size:80%%\n", i, start, end)
		fmt.Fprintf(&sb, "<v Speaker %d>Line <i>number</i> %d &amp; <b>more</b></v>\nsecond line of the cue\n", i%5, i)
	}

	return sb.String()
}

// regionFile is a file of n regions and of n cues, each of a region.
func regionFile(n int) string {
	var sb strings.Builder
	sb.WriteString("WEBVTT\n")
	for i := range n {
		fmt.Fprintf(&sb, "\nREGION\nid:r%d width:40%% lines:3 regionanchor:0%%,100%% viewportanchor:10%%,90%% scroll:up\n", i)
	}
	for i := range n {
		start := vtt.FormatTimestamp(ms(int64(i) * 1000))
		end := vtt.FormatTimestamp(ms(int64(i)*1000 + 900))
		fmt.Fprintf(&sb, "\n%s --> %s region:r%d\ntext %d\n", start, end, i, i)
	}

	return sb.String()
}

const benchCueText = "<c.yellow.bg_blue>Hello</c> <v.loud Roger Smith>you &amp; <i>me</i></v> " +
	"<lang en-US><b>bold <u>under</u></b></lang> <ruby>漢<rt>kan</rt>字<rt>ji</rt></ruby> " +
	"<00:00:01.000>karaoke <00:00:02.000>words &lt;&gt;&nbsp;&#x41;"

func benchmarkParse(b *testing.B, s string) {
	b.SetBytes(int64(len(s)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := vtt.ParseString(s); err != nil {
			b.Fatal(err)
		}
	}
}

func benchmarkParseBytes(b *testing.B, s string) {
	input := []byte(s)
	b.SetBytes(int64(len(input)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := vtt.ParseBytes(input); err != nil {
			b.Fatal(err)
		}
	}
}

func benchmarkMarshalText(b *testing.B, s string) {
	f, err := vtt.ParseString(s)
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(s)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := f.MarshalText(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParse(b *testing.B) {
	for _, n := range []int{10, 1000, 10000} {
		b.Run(fmt.Sprintf("cues=%d", n), func(b *testing.B) { benchmarkParse(b, typicalFile(n)) })
	}
}

func BenchmarkParseBytes(b *testing.B) {
	for _, n := range []int{10, 1000, 10000} {
		b.Run(fmt.Sprintf("cues=%d", n), func(b *testing.B) { benchmarkParseBytes(b, typicalFile(n)) })
	}
}

func BenchmarkMarshalText(b *testing.B) {
	for _, n := range []int{10, 1000, 10000} {
		b.Run(fmt.Sprintf("cues=%d", n), func(b *testing.B) { benchmarkMarshalText(b, typicalFile(n)) })
	}
}

func BenchmarkParseRegions(b *testing.B) {
	for _, n := range []int{10, 1000} {
		b.Run(fmt.Sprintf("regions=%d", n), func(b *testing.B) { benchmarkParse(b, regionFile(n)) })
	}
}

func BenchmarkMarshalTextRegions(b *testing.B) {
	for _, n := range []int{10, 1000} {
		b.Run(fmt.Sprintf("regions=%d", n), func(b *testing.B) { benchmarkMarshalText(b, regionFile(n)) })
	}
}

func BenchmarkParseCueText(b *testing.B) {
	b.Run("typical", func(b *testing.B) {
		b.SetBytes(int64(len(benchCueText)))
		b.ReportAllocs()
		for b.Loop() {
			vtt.ParseCueText(benchCueText)
		}
	})
	// deeply nested tags that are never closed.
	deep := strings.Repeat("<i><b>", 5000) + "x"
	b.Run("deep", func(b *testing.B) {
		b.SetBytes(int64(len(deep)))
		b.ReportAllocs()
		for b.Loop() {
			vtt.ParseCueText(deep)
		}
	})
}

var timestampSink string

func BenchmarkFormatTimestamp(b *testing.B) {
	d := 12*time.Hour + 34*time.Minute + 56*time.Second + 789*time.Millisecond
	b.ReportAllocs()
	for b.Loop() {
		timestampSink = vtt.FormatTimestamp(d)
	}
}

func BenchmarkNodeHTML(b *testing.B) {
	for name, text := range map[string]string{
		"typical": benchCueText,
		"deep":    strings.Repeat("<i><b>", 5000) + "x",
	} {
		root := vtt.ParseCueText(text)
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = root.HTML()
			}
		})
	}
}

func BenchmarkNodeCueText(b *testing.B) {
	for name, text := range map[string]string{
		"typical": benchCueText,
		"deep":    strings.Repeat("<i><b>", 5000) + "x",
	} {
		root := vtt.ParseCueText(text)
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = root.CueText()
			}
		})
	}
}

func BenchmarkDecoder(b *testing.B) {
	for _, n := range []int{10, 1000, 10000} {
		s := typicalFile(n)
		b.Run(fmt.Sprintf("cues=%d", n), func(b *testing.B) {
			b.SetBytes(int64(len(s)))
			b.ReportAllocs()
			for b.Loop() {
				d := vtt.NewDecoder(strings.NewReader(s))
				for _, err := range d.Cues() {
					if err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

func BenchmarkEncoder(b *testing.B) {
	for _, n := range []int{10, 1000, 10000} {
		s := typicalFile(n)
		f, err := vtt.ParseString(s)
		if err != nil {
			b.Fatal(err)
		}
		header := *f
		header.Cues = nil
		b.Run(fmt.Sprintf("cues=%d", n), func(b *testing.B) {
			b.SetBytes(int64(len(s)))
			b.ReportAllocs()
			for b.Loop() {
				e := vtt.NewEncoder(io.Discard)
				if err := e.WriteHeader(&header); err != nil {
					b.Fatal(err)
				}
				for _, cue := range f.Cues {
					if err := e.WriteCue(cue); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}
