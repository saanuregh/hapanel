package ui

/*
#include <stdlib.h>
#include <string.h>
#include "ui.h"
*/
import "C"

import (
	"unsafe"

	"github.com/saanuregh/hapanel/internal/graph"
	"github.com/saanuregh/hapanel/internal/look"
	"github.com/saanuregh/hapanel/internal/view"
)

// cArena allocates C-heap memory for one Cgo call so nested struct pointers
// never reference Go memory (satisfying Cgo pointer rules) and are freed together.
type cArena struct {
	ptrs []unsafe.Pointer
}

func (a *cArena) alloc(n C.size_t) unsafe.Pointer {
	if n == 0 {
		return nil
	}
	p := C.calloc(1, n)
	if p != nil {
		a.ptrs = append(a.ptrs, p)
	}
	return p
}

func (a *cArena) str(s string) *C.char {
	if s == "" {
		return nil
	}
	p := C.CString(s)
	a.ptrs = append(a.ptrs, unsafe.Pointer(p))
	return p
}

func (a *cArena) bytes(b []byte) *C.uint8_t {
	if len(b) == 0 {
		return nil
	}
	p := C.CBytes(b)
	a.ptrs = append(a.ptrs, p)
	return (*C.uint8_t)(p)
}

func (a *cArena) free() {
	for _, p := range a.ptrs {
		C.free(p)
	}
	a.ptrs = nil
}

func marshalCurve(a *cArena, c graph.Curve) C.ui_curve_t {
	out := C.ui_curve_t{
		start_x: C.float(c.StartX),
		start_y: C.float(c.StartY),
	}
	if len(c.Segs) == 0 {
		return out
	}
	raw := a.alloc(C.size_t(len(c.Segs)) * C.size_t(unsafe.Sizeof(C.ui_cubic_seg_t{})))
	segs := unsafe.Slice((*C.ui_cubic_seg_t)(raw), len(c.Segs))
	for i, s := range c.Segs {
		segs[i] = C.ui_cubic_seg_t{
			c1x: C.float(s.C1X),
			c1y: C.float(s.C1Y),
			c2x: C.float(s.C2X),
			c2y: C.float(s.C2Y),
			x:   C.float(s.X),
			y:   C.float(s.Y),
		}
	}
	out.segs = (*C.ui_cubic_seg_t)(raw)
	out.seg_count = C.int32_t(len(c.Segs))
	return out
}

func marshalGraphLabels(a *cArena, labels []look.GraphLabel) (*C.ui_graph_label_t, C.int32_t) {
	if len(labels) == 0 {
		return nil, 0
	}
	raw := a.alloc(C.size_t(len(labels)) * C.size_t(unsafe.Sizeof(C.ui_graph_label_t{})))
	dst := unsafe.Slice((*C.ui_graph_label_t)(raw), len(labels))
	for i, l := range labels {
		dst[i] = C.ui_graph_label_t{
			x:    C.float(l.X),
			y:    C.float(l.Y),
			text: a.str(l.Text),
		}
	}
	return (*C.ui_graph_label_t)(raw), C.int32_t(len(labels))
}

func marshalTile(a *cArena, t view.TileView) C.ui_tile_t {
	return C.ui_tile_t{
		card:        C.int32_t(t.Card),
		name:        a.str(t.Name),
		value:       a.str(t.Value),
		unit:        a.str(t.Unit),
		icon:        a.str(t.Icon),
		accent:      C.ui_rgb_t(t.Accent),
		on:          C.bool(t.On),
		available:   C.bool(t.Available),
		tappable:    C.bool(t.Tappable),
		level:       C.float(t.Level),
		spin:        C.float(t.Spin),
		badge:       a.str(t.Badge),
		badge_color: C.ui_rgb_t(t.BadgeColor),
		lamp:        C.bool(t.Lamp),
		vertical:    C.bool(t.Vertical),
		graph:       marshalCurve(a, t.Graph),
		has_graph:   C.bool(t.HasGraph),
	}
}

