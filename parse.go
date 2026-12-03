package vtt

import (
	"io"
	"strings"
)

// Parse reads a WebVTT file from r. It fails with ErrInvalidSignature for a
// file that does not start with the WebVTT file signature, and with the error
// of r; whatever else the file has, it is parsed as WebVTT parsers do: what is
// not understood is passed over.
//
// Parse reads all of r into memory with no limit on its size or on its cues.
// For input that is not trusted, use ParseWithOptions with limits.
func Parse(r io.Reader) (*File, error) {
	return ParseWithOptions(r, ParseOptions{})
}

// ParseWithOptions is Parse with the limits of opts. With opts.MaxBytes, it
// reads no more than opts.MaxBytes+1 bytes of r, and fails with ErrTooLarge
// for a file larger than opts.MaxBytes.
func ParseWithOptions(r io.Reader, opts ParseOptions) (*File, error) {
	if opts.MaxBytes > 0 {
		r = io.LimitReader(r, opts.MaxBytes+1)
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}

	return ParseBytesWithOptions(b, opts)
}

// ParseBytes parses a WebVTT file of b. See Parse.
func ParseBytes(b []byte) (*File, error) {
	return ParseBytesWithOptions(b, ParseOptions{})
}

// ParseBytesWithOptions parses a WebVTT file of b with the limits of opts.
// See ParseWithOptions.
func ParseBytesWithOptions(b []byte, opts ParseOptions) (*File, error) {
	if opts.MaxBytes > 0 && int64(len(b)) > opts.MaxBytes {
		return nil, ErrTooLarge
	}

	// b may be changed after ParseBytes returns, so it is copied, once, into
	// the string the strings of the file are of.
	return parseString(string(b), opts)
}

// ParseString parses a WebVTT file of s. See Parse.
func ParseString(s string) (*File, error) {
	return parseString(s, ParseOptions{})
}

// parseString parses a WebVTT file of s with the limits of opts, with no copy
// of s unless it has to be decoded.
func parseString(s string, opts ParseOptions) (*File, error) {
	p := parser{input: decode(s), opts: opts}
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
	// regions maps the identifier of each region of file to the last region
	// of the identifier, for cue settings to look a region up in.
	regions map[string]*Region
	opts    ParseOptions
	err     error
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

	for !p.pastEnd() && p.err == nil {
		p.collectBlock(false)
		p.collectLineFeeds()
	}

	return p.err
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
		buffer     strings.Builder
		seenEOF    bool
		seenArrow  bool
		cue        *Cue
		stylesheet bool
		region     *Region
	)

	for {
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
			cue.ID = buffer.String()
			if collectTimingsAndSettings(line, p.regions, cue) {
				buffer.Reset()
				p.seenCue = true
			} else {
				cue = nil
			}
		case line == "":
			goto end
		default:
			if !inHeader && lineCount == 2 && !p.seenCue {
				if isBlockHeader(buffer.String(), "STYLE") {
					stylesheet = true
					buffer.Reset()
				} else if isBlockHeader(buffer.String(), "REGION") {
					region = NewRegion()
					buffer.Reset()
				}
			}
			if buffer.Len() > 0 {
				buffer.WriteByte('\n')
			}
			buffer.WriteString(line)
			previous = p.pos
		}

		if seenEOF {
			break
		}
	}

end:
	switch {
	case cue != nil:
		cue.Text = buffer.String()
		p.addCue(cue)
	case stylesheet:
		p.file.StyleSheets = append(p.file.StyleSheets, buffer.String())
	case region != nil:
		collectRegionSettings(buffer.String(), region)
		p.file.Regions = append(p.file.Regions, region)
		if p.regions == nil {
			p.regions = make(map[string]*Region)
		}
		p.regions[region.ID] = region
	}
}

// addCue adds cue to the file, or fails the parse for a cue past the limits.
func (p *parser) addCue(cue *Cue) {
	if p.opts.MaxCues > 0 && len(p.file.Cues) >= p.opts.MaxCues {
		p.err = ErrTooManyCues
		return
	}
	if p.opts.MaxNestingDepth > 0 && cueTextDepthExceeds(cue.Text, p.opts.MaxNestingDepth) {
		p.err = ErrTooDeep
		return
	}
	p.file.Cues = append(p.file.Cues, cue)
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

// splitOnASCIIWhitespace splits s on ASCII whitespace, leaving out empty
// tokens.
func splitOnASCIIWhitespace(s string) []string {
	return strings.FieldsFunc(s, isASCIIWhitespace)
}
