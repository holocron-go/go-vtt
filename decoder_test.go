package vtt_test

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	vtt "github.com/holocron-go/go-vtt"
)

// decodeAll reads the file of d as Parse does: the header with its cues.
func decodeAll(d *vtt.Decoder) (*vtt.File, error) {
	header, err := d.Header()
	if err != nil {
		return nil, err
	}
	f := *header
	for cue, err := range d.Cues() {
		if err != nil {
			return nil, err
		}
		f.Cues = append(f.Cues, cue)
	}

	return &f, nil
}

// readers are readers of s that read it in the ways readers do.
func readers(s string) map[string]io.Reader {
	return map[string]io.Reader{
		"whole":    strings.NewReader(s),
		"one byte": iotest.OneByteReader(strings.NewReader(s)),
		"half":     iotest.HalfReader(strings.NewReader(s)),
		"data err": iotest.DataErrReader(strings.NewReader(s)),
	}
}

// requireDecodesAsParse checks a decoder of s, of each of readers, has the file
// and the error of Parse.
func requireDecodesAsParse(t *testing.T, s string) {
	t.Helper()
	want, wantErr := vtt.ParseString(s)
	for name, r := range readers(s) {
		got, err := decodeAll(vtt.NewDecoder(r))
		require.Equal(t, wantErr, err, "%s: %q", name, s)
		require.Equal(t, want, got, "%s: %q", name, s)
	}
}

func TestDecoder_AsParse(t *testing.T) {
	inputs := append([]string{
		typicalFile(100),
		regionFile(50),
		"WEBVTT\r\n\r\n00:00.000 --> 00:01.000\r\na\r\n\r\n00:01.000 --> 00:02.000\r\rb",
		"WEBVTT\n\n00:00.000 --> 00:01.000\n\uFEFFa BOM past the start\n",
		"WEBVTT\n\n00:00.000 --> 00:01.000\nill-formed \xe3\x81 at the end\xf0\x9f",
		"WEBVTT\n\n00:00.000 --> 00:01.000\nill-formed \xe3\x81\r\xe3\x81\n",
		"WEBVTT\nheader\n00:00.000 --> 00:01.000\nnot a cue of the header\n",
		"WEBVTT\n\n00:00.000 --> 00:01.000\na\n\nSTYLE\nnot a style sheet past a cue\n",
		"WEBVTT\n\n00:00.000 --> 00:01.000\na\n00:01.000 --> 00:02.000\nb\n",
		"WEBVTT x\n\n\n\n",
		"\uFEFF",
		"WEBVTTx",
	}, fileSeeds...)
	for _, s := range inputs {
		requireDecodesAsParse(t, s)
	}
}

func TestDecoder_Header(t *testing.T) {
	d := vtt.NewDecoder(strings.NewReader("WEBVTT - title\n\nSTYLE\n::cue {}\n\nREGION\nid:r\n\n" +
		"00:00.000 --> 00:01.000 region:r\na\n\n00:01.000 --> 00:02.000\nb\n"))

	header, err := d.Header()
	require.NoError(t, err)
	assert.Equal(t, "- title", header.Description)
	assert.Equal(t, []string{"::cue {}"}, header.StyleSheets)
	require.Len(t, header.Regions, 1)
	assert.Nil(t, header.Cues)

	again, err := d.Header()
	require.NoError(t, err)
	assert.Same(t, header, again)

	first, err := d.Next()
	require.NoError(t, err)
	assert.Equal(t, "a", first.Text)
	assert.Same(t, header.Regions[0], first.Region)

	second, err := d.Next()
	require.NoError(t, err)
	assert.Equal(t, "b", second.Text)

	for range 2 {
		_, err = d.Next()
		assert.Equal(t, io.EOF, err)
	}
	assert.Nil(t, header.Cues)
}

