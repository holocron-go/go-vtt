/*
Package vtt parses and writes WebVTT, the Web Video Text Tracks format.

The parser follows the parsing algorithms of the WebVTT specification step by
step: the file parser and its blocks, the region settings, the cue timings and
settings, and the cue text parsing rules into a tree of nodes. What is not a
part of the WebVTT data model is left to the caller: the CSS of a STYLE block is
kept as its text, and the rendering of cues is not done here.

	f, err := vtt.Parse(r)
	if err != nil {
		return err
	}
	for _, cue := range f.Cues {
		fmt.Println(cue.Start, cue.End, vtt.ParseCueText(cue.Text).Text())
	}

Parse reads all of its input into memory, with no limit on its size, on its
cues or on the nesting of their text. For input that is not trusted, use
ParseWithOptions with the limits of ParseOptions:

	f, err := vtt.ParseWithOptions(r, vtt.ParseOptions{
		MaxBytes:        1 << 20,
		MaxCues:         10000,
		MaxNestingDepth: 64,
	})

A File, or the cues and regions made with NewCue and NewRegion, is written back
as WebVTT with File.WriteTo or File.MarshalText. File.Validate, Cue.Validate and
Region.Validate check what the writer checks, without writing.

refs: https://w3c.github.io/webvtt/
*/
package vtt