func marshalTiles(a *cArena, tiles []view.TileView) (*C.ui_tile_t, C.int32_t) {
	if len(tiles) == 0 {
		return nil, 0
	}
	raw := a.alloc(C.size_t(len(tiles)) * C.size_t(unsafe.Sizeof(C.ui_tile_t{})))
	dst := unsafe.Slice((*C.ui_tile_t)(raw), len(tiles))
	for i, t := range tiles {
		dst[i] = marshalTile(a, t)
	}
	return (*C.ui_tile_t)(raw), C.int32_t(len(tiles))
}

func marshalWeather(a *cArena, w view.WeatherView) C.ui_weather_t {
	cl, cln := marshalGraphLabels(a, w.CurveLabels)
	hl, hln := marshalGraphLabels(a, w.Hours)
	return C.ui_weather_t{
		condition:         a.str(w.Condition),
		icon:              a.str(w.Icon),
		icon_color:        C.ui_rgb_t(w.IconColor),
		temperature:       a.str(w.Temperature),
		unit:              a.str(w.Unit),
		detail:            a.str(w.Detail),
		scene:             C.ui_weather_scene_t(w.Scene),
		night:             C.bool(w.Night),
		sky_top:           C.ui_rgb_t(w.SkyTop),
		sky_bottom:        C.ui_rgb_t(w.SkyBottom),
		rain:              a.str(w.Rain),
		curve:             marshalCurve(a, w.Curve),
		has_curve:         C.bool(w.HasCurve),
		curve_labels:      cl,
		curve_label_count: cln,
		hours:             hl,
		hour_count:        hln,
	}
}

func marshalSegments(a *cArena, segs []view.SegmentView) (*C.ui_segment_t, C.int32_t) {
	if len(segs) == 0 {
		return nil, 0
	}
	raw := a.alloc(C.size_t(len(segs)) * C.size_t(unsafe.Sizeof(C.ui_segment_t{})))
	dst := unsafe.Slice((*C.ui_segment_t)(raw), len(segs))
	for i, s := range segs {
		dst[i] = C.ui_segment_t{
			entity:   a.str(s.Entity),
			name:     a.str(s.Name),
			value:    a.str(s.Value),
			share:    a.str(s.Share),
			start:    C.float(s.Start),
			fraction: C.float(s.Fraction),
			color:    C.ui_rgb_t(s.Color),
		}
	}
	return (*C.ui_segment_t)(raw), C.int32_t(len(segs))
}

func marshalEventRows(a *cArena, rows []view.EventRowView) (*C.ui_event_row_t, C.int32_t) {
	if len(rows) == 0 {
		return nil, 0
	}
	raw := a.alloc(C.size_t(len(rows)) * C.size_t(unsafe.Sizeof(C.ui_event_row_t{})))
	dst := unsafe.Slice((*C.ui_event_row_t)(raw), len(rows))
	for i, r := range rows {
		dst[i] = C.ui_event_row_t{
			summary: a.str(r.Summary),
			detail:  a.str(r.Detail),
			color:   C.ui_rgb_t(r.Color),
		}
	}
	return (*C.ui_event_row_t)(raw), C.int32_t(len(rows))
}

func marshalCalendar(a *cArena, cal view.CalendarView) C.ui_calendar_t {
	var cDays *C.ui_day_cell_t
	if len(cal.Days) > 0 {
		raw := a.alloc(C.size_t(len(cal.Days)) * C.size_t(unsafe.Sizeof(C.ui_day_cell_t{})))
		dst := unsafe.Slice((*C.ui_day_cell_t)(raw), len(cal.Days))
		for i, d := range cal.Days {
			var cDots *C.ui_rgb_t
			if len(d.Dots) > 0 {
				dRaw := a.alloc(C.size_t(len(d.Dots)) * C.size_t(unsafe.Sizeof(C.ui_rgb_t(0))))
				dDst := unsafe.Slice((*C.ui_rgb_t)(dRaw), len(d.Dots))
				for j, col := range d.Dots {
					dDst[j] = C.ui_rgb_t(col)
				}
				cDots = (*C.ui_rgb_t)(dRaw)
			}
			dst[i] = C.ui_day_cell_t{
				number:    a.str(d.Number),
				in_month:  C.bool(d.InMonth),
				today:     C.bool(d.Today),
				selected:  C.bool(d.Selected),
				dots:      cDots,
				dot_count: C.int32_t(len(d.Dots)),
			}
		}
		cDays = (*C.ui_day_cell_t)(raw)
	}
	ev, evn := marshalEventRows(a, cal.Events)
	up, upn := marshalEventRows(a, cal.Upcoming)
	return C.ui_calendar_t{
		month:          a.str(cal.Month),
		days:           cDays,
		day_count:      C.int32_t(len(cal.Days)),
		heading:        a.str(cal.Heading),
		events:         ev,
		event_count:    evn,
		upcoming:       up,
		upcoming_count: upn,
	}
}

