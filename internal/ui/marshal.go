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

func allocSlice[T any](a *cArena, n int) (*T, []T) {
	if n <= 0 {
		return nil, nil
	}
	var zero T
	raw := a.alloc(C.size_t(n) * C.size_t(unsafe.Sizeof(zero)))
	ptr := (*T)(raw)
	return ptr, unsafe.Slice(ptr, n)
}

func marshalCurve(a *cArena, c graph.Curve) C.ui_curve_t {
	out := C.ui_curve_t{
		start_x: C.float(c.StartX),
		start_y: C.float(c.StartY),
	}
	if len(c.Segs) == 0 {
		return out
	}
	ptr, segs := allocSlice[C.ui_cubic_seg_t](a, len(c.Segs))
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
	out.segs = ptr
	out.seg_count = C.int32_t(len(c.Segs))
	return out
}

func marshalGraphLabels(a *cArena, labels []look.GraphLabel) (*C.ui_graph_label_t, C.int32_t) {
	ptr, dst := allocSlice[C.ui_graph_label_t](a, len(labels))
	for i, l := range labels {
		dst[i] = C.ui_graph_label_t{
			x:    C.float(l.X),
			y:    C.float(l.Y),
			text: a.str(l.Text),
		}
	}
	return ptr, C.int32_t(len(labels))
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
		action:      C.ui_action_state_t(t.Action),
		action_msg:  a.str(t.ActionMsg),
	}
}

func marshalTiles(a *cArena, tiles []view.TileView) (*C.ui_tile_t, C.int32_t) {
	ptr, dst := allocSlice[C.ui_tile_t](a, len(tiles))
	for i, t := range tiles {
		dst[i] = marshalTile(a, t)
	}
	return ptr, C.int32_t(len(tiles))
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
	ptr, dst := allocSlice[C.ui_segment_t](a, len(segs))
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
	return ptr, C.int32_t(len(segs))
}

func marshalEventRows(a *cArena, rows []view.EventRowView) (*C.ui_event_row_t, C.int32_t) {
	ptr, dst := allocSlice[C.ui_event_row_t](a, len(rows))
	for i, r := range rows {
		dst[i] = C.ui_event_row_t{
			summary: a.str(r.Summary),
			detail:  a.str(r.Detail),
			color:   C.ui_rgb_t(r.Color),
		}
	}
	return ptr, C.int32_t(len(rows))
}

func marshalCalendar(a *cArena, cal view.CalendarView) C.ui_calendar_t {
	cDays, dst := allocSlice[C.ui_day_cell_t](a, len(cal.Days))
	for i, d := range cal.Days {
		cDots, dDst := allocSlice[C.ui_rgb_t](a, len(d.Dots))
		for j, col := range d.Dots {
			dDst[j] = C.ui_rgb_t(col)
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
	cItems, dst := allocSlice[C.ui_todo_row_t](a, len(td.Items))
	for i, it := range td.Items {
		dst[i] = C.ui_todo_row_t{
			uid:     a.str(it.UID),
			summary: a.str(it.Summary),
			due:     a.str(it.Due),
			late:    C.bool(it.Late),
			ticked:  C.bool(it.Ticked),
			action:  C.ui_action_state_t(it.Action),
		}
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
			name:        a.str(c.Media.Name),
			title:       a.str(c.Media.Title),
			artist:      a.str(c.Media.Artist),
			active:      C.bool(c.Media.Active),
			playing:     C.bool(c.Media.Playing),
			state:       a.str(c.Media.State),
			has_art:     C.bool(c.Media.HasArt),
			art_gen:     C.uint64_t(c.Media.ArtGen),
			art_width:   C.int32_t(c.Media.Art.Width),
			art_height:  C.int32_t(c.Media.Art.Height),
			art_bgra:    a.bytes(c.Media.Art.BGRA),
			art_len:     C.int32_t(len(c.Media.Art.BGRA)),
			tint:        C.ui_rgb_t(c.Media.Tint),
			position:    C.float(c.Media.Position),
			prev_action: C.ui_action_state_t(c.Media.PrevAction),
			play_action: C.ui_action_state_t(c.Media.PlayAction),
			next_action: C.ui_action_state_t(c.Media.NextAction),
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
	sPtr, sDst := allocSlice[C.ui_section_t](a, len(p.Sections))
	for si, sec := range p.Sections {
		rPtr, rDst := allocSlice[C.ui_row_t](a, len(sec.Rows))
		for ri, row := range sec.Rows {
			cPtr, cDst := allocSlice[C.ui_card_t](a, len(row.Cells))
			for ci, cell := range row.Cells {
				cDst[ci] = marshalCard(a, cell)
			}
			rDst[ri] = C.ui_row_t{cells: cPtr, cell_count: C.int32_t(len(row.Cells))}
		}
		sDst[si] = C.ui_section_t{
			title:       a.str(sec.Title),
			large_title: C.bool(sec.LargeTitle),
			subtitle:    a.str(sec.Subtitle),
			rows:        rPtr,
			row_count:   C.int32_t(len(sec.Rows)),
		}
	}
	out.sections = sPtr
	out.section_count = C.int32_t(len(p.Sections))
	return out
}

func marshalSheet(a *cArena, s view.SheetView) C.ui_sheet_t {
	gt, gtn := marshalGraphLabels(a, s.GraphTimes)

	cPresets, pDst := allocSlice[*C.char](a, len(s.Presets))
	for i, p := range s.Presets {
		pDst[i] = a.str(p)
	}

	cSwatches, swDst := allocSlice[C.ui_rgb_t](a, len(s.Swatches))
	for i, sw := range s.Swatches {
		swDst[i] = C.ui_rgb_t(sw)
	}

	cTimeline, tlDst := allocSlice[C.ui_segment_t](a, len(s.Timeline))
	for i, seg := range s.Timeline {
		tlDst[i] = C.ui_segment_t{
			name:     a.str(seg.Name),
			start:    C.float(seg.Start),
			fraction: C.float(seg.Fraction),
			color:    C.ui_rgb_t(seg.Color),
		}
	}

	cDetails, dDst := allocSlice[C.ui_stat_row_t](a, len(s.Details))
	for i, d := range s.Details {
		dDst[i] = C.ui_stat_row_t{label: a.str(d.Label), value: a.str(d.Value)}
	}

	cHourly, hDst := allocSlice[C.ui_hour_t](a, len(s.Hourly))
	for i, h := range s.Hourly {
		hDst[i] = C.ui_hour_t{
			time:        a.str(h.Time),
			icon:        a.str(h.Icon),
			icon_color:  C.ui_rgb_t(h.IconColor),
			temperature: a.str(h.Temperature),
			rain_chance: C.float(h.RainChance),
		}
	}

	cDaily, dyDst := allocSlice[C.ui_day_t](a, len(s.Daily))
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
		power_action:     C.ui_action_state_t(s.PowerAction),
		level_action:     C.ui_action_state_t(s.LevelAction),
		preset_action:    C.ui_action_state_t(s.PresetAction),
		swatch_action:    C.ui_action_state_t(s.SwatchAction),
		preset_target:    C.int32_t(s.PresetTarget),
		swatch_target:    C.int32_t(s.SwatchTarget),
		action_error:     a.str(s.ActionError),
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
