# go-vtt

[![ci](https://github.com/holocron-go/go-vtt/actions/workflows/ci.yaml/badge.svg)](https://github.com/holocron-go/go-vtt/actions/workflows/ci.yaml)
[![Go Reference](https://pkg.go.dev/badge/github.com/holocron-go/go-vtt.svg)](https://pkg.go.dev/github.com/holocron-go/go-vtt)

A [WebVTT](https://w3c.github.io/webvtt/) parser and writer for Go, with no
dependencies but the standard library.

The parser follows the parsing algorithms of the WebVTT specification step by
step, as browsers do:

- the file parser: the signature, the header, the `STYLE`, `REGION` and
  `NOTE` blocks and the cues, of the UTF-8 decode of the Encoding Standard
  and its newline and NULL handling,
- the cue timings and settings (`region`, `vertical`, `line`, `position`,
  `size`, `align`) and the region settings,
- the cue text parsing rules into a tree of nodes (`<c>`, `<i>`, `<b>`, `<u>`,
  `<ruby>`, `<rt>`, `<v>`, `<lang>`, timestamps, HTML character references),
  its text, its chapter title, the HTML of its DOM construction, and cue text
  back from an edited tree.

It was split out of [holocron](https://github.com/poteto0/holocron), whose
`<track>` element reads WebVTT.

## Install

```sh
go get github.com/holocron-go/go-vtt
```

## Usage

```go
import vtt "github.com/holocron-go/go-vtt"

f, err := vtt.Parse(r)
if err != nil {
	return err // vtt.ErrInvalidSignature for a file not of WEBVTT
}

for _, cue := range f.Cues {
	nodes := vtt.ParseCueText(cue.Text) // or cue.Nodes()
	fmt.Println(cue.Start, cue.End, nodes.Text())
}

// write a file back
cue := vtt.NewCue(time.Second, 2*time.Second, "<v Roger>Hello")
cue.Align = vtt.AlignStart
f = &vtt.File{Cues: []*vtt.Cue{cue}}
_, err = f.WriteTo(w)
```

| API | |
| --- | --- |
| `vtt.Parse`, `vtt.ParseBytes`, `vtt.ParseString`, `(*File).UnmarshalText` | parse a file |
| `vtt.ParseWithOptions`, `vtt.ParseBytesWithOptions` | parse a file with the limits of `vtt.ParseOptions` |
| `(*File).WriteTo`, `(*File).MarshalText` | write a file (`vtt.ErrInvalid` for what WebVTT cannot hold) |
| `(*File).WriteToWithOptions`, `(*File).MarshalTextWithOptions`, `vtt.NewEncoderWithOptions` | write a file as `vtt.WriteOptions` tell: line breaks, blank lines, default settings, timestamps |
| `vtt.NewDecoder`, `vtt.NewDecoderWithOptions`, `(*Decoder).Header`, `(*Decoder).Next`, `(*Decoder).Cues` | read a file as it goes: the header, then a cue at a time |
| `vtt.NewEncoder`, `(*Encoder).WriteHeader`, `(*Encoder).WriteCue` | write a file as it goes: the header, then a cue at a time |
| `(*File).Validate`, `(*Cue).Validate`, `(*Region).Validate` | check what the writer checks, without writing (`vtt.ErrInvalid`) |
| `(*File).ValidateStrict`, `(*Cue).ValidateStrict` | also check that each cue ends after it starts and the cues are in the order of their start times, as a valid WebVTT file has them |
| `vtt.ParseOptions.Warn`, `vtt.ParseOptions.Strict`, `vtt.Diagnostic` | report what the parser passes over, by line, or fail on it |
| `vtt.NewCue`, `vtt.NewRegion` | a cue and a region of the defaults of WebVTT |
| `vtt.ParseCueText`, `vtt.ParseCueTextLanguage` | parse cue text into a `*vtt.Node` tree |
| `(*Node).Text`, `(*Node).ChapterTitle`, `(*Node).HTML` | the text, the chapter title and the HTML of nodes |
| `(*Node).Children`, `(*Node).AppendChild`, `(*Node).RemoveChild` | the children of a node (`FirstChild` / `NextSibling`), and to edit them |
| `(*Node).Language`, `(*Node).ClassList` | the applicable language, and the classes as a list |
| `(*Node).CueText` | nodes as cue text, which `vtt.ParseCueText` parses back (to write an edited tree to `Cue.Text`) |
| `vtt.ParseTimestamp`, `vtt.FormatTimestamp` | `[hh:]mm:ss.ttt` ⇄ `time.Duration` |

The CSS of `STYLE` blocks is kept as text, and rendering is left to the caller.

### Streaming

`vtt.Parse` and `(*File).WriteTo` hold the whole file in memory. For a large
file, or a live stream such as the WebVTT segments of HLS, `vtt.Decoder` and
`vtt.Encoder` read and write it a cue at a time:

```go
d := vtt.NewDecoder(r) // or vtt.NewDecoderWithOptions(r, opts)
header, err := d.Header() // the description, the style sheets and the regions
if err != nil {
	return err
}

e := vtt.NewEncoder(w)
if err := e.WriteHeader(header); err != nil {
	return err
}
for cue, err := range d.Cues() { // or d.Next() until io.EOF
	if err != nil {
		return err
	}
	if err := e.WriteCue(cue); err != nil {
		return err
	}
}
```

The decoder parses as `vtt.Parse` does, and the encoder writes what
`(*File).WriteTo` writes and checks each value as `(*File).Validate` does. But
neither keeps the file whole on an error: `vtt.Parse` returns no cues, and
`WriteTo` writes nothing, while the decoder has returned, and the encoder
written, the cues before the error.

### Write options

`vtt.WriteOptions` tell how a file is written, not what: the file is parsed
back to the same file whatever they are. The zero `WriteOptions` write as
`(*File).WriteTo` does.

```go
_, err = f.WriteToWithOptions(w, vtt.WriteOptions{
	CRLF:             true, // "\r\n" line breaks instead of "\n"
	BlankLines:       2,    // blank lines before each block (less than 1 is 1)
	ExplicitDefaults: true, // also write size:100%, align:center and line:N,start
	OmitZeroHours:    true, // mm:ss.ttt for a time less than an hour
})
// or vtt.NewEncoderWithOptions(w, opts) to write it a cue at a time
```

### Untrusted input

`vtt.Parse` reads all of its input into memory with no limit on its size, on
its cues or on the nesting of their text, and the parsed cues and nodes take
more memory than the bytes they come from. For input that is not trusted, use
`vtt.ParseWithOptions` (or `vtt.ParseBytesWithOptions`) with limits:

```go
f, err := vtt.ParseWithOptions(r, vtt.ParseOptions{
	MaxBytes:        1 << 20, // vtt.ErrTooLarge; reads no more than MaxBytes+1 bytes
	MaxCues:         10000,   // vtt.ErrTooManyCues
	MaxNestingDepth: 64,      // vtt.ErrTooDeep for a cue text nesting deeper
})
```

A limit of zero is no limit.

### Diagnostics

The parser passes over what it does not understand, as browsers do. For
authoring or linting, `vtt.ParseOptions.Warn` reports each part of the file
that is passed over, or that a valid WebVTT file does not have, with its line:
text after the signature line, blocks that are not a cue, a style sheet, a
region or a comment (as a cue of timings not valid), cue and region settings
that are unknown or not valid, a cue setting of no region, a region dropped by
a cue setting, a region of no id or of an id given before, and cues that do not
end after they start or that start before the cue before them.

```go
f, err := vtt.ParseWithOptions(r, vtt.ParseOptions{
	Warn: func(d vtt.Diagnostic) {
		log.Printf("line %d: %s", d.Line, d.Message)
	},
	Strict: false, // true fails the parse with the first vtt.Diagnostic (vtt.ErrInvalid)
})
```

The writer does not check the times, so that a parsed file is written back as
it is. `(*File).ValidateStrict` checks them before writing.

## Develop

The development environment is a nix dev shell, as in holocron.

```sh
nix develop
just unit-test
just lint
just fmt-check
just vuln
just hooks # format on commit
```

## License

[MIT](./LICENSE)
