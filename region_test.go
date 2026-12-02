package vtt_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	vtt "github.com/holocron-go/go-vtt"
)

// manyRegions is a WebVTT file of regions REGION blocks, the identifiers of
// which are distinct except the first two, both "zz", then of cues cues of a
// region:zz setting each: the region of the cues is the second one, the
// furthest from the end.
func manyRegions(regions, cues int) string {
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	for i := range regions {
		id := "r" + strconv.Itoa(i)
		if i < 2 {
			id = "zz"
		}
		b.WriteString("REGION\nid:" + id + " lines:" + strconv.Itoa(i) + "\n\n")
	}
	for range cues {
		b.WriteString("00:00.000 --> 00:01.000 region:zz\nx\n\n")
	}

	return b.String()
}

// manyRegionSettings is a WebVTT file of regions REGION blocks then one cue
// of settings region:zz settings.
func manyRegionSettings(regions, settings int) string {
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	for i := range regions {
		b.WriteString("REGION\nid:r" + strconv.Itoa(i) + "\n\n")
	}
	b.WriteString("00:00.000 --> 00:01.000")
	b.WriteString(strings.Repeat(" region:zz", settings))
	b.WriteString("\nx\n")

	return b.String()
}

func TestParseManyRegions(t *testing.T) {
	const n = 20000
	f := mustParse(t, manyRegions(n, n))
	require.Len(t, f.Regions, n)
	require.Len(t, f.Cues, n)
	for _, cue := range f.Cues {
		require.Same(t, f.Regions[1], cue.Region, "the last region of the id")
	}

	b, err := f.MarshalText()
	require.NoError(t, err)
	parsed := mustParse(t, string(b))
	assert.Len(t, parsed.Regions, n)
	assert.Same(t, parsed.Regions[1], parsed.Cues[n-1].Region)
}

func TestParseManyRegionSettings(t *testing.T) {
	f := mustParse(t, manyRegionSettings(20000, 50000))
	require.Len(t, f.Cues, 1)
	assert.Nil(t, f.Cues[0].Region, "no region of id zz")
}

func BenchmarkParseManyRegions(b *testing.B) {
	input := []byte(manyRegions(20000, 20000))
	b.SetBytes(int64(len(input)))
	for b.Loop() {
		if _, err := vtt.ParseBytes(input); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseManyRegionSettings(b *testing.B) {
	input := []byte(manyRegionSettings(20000, 50000))
	b.SetBytes(int64(len(input)))
	for b.Loop() {
		if _, err := vtt.ParseBytes(input); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWriteManyRegions(b *testing.B) {
	f, err := vtt.ParseString(manyRegions(20000, 20000))
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := f.MarshalText(); err != nil {
			b.Fatal(err)
		}
	}
}
