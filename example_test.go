package vtt_test

import (
	"errors"
	"fmt"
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

func ExampleParseWithOptions() {
	opts := vtt.ParseOptions{MaxBytes: 1 << 20, MaxCues: 2, MaxNestingDepth: 2}

	f, err := vtt.ParseWithOptions(strings.NewReader("WEBVTT\n\n00:01.000 --> 00:02.000\n<b><i>Hello</i></b>\n"), opts)
	fmt.Println(len(f.Cues), err)

	_, err = vtt.ParseWithOptions(strings.NewReader("WEBVTT\n\n00:01.000 --> 00:02.000\n<b><i><u>Hello\n"), opts)
	fmt.Println(errors.Is(err, vtt.ErrTooDeep))

	_, err = vtt.ParseWithOptions(strings.NewReader("WEBVTT\n\n"+strings.Repeat("00:01.000 --> 00:02.000\nHello\n\n", 3)), opts)
	fmt.Println(errors.Is(err, vtt.ErrTooManyCues))
	// Output:
	// 1 <nil>
	// true
	// true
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

func ExampleNode_CueText() {
	cue := vtt.NewCue(0, time.Second, "<v Roger>Hello <b>you</b></v>")
	root := cue.Nodes()
	voice := root.Children[0]
	voice.Classes = append(voice.Classes, "loud")
	voice.Children[1].Children[0].Value = "you & me"

	cue.Text = root.CueText()
	fmt.Println(cue.Text)
	// Output:
	// <v.loud Roger>Hello <b>you &amp; me</b></v>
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

func ExampleFile_Validate() {
	cue := vtt.NewCue(time.Second, 2*time.Second, "Hello\n\nworld")
	f := &vtt.File{Cues: []*vtt.Cue{cue}}

	err := f.Validate()
	fmt.Println(errors.Is(err, vtt.ErrInvalid))
	fmt.Println(err)
	// Output:
	// true
	// cue 0: vtt: invalid value: text has a blank line
}

func ExampleDecoder() {
	d := vtt.NewDecoder(strings.NewReader(`WEBVTT - a stream

REGION
id:bottom width:80%

00:00.000 --> 00:01.000 region:bottom
first

00:01.000 --> 00:02.000
second
`))

	header, err := d.Header()
	if err != nil {
		panic(err)
	}
	fmt.Println(header.Description, len(header.Regions))

	for cue, err := range d.Cues() {
		if err != nil {
			panic(err)
		}
		fmt.Println(cue.Start, cue.Text, cue.Region != nil)
	}
	// Output:
	// - a stream 1
	// 0s first true
	// 1s second false
}

func ExampleEncoder() {
	e := vtt.NewEncoder(os.Stdout)
	if err := e.WriteHeader(&vtt.File{Description: "- live"}); err != nil {
		panic(err)
	}
	for i, text := range []string{"Hello", "world"} {
		start := time.Duration(i) * time.Second
		if err := e.WriteCue(vtt.NewCue(start, start+time.Second, text)); err != nil {
			panic(err)
		}
	}
	// Output:
	// WEBVTT - live
	//
	// 00:00:00.000 --> 00:00:01.000
	// Hello
	//
	// 00:00:01.000 --> 00:00:02.000
	// world
}