func marshalTodo(a *cArena, td view.TodoView) C.ui_todo_t {
	var cItems *C.ui_todo_row_t
	if len(td.Items) > 0 {
		raw := a.alloc(C.size_t(len(td.Items)) * C.size_t(unsafe.Sizeof(C.ui_todo_row_t{})))
		dst := unsafe.Slice((*C.ui_todo_row_t)(raw), len(td.Items))
		for i, it := range td.Items {
			dst[i] = C.ui_todo_row_t{
				uid:     a.str(it.UID),
				summary: a.str(it.Summary),
				due:     a.str(it.Due),
				late:    C.bool(it.Late),
				ticked:  C.bool(it.Ticked),
			}
		}
		cItems = (*C.ui_todo_row_t)(raw)
	}
	return C.ui_todo_t{
		title:      a.str(td.Title),
		open_count: a.str(td.Open),
		items:      cItems,
		item_count: C.int32_t(len(td.Items)),
	}
}

func marshalCard(a *cArena, c view.CardView) C.ui_card_t {
	out := C.ui_card_t{
		kind:  C.ui_card_kind_t(c.Kind),
		card:  C.int32_t(c.Card),
		span:  C.float(c.Span),
		start: C.float(c.Start),
	}
	switch c.Kind {
	case view.CardTile:
		out.tile = marshalTile(a, c.Tile)
	case view.CardGroup:
		togs, togn := marshalTiles(a, c.Group.Toggles)
		stats, statn := marshalTiles(a, c.Group.Stats)
		out.group = C.ui_group_t{
			title:        a.str(c.Group.Title),
			header:       marshalTile(a, c.Group.Header),
			has_header:   C.bool(c.Group.HasHeader),
			headline:     marshalTile(a, c.Group.Headline),
			has_headline: C.bool(c.Group.HasHeadline),
			stat_graphs:  C.bool(c.Group.StatGraphs),
			toggles:      togs,
			toggle_count: togn,
			stats:        stats,
			stat_count:   statn,
		}
	case view.CardWeather:
		out.weather = marshalWeather(a, c.Weather)
	case view.CardDistribution:
		segs, segn := marshalSegments(a, c.Distribution.Segments)
		out.dist = C.ui_dist_t{segments: segs, segment_count: segn}
	case view.CardClock:
		out.clock = C.ui_clock_t{
			title:       a.str(c.Clock.Title),
			analog:      C.bool(c.Clock.Analog),
			size:        C.ui_clock_size_t(c.Clock.Size),
			seconds:     C.bool(c.Clock.Seconds),
			twelve_hour: C.bool(c.Clock.TwelveHour),
			background:  C.bool(c.Clock.Background),
			date:        a.str(c.Clock.Date),
			ticks:       C.ui_clock_ticks_t(c.Clock.Ticks),
			border:      C.bool(c.Clock.Border),
		}
	case view.CardMedia:
		out.media = C.ui_media_t{
			name:       a.str(c.Media.Name),
			title:      a.str(c.Media.Title),
			artist:     a.str(c.Media.Artist),
			active:     C.bool(c.Media.Active),
			playing:    C.bool(c.Media.Playing),
			state:      a.str(c.Media.State),
			has_art:    C.bool(c.Media.HasArt),
			art_gen:    C.uint64_t(c.Media.ArtGen),
			art_width:  C.int32_t(c.Media.Art.Width),
			art_height: C.int32_t(c.Media.Art.Height),
			art_bgra:   a.bytes(c.Media.Art.BGRA),
			art_len:    C.int32_t(len(c.Media.Art.BGRA)),
			tint:       C.ui_rgb_t(c.Media.Tint),
			position:   C.float(c.Media.Position),
		}
	case view.CardCalendar:
		out.calendar = marshalCalendar(a, c.Calendar)
	case view.CardTodo:
		out.todo = marshalTodo(a, c.Todo)
	}
	return out
}

