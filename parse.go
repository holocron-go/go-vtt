package vtt

import (
	"io"
	"strings"
	"time"
)

// Parse reads a WebVTT file from r. It fails with ErrInvalidSignature for a
// file that does not start with the WebVTT file signature, and with the error
// of r; whatever else the file has, it is parsed as WebVTT parsers do: what is
// not understood is passed over.
//
// Parse reads all of r into memory with no limit on its size or on its cues.
// For input that is not trusted, use ParseWithOptions with limits. To read a
// file a cue at a time, use Decoder.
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
	p := parser{lines: &stringLines{s: decode(s)}, opts: opts}
	if err := p.parseHeader(); err != nil {
		return nil, err
	}
	for {
		cue, err := p.nextCue()
		if err == io.EOF {
			return &p.file, nil
		}
		if err != nil {
			return nil, err
		}
		p.file.Cues = append(p.file.Cues, cue)
	}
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

// lineReader is the input of the WebVTT parser algorithm as lines, decoded,
// each without its line feed. The last line is one that does not end in a line
// feed, when it is not empty.
type lineReader interface {
	// next is the next line, or io.EOF past the last line, or the error of the
	// input.
	next() (string, error)
}

// stringLines are the lines of a decoded string, with no copy of it.
type stringLines struct {
	s   string
	pos int
}

func (l *stringLines) next() (string, error) {
	if l.pos >= len(l.s) {
		return "", io.EOF
	}
	rest := l.s[l.pos:]
	if i := strings.IndexByte(rest, '\n'); i >= 0 {
		l.pos += i + 1
		return rest[:i], nil
	}
	l.pos = len(l.s)

	return rest, nil
}

/*
parser is the state of the WebVTT parser algorithm, run on lines rather than on
a position in a string so that it runs on a stream as well. The algorithm is
split in two: parseHeader, up to the first cue, of which the style sheets and
the regions are, and nextCue, a cue at a time, as only cues follow the first
one.
*/
type parser struct {
	lines lineReader
	// unread is a line given back by unreadLine, which readLine reads again.
	unread    string
	hasUnread bool
	// line is the number of the line last read, from 1.
	line    int
	seenCue bool
	// lastStart is the start time of the last cue, if seenCue.
	lastStart time.Duration
	// file is the header of the file: all but its cues.
	file File
	// regions maps the identifier of each region of file to the last region
	// of the identifier, for cue settings to look a region up in.
	regions map[string]*Region
	// pending is the first cue, collected by parseHeader for nextCue.
	pending *Cue
	cues    int
	opts    ParseOptions
	err     error
}

// signature is the WebVTT file signature.
const signature = "WEBVTT"

// readLine is the next line, false past the last line or on an error of the
// input, which is then p.err.
func (p *parser) readLine() (string, bool) {
	if p.hasUnread {
		p.hasUnread = false
		p.line++
		return p.unread, true
	}
	line, err := p.lines.next()
	if err != nil {
		if err != io.EOF && p.err == nil {
			p.err = err
		}
		return "", false
	}
	p.line++

	return line, true
}

// unreadLine gives line, the line last read, back to be read again by
// readLine.
func (p *parser) unreadLine(line string) {
	p.unread, p.hasUnread = line, true
	p.line--
}

// parseHeader runs the parser algorithm up to the first cue, which it leaves
// to nextCue.
//
// refs: https://w3c.github.io/webvtt/#webvtt-parser-algorithm
func (p *parser) parseHeader() error {
	line, ok := p.readLine()
	if !ok {
		if p.err != nil {
			return p.err
		}
		return ErrInvalidSignature
	}
	rest, found := strings.CutPrefix(line, signature)
	if !found || (rest != "" && rest[0] != ' ' && rest[0] != '\t') {
		return ErrInvalidSignature
	}
	if rest != "" {
		p.file.Description = rest[1:]
	}

	line, ok = p.readLine()
	if !ok {
		return p.err
	}
	if line != "" {
		p.unreadLine(line)
		p.collectBlock(true)
	}

	for p.pending == nil && p.err == nil && p.skipBlankLines() {
		p.pending = p.collectBlock(false)
	}

	return p.err
}

// nextCue is the next cue of the file, or io.EOF past the last one.
func (p *parser) nextCue() (*Cue, error) {
	cue := p.pending
	p.pending = nil
	for cue == nil && p.err == nil {
		if !p.skipBlankLines() {
			if p.err == nil {
				return nil, io.EOF
			}
			break
		}
		cue = p.collectBlock(false)
	}
	if p.err != nil {
		// a cue cut short by an error of the input is not a cue of the file.
		return nil, p.err
	}

	if p.opts.MaxCues > 0 && p.cues >= p.opts.MaxCues {
		p.err = ErrTooManyCues
		return nil, p.err
	}
	if p.opts.MaxNestingDepth > 0 && cueTextDepthExceeds(cue.Text, p.opts.MaxNestingDepth) {
		p.err = ErrTooDeep
		return nil, p.err
	}
	p.cues++

	return cue, nil
}

// skipBlankLines skips blank lines, and reports whether a line follows.
func (p *parser) skipBlankLines() bool {
	for {
		line, ok := p.readLine()
		if !ok {
			return false
		}
		if line != "" {
			p.unreadLine(line)
			return true
		}
	}
}

// block is the state of collectBlock: the block collected so far.
type block struct {
	inHeader  bool
	lineCount int
	// startLine is the number of the first line of the block.
	startLine  int
	buffer     strings.Builder
	seenArrow  bool
	cue        *Cue
	stylesheet bool
	region     *Region
}

