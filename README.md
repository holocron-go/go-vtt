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
  its text, its chapter title and the HTML of its DOM construction.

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
| `(*File).Validate`, `(*Cue).Validate`, `(*Region).Validate` | check what the writer checks, without writing (`vtt.ErrInvalid`) |
| `vtt.NewCue`, `vtt.NewRegion` | a cue and a region of the defaults of WebVTT |
| `vtt.ParseCueText`, `vtt.ParseCueTextLanguage` | parse cue text into a `*vtt.Node` tree |
| `(*Node).Text`, `(*Node).ChapterTitle`, `(*Node).HTML` | the text, the chapter title and the HTML of nodes |
| `vtt.ParseTimestamp`, `vtt.FormatTimestamp` | `[hh:]mm:ss.ttt` ⇄ `time.Duration` |

The CSS of `STYLE` blocks is kept as text, and rendering is left to the caller.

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
