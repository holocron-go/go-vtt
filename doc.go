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

The parser passes over what it does not understand, as WebVTT parsers do. To
know what it passes over, for authoring or linting, ParseOptions.Warn is called
with a Diagnostic of each, of its line, and ParseOptions.Strict fails the parse
with the first one:

	f, err := vtt.ParseWithOptions(r, vtt.ParseOptions{
		Warn: func(d vtt.Diagnostic) { log.Printf("line %d: %s", d.Line, d.Message) },
	})

A File, or the cues and regions made with NewCue and NewRegion, is written back
as WebVTT with File.WriteTo or File.MarshalText, or with WriteToWithOptions,
MarshalTextWithOptions and NewEncoderWithOptions as WriteOptions tell: the line
breaks, the blank lines between blocks, the settings of default values and the
hours of timestamps. File.Validate, Cue.Validate and Region.Validate check what
the writer checks, without writing. File.ValidateStrict and Cue.ValidateStrict
also check what a valid WebVTT file has but the writer
does not need: each cue ends after it starts, and the cues are in the order of
their start times.

Decoder and Encoder read and write a file as they go, a cue at a time, for a
large file or a live stream, without holding the whole of it:

	d := vtt.NewDecoder(r)
	header, err := d.Header() // the description, the style sheets and the regions
	if err != nil {
		return err
	}
	e := vtt.NewEncoder(w)
	if err := e.WriteHeader(header); err != nil {
		return err
	}
	for cue, err := range d.Cues() {
		if err != nil {
			return err
		}
		if err := e.WriteCue(cue); err != nil {
			return err
		}
	}

Unlike Parse and File.WriteTo, they find an error only once they are that far:
the cues before it are returned, or written, already.

refs: https://w3c.github.io/webvtt/
*/
package vtt
