package vtt

import (
	"bytes"
	"errors"
	"io"
)

var (
	errNoHeader      = errors.New("vtt: WriteCue before WriteHeader")
	errHeaderWritten = errors.New("vtt: WriteHeader after the header is written")
)

/*
Encoder writes a WebVTT file to a writer as it goes: the header with
WriteHeader, then a cue at a time with WriteCue, so that a file is written with
no more memory than a cue and before its last cue is known, as a WebVTT segment
of a live stream.

What it writes is what File.WriteTo writes of the same file. Each call checks
its value as File.Validate does, and writes nothing for a value that is not
valid, for which the error wraps ErrInvalid; the encoder can be used on after
it. Unlike WriteTo, nothing keeps the file whole: the header and the cues
before a value that is not valid, or before an error of the writer, are written
already. After an error of the writer, every call is that error.

An Encoder does not buffer: each call is one Write to the writer, which can be
a bufio.Writer for fewer.
*/
type Encoder struct {
	w             io.Writer
	buf           bytes.Buffer
	headerWritten bool
	regions       map[string]*Region
	cues          int
	err           error
	opts          WriteOptions
}

// NewEncoder is an encoder that writes to w. See Encoder.
func NewEncoder(w io.Writer) *Encoder {
	return &Encoder{w: w}
}

// NewEncoderWithOptions is an encoder that writes to w as opts tell, which is
// what File.WriteToWithOptions writes with opts. See Encoder and WriteOptions.
func NewEncoderWithOptions(w io.Writer, opts WriteOptions) *Encoder {
	return &Encoder{w: w, opts: opts}
}

/*
WriteHeader writes the header of f: the signature line with the description,
the style sheets and the regions. The cues of f are not written; WriteCue
writes them. A nil f is a file of none of these, of the signature line alone.

WriteHeader is called once, before WriteCue. Nothing is written when the header
is not valid by File.Validate.
*/
func (e *Encoder) WriteHeader(f *File) error {
	if e.err != nil {
		return e.err
	}
	if e.headerWritten {
		return errHeaderWritten
	}
	if f == nil {
		f = &File{}
	}
	if err := f.validateHeader(); err != nil {
		return err
	}

	e.buf.Reset()
	e.opts.writeHeader(&e.buf, f)
	e.headerWritten = true
	e.regions = lastRegions(f.Regions)

	return e.flush()
}

/*
WriteCue writes c after the header and the cues written before it. Nothing is
written when c is not valid by File.Validate as a cue of the file: by
Cue.Validate, and of no region or of a region of the identifier and the
settings of the last region of its identifier among the regions of
WriteHeader. The error tells the index of c among the cues
written, as "cue 2: ...".
*/
func (e *Encoder) WriteCue(c *Cue) error {
	if e.err != nil {
		return e.err
	}
	if !e.headerWritten {
		return errNoHeader
	}
	if err := validateCueIn(e.cues, c, e.regions); err != nil {
		return err
	}

	e.buf.Reset()
	e.opts.writeCue(&e.buf, c)
	e.cues++

	return e.flush()
}

// flush writes buf to w.
func (e *Encoder) flush() error {
	if _, err := e.w.Write(e.buf.Bytes()); err != nil {
		e.err = err
		return err
	}

	return nil
}
