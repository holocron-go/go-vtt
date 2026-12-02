package vtt_test

import (
	"errors"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	vtt "github.com/holocron-go/go-vtt"
)

func cueFile(texts ...string) string {
	var sb strings.Builder
	sb.WriteString("WEBVTT\n")
	for _, text := range texts {
		sb.WriteString("\n00:01.000 --> 00:02.000\n")
		sb.WriteString(text)
		sb.WriteString("\n")
	}

	return sb.String()
}

func TestParseWithOptions_Zero(t *testing.T) {
	input := cueFile(strings.Repeat("<b>", 100), "a", "b")
	f, err := vtt.ParseWithOptions(strings.NewReader(input), vtt.ParseOptions{})
	require.NoError(t, err)
	assert.Len(t, f.Cues, 3)

	f, err = vtt.ParseWithOptions(strings.NewReader(input), vtt.ParseOptions{MaxBytes: -1, MaxCues: -1, MaxNestingDepth: -1})
	require.NoError(t, err)
	assert.Len(t, f.Cues, 3)
}

func TestParseWithOptions_MaxBytes(t *testing.T) {
	input := cueFile("hi")
	n := int64(len(input))

	f, err := vtt.ParseWithOptions(strings.NewReader(input), vtt.ParseOptions{MaxBytes: n})
	require.NoError(t, err)
	assert.Len(t, f.Cues, 1)

	_, err = vtt.ParseWithOptions(strings.NewReader(input), vtt.ParseOptions{MaxBytes: n - 1})
	assert.ErrorIs(t, err, vtt.ErrTooLarge)

	_, err = vtt.ParseBytesWithOptions([]byte(input), vtt.ParseOptions{MaxBytes: n - 1})
	assert.ErrorIs(t, err, vtt.ErrTooLarge)

	// no more than MaxBytes+1 bytes are read
	r := strings.NewReader(input + strings.Repeat("x", 1000))
	_, err = vtt.ParseWithOptions(r, vtt.ParseOptions{MaxBytes: n})
	assert.ErrorIs(t, err, vtt.ErrTooLarge)
	assert.Equal(t, 1000-1, r.Len())

	readErr := errors.New("read")
	_, err = vtt.ParseWithOptions(iotest.ErrReader(readErr), vtt.ParseOptions{MaxBytes: n})
	assert.ErrorIs(t, err, readErr)
}

func TestParseWithOptions_MaxCues(t *testing.T) {
	input := cueFile("a", "b", "c")

	f, err := vtt.ParseBytesWithOptions([]byte(input), vtt.ParseOptions{MaxCues: 3})
	require.NoError(t, err)
	assert.Len(t, f.Cues, 3)

	_, err = vtt.ParseBytesWithOptions([]byte(input), vtt.ParseOptions{MaxCues: 2})
	assert.ErrorIs(t, err, vtt.ErrTooManyCues)

	// blocks that are not cues do not count
	f, err = vtt.ParseBytesWithOptions([]byte("WEBVTT\n\nSTYLE\n::cue {}\n\nNOTE x\n\n00:01.000 --> 00:02.000\na\n"), vtt.ParseOptions{MaxCues: 1})
	require.NoError(t, err)
	assert.Len(t, f.Cues, 1)
}

func TestParseWithOptions_MaxNestingDepth(t *testing.T) {
	for _, tc := range []struct {
		text  string
		depth int
	}{
		{"plain", 0},
		{"<b>a</b>", 1},
		{"<b><i>a</i></b><u>b</u>", 2},
		{"<b><i><u>a", 3},
		{"<b></b><b></b><b></b>", 1},
		{"<x><y><z>a", 0},
		{"</b></i><b>a", 1},
		{"<rt>a<b>b", 1},
		{"<ruby>a<rt>b</rt></ruby>", 2},
		{"<ruby><rt>a</ruby><b>", 2},
		{"<b><ruby><rt>a</ruby></b>", 3},
		{"<b><i>a</b></i>", 2},
		{"<lang en><lang fr>a</lang></lang><c>", 2},
	} {
		t.Run(tc.text, func(t *testing.T) {
			assert.Equal(t, tc.depth, depth(vtt.ParseCueText(tc.text)))

			input := []byte(cueFile("ok", tc.text))
			if tc.depth > 0 {
				f, err := vtt.ParseBytesWithOptions(input, vtt.ParseOptions{MaxNestingDepth: tc.depth})
				require.NoError(t, err)
				assert.Len(t, f.Cues, 2)
			}
			if tc.depth > 1 {
				_, err := vtt.ParseBytesWithOptions(input, vtt.ParseOptions{MaxNestingDepth: tc.depth - 1})
				assert.ErrorIs(t, err, vtt.ErrTooDeep)
			}
		})
	}

	deep := strings.Repeat("<b>", 100000)
	_, err := vtt.ParseString(cueFile(deep))
	require.NoError(t, err)
	_, err = vtt.ParseBytesWithOptions([]byte(cueFile(deep)), vtt.ParseOptions{MaxNestingDepth: 1024})
	assert.ErrorIs(t, err, vtt.ErrTooDeep)
}

// depth is how deep the nodes under n nest.
func depth(n *vtt.Node) int {
	d := 0
	for _, child := range n.Children {
		if child.Type == vtt.TextNode || child.Type == vtt.TimestampNode {
			continue
		}
		d = max(d, 1+depth(child))
	}

	return d
}
