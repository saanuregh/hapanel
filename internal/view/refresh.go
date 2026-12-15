package view

import (
	"fmt"
	"slices"

	"github.com/saanuregh/hapanel/internal/dashboard"
	"github.com/saanuregh/hapanel/internal/graph"
	"github.com/saanuregh/hapanel/internal/look"
)

// isNeighbor reports whether page is within reach of current (current and its
// immediate neighbors) and should be kept built in the renderer.
func isNeighbor(current, page int) bool {
	diff := current - page
	if diff < 0 {
		diff = -diff
	}
	return diff <= 1
}

func cardShows(card dashboard.Card, ids []string) bool {
	for _, eid := range card.EntityIDs() {
		if slices.Contains(ids, eid) {
			return true
		}
	}
	return false
}

// changedCards reports, per card in sec, whether ids affect what it draws:
// either it shows one of ids or it shares a section-shortened domain with one that does.
func changedCards(sec *dashboard.Section, ids []string) []bool {
	shows := make([]bool, len(sec.Cards))
	var renamed []string
	for i, card := range sec.Cards {
		if cardShows(card, ids) {
			shows[i] = true
			if dom := namedAmong(card); dom != "" && !slices.Contains(renamed, dom) {
				renamed = append(renamed, dom)
			}
		}
	}
	out := make([]bool, len(sec.Cards))
	for i, card := range sec.Cards {
		if shows[i] {
			out[i] = true
			continue
		}
		if dom := namedAmong(card); dom != "" && slices.Contains(renamed, dom) {
			out[i] = true
		}
	}
	return out
}

func (c *Controller) applyLayout(layout *dashboard.Layout, layoutErr *dashboard.LayoutError) {
	c.clearLayoutActions()
	clear(c.Extras.shown)
	clear(c.Extras.ticked)
	c.pages = nil
	if layoutErr != nil || layout == nil {
		c.Layout = nil
		if layoutErr != nil {
			c.message = fmt.Sprintf("This dashboard cannot be shown: %s.", layoutErr.Error())
		} else {
			c.message = ""
		}
		c.renderer.SetStatus(c.status, c.message)
		c.renderer.SetLayout(nil)
	} else {
		c.Layout = layout
		c.message = ""
		c.renderer.SetStatus(c.status, c.message)
		// Clamp currentPage before deciding which pages are within neighbor reach.
		c.clampCurrentPage()
		count := len(layout.Pages)
		c.pages = make([]pageState, count)
		views := make([]PageView, count)
		for p := range count {
			moving := c.pageMoving(p)
			if isNeighbor(c.currentPage, p) {
				pv := c.buildPage(p)
				c.pages[p] = pageState{
					snapshot: pv,
					built:    true,
					stale:    false,
					moving:   pv.Moving,
				}
				views[p] = pv
			} else {
				pv := PageView{
					Title:  layout.Pages[p].Title,
					Moving: moving,
				}
				c.pages[p] = pageState{
					snapshot: pv,
					built:    false,
					stale:    true,
					moving:   moving,
				}
				views[p] = pv
			}
		}
		c.renderer.SetLayout(views)
	}
	if c.OpenSheet != nil {
		c.OpenSheet = nil
		c.renderer.SetSheet(false, SheetView{})
	}
	c.keepPage()
	c.extrasLayoutChanged()
	c.syncStatsShown()
}

func (c *Controller) showSky() {
	var condition string
	if c.Layout != nil {
	outer:
		for _, page := range c.Layout.Pages {
			for _, sec := range page.Sections {
				for _, card := range sec.Cards {
					if card.Kind == dashboard.CardWeather && card.Weather != nil {
						if st, ok := c.Entities[card.Weather.EntityID]; ok {
							condition = st.State
						}
						break outer
					}
				}
			}
		}
	}
	sun := c.entityInfo("sun.sun")
	hour := c.localNow().Hour()
	sky := look.BackdropSky(condition, sun, hour)
	top, mid, glow := look.SkyColors(sky)
	b := BackdropView{
		Top:    top,
		Middle: mid,
		Glow:   glow,
		Night:  sky == look.SkyNight,
	}
	if !c.hasBackdrop || c.lastSky != b {
		c.lastSky = b
		c.hasBackdrop = true
		c.renderer.SetBackdrop(b)
	}
	c.setNight(look.IsNight(sun, hour))
}

func (c *Controller) pageMoving(page int) bool {
	if c.Layout == nil || page < 0 || page >= len(c.Layout.Pages) {
		return false
	}
	for _, sec := range c.Layout.Pages[page].Sections {
		for _, card := range sec.Cards {
			if card.Kind == dashboard.CardTile && card.Tile != nil {
				if look.Spin(card.Tile.EntityID, c.entityInfo(card.Tile.EntityID)) > 0 {
					return true
				}
			}
		}
	}
	return false
}

