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

func ExampleParseOptions_warn() {
	input := `WEBVTT

00:01.000 --> 00:02.000 align:middle
Hello

00:03.000 -> 00:04.000
world
`
	f, err := vtt.ParseWithOptions(strings.NewReader(input), vtt.ParseOptions{
		Warn: func(d vtt.Diagnostic) { fmt.Println(d.Line, d.Message) },
	})
	fmt.Println(len(f.Cues), err)

	_, err = vtt.ParseWithOptions(strings.NewReader(input), vtt.ParseOptions{Strict: true})
	fmt.Println(errors.Is(err, vtt.ErrInvalid))
	fmt.Println(err)
	// Output:
	// 3 the value of the cue setting "align:middle" is not valid, so it is ignored
	// 6 the block is not a cue, a style sheet, a region or a comment, so it is ignored
	// 1 <nil>
	// true
	// vtt: line 3: the value of the cue setting "align:middle" is not valid, so it is ignored
}

func ExampleParseCueText() {
	n := vtt.ParseCueText("<v.loud Roger>Hi</v> <ruby>漢<rt>kan</rt></ruby>")
	voice := n.FirstChild
	fmt.Println(voice.Type, voice.Value, voice.Classes)
	fmt.Println(n.Text())
	fmt.Println(n.ChapterTitle())
	fmt.Println(n.HTML())
	// Output:
	// Voice Roger loud
	// Hi 漢kan
	// Hi 漢
	// <span class="loud" title="Roger">Hi</span> <ruby>漢<rt>kan</rt></ruby>
}

func ExampleNode_CueText() {
	cue := vtt.NewCue(0, time.Second, "<v Roger>Hello <b>you</b></v>")
	root := cue.Nodes()
	voice := root.FirstChild
	voice.Classes = "loud"
	voice.FirstChild.NextSibling.FirstChild.Value = "you & me"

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

func ExampleFile_ValidateStrict() {
	f := &vtt.File{Cues: []*vtt.Cue{
		vtt.NewCue(2*time.Second, 3*time.Second, "Hello"),
		vtt.NewCue(time.Second, 2*time.Second, "world"),
	}}

	fmt.Println(f.Validate())
	fmt.Println(f.ValidateStrict())
	// Output:
	// <nil>
	// cue 1: vtt: invalid value: start 00:00:01.000 is before the start 00:00:02.000 of the cue before it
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

func ExampleFile_WriteToWithOptions() {
	cue := vtt.NewCue(time.Second, 2500*time.Millisecond, "Hello")

	f := &vtt.File{Cues: []*vtt.Cue{cue}}
	opts := vtt.WriteOptions{ExplicitDefaults: true, OmitZeroHours: true}
	if _, err := f.WriteToWithOptions(os.Stdout, opts); err != nil {
		panic(err)
	}
	// Output:
	// WEBVTT
	//
	// 00:01.000 --> 00:02.500 size:100% align:center
	// Hello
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
