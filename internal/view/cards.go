package view

import (
	"fmt"
	"math"

	"github.com/saanuregh/hapanel/internal/dashboard"
	"github.com/saanuregh/hapanel/internal/graph"
	"github.com/saanuregh/hapanel/internal/ha"
	"github.com/saanuregh/hapanel/internal/icons"
	"github.com/saanuregh/hapanel/internal/look"
)

// sectionRows breaks section's cards into grid rows by card index: a card starts
// a new row when it requests one, when the prior card ended a row, or when it
// does not fit the remaining columns. A group's tiles share a row of their own.
func sectionRows(sec *dashboard.Section) [][]int {
	var rows [][]int
	var used float32
	closed := true
	prevGroup := dashboard.NoGroup
	for i, place := range sec.Places {
		var newRow bool
		switch {
		case place.Group != dashboard.NoGroup && place.Group == prevGroup:
			newRow = false
		case place.Group != dashboard.NoGroup || prevGroup != dashboard.NoGroup:
			newRow = true
		default:
			// Slack for fractional widths from stacks, such as three thirds of a row.
			newRow = closed || place.NewRow || used+place.Columns > dashboard.Columns+0.01
		}
		if newRow {
			rows = append(rows, nil)
			used = 0
		}
		last := len(rows) - 1
		rows[last] = append(rows[last], i)
		used += place.Columns
		closed = place.EndsRow
		prevGroup = place.Group
	}
	return rows
}

// namedAmong returns the domain whose unnamed tiles in a section are shortened
// together, or "" when the card is named on its own.
func namedAmong(card dashboard.Card) string {
	if card.Kind == dashboard.CardTile && card.Tile != nil && card.Tile.Name == "" {
		return ha.Domain(card.Tile.EntityID)
	}
	return ""
}

func (c *Controller) buildPage(page int) PageView {
	p := &c.Layout.Pages[page]
	sections := make([]SectionView, len(p.Sections))
	for s := range p.Sections {
		sections[s] = c.buildSection(page, s, &p.Sections[s])
	}
	return PageView{
		Title:    p.Title,
		Sections: sections,
		Moving:   c.pageMoving(page),
	}
}

func (c *Controller) buildSection(page, section int, sec *dashboard.Section) SectionView {
	rowIndices := sectionRows(sec)
	rows := make([]RowView, len(rowIndices))
	for i, indices := range rowIndices {
		rows[i] = RowView{Cells: c.buildRow(page, section, sec, indices)}
	}
	return SectionView{
		Title:      sec.Title,
		LargeTitle: sec.LargeTitle,
		Subtitle:   c.sectionSubtitle(sec),
		Rows:       rows,
	}
}

// sectionSubtitle returns a distribution's total, else how many of a section's
// toggleable entities are on ("All off" or "N on").
func (c *Controller) sectionSubtitle(sec *dashboard.Section) string {
	for _, card := range sec.Cards {
		if card.Kind == dashboard.CardDistribution && card.Distribution != nil {
			total, unit := c.distributionTotal(card.Distribution)
			return look.WithUnit(formatAmount(total), unit)
		}
	}
	var switches []*dashboard.Tile
	for _, card := range sec.Cards {
		if card.Kind == dashboard.CardTile && card.Tile != nil && ha.CanToggle(card.Tile.EntityID) {
			switches = append(switches, card.Tile)
		}
	}
	if len(switches) < 2 || len(switches) < len(sec.Cards) {
		return ""
	}
	on := 0
	for _, t := range switches {
		if look.IsOn(c.entityInfo(t.EntityID)) {
			on++
		}
	}
	if on == 0 {
		return "All off"
	}
	return fmt.Sprintf("%d on", on)
}