func (c *Controller) trimHistory() {
	longest := sheetHours
	if c.Layout != nil {
		for _, t := range c.Layout.Trends() {
			if t.Hours > longest {
				longest = t.Hours
			}
		}
	}
	cut := c.nowSec() - float64(longest+1)*3600.0
	for id, pts := range c.History {
		older := 0
		for older < len(pts) && pts[older].Time < cut {
			older++
		}
		if older > 1 {
			c.History[id] = pts[older-1:]
		}
	}
}

func (c *Controller) refreshEntities(ids []string) {
	if c.Layout == nil || len(ids) == 0 {
		return
	}
	touchedPages := make([]bool, len(c.Layout.Pages))
	for p := range c.Layout.Pages {
		page := &c.Layout.Pages[p]
		for s := range page.Sections {
			if slices.Contains(changedCards(&page.Sections[s], ids), true) {
				touchedPages[p] = true
				break
			}
		}
	}

	for p, touched := range touchedPages {
		if !touched {
			continue
		}
		var oldMoving bool
		if p < len(c.pages) {
			oldMoving = c.pages[p].moving
		}
		if isNeighbor(c.currentPage, p) {
			c.refreshPage(p)
		} else if p < len(c.pages) {
			c.pages[p].stale = true
		}
		moving := c.pageMoving(p)
		if p < len(c.pages) && oldMoving != moving {
			c.pages[p].moving = moving
			c.pages[p].snapshot.Moving = moving
			c.renderer.SetPageMoving(p, moving)
		}
	}

	if c.OpenSheet != nil {
		sheetAffected := false
		switch c.OpenSheet.target.kind {
		case targetEntity:
			sheetAffected = slices.Contains(ids, c.OpenSheet.target.entityID)
		case targetWeather:
			if card := c.cardAt(c.OpenSheet.target.page, c.OpenSheet.target.section, c.OpenSheet.target.card); card != nil {
				sheetAffected = cardShows(*card, ids)
			}
		}
		if sheetAffected {
			c.showSheet()
		}
	}
}

func (c *Controller) refreshAll() {
	c.trimHistory()
	c.resetCalendars(false)
	c.expireTicks()
	c.showSky()
	for p := range c.pages {
		if isNeighbor(c.currentPage, p) {
			c.refreshPage(p)
		} else {
			c.pages[p].stale = true
		}
	}
	if c.OpenSheet != nil {
		c.showSheet()
	}
}

func (c *Controller) onPageChanged(page int) {
	for p := range c.pages {
		if isNeighbor(page, p) {
			if c.pages[p].stale || !c.pages[p].built {
				c.refreshPage(p)
			}
		} else if c.pages[p].built {
			c.pages[p].built = false
			c.pages[p].stale = true
			c.pages[p].snapshot = PageView{
				Title:  c.pages[p].snapshot.Title,
				Moving: c.pages[p].moving,
			}
			c.renderer.EvictPage(p)
		}
	}
	c.resetCalendars(true)
	c.updateMediaProgress()
	c.syncStatsShown()
}

func (c *Controller) refreshPage(p int) {
	if c.Layout == nil || p < 0 || p >= len(c.pages) {
		return
	}
	next := c.buildPage(p)
	ps := &c.pages[p]
	ps.stale = false
	ps.moving = next.Moving
	if ps.built && pageViewEqual(ps.snapshot, next) {
		return
	}
	ps.snapshot = next
	ps.built = true
	c.renderer.UpdatePage(p, next)
}

func pageViewEqual(a, b PageView) bool {
	if a.Title != b.Title || a.Moving != b.Moving || len(a.Sections) != len(b.Sections) {
		return false
	}
	for i := range a.Sections {
		if !sectionViewEqual(a.Sections[i], b.Sections[i]) {
			return false
		}
	}
	return true
}

func sectionViewEqual(a, b SectionView) bool {
	if a.Title != b.Title || a.LargeTitle != b.LargeTitle || a.Subtitle != b.Subtitle || len(a.Rows) != len(b.Rows) {
		return false
	}
	for i := range a.Rows {
		if !rowViewEqual(a.Rows[i], b.Rows[i]) {
			return false
		}
	}
	return true
}

func rowViewEqual(a, b RowView) bool {
	if len(a.Cells) != len(b.Cells) {
		return false
	}
	for i := range a.Cells {
		if !cardViewEqual(a.Cells[i], b.Cells[i]) {
			return false
		}
	}
	return true
}

