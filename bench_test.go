package vtt_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	vtt "github.com/holocron-go/go-vtt"
)

// benchFile is a WebVTT file of n cues, as subtitles have them: identifiers,
// settings on some cues, and tags and character references in the text.
func benchFile(n int) string {
	var sb strings.Builder
	sb.WriteString("WEBVTT - a benchmark\n\nSTYLE\n::cue { color: white }\n\nREGION\nid:fred width:40% lines:3 regionanchor:0%,100% viewportanchor:10%,90% scroll:up\n\nNOTE a comment\n\n")
	for i := range n {
		start := time.Duration(i) * 2 * time.Second
		fmt.Fprintf(&sb, "cue-%d\n%s --> %s", i, vtt.FormatTimestamp(start), vtt.FormatTimestamp(start+1500*time.Millisecond))
		switch i % 4 {
		case 1:
			sb.WriteString(" region:fred align:start")
		case 2:
			sb.WriteString(" line:-2 position:30%,line-left size:50%")
		}
		switch i % 3 {
		case 0:
			sb.WriteString("\nHello, this is a plain line of subtitles.\nAnd a second line of it.\n\n")
		case 1:
			sb.WriteString("\n<v.loud Roger Bingham>We are in New York City &amp; it's <i>hot</i></v>\n\n")
		default:
			sb.WriteString("\n<c.yellow.bg_blue>Tom &lt;3</c> <00:00:01.500><ruby>漢<rt>かん</rt></ruby>&nbsp;字\n\n")
		}
	}

	return sb.String()
}

var benchInput = benchFile(2000)

// sink keeps the results of the benchmarks, so the compiler cannot drop the
// work that makes them.
var sink string

func BenchmarkParse(b *testing.B) {
	data := []byte(benchInput)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := vtt.ParseBytes(data); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseString(b *testing.B) {
	b.SetBytes(int64(len(benchInput)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := vtt.ParseString(benchInput); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseCRLF(b *testing.B) {
	data := []byte(strings.ReplaceAll(benchInput, "\n", "\r\n"))
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := vtt.ParseBytes(data); err != nil {
			b.Fatal(err)
		}
	}
}

func benchCues(b *testing.B) []*vtt.Cue {
	b.Helper()
	f, err := vtt.ParseString(benchInput)
	if err != nil {
		b.Fatal(err)
	}

	return f.Cues
}

func BenchmarkParseCueText(b *testing.B) {
	cues := benchCues(b)
	b.ReportAllocs()
	for b.Loop() {
		for _, cue := range cues {
			cue.Nodes()
		}
	}
}

func BenchmarkNode_Text(b *testing.B) {
	cues := benchCues(b)
	nodes := make([]*vtt.Node, len(cues))
	for i, cue := range cues {
		nodes[i] = cue.Nodes()
	}
	b.ReportAllocs()
	for b.Loop() {
		for _, n := range nodes {
			sink = n.Text()
		}
	}
}

func BenchmarkNode_HTML(b *testing.B) {
	cues := benchCues(b)
	nodes := make([]*vtt.Node, len(cues))
	for i, cue := range cues {
		nodes[i] = cue.Nodes()
	}
	b.ReportAllocs()
	for b.Loop() {
		for _, n := range nodes {
			sink = n.HTML()
		}
	}
}

func BenchmarkFile_MarshalText(b *testing.B) {
	f, err := vtt.ParseString(benchInput)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := f.MarshalText(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFormatTimestamp(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		sink = vtt.FormatTimestamp(12*time.Hour + 34*time.Minute + 56*time.Second + 789*time.Millisecond)
	}
}

func BenchmarkParseTimestamp(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if _, err := vtt.ParseTimestamp("12:34:56.789"); err != nil {
			b.Fatal(err)
		}
	}
}