func (c *Controller) buildRow(page, section int, sec *dashboard.Section, indices []int) []CardView {
	if len(indices) == 0 {
		return nil
	}
	if sec.Places[indices[0]].Group != dashboard.NoGroup {
		return []CardView{c.buildGroupCard(page, section, sec, indices)}
	}
	tiles := c.buildTiles(page, section, sec, indices)
	tileIdx := 0
	var start float32
	cells := make([]CardView, len(indices))
	for i, cardIdx := range indices {
		span := sec.Places[cardIdx].Columns
		cell := CardView{
			Card:  cardIdx,
			Span:  span,
			Start: start,
		}
		start += span
		card := sec.Cards[cardIdx]
		switch card.Kind {
		case dashboard.CardTile:
			cell.Kind = CardTile
			if tileIdx < len(tiles) {
				cell.Tile = tiles[tileIdx]
				tileIdx++
			}
		case dashboard.CardWeather:
			cell.Kind = CardWeather
			if card.Weather != nil {
				cell.Weather = look.BuildWeather(
					card.Weather.EntityID,
					c.entityInfo(card.Weather.EntityID),
					c.entityInfo("sun.sun"),
					c.Forecasts,
					int64(c.nowSec()),
				)
			}
		case dashboard.CardDistribution:
			cell.Kind = CardDistribution
			if card.Distribution != nil {
				cell.Distribution = c.buildDistribution(card.Distribution)
			}
		case dashboard.CardClock:
			cell.Kind = CardClock
			if card.Clock != nil {
				cell.Clock = c.buildClock(card.Clock)
			}
		case dashboard.CardMedia:
			cell.Kind = CardMedia
			if card.Media != nil {
				cell.Media = c.buildMedia(page, section, cardIdx, card.Media)
			}
		case dashboard.CardCalendar:
			cell.Kind = CardCalendar
			if card.Calendar != nil {
				cell.Calendar = c.buildCalendar(card.Calendar)
			}
		case dashboard.CardTodo:
			cell.Kind = CardTodo
			if card.Todo != nil {
				cell.Todo = c.buildTodo(card.Todo)
			}
		}
		cells[i] = cell
	}
	return cells
}

type domainGroup struct {
	domain  string
	indices []int
	names   []string
}

// buildTiles builds TileViews for the tile cards in cardIndices, shortening unnamed
// tiles' friendly names across all same-domain unnamed tiles in the section.
func (c *Controller) buildTiles(page, section int, sec *dashboard.Section, cardIndices []int) []TileView {
	var groups []domainGroup
	for i, card := range sec.Cards {
		dom := namedAmong(card)
		if dom == "" || card.Tile == nil {
			continue
		}
		name := look.Name(card.Tile.EntityID, "", c.entityInfo(card.Tile.EntityID))
		found := -1
		for g := range groups {
			if groups[g].domain == dom {
				found = g
				break
			}
		}
		if found >= 0 {
			groups[found].indices = append(groups[found].indices, i)
			groups[found].names = append(groups[found].names, name)
		} else {
			groups = append(groups, domainGroup{
				domain:  dom,
				indices: []int{i},
				names:   []string{name},
			})
		}
	}
	for g := range groups {
		look.Shorten(groups[g].names)
	}
	shortByCard := make(map[int]string)
	for _, g := range groups {
		for k, idx := range g.indices {
			shortByCard[idx] = g.names[k]
		}
	}

	out := make([]TileView, 0, len(cardIndices))
	for _, idx := range cardIndices {
		card := sec.Cards[idx]
		if card.Kind != dashboard.CardTile || card.Tile == nil {
			continue
		}
		name := card.Tile.Name
		if name == "" {
			name = shortByCard[idx]
		}
		out = append(out, c.buildTile(page, section, idx, card.Tile, name))
	}
	return out
}