func TestDecoder_NextBeforeHeader(t *testing.T) {
	d := vtt.NewDecoder(strings.NewReader("WEBVTT - title\n\n00:00.000 --> 00:01.000\na\n"))

	cue, err := d.Next()
	require.NoError(t, err)
	assert.Equal(t, "a", cue.Text)

	header, err := d.Header()
	require.NoError(t, err)
	assert.Equal(t, "- title", header.Description)
}

func TestDecoder_InvalidSignature(t *testing.T) {
	for _, s := range []string{"", "WEBVT", "WEBVTTx\n", "\n\nWEBVTT"} {
		d := vtt.NewDecoder(strings.NewReader(s))
		_, err := d.Header()
		require.ErrorIs(t, err, vtt.ErrInvalidSignature, "%q", s)
		_, err = d.Next()
		require.ErrorIs(t, err, vtt.ErrInvalidSignature, "%q", s)
	}
}

func TestDecoder_ReadError(t *testing.T) {
	readErr := errors.New("read error")

	d := vtt.NewDecoder(iotest.ErrReader(readErr))
	_, err := d.Header()
	require.ErrorIs(t, err, readErr)

	// the error is found before the first cue.
	d = vtt.NewDecoder(io.MultiReader(strings.NewReader("WEBVTT\n\nSTYLE\na"), iotest.ErrReader(readErr)))
	_, err = d.Header()
	require.ErrorIs(t, err, readErr)

	// the cues before the error are returned, and the cue it cuts short is not.
	d = vtt.NewDecoder(io.MultiReader(
		strings.NewReader("WEBVTT\n\n00:00.000 --> 00:01.000\na\n\n00:01.000 --> 00:02.000\nb"),
		iotest.ErrReader(readErr)))
	cue, err := d.Next()
	require.NoError(t, err)
	assert.Equal(t, "a", cue.Text)
	for range 2 {
		_, err = d.Next()
		require.ErrorIs(t, err, readErr)
	}

	// a cue whose blank line is read before the error is returned.
	d = vtt.NewDecoder(io.MultiReader(
		strings.NewReader("WEBVTT\n\n00:00.000 --> 00:01.000\na\n\n"), iotest.ErrReader(readErr)))
	cue, err = d.Next()
	require.NoError(t, err)
	assert.Equal(t, "a", cue.Text)
	_, err = d.Next()
	require.ErrorIs(t, err, readErr)

	// the error after a CR, read for an LF after it.
	d = vtt.NewDecoder(io.MultiReader(strings.NewReader("WEBVTT\r"), iotest.ErrReader(readErr)))
	_, err = d.Header()
	require.ErrorIs(t, err, readErr)
}

// emptyReader reads no bytes and no error.
type emptyReader struct{}

func (emptyReader) Read([]byte) (int, error) { return 0, nil }

func TestDecoder_NoProgress(t *testing.T) {
	_, err := vtt.NewDecoder(emptyReader{}).Header()
	require.ErrorIs(t, err, io.ErrNoProgress)
}

func TestDecoder_Cues(t *testing.T) {
	d := vtt.NewDecoder(strings.NewReader(typicalFile(10)))
	var n int
	for cue, err := range d.Cues() {
		require.NoError(t, err)
		require.NotNil(t, cue)
		n++
		if n == 3 {
			break
		}
	}
	assert.Equal(t, 3, n)

	// the iterator goes on from where the decoder is.
	for _, err := range d.Cues() {
		require.NoError(t, err)
		n++
	}
	assert.Equal(t, 10, n)

	readErr := errors.New("read error")
	d = vtt.NewDecoder(io.MultiReader(
		strings.NewReader("WEBVTT\n\n00:00.000 --> 00:01.000\na\n\nb"), iotest.ErrReader(readErr)))
	var errs []error
	for cue, err := range d.Cues() {
		if err != nil {
			assert.Nil(t, cue)
			errs = append(errs, err)
		}
	}
	assert.Equal(t, []error{readErr}, errs)
}

// countingReader counts the bytes read of r.
type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)

	return n, err
}

