package vtt_test

import (
	"bytes"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	vtt "github.com/holocron-go/go-vtt"
)

func TestFile_Validate(t *testing.T) {
	require.NoError(t, sampleFile().Validate())
	require.NoError(t, (&vtt.File{}).Validate())

	// Validate finds what MarshalText does not write, and writes nothing.
	for name, mutate := range invalidFileCases() {
		f := sampleFile()
		mutate(f)
		err := f.Validate()
		require.ErrorIs(t, err, vtt.ErrInvalid, name)

		_, marshalErr := f.MarshalText()
		assert.Equal(t, err, marshalErr, name)
	}
}

func TestFile_Validate_Index(t *testing.T) {
	f := sampleFile()
	f.Regions[1].Lines = -1
	assert.EqualError(t, f.Validate(), "region 1: vtt: invalid value: lines -1 is negative")

	f = sampleFile()
	f.Cues[2].Align = "middle"
	assert.EqualError(t, f.Validate(), `cue 2: vtt: invalid value: align "middle"`)

	f = sampleFile()
	f.Cues[0].Region = vtt.NewRegion()
	f.Cues[0].Region.ID = "r1"
	assert.EqualError(t, f.Validate(),
		`cue 0: vtt: invalid value: region "r1" is not of the settings of the last region of its id in the file`)

	f = sampleFile()
	f.Cues[0].Region = vtt.NewRegion()
	f.Cues[0].Region.ID = "r2"
	assert.EqualError(t, f.Validate(), `cue 0: vtt: invalid value: region "r2" is not in the file`)
}

func TestFile_Validate_RegionByID(t *testing.T) {
	// a copy of the region of the file is resolved by its identifier.
	f := sampleFile()
	copied := *f.Regions[0]
	f.Cues[0].Region = &copied
	require.NoError(t, f.Validate())

	b, err := f.MarshalText()
	require.NoError(t, err)
	want, err := sampleFile().MarshalText()
	require.NoError(t, err)
	assert.Equal(t, string(want), string(b))

	parsed, err := vtt.Parse(bytes.NewReader(b))
	require.NoError(t, err)
	assert.Same(t, parsed.Regions[0], parsed.Cues[0].Region)

	// a copy of other settings is not.
	copied.Lines = 5
	require.ErrorIs(t, f.Validate(), vtt.ErrInvalid)

	// a copy of the last region of its identifier is, of an earlier one not.
	f = sampleFile()
	last := *f.Regions[0]
	last.Lines = 7
	f.Regions = append(f.Regions, &last)
	copied = last
	f.Cues[0].Region = &copied
	require.NoError(t, f.Validate())
	f.Cues[0].Region = f.Regions[0]
	require.ErrorIs(t, f.Validate(), vtt.ErrInvalid)
}

func TestRegion_Validate(t *testing.T) {
	require.NoError(t, vtt.NewRegion().Validate())

	cases := map[string]func(r *vtt.Region){
		"id whitespace": func(r *vtt.Region) { r.ID = "a\tb" },
		"id arrow":      func(r *vtt.Region) { r.ID = "-->" },
		"id UTF-8":      func(r *vtt.Region) { r.ID = "\xff" },
		"width":         func(r *vtt.Region) { r.Width = -0.1 },
		"lines":         func(r *vtt.Region) { r.Lines = -1 },
		"anchor":        func(r *vtt.Region) { r.RegionAnchorX = math.NaN() },
		"viewport":      func(r *vtt.Region) { r.ViewportAnchorX = 100.1 },
		"scroll":        func(r *vtt.Region) { r.Scroll = "down" },
	}
	for name, mutate := range cases {
		r := vtt.NewRegion()
		mutate(r)
		assert.ErrorIs(t, r.Validate(), vtt.ErrInvalid, name)
	}

	var nilRegion *vtt.Region
	assert.ErrorIs(t, nilRegion.Validate(), vtt.ErrInvalid)
}

func TestCue_Validate(t *testing.T) {
	require.NoError(t, vtt.NewCue(0, 0, "").Validate())
	for i, cue := range sampleFile().Cues {
		require.NoError(t, cue.Validate(), i)
	}

	region := vtt.NewRegion()
	region.ID = "r"
	cases := map[string]func(c *vtt.Cue){
		"id":                 func(c *vtt.Cue) { c.ID = "a\nb" },
		"text":               func(c *vtt.Cue) { c.Text = "a\n\nb" },
		"start":              func(c *vtt.Cue) { c.Start = -1 },
		"region no id":       func(c *vtt.Cue) { c.Region = vtt.NewRegion() },
		"region invalid":     func(c *vtt.Cue) { c.Region = &vtt.Region{ID: "r", Width: 200} },
		"region vertical":    func(c *vtt.Cue) { c.Region, c.Vertical = region, vtt.VerticalGrowingLeft },
		"vertical":           func(c *vtt.Cue) { c.Vertical = "up" },
		"line":               func(c *vtt.Cue) { c.LineAuto, c.Line = false, math.Inf(1) },
		"line percentage":    func(c *vtt.Cue) { c.LineAuto, c.SnapToLines, c.Line = false, false, -1 },
		"auto line align":    func(c *vtt.Cue) { c.LineAlign = vtt.LineAlignCenter },
		"position":           func(c *vtt.Cue) { c.PositionAuto, c.Position = false, 101 },
		"auto position":      func(c *vtt.Cue) { c.PositionAlign = vtt.PositionAlignLineLeft },
		"size":               func(c *vtt.Cue) { c.Size = math.NaN() },
		"align":              func(c *vtt.Cue) { c.Align = "" },
		"position align":     func(c *vtt.Cue) { c.PositionAlign = "" },
		"line align invalid": func(c *vtt.Cue) { c.LineAlign = "" },
	}
	for name, mutate := range cases {
		c := vtt.NewCue(0, 0, "x")
		mutate(c)
		assert.ErrorIs(t, c.Validate(), vtt.ErrInvalid, name)
	}

	// A cue alone does not know the regions of its file.
	c := vtt.NewCue(0, 0, "x")
	c.Region = region
	require.NoError(t, c.Validate())
	assert.ErrorIs(t, (&vtt.File{Cues: []*vtt.Cue{c}}).Validate(), vtt.ErrInvalid)

	var nilCue *vtt.Cue
	assert.ErrorIs(t, nilCue.Validate(), vtt.ErrInvalid)
}
