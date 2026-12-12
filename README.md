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

## Features

- :zap: Streaming
- :lock: Limit Option
- :test_tube: Validate

## Install

```sh
go get github.com/holocron-go/go-vtt@latest
```

## Usage

```go
import vtt "github.com/holocron-go/go-vtt"

func main() {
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
}
```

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
