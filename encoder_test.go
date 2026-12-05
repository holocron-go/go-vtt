package vtt_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	vtt "github.com/holocron-go/go-vtt"
)

// encode writes f with an encoder, the header then each cue.
func encode(f *vtt.File) ([]byte, error) {
	return encodeWithOptions(f, vtt.WriteOptions{})
}

// encodeWithOptions is encode with an encoder of opts.
func encodeWithOptions(f *vtt.File, opts vtt.WriteOptions) ([]byte, error) {
	var buf bytes.Buffer
	e := vtt.NewEncoderWithOptions(&buf, opts)
	header := *f
	header.Cues = nil
	if err := e.WriteHeader(&header); err != nil {
		return nil, err
	}
	for _, cue := range f.Cues {
		if err := e.WriteCue(cue); err != nil {
			return nil, err
		}
	}

	return buf.Bytes(), nil
}

func TestEncoder_AsMarshalText(t *testing.T) {
	for _, s := range append([]string{typicalFile(100), regionFile(50)}, fileSeeds...) {
		f, err := vtt.ParseString(s)
		if err != nil {
			continue
		}
		want, wantErr := f.MarshalText()
		got, err := encode(f)
		require.Equal(t, wantErr, err, "%q", s)
		if wantErr == nil {
			assert.Equal(t, string(want), string(got), "%q", s)
		}
	}

	for name, mutate := range invalidFileCases() {
		f := sampleFile()
		mutate(f)
		_, wantErr := f.MarshalText()
		_, err := encode(f)
		require.ErrorIs(t, err, vtt.ErrInvalid, name)
		assert.Equal(t, wantErr.Error(), err.Error(), name)
	}
}

func TestEncoder_WithOptions(t *testing.T) {
	for _, opts := range allWriteOptions() {
		want, err := sampleFile().MarshalTextWithOptions(opts)
		require.NoError(t, err)
		got, err := encodeWithOptions(sampleFile(), opts)
		require.NoError(t, err)
		assert.Equal(t, string(want), string(got), "%+v", opts)
	}
}

// writeCounter counts the writes to it.
type writeCounter struct {
	bytes.Buffer
	writes int
}

func (w *writeCounter) Write(b []byte) (int, error) {
	w.writes++
	return w.Buffer.Write(b)
}

func TestEncoder(t *testing.T) {
	var w writeCounter
	e := vtt.NewEncoder(&w)

	require.EqualError(t, e.WriteCue(vtt.NewCue(0, time.Second, "a")), "vtt: WriteCue before WriteHeader")
	assert.Equal(t, 0, w.writes)

	region := vtt.NewRegion()
	region.ID = "r"
	require.NoError(t, e.WriteHeader(&vtt.File{
		Description: "- title",
		Regions:     []*vtt.Region{region},
		// the cues of the header are not written.
		Cues: []*vtt.Cue{vtt.NewCue(0, time.Second, "not written")},
	}))
	assert.Equal(t, 1, w.writes)
	require.EqualError(t, e.WriteHeader(&vtt.File{}), "vtt: WriteHeader after the header is written")

	cue := vtt.NewCue(time.Second, 2*time.Second, "in a region")
	cue.Region = region
	require.NoError(t, e.WriteCue(cue))
	assert.Equal(t, 2, w.writes)

	// a cue that is not valid is not written, and the encoder goes on.
	err := e.WriteCue(vtt.NewCue(0, time.Second, "a\n\nb"))
	require.ErrorIs(t, err, vtt.ErrInvalid)
	assert.EqualError(t, err, "cue 1: vtt: invalid value: text has a blank line")
	other := vtt.NewRegion()
	other.ID = "r"
	other.Lines = 1
	notInHeader := vtt.NewCue(0, time.Second, "")
	notInHeader.Region = other
	err = e.WriteCue(notInHeader)
	require.ErrorIs(t, err, vtt.ErrInvalid)
	assert.EqualError(t, err,
		`cue 1: vtt: invalid value: region "r" is not of the settings of the last region of its id in the file`)
	other.ID = "s"
	err = e.WriteCue(notInHeader)
	assert.EqualError(t, err, `cue 1: vtt: invalid value: region "s" is not in the file`)
	assert.Equal(t, 2, w.writes)

	require.NoError(t, e.WriteCue(vtt.NewCue(2*time.Second, 3*time.Second, "last")))
	assert.Equal(t, 3, w.writes)

	assert.Equal(t, "WEBVTT - title\n\n"+
		"REGION\nid:r width:100% lines:3 regionanchor:0%,100% viewportanchor:0%,100%\n\n"+
		"00:00:01.000 --> 00:00:02.000 region:r\nin a region\n\n"+
		"00:00:02.000 --> 00:00:03.000\nlast\n", w.String())

	f, err := vtt.ParseString(w.String())
	require.NoError(t, err)
	require.Len(t, f.Cues, 2)
	assert.Same(t, f.Regions[0], f.Cues[0].Region)
}

