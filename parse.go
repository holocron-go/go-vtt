package vtt

import (
	"io"
	"strings"
)

// Parse reads a WebVTT file from r. It fails with ErrInvalidSignature for a
// file that does not start with the WebVTT file signature, and with the error
// of r; whatever else the file has, it is parsed as WebVTT parsers do: what is
// not understood is passed over.
func Parse(r io.Reader) (*File, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}

	return ParseBytes(b)
}

// ParseBytes parses a WebVTT file of b. See Parse.
func ParseBytes(b []byte) (*File, error) {
	return ParseString(string(b))
}

// ParseString parses a WebVTT file of s. See Parse.
func ParseString(s string) (*File, error) {
	p := parser{input: decode(s)}
	if err := p.parse(); err != nil {
		return nil, err
	}

	return &p.file, nil
}

// UnmarshalText parses a WebVTT file of text into f. See Parse.
func (f *File) UnmarshalText(text []byte) error {
	parsed, err := ParseBytes(text)
	if err != nil {
		return err
	}
	*f = *parsed

	return nil
}

// parser is the state of the WebVTT parser algorithm.
type parser struct {
	input   string
	pos     int
	seenCue bool
	file    File
}

// signature is the WebVTT file signature.
const signature = "WEBVTT"

// refs: https://w3c.github.io/webvtt/#webvtt-parser-algorithm
func (p *parser) parse() error {
	input := p.input
	if len(input) < len(signature) || !strings.HasPrefix(input, signature) {
		return ErrInvalidSignature
	}
	if len(input) > len(signature) {
		switch input[len(signature)] {
		case ' ', '\t', '\n':
		default:
			return ErrInvalidSignature
		}
	}

	line := p.collectNot('\n')
	if len(line) > len(signature) {
		p.file.Description = line[len(signature)+1:]
	}
	if p.pastEnd() {
		return nil
	}
	p.pos++
	if p.pastEnd() {
		return nil
	}

	if input[p.pos] != '\n' {
		p.collectBlock(true)
	} else {
		p.pos++
	}
	p.collectLineFeeds()

	for !p.pastEnd() {
		p.collectBlock(false)
		p.collectLineFeeds()
	}

	return nil
}

func (p *parser) pastEnd() bool { return p.pos >= len(p.input) }

// collectNot collects a sequence of code points that are not c.
func (p *parser) collectNot(c byte) string {
	start := p.pos
	if i := strings.IndexByte(p.input[p.pos:], c); i >= 0 {
		p.pos += i
	} else {
		p.pos = len(p.input)
	}

	return p.input[start:p.pos]
}

func (p *parser) collectLineFeeds() {
	for !p.pastEnd() && p.input[p.pos] == '\n' {
		p.pos++
	}
}

// collectBlock collects a WebVTT block, and adds the cue, the style sheet or
// the region it is to the file.
//
// refs: https://w3c.github.io/webvtt/#collect-a-webvtt-block
func (p *parser) collectBlock(inHeader bool) {
	var (
		lineCount  int
		previous   = p.pos
		seenEOF    bool
		seenArrow  bool
		cue        *Cue
		stylesheet bool
		region     *Region
		// The buffer is the lines input[bufStart:bufEnd]: the lines it
		// collects follow each other, apart by the "\n" decode left.
		bufStart, bufEnd int
	)

	for {
		lineStart := p.pos
		line := p.collectNot('\n')
		lineCount++
		if p.pastEnd() {
			seenEOF = true
		} else {
			p.pos++
		}

		switch {
		case strings.Contains(line, "-->"):
			if inHeader || (lineCount != 1 && (lineCount != 2 || seenArrow)) {
				p.pos = previous
				goto end
			}

			seenArrow = true
			previous = p.pos
			cue = NewCue(0, 0, "")
			cue.ID = p.input[bufStart:bufEnd]
			if p.collectTimingsAndSettings(line, cue) {
				bufStart, bufEnd = p.pos, p.pos
				p.seenCue = true
			} else {
				cue = nil
			}
		case line == "":
			goto end
		default:
			if !inHeader && lineCount == 2 && !p.seenCue {
				if isBlockHeader(p.input[bufStart:bufEnd], "STYLE") {
					stylesheet = true
					bufStart = lineStart
				} else if isBlockHeader(p.input[bufStart:bufEnd], "REGION") {
					region = NewRegion()
					bufStart = lineStart
				}
			}
			if bufStart == bufEnd {
				bufStart = lineStart
			}
			bufEnd = lineStart + len(line)
			previous = p.pos
		}

		if seenEOF {
			break
		}
	}

end:
	buffer := p.input[bufStart:bufEnd]
	switch {
	case cue != nil:
		cue.Text = buffer
		p.file.Cues = append(p.file.Cues, cue)
	case stylesheet:
		p.file.StyleSheets = append(p.file.StyleSheets, buffer)
	case region != nil:
		collectRegionSettings(buffer, region)
		p.file.Regions = append(p.file.Regions, region)
	}
}

// isBlockHeader reports whether buffer starts with name, the rest of it ASCII
// whitespace.
func isBlockHeader(buffer, name string) bool {
	rest, ok := strings.CutPrefix(buffer, name)
	return ok && strings.TrimLeft(rest, asciiWhitespace) == ""
}

// asciiWhitespace are the ASCII whitespace of the Infra Standard.
const asciiWhitespace = "\t\n\f\r "

func isASCIIWhitespace(c rune) bool {
	return c == '\t' || c == '\n' || c == '\f' || c == '\r' || c == ' '
}

func isASCIIDigit(c byte) bool { return '0' <= c && c <= '9' }
