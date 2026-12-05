package vtt

import (
	"fmt"
	"time"
)

/*
Diagnostic is a note of the parser on a part of a file that it passes over, as
WebVTT parsers do, or that a valid WebVTT file does not have. The parser
reports them to ParseOptions.Warn, and fails with the first one with
ParseOptions.Strict. They are:

  - text after the signature line, before the first blank line,
  - a block that is not a cue, a style sheet, a region or a comment, as a
    block of cue timings that are not valid, or a STYLE or a REGION block
    after the first cue,
  - a region of no identifier, or of the identifier of a region before it,
  - a cue setting or a region setting that is not name:value, of a name that
    is not of WebVTT, or of a value that is not valid,
  - a cue setting of a region that is not in the file, and a cue region
    dropped by a vertical, a line or a size setting,
  - a cue that does not end after it starts, or that starts before the cue
    before it.

A Diagnostic is an error, that of the parse with ParseOptions.Strict, which
wraps ErrInvalid.
*/
type Diagnostic struct {
	// Line is the number of the line of the file, from 1, as the parser
	// splits the file into lines on LF, CR and CRLF.
	Line int

	// Message tells what is passed over or not valid.
	Message string
}

func (d Diagnostic) Error() string {
	return fmt.Sprintf("vtt: line %d: %s", d.Line, d.Message)
}

// Unwrap is ErrInvalid.
func (d Diagnostic) Unwrap() error { return ErrInvalid }

// diagnoseFunc reports a diagnostic of the line of a file. A nil diagnoseFunc
// reports nothing, and is of a parser that wants no diagnostic, so that it does
// not look for them.
type diagnoseFunc func(line int, format string, args ...any)

func (f diagnoseFunc) report(line int, format string, args ...any) {
	if f != nil {
		f(line, format, args...)
	}
}

// diagnosing reports whether p wants diagnostics.
func (p *parser) diagnosing() bool {
	return p.opts.Warn != nil || p.opts.Strict
}

// diagnoser is p.diagnose, nil if p wants no diagnostic. It is made where it is
// used rather than held by p, so that p does not refer to itself and escape to
// the heap.
func (p *parser) diagnoser() diagnoseFunc {
	if !p.diagnosing() {
		return nil
	}

	return p.diagnose
}

// diagnose reports a diagnostic to opts.Warn, and with opts.Strict fails the
// parse with the first one. It reports nothing once the parse has failed.
func (p *parser) diagnose(line int, format string, args ...any) {
	if p.err != nil {
		return
	}
	d := Diagnostic{Line: line, Message: fmt.Sprintf(format, args...)}
	if p.opts.Warn != nil {
		p.opts.Warn(d)
	}
	if p.opts.Strict {
		p.err = d
	}
}

// diagnoseCueTimes reports a cue of the line, collected after a cue of the
// start time previous if seenCue, that does not end after it starts or that
// starts before the cue before it.
func diagnoseCueTimes(diag diagnoseFunc, line int, cue *Cue, previous time.Duration, seenCue bool) {
	if cue.End <= cue.Start {
		diag.report(line, "the cue ends at %s, not after it starts at %s",
			FormatTimestamp(cue.End), FormatTimestamp(cue.Start))
	}
	if seenCue && cue.Start < previous {
		diag.report(line, "the cue starts at %s, before the cue before it at %s",
			FormatTimestamp(cue.Start), FormatTimestamp(previous))
	}
}
