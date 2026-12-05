package vtt

import (
	"bytes"
	"io"
	"iter"
)

/*
Decoder reads a WebVTT file from a reader as it goes: the header, of the
description, the style sheets and the regions, then a cue at a time. It holds
the header and the block it reads, but not the cues it has returned, so that a
large file, or one that is still being written, as a WebVTT segment of a live
stream, is read with no more memory than its header and its largest block, and
before its end.

The header and the cues are those of Parse, which a Decoder parses as it does.
Unlike Parse, an error is found only once the decoder reads that far: the cues
before it have been returned already. A cue is returned once the blank line
after it, or the end of the file, is read, as the lines up to it could be a
part of the cue; a line that ends in a CR, once the byte after the CR is, as it
could be a CRLF.
*/
type Decoder struct {
	p          parser
	readHeader bool
	err        error
}

// NewDecoder is a decoder of the WebVTT file of r. See Decoder.
//
// A Decoder has no limit on the size of a file or on its cues. For input that
// is not trusted, use NewDecoderWithOptions with limits.
func NewDecoder(r io.Reader) *Decoder {
	return NewDecoderWithOptions(r, ParseOptions{})
}

/*
NewDecoderWithOptions is NewDecoder with the limits of opts, as
ParseWithOptions has them. The decoder fails once it finds the file past a
limit: with ErrTooLarge once it reads past opts.MaxBytes, reading no more than
opts.MaxBytes+1 bytes of r; with ErrTooManyCues for the cue past opts.MaxCues;
and with ErrTooDeep for a cue that nests deeper than opts.MaxNestingDepth.

As the decoder holds no more than a block, opts.MaxBytes also limits the size
of a line, which would otherwise be held whole however long it is.
*/
func NewDecoderWithOptions(r io.Reader, opts ParseOptions) *Decoder {
	if opts.MaxBytes > 0 {
		r = &limitReader{r: r, remaining: opts.MaxBytes}
	}

	return &Decoder{p: parser{lines: &readerLines{r: r}, opts: opts}}
}

// Header is the header of the file: the description, the style sheets and the
// regions, which come before the first cue. The Cues of the file are nil; Next
// and Cues read them.
//
// Header reads up to the first cue. It fails with ErrInvalidSignature for a
// file that does not start with the WebVTT file signature, and with the error
// of the reader. It is the same File, or the same error, each time.
func (d *Decoder) Header() (*File, error) {
	if !d.readHeader {
		d.readHeader = true
		d.err = d.p.parseHeader()
	}
	if d.err != nil {
		return nil, d.err
	}

	return &d.p.file, nil
}

// Next is the next cue of the file, reading the header first if Header has not.
// It is io.EOF past the last cue. After an error, Next is that error each time.
//
// The region of a cue is one of the Regions of Header.
func (d *Decoder) Next() (*Cue, error) {
	if _, err := d.Header(); err != nil {
		return nil, err
	}

	return d.p.nextCue()
}

// Cues is an iterator over the cues of Next. It stops past the last cue, or
// after the error of Next, which it yields with a nil cue; io.EOF is not
// yielded.
func (d *Decoder) Cues() iter.Seq2[*Cue, error] {
	return func(yield func(*Cue, error) bool) {
		for {
			cue, err := d.Next()
			if err == io.EOF {
				return
			}
			if !yield(cue, err) || err != nil {
				return
			}
		}
	}
}

// readerLines are the lines of a reader, decoded as decode does: split on LF,
// CR and CRLF, each line decoded by the UTF-8 decoder, with its NULLs
// replaced, and the byte order mark removed from the first one.
//
// Decoding the lines one by one is decoding the whole: CR and LF are ASCII,
// which end an ill-formed UTF-8 sequence before them as the end of the input
// does.
type readerLines struct {
	r io.Reader
	// buf[start:end] are the bytes read but not yet a part of a line.
	buf        []byte
	start, end int
	line       []byte
	started    bool
	// err is the error of r, io.EOF at its end, which comes after the bytes
	// read with it.
	err error
}

const readerLinesBufferSize = 4096

func (l *readerLines) next() (string, error) {
	l.line = l.line[:0]
	for {
		if l.start == l.end && !l.fill() {
			if l.err == io.EOF && len(l.line) > 0 {
				return l.decode(), nil
			}
			// a line cut short by an error is dropped with the error.
			return "", l.err
		}

		window := l.buf[l.start:l.end]
		i := bytes.IndexAny(window, "\r\n")
		if i < 0 {
			l.line = append(l.line, window...)
			l.start = l.end
			continue
		}
		l.line = append(l.line, window[:i]...)
		l.start += i + 1
		if window[i] == '\r' && (l.start < l.end || l.fill()) && l.buf[l.start] == '\n' {
			l.start++
		}

		return l.decode(), nil
	}
}

// maxEmptyReads is the number of reads of no bytes and no error in a row after
// which a reader is taken as not making progress, as bufio does.
const maxEmptyReads = 100

// fill reads the next bytes into buf, all of whose bytes are consumed, and
// reports whether there are any.
func (l *readerLines) fill() bool {
	if l.err != nil {
		return false
	}
	if l.buf == nil {
		l.buf = make([]byte, readerLinesBufferSize)
	}
	for range maxEmptyReads {
		n, err := l.r.Read(l.buf)
		l.start, l.end = 0, n
		if err != nil {
			l.err = err
		}
		if n > 0 {
			return true
		}
		if err != nil {
			return false
		}
	}
	l.err = io.ErrNoProgress

	return false
}

func (l *readerLines) decode() string {
	line := l.line
	if !l.started {
		l.started = true
		line = bytes.TrimPrefix(line, []byte("\uFEFF"))
	}

	return decodeText(string(line))
}

// limitReader reads no more than remaining bytes of r, and then fails with
// ErrTooLarge if r has a byte more.
type limitReader struct {
	r         io.Reader
	remaining int64
}

func (l *limitReader) Read(b []byte) (int, error) {
	if l.remaining <= 0 {
		var one [1]byte
		n, err := l.r.Read(one[:])
		if n > 0 {
			return 0, ErrTooLarge
		}
		return 0, err
	}
	if int64(len(b)) > l.remaining {
		b = b[:l.remaining]
	}
	n, err := l.r.Read(b)
	l.remaining -= int64(n)

	return n, err
}
