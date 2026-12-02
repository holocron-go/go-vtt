package vtt_test

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	vtt "github.com/holocron-go/go-vtt"
)

func ExampleParse() {
	f, err := vtt.Parse(strings.NewReader(`WEBVTT

intro
00:00.500 --> 00:02.000 align:start
<v Roger>Hello</v> &amp; welcome
`))
	if err != nil {
		panic(err)
	}

	for _, cue := range f.Cues {
		fmt.Println(cue.ID, cue.Start, cue.End, cue.Align)
		fmt.Println(cue.Nodes().Text())
	}
	// Output:
	// intro 500ms 2s start
	// Hello & welcome
}

// For input that is not trusted, limit what is read: read one byte past the
// limit to tell a file that is too large from a file of the limit.
func ExampleParse_limit() {
	const maxSize = 64

	parse := func(r io.Reader) (*vtt.File, error) {
		b, err := io.ReadAll(io.LimitReader(r, maxSize+1))
		if err != nil {
			return nil, err
		}
		if len(b) > maxSize {
			return nil, errors.New("vtt: file too large")
		}

		return vtt.ParseBytes(b)
	}

	f, err := parse(strings.NewReader("WEBVTT\n\n00:01.000 --> 00:02.000\nHello\n"))
	fmt.Println(len(f.Cues), err)

	_, err = parse(strings.NewReader("WEBVTT\n\n" + strings.Repeat("00:01.000 --> 00:02.000\nHello\n\n", 4)))
	fmt.Println(err)
	// Output:
	// 1 <nil>
	// vtt: file too large
}

func ExampleParseCueText() {
	n := vtt.ParseCueText("<v.loud Roger>Hi</v> <ruby>漢<rt>kan</rt></ruby>")
	fmt.Println(n.Children[0].Type, n.Children[0].Value, n.Children[0].Classes)
	fmt.Println(n.Text())
	fmt.Println(n.ChapterTitle())
	fmt.Println(n.HTML())
	// Output:
	// Voice Roger [loud]
	// Hi 漢kan
	// Hi 漢
	// <span class="loud" title="Roger">Hi</span> <ruby>漢<rt>kan</rt></ruby>
}

func ExampleFile_WriteTo() {
	cue := vtt.NewCue(time.Second, 2500*time.Millisecond, "Hello")
	cue.LineAuto, cue.Line = false, -1

	f := &vtt.File{Cues: []*vtt.Cue{cue}}
	if _, err := f.WriteTo(os.Stdout); err != nil {
		panic(err)
	}
	// Output:
	// WEBVTT
	//
	// 00:00:01.000 --> 00:00:02.500 line:-1
	// Hello
}
