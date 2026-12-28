package view

import (
	"slices"

	"github.com/saanuregh/hapanel/internal/icons"
	"github.com/saanuregh/hapanel/internal/sys"
)

func (c *Controller) isStatsPage() bool {
	return c.statsEnabled && c.currentPage == c.haPageCount()
}

func (c *Controller) syncStatsShown() {
	shown := c.isStatsPage()
	c.setStatsShown(shown)
	// Pre-sample once when the user reaches the page adjacent to Stats so
	// dragging into Stats for the first time never flashes an empty tile grid.
	if !shown && c.statsEnabled && len(c.lastStats) == 0 && c.haPageCount() > 0 && c.currentPage == c.haPageCount()-1 {
		c.sampleStats()
	}
}

func (c *Controller) setStatsShown(shown bool) {
	if shown == c.statsShown {
		return
	}
	c.statsShown = shown
	now := c.localNow()
	c.sched.SetStatsShown(shown, now)
	if shown {
		// CPU use is measured from this visit's first sample, not from the last visit.
		c.statsSampler = sys.Sampler{}
		c.sampleStats()
	}
}

func (c *Controller) sampleStats() {
	stats := c.statsSampler.Sample(c.statsRoot)
	var bat *sys.Battery
	hasBat := c.batteryDir != ""
	if hasBat {
		bat = sys.ReadBattery(c.batteryDir)
	}
	rows := sys.Rows(stats, bat, hasBat)
	tiles := make([]StatTileView, len(rows))
	for i, r := range rows {
		tiles[i] = StatTileView{
			Label: r.Label,
			Value: r.Value,
			Glyph: icons.Named(r.Icon),
			Tone:  r.Tone,
		}
	}
	if slices.Equal(c.lastStats, tiles) {
		return
	}
	c.lastStats = tiles
	c.renderer.SetStats(tiles)
}