func TestDecoder_MaxBytes(t *testing.T) {
	input := typicalFile(20)
	n := int64(len(input))

	for name, r := range readers(input) {
		f, err := decodeAll(vtt.NewDecoderWithOptions(r, vtt.ParseOptions{MaxBytes: n}))
		require.NoError(t, err, name)
		assert.Len(t, f.Cues, 20, name)
	}

	for name, r := range readers(input) {
		counting := &countingReader{r: r}
		d := vtt.NewDecoderWithOptions(counting, vtt.ParseOptions{MaxBytes: n - 1})
		var cues int
		for _, err := range d.Cues() {
			if err != nil {
				require.ErrorIs(t, err, vtt.ErrTooLarge, name)
				break
			}
			cues++
		}
		assert.Less(t, cues, 20, name)
		assert.LessOrEqual(t, counting.n, n, name)
		_, err := d.Next()
		require.ErrorIs(t, err, vtt.ErrTooLarge, name)
	}

	// a line longer than the limit is not held whole.
	counting := &countingReader{r: strings.NewReader("WEBVTT " + strings.Repeat("x", 1<<20))}
	_, err := vtt.NewDecoderWithOptions(counting, vtt.ParseOptions{MaxBytes: 100}).Header()
	require.ErrorIs(t, err, vtt.ErrTooLarge)
	assert.LessOrEqual(t, counting.n, int64(101))
}

func TestDecoder_MaxCues(t *testing.T) {
	input := "WEBVTT\n\n" + strings.Repeat("00:00.000 --> 00:01.000\na\n\n", 3)

	f, err := decodeAll(vtt.NewDecoderWithOptions(strings.NewReader(input), vtt.ParseOptions{MaxCues: 3}))
	require.NoError(t, err)
	assert.Len(t, f.Cues, 3)

	d := vtt.NewDecoderWithOptions(strings.NewReader(input), vtt.ParseOptions{MaxCues: 2})
	for range 2 {
		_, err = d.Next()
		require.NoError(t, err)
	}
	for range 2 {
		_, err = d.Next()
		require.ErrorIs(t, err, vtt.ErrTooManyCues)
	}
}

func TestDecoder_MaxNestingDepth(t *testing.T) {
	d := vtt.NewDecoderWithOptions(strings.NewReader("WEBVTT\n\n00:00.000 --> 00:01.000\n<b>a\n\n00:01.000 --> 00:02.000\n<b><i>b\n"),
		vtt.ParseOptions{MaxNestingDepth: 1})
	_, err := d.Header()
	require.NoError(t, err)
	cue, err := d.Next()
	require.NoError(t, err)
	assert.Equal(t, "<b>a", cue.Text)
	_, err = d.Next()
	require.ErrorIs(t, err, vtt.ErrTooDeep)
}

// TestDecoder_Live checks a cue is returned once its blank line is written,
// before the rest of the file is.
func TestDecoder_Live(t *testing.T) {
	r, w := io.Pipe()
	proceed := make(chan struct{})
	go func() {
		_, _ = io.WriteString(w, "WEBVTT\n\n00:00.000 --> 00:01.000\nfirst\n\n")
		<-proceed
		_, _ = io.WriteString(w, "00:01.000 --> 00:02.000\nsecond")
		_ = w.Close()
	}()

	d := vtt.NewDecoder(r)
	type result struct {
		cue *vtt.Cue
		err error
	}
	next := make(chan result, 1)
	go func() {
		cue, err := d.Next()
		next <- result{cue, err}
	}()
	select {
	case got := <-next:
		require.NoError(t, got.err)
		assert.Equal(t, "first", got.cue.Text)
	case <-time.After(5 * time.Second):
		close(proceed)
		t.Fatal("the cue is not returned before the rest of the file is written")
	}

	close(proceed)
	cue, err := d.Next()
	require.NoError(t, err)
	assert.Equal(t, "second", cue.Text)
	_, err = d.Next()
	assert.Equal(t, io.EOF, err)
}