// collectBlock collects a WebVTT block, and adds the style sheet or the region
// it is to the file, or is the cue it is.
//
// refs: https://w3c.github.io/webvtt/#collect-a-webvtt-block
func (p *parser) collectBlock(inHeader bool) *Cue {
	b := block{inHeader: inHeader}
	for {
		line, ok := p.readLine()
		if !ok || !p.collectBlockLine(&b, line) {
			break
		}
	}

	return p.finishBlock(&b)
}

// collectBlockLine collects line into b, and reports whether the block goes
// on past it. A line that starts the next block is given back to be read
// again.
func (p *parser) collectBlockLine(b *block, line string) bool {
	b.lineCount++
	if b.lineCount == 1 {
		b.startLine = p.line
	}

	switch {
	case strings.Contains(line, "-->"):
		if b.inHeader || (b.lineCount != 1 && (b.lineCount != 2 || b.seenArrow)) {
			// the line starts the next block.
			p.unreadLine(line)
			return false
		}

		b.seenArrow = true
		b.cue = NewCue(0, 0, "")
		b.cue.ID = b.buffer.String()
		diag := p.diagnoser()
		if collectTimingsAndSettings(line, p.regions, b.cue, diag, p.line) {
			if diag != nil {
				diagnoseCueTimes(diag, p.line, b.cue, p.lastStart, p.seenCue)
			}
			b.buffer.Reset()
			p.seenCue = true
			p.lastStart = b.cue.Start
		} else {
			b.cue = nil
			diag.report(p.line, "the cue timings are not valid, so the block is ignored")
		}
	case line == "":
		return false
	default:
		if !b.inHeader && b.lineCount == 2 && !p.seenCue {
			if isBlockHeader(b.buffer.String(), "STYLE") {
				b.stylesheet = true
				b.buffer.Reset()
			} else if isBlockHeader(b.buffer.String(), "REGION") {
				b.region = NewRegion()
				b.buffer.Reset()
			}
		}
		if b.buffer.Len() > 0 {
			b.buffer.WriteByte('\n')
		}
		b.buffer.WriteString(line)
	}

	return true
}

// finishBlock adds the style sheet or the region of b to the file, or is the
// cue of b.
func (p *parser) finishBlock(b *block) *Cue {
	switch {
	case b.cue != nil:
		b.cue.Text = b.buffer.String()
		return b.cue
	case b.stylesheet:
		p.file.StyleSheets = append(p.file.StyleSheets, b.buffer.String())
	case b.region != nil:
		collectRegionSettings(b.buffer.String(), b.region, p.diagnoser(), b.startLine+1)
		p.addRegion(b.region, b.startLine)
	case p.diagnosing():
		p.diagnoseIgnoredBlock(b)
	}

	return nil
}

// addRegion adds region, of the block of startLine, to the file.
func (p *parser) addRegion(region *Region, startLine int) {
	if p.diagnosing() {
		if region.ID == "" {
			p.diagnose(startLine, "the region has no id, so no cue can refer to it")
		} else if _, ok := p.regions[region.ID]; ok {
			p.diagnose(startLine, "the region id %q is of a region before it too; cues refer to this one", region.ID)
		}
	}

	p.file.Regions = append(p.file.Regions, region)
	if p.regions == nil {
		p.regions = make(map[string]*Region)
	}
	p.regions[region.ID] = region
}

// diagnoseIgnoredBlock reports b, a block that is not a cue, a style sheet or
// a region, unless it is a comment or a block of cue timings not valid, which
// collectBlockLine reports.
func (p *parser) diagnoseIgnoredBlock(b *block) {
	if b.seenArrow || b.buffer.Len() == 0 {
		return
	}
	first, _, _ := strings.Cut(b.buffer.String(), "\n")
	switch {
	case b.inHeader:
		p.diagnose(b.startLine, "the text after the signature line, up to a blank line, is ignored")
	case isComment(first):
		return
	case p.seenCue && isBlockHeader(first, "STYLE"):
		p.diagnose(b.startLine, "a STYLE block after a cue is ignored")
	case p.seenCue && isBlockHeader(first, "REGION"):
		p.diagnose(b.startLine, "a REGION block after a cue is ignored")
	default:
		p.diagnose(b.startLine, "the block is not a cue, a style sheet, a region or a comment, so it is ignored")
	}
}

// isComment reports whether line, the first line of a block, is of a NOTE
// block: "NOTE", then a space, a tab or nothing.
func isComment(line string) bool {
	rest, ok := strings.CutPrefix(line, "NOTE")
	return ok && (rest == "" || rest[0] == ' ' || rest[0] == '\t')
}

// isBlockHeader reports whether buffer starts with name, the rest of it ASCII
// whitespace.
func isBlockHeader(buffer, name string) bool {
	rest, ok := strings.CutPrefix(buffer, name)
	return ok && strings.TrimLeft(rest, asciiWhitespace) == ""
}

// asciiWhitespace are the ASCII whitespace of the Infra Standard.
const asciiWhitespace = "\t\n\f\r "

// char is a byte, of a string looked at a byte at a time, or a rune, of the
// functions of the strings package. The character classes are of ASCII only,
// so they are the same of both, and a rune is not truncated to a byte.
type char interface{ ~byte | ~rune }

func isASCIIWhitespace[C char](c C) bool {
	return c == '\t' || c == '\n' || c == '\f' || c == '\r' || c == ' '
}

func isASCIIDigit[C char](c C) bool { return '0' <= c && c <= '9' }

func isASCIIAlphanumeric[C char](c C) bool {
	return isASCIIDigit(c) || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// splitOnASCIIWhitespace splits s on ASCII whitespace, leaving out empty
// tokens.
func splitOnASCIIWhitespace(s string) []string {
	return strings.FieldsFunc(s, isASCIIWhitespace[rune])
}