func marshalPage(a *cArena, p view.PageView) C.ui_page_t {
	out := C.ui_page_t{
		title:  a.str(p.Title),
		moving: C.bool(p.Moving),
	}
	if len(p.Sections) == 0 {
		return out
	}
	sRaw := a.alloc(C.size_t(len(p.Sections)) * C.size_t(unsafe.Sizeof(C.ui_section_t{})))
	sDst := unsafe.Slice((*C.ui_section_t)(sRaw), len(p.Sections))
	for si, sec := range p.Sections {
		var rPtr *C.ui_row_t
		if len(sec.Rows) > 0 {
			rRaw := a.alloc(C.size_t(len(sec.Rows)) * C.size_t(unsafe.Sizeof(C.ui_row_t{})))
			rDst := unsafe.Slice((*C.ui_row_t)(rRaw), len(sec.Rows))
			for ri, row := range sec.Rows {
				var cPtr *C.ui_card_t
				if len(row.Cells) > 0 {
					cRaw := a.alloc(C.size_t(len(row.Cells)) * C.size_t(unsafe.Sizeof(C.ui_card_t{})))
					cDst := unsafe.Slice((*C.ui_card_t)(cRaw), len(row.Cells))
					for ci, cell := range row.Cells {
						cDst[ci] = marshalCard(a, cell)
					}
					cPtr = (*C.ui_card_t)(cRaw)
				}
				rDst[ri] = C.ui_row_t{cells: cPtr, cell_count: C.int32_t(len(row.Cells))}
			}
			rPtr = (*C.ui_row_t)(rRaw)
		}
		sDst[si] = C.ui_section_t{
			title:       a.str(sec.Title),
			large_title: C.bool(sec.LargeTitle),
			subtitle:    a.str(sec.Subtitle),
			rows:        rPtr,
			row_count:   C.int32_t(len(sec.Rows)),
		}
	}
	out.sections = (*C.ui_section_t)(sRaw)
	out.section_count = C.int32_t(len(p.Sections))
	return out
}