func (c *Controller) buildTile(page, section, index int, tile *dashboard.Tile, name string) TileView {
	st := c.entityInfo(tile.EntityID)
	val, unit := look.Value(tile.EntityID, st)
	badge, badgeColor, _ := look.Badge(st)

	var stateStr, attrIcon, devClass string
	if st != nil {
		stateStr = st.State
		attrIcon, _ = st.Text("icon")
		devClass, _ = st.Text("device_class")
	}

	accent := look.Accent(tile.EntityID, st)
	// HA uses a tile's own colour only while its entity is active.
	if tile.Color != "" && look.Active(st) {
		if themed, ok := look.ThemeColor(tile.Color); ok {
			accent = themed
		}
	}

	lvl, hasLvl := look.Level(tile.EntityID, st)
	if !hasLvl {
		lvl = -1.0
	}

	action, actionMsg := c.cardActionState(page, section, index)
	tv := TileView{
		Card:       index,
		Name:       name,
		Value:      val,
		Unit:       unit,
		Icon:       icons.ForEntity(tile.EntityID, tile.Icon, stateStr, attrIcon, devClass),
		Accent:     accent,
		On:         look.IsOn(st),
		Available:  look.Available(st),
		Tappable:   tile.Action.Kind != dashboard.TapActionNone,
		Level:      lvl,
		Spin:       look.Spin(tile.EntityID, st),
		Badge:      badge,
		BadgeColor: badgeColor,
		Lamp:       ha.Domain(tile.EntityID) == "light",
		Vertical:   tile.Vertical,
		Action:     action,
		ActionMsg:  actionMsg,
	}

	if tile.TrendHours > 0 {
		if pts, ok := c.History[tile.EntityID]; ok {
			end := c.nowSec()
			start := end - float64(tile.TrendHours)*3600.0
			numPts := ha.NumericSince(pts, start)
			gpts := make([]graph.Point, len(numPts))
			for i, p := range numPts {
				gpts[i] = graph.Point{Time: p.Time, Value: p.Value}
			}
			buckets := graph.Buckets(gpts, start, end, 36)
			u, _ := st.Text("unit_of_measurement")
			if curve, ok := graph.Build(buckets, start, end, 0.14, graph.ScaleFor(u)); ok {
				tv.Graph = curve
				tv.HasGraph = true
			}
		}
	}
	return tv
}

func (c *Controller) shownName(page, section, card int) string {
	sec := c.section(page, section)
	if sec == nil {
		return ""
	}
	tiles := c.buildTiles(page, section, sec, []int{card})
	if len(tiles) == 0 {
		return ""
	}
	return tiles[0].Name
}

func (c *Controller) reading(entityID string) float64 {
	st, ok := c.Entities[entityID]
	if !ok {
		return 0
	}
	v, ok := st.Numeric()
	if !ok || v < 0 {
		return 0
	}
	return v
}

func (c *Controller) distributionTotal(dist *dashboard.Distribution) (float64, string) {
	var unit string
	if len(dist.Entities) > 0 {
		if st, ok := c.Entities[dist.Entities[0].EntityID]; ok {
			unit, _ = st.Text("unit_of_measurement")
		}
	}
	var total float64
	for _, e := range dist.Entities {
		total += c.reading(e.EntityID)
	}
	return total, unit
}

func (c *Controller) buildDistribution(dist *dashboard.Distribution) DistView {
	total, unit := c.distributionTotal(dist)
	var unnamed []string
	for _, e := range dist.Entities {
		if e.Name == "" {
			unnamed = append(unnamed, look.Name(e.EntityID, "", c.entityInfo(e.EntityID)))
		}
	}
	look.Shorten(unnamed)
	unnamedIdx := 0

	var start float32
	segs := make([]SegmentView, len(dist.Entities))
	for i, e := range dist.Entities {
		val := c.reading(e.EntityID)
		var frac float32
		if total > 0 {
			frac = float32(val / total)
		}
		name := e.Name
		if name == "" && unnamedIdx < len(unnamed) {
			name = unnamed[unnamedIdx]
			unnamedIdx++
		}
		var share string
		if total > 0 {
			share = fmt.Sprintf("%.0f%%", frac*100.0)
		}
		segs[i] = SegmentView{
			Entity:   e.EntityID,
			Name:     name,
			Value:    look.WithUnit(formatAmount(val), unit),
			Share:    share,
			Start:    start,
			Fraction: frac,
			Color:    segmentColor(i),
		}
		start += frac
	}
	return DistView{Segments: segs}
}

func (c *Controller) buildClock(clock *dashboard.ClockCard) ClockView {
	return ClockView{
		Title:      clock.Title,
		Analog:     clock.Analog,
		Size:       clock.Size,
		Seconds:    clock.ShowSeconds,
		TwelveHour: clock.TwelveHour,
		Background: clock.Background,
		Date:       look.DateLine(clock.DateFormat, c.localNow()),
		Ticks:      clock.Ticks,
		Border:     clock.Border,
	}
}

// formatAmount formats 3.3 -> "3.3" and 276.9 -> "277".
func formatAmount(value float64) string {
	dec := 0
	if math.Abs(value) < 10.0 {
		dec = 1
	}
	return look.Number(value, dec)
}