func cardViewEqual(a, b CardView) bool {
	if a.Kind != b.Kind || a.Card != b.Card || a.Span != b.Span || a.Start != b.Start {
		return false
	}
	switch a.Kind {
	case CardTile:
		return tileViewEqual(a.Tile, b.Tile)
	case CardGroup:
		return groupViewEqual(a.Group, b.Group)
	case CardWeather:
		return weatherViewEqual(a.Weather, b.Weather)
	case CardDistribution:
		return slices.Equal(a.Distribution.Segments, b.Distribution.Segments)
	case CardClock:
		return a.Clock == b.Clock
	case CardMedia:
		return mediaViewEqual(a.Media, b.Media)
	case CardCalendar:
		return calendarViewEqual(a.Calendar, b.Calendar)
	case CardTodo:
		return todoViewEqual(a.Todo, b.Todo)
	default:
		return true
	}
}

func curveEqual(a, b graph.Curve) bool {
	return a.StartX == b.StartX && a.StartY == b.StartY && a.Low == b.Low && a.High == b.High && slices.Equal(a.Segs, b.Segs)
}

func tileViewEqual(a, b TileView) bool {
	return a.Card == b.Card &&
		a.Name == b.Name &&
		a.Value == b.Value &&
		a.Unit == b.Unit &&
		a.Icon == b.Icon &&
		a.Accent == b.Accent &&
		a.On == b.On &&
		a.Available == b.Available &&
		a.Tappable == b.Tappable &&
		a.Level == b.Level &&
		a.Spin == b.Spin &&
		a.Badge == b.Badge &&
		a.BadgeColor == b.BadgeColor &&
		a.Lamp == b.Lamp &&
		a.Vertical == b.Vertical &&
		a.HasGraph == b.HasGraph &&
		a.Action == b.Action &&
		a.ActionMsg == b.ActionMsg &&
		(!a.HasGraph || curveEqual(a.Graph, b.Graph))
}

func tileSliceEqual(a, b []TileView) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !tileViewEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

func groupViewEqual(a, b GroupView) bool {
	return a.Title == b.Title &&
		a.HasHeader == b.HasHeader &&
		a.HasHeadline == b.HasHeadline &&
		a.StatGraphs == b.StatGraphs &&
		tileViewEqual(a.Header, b.Header) &&
		tileViewEqual(a.Headline, b.Headline) &&
		tileSliceEqual(a.Toggles, b.Toggles) &&
		tileSliceEqual(a.Stats, b.Stats)
}

func weatherViewEqual(a, b WeatherView) bool {
	return a.Condition == b.Condition &&
		a.Icon == b.Icon &&
		a.IconColor == b.IconColor &&
		a.Temperature == b.Temperature &&
		a.Unit == b.Unit &&
		a.Detail == b.Detail &&
		a.Scene == b.Scene &&
		a.Night == b.Night &&
		a.SkyTop == b.SkyTop &&
		a.SkyBottom == b.SkyBottom &&
		a.Rain == b.Rain &&
		a.HasCurve == b.HasCurve &&
		(!a.HasCurve || curveEqual(a.Curve, b.Curve)) &&
		slices.Equal(a.CurveLabels, b.CurveLabels) &&
		slices.Equal(a.Hours, b.Hours)
}

func mediaViewEqual(a, b MediaView) bool {
	return a.Name == b.Name &&
		a.Title == b.Title &&
		a.Artist == b.Artist &&
		a.Active == b.Active &&
		a.Playing == b.Playing &&
		a.State == b.State &&
		a.HasArt == b.HasArt &&
		a.ArtURL == b.ArtURL &&
		a.ArtGen == b.ArtGen &&
		a.Tint == b.Tint &&
		a.Position == b.Position &&
		a.PrevAction == b.PrevAction &&
		a.PlayAction == b.PlayAction &&
		a.NextAction == b.NextAction
}

func calendarViewEqual(a, b CalendarView) bool {
	if a.Month != b.Month || a.Heading != b.Heading || len(a.Days) != len(b.Days) {
		return false
	}
	for i := range a.Days {
		da, db := a.Days[i], b.Days[i]
		if da.Number != db.Number || da.InMonth != db.InMonth || da.Today != db.Today || da.Selected != db.Selected || !slices.Equal(da.Dots, db.Dots) {
			return false
		}
	}
	return slices.Equal(a.Events, b.Events) && slices.Equal(a.Upcoming, b.Upcoming)
}

func todoViewEqual(a, b TodoView) bool {
	return a.Title == b.Title && a.Open == b.Open && slices.Equal(a.Items, b.Items)
}