func TestEncoder_NilHeader(t *testing.T) {
	var buf bytes.Buffer
	e := vtt.NewEncoder(&buf)
	require.NoError(t, e.WriteHeader(nil))
	require.NoError(t, e.WriteCue(vtt.NewCue(0, time.Second, "a")))
	assert.Equal(t, "WEBVTT\n\n00:00:00.000 --> 00:00:01.000\na\n", buf.String())
}

func TestEncoder_InvalidHeader(t *testing.T) {
	var buf bytes.Buffer
	e := vtt.NewEncoder(&buf)

	err := e.WriteHeader(&vtt.File{Description: "a\nb"})
	require.ErrorIs(t, err, vtt.ErrInvalid)
	assert.Empty(t, buf.String())
	require.EqualError(t, e.WriteCue(vtt.NewCue(0, time.Second, "a")), "vtt: WriteCue before WriteHeader")

	region := vtt.NewRegion()
	region.Lines = -1
	err = e.WriteHeader(&vtt.File{Regions: []*vtt.Region{region}})
	require.ErrorIs(t, err, vtt.ErrInvalid)
	assert.Contains(t, err.Error(), "region 0: ")
	assert.Empty(t, buf.String())

	require.NoError(t, e.WriteHeader(&vtt.File{}))
	assert.Equal(t, "WEBVTT\n", buf.String())
}

// failAfterWriter fails each write after the first n.
type failAfterWriter struct {
	n      int
	err    error
	writes int
}

func (w *failAfterWriter) Write(b []byte) (int, error) {
	w.writes++
	if w.writes > w.n {
		return 0, w.err
	}

	return len(b), nil
}

func TestEncoder_WriteError(t *testing.T) {
	writeErr := errors.New("write error")

	w := &failAfterWriter{n: 0, err: writeErr}
	e := vtt.NewEncoder(w)
	require.ErrorIs(t, e.WriteHeader(&vtt.File{}), writeErr)
	require.ErrorIs(t, e.WriteHeader(&vtt.File{}), writeErr)
	require.ErrorIs(t, e.WriteCue(vtt.NewCue(0, time.Second, "a")), writeErr)
	assert.Equal(t, 1, w.writes)

	w = &failAfterWriter{n: 1, err: writeErr}
	e = vtt.NewEncoder(w)
	require.NoError(t, e.WriteHeader(&vtt.File{}))
	require.ErrorIs(t, e.WriteCue(vtt.NewCue(0, time.Second, "a")), writeErr)
	// the error is kept, even for a value that is not valid.
	require.ErrorIs(t, e.WriteCue(vtt.NewCue(0, time.Second, "a\n\nb")), writeErr)
	assert.Equal(t, 2, w.writes)
}

// TestDecoder_Encoder checks a file decoded a cue at a time and encoded a cue
// at a time is the file.
func TestDecoder_Encoder(t *testing.T) {
	input := typicalFile(50)
	want, err := vtt.ParseString(input)
	require.NoError(t, err)
	wantText, err := want.MarshalText()
	require.NoError(t, err)

	d := vtt.NewDecoder(strings.NewReader(input))
	var buf bytes.Buffer
	e := vtt.NewEncoder(&buf)
	header, err := d.Header()
	require.NoError(t, err)
	require.NoError(t, e.WriteHeader(header))
	for cue, err := range d.Cues() {
		require.NoError(t, err)
		require.NoError(t, e.WriteCue(cue))
	}
	assert.Equal(t, string(wantText), buf.String())
}
