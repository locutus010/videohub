package preview

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHoverClipsLong(t *testing.T) {
	c := HoverClips(600)
	require.Len(t, c, 20)
	assert.InDelta(t, 14.625, c[0].Start, 0.001)
	for i, cl := range c {
		assert.InDelta(t, 0.75, cl.Length, 1e-9)
		if i > 0 {
			assert.Greater(t, cl.Start, c[i-1].Start)
		}
	}
	last := c[len(c)-1]
	assert.LessOrEqual(t, last.Start+last.Length, 600.0)
}

func TestHoverClipsShort(t *testing.T) {
	assert.Len(t, HoverClips(10), 3)
	c := HoverClips(2)
	require.Len(t, c, 1)
	assert.InDelta(t, 0.75, c[0].Length, 1e-9)
	c = HoverClips(0.5)
	require.Len(t, c, 1)
	assert.InDelta(t, 0.5, c[0].Length, 1e-9)
	assert.Equal(t, 0.0, c[0].Start)
	assert.Empty(t, HoverClips(0))
	assert.Empty(t, HoverClips(-3))
	for _, d := range []float64{0.5, 1, 2, 3, 5, 10, 14.9, 15, 59, 60, 61, 600} {
		cs := HoverClips(d)
		for i, cl := range cs {
			assert.GreaterOrEqual(t, cl.Start, 0.0)
			assert.LessOrEqual(t, cl.Start+cl.Length, d+1e-9)
			if i > 0 {
				assert.LessOrEqual(t, cs[i-1].Start+cs[i-1].Length, cl.Start+1e-9, "keine Überlappung bei %v", d)
			}
		}
	}
}

func TestPlanSprite(t *testing.T) {
	p := PlanSprite(60, 1920, 1080)
	assert.Equal(t, SpritePlan{Interval: 10, Count: 6, Columns: 10, Rows: 1, TileW: 160, TileH: 90}, p)
	p = PlanSprite(7200, 1920, 1080)
	assert.Equal(t, 36.0, p.Interval)
	assert.Equal(t, 200, p.Count)
	assert.Equal(t, 20, p.Rows)
	assert.Equal(t, 66, PlanSprite(60, 3840, 1600).TileH)
	assert.Equal(t, 90, PlanSprite(60, 0, 0).TileH)
}

func TestSpriteVTT(t *testing.T) {
	p := PlanSprite(25, 1920, 1080)
	v := SpriteVTT(p, 25, "sprite.jpg")
	assert.Equal(t, 3, p.Count)
	assert.Contains(t, v, "WEBVTT")
	assert.Contains(t, v, "00:00:20.000 --> 00:00:25.000")
	assert.Contains(t, v, "sprite.jpg#xywh=160,0,160,90")
}