func marshalSheet(a *cArena, s view.SheetView) C.ui_sheet_t {
	gt, gtn := marshalGraphLabels(a, s.GraphTimes)

	var cPresets **C.char
	if len(s.Presets) > 0 {
		pRaw := a.alloc(C.size_t(len(s.Presets)) * C.size_t(unsafe.Sizeof((*C.char)(nil))))
		pDst := unsafe.Slice((**C.char)(pRaw), len(s.Presets))
		for i, p := range s.Presets {
			pDst[i] = a.str(p)
		}
		cPresets = (**C.char)(pRaw)
	}

	var cSwatches *C.ui_rgb_t
	if len(s.Swatches) > 0 {
		swRaw := a.alloc(C.size_t(len(s.Swatches)) * C.size_t(unsafe.Sizeof(C.ui_rgb_t(0))))
		swDst := unsafe.Slice((*C.ui_rgb_t)(swRaw), len(s.Swatches))
		for i, sw := range s.Swatches {
			swDst[i] = C.ui_rgb_t(sw)
		}
		cSwatches = (*C.ui_rgb_t)(swRaw)
	}

	var cTimeline *C.ui_segment_t
	if len(s.Timeline) > 0 {
		tlRaw := a.alloc(C.size_t(len(s.Timeline)) * C.size_t(unsafe.Sizeof(C.ui_segment_t{})))
		tlDst := unsafe.Slice((*C.ui_segment_t)(tlRaw), len(s.Timeline))
		for i, seg := range s.Timeline {
			tlDst[i] = C.ui_segment_t{
				name:     a.str(seg.Name),
				start:    C.float(seg.Start),
				fraction: C.float(seg.Fraction),
				color:    C.ui_rgb_t(seg.Color),
			}
		}
		cTimeline = (*C.ui_segment_t)(tlRaw)
	}

	var cDetails *C.ui_stat_row_t
	if len(s.Details) > 0 {
		dRaw := a.alloc(C.size_t(len(s.Details)) * C.size_t(unsafe.Sizeof(C.ui_stat_row_t{})))
		dDst := unsafe.Slice((*C.ui_stat_row_t)(dRaw), len(s.Details))
		for i, d := range s.Details {
			dDst[i] = C.ui_stat_row_t{label: a.str(d.Label), value: a.str(d.Value)}
		}
		cDetails = (*C.ui_stat_row_t)(dRaw)
	}

	var cHourly *C.ui_hour_t
	if len(s.Hourly) > 0 {
		hRaw := a.alloc(C.size_t(len(s.Hourly)) * C.size_t(unsafe.Sizeof(C.ui_hour_t{})))
		hDst := unsafe.Slice((*C.ui_hour_t)(hRaw), len(s.Hourly))
		for i, h := range s.Hourly {
			hDst[i] = C.ui_hour_t{
				time:        a.str(h.Time),
				icon:        a.str(h.Icon),
				icon_color:  C.ui_rgb_t(h.IconColor),
				temperature: a.str(h.Temperature),
				rain_chance: C.float(h.RainChance),
			}
		}
		cHourly = (*C.ui_hour_t)(hRaw)
	}

	var cDaily *C.ui_day_t
	if len(s.Daily) > 0 {
		dyRaw := a.alloc(C.size_t(len(s.Daily)) * C.size_t(unsafe.Sizeof(C.ui_day_t{})))
		dyDst := unsafe.Slice((*C.ui_day_t)(dyRaw), len(s.Daily))
		for i, d := range s.Daily {
			dyDst[i] = C.ui_day_t{
				label:       a.str(d.Label),
				icon:        a.str(d.Icon),
				icon_color:  C.ui_rgb_t(d.IconColor),
				high:        a.str(d.High),
				low:         a.str(d.Low),
				from:        C.float(d.From),
				to:          C.float(d.To),
				rain:        a.str(d.Rain),
				rain_chance: C.float(d.RainChance),
			}
		}
		cDaily = (*C.ui_day_t)(dyRaw)
	}

	return C.ui_sheet_t{
		kind:             C.ui_sheet_kind_t(s.Kind),
		name:             a.str(s.Name),
		icon:             a.str(s.Icon),
		accent:           C.ui_rgb_t(s.Accent),
		value:            a.str(s.Value),
		unit:             a.str(s.Unit),
		since:            a.str(s.Since),
		on:               C.bool(s.On),
		available:        C.bool(s.Available),
		can_toggle:       C.bool(s.CanToggle),
		level:            C.float(s.Level),
		level_label:      a.str(s.LevelLabel),
		level_steps:      C.int32_t(s.LevelSteps),
		loading:          C.bool(s.Loading),
		preset:           C.int32_t(s.Preset),
		presets:          cPresets,
		preset_count:     C.int32_t(len(s.Presets)),
		swatch:           C.int32_t(s.Swatch),
		swatches:         cSwatches,
		swatch_count:     C.int32_t(len(s.Swatches)),
		graph:            marshalCurve(a, s.Graph),
		has_graph:        C.bool(s.HasGraph),
		graph_high:       a.str(s.GraphHigh),
		graph_low:        a.str(s.GraphLow),
		graph_times:      gt,
		graph_time_count: gtn,
		timeline:         cTimeline,
		timeline_count:   C.int32_t(len(s.Timeline)),
		details:          cDetails,
		detail_count:     C.int32_t(len(s.Details)),
		weather:          marshalWeather(a, s.Weather),
		hourly:           cHourly,
		hourly_count:     C.int32_t(len(s.Hourly)),
		daily:            cDaily,
		daily_count:      C.int32_t(len(s.Daily)),
	}
}
