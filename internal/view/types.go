// Package view implements the pure-Go UI state machine, snapshot DTOs,
// dirty-diffing neighbor-page refresh, unified timer scheduler, and action routing.
package view

import (
	"github.com/saanuregh/hapanel/internal/art"
	"github.com/saanuregh/hapanel/internal/dashboard"
	"github.com/saanuregh/hapanel/internal/graph"
	"github.com/saanuregh/hapanel/internal/look"
	"github.com/saanuregh/hapanel/internal/sys"
)

// Renderer is the UI backend interface implemented by internal/ui and by fakeRenderer in tests.
type Renderer interface {
	SetStatus(status, message string)
	SetBackdrop(b BackdropView)
	SetClock(hour, minute, second int)
	SetStatsEnabled(enabled bool)
	SetStats(tiles []StatTileView)
	SetLayout(pages []PageView)
	UpdatePage(page int, p PageView)
	SetPageMoving(page int, moving bool)
	EvictPage(page int)
	ShowPage(page int)
	KeepPage(count int)
	SetSheet(open bool, s SheetView)
	SetMotion(lively, resting bool)
	SetBrightness(bright bool)
	SetAudioVolume(enabled bool, volume uint8, nightMuted bool)
	SetVolumeHUD(visible bool, volume uint8, nightMuted bool)
}

// EventKind identifies a UI event drained from the renderer.
type EventKind int

const (
	EventTap EventKind = iota
	EventHold
	EventHoldEntity
	EventCardAction
	EventPageChanged
	EventSheetClosed
	EventSheetToggle
	EventSheetLevel
	EventSheetPreset
	EventSheetSwatch
	EventStatsShownChanged
	EventTouched
	EventVolumeSet
	EventVolumeStep
	EventVolumeToggleMute
)

// Event is one user or lifecycle event produced by the renderer.
type Event struct {
	Kind    EventKind
	Page    int
	Section int
	Card    int
	Index   int
	Level   float32
	Name    string
	Value   string
	Shown   bool
}

// BackdropView holds the ambient sky gradient colours and night flag.
type BackdropView struct {
	Top    look.RGB
	Middle look.RGB
	Glow   look.RGB
	Night  bool
}

// StatTileView is one tile on the Panel stats page.
type StatTileView struct {
	Label string
	Value string
	Glyph string
	Tone  sys.StatTone
}

// PageView is the rendered snapshot of one Home Assistant dashboard page.
type PageView struct {
	Title    string
	Sections []SectionView
	Moving   bool
}

// SectionView is the rendered snapshot of one dashboard section.
type SectionView struct {
	Title      string
	LargeTitle bool
	Subtitle   string
	Rows       []RowView
}

// RowView is one horizontal row of cards inside a section.
type RowView struct {
	Cells []CardView
}

// CardKind selects which card payload is active in a CardView.
type CardKind int

const (
	CardTile CardKind = iota
	CardGroup
	CardWeather
	CardDistribution
	CardClock
	CardMedia
	CardCalendar
	CardTodo
)

// CardView is one cell in a RowView.
type CardView struct {
	Kind         CardKind
	Card         int
	Span         float32
	Start        float32
	Tile         TileView
	Group        GroupView
	Weather      WeatherView
	Distribution DistView
	Clock        ClockView
	Media        MediaView
	Calendar     CalendarView
	Todo         TodoView
}

// ActionState reports the visual feedback state of an in-flight or failed user action.
type ActionState = look.ActionState

const (
	ActionNone  = look.ActionNone
	ActionBusy  = look.ActionBusy
	ActionError = look.ActionError
)

// TileView is the rendered snapshot of a single-entity tile.
type TileView struct {
	Card       int
	Name       string
	Value      string
	Unit       string
	Icon       string
	Accent     look.RGB
	On         bool
	Available  bool
	Tappable   bool
	Level      float32
	Spin       float32
	Badge      string
	BadgeColor look.RGB
	Lamp       bool
	Vertical   bool
	Graph      graph.Curve
	HasGraph   bool
	Action     ActionState
	ActionMsg  string
}

// GroupView is the rendered snapshot of an auto-grouped tile stack or grid.
type GroupView struct {
	Title       string
	Header      TileView
	HasHeader   bool
	Headline    TileView
	HasHeadline bool
	StatGraphs  bool
	Toggles     []TileView
	Stats       []TileView
}

// WeatherView is the rendered snapshot of a weather-forecast card.
type WeatherView = look.WeatherData

// ClockView is the rendered snapshot of a digital or analog clock card.
type ClockView struct {
	Title      string
	Analog     bool
	Size       dashboard.ClockSize
	Seconds    bool
	TwelveHour bool
	Background bool
	Date       string
	Ticks      dashboard.ClockTicks
	Border     bool
}

// SegmentView is one slice of a distribution card.
type SegmentView struct {
	Entity   string
	Name     string
	Value    string
	Share    string
	Start    float32
	Fraction float32
	Color    look.RGB
}

// DistView is the rendered snapshot of a distribution card.
type DistView struct {
	Segments []SegmentView
}

// MediaView is the rendered snapshot of a media-control card.
type MediaView struct {
	Name       string
	Title      string
	Artist     string
	Active     bool
	Playing    bool
	State      string
	HasArt     bool
	ArtURL     string
	ArtGen     uint64
	Art        art.Shaped
	Tint       look.RGB
	Position   float32
	PrevAction ActionState
	PlayAction ActionState
	NextAction ActionState
}

// DayCellView is one day cell in a calendar month grid.
type DayCellView struct {
	Number   string
	InMonth  bool
	Today    bool
	Selected bool
	Dots     []look.RGB
}

// EventRowView is one event row in a calendar card's selected or upcoming list.
type EventRowView struct {
	Summary string
	Detail  string
	Color   look.RGB
}

// CalendarView is the rendered snapshot of a calendar card.
type CalendarView struct {
	Month    string
	Days     []DayCellView
	Heading  string
	Events   []EventRowView
	Upcoming []EventRowView
}

// TodoRowView is one open item row in a to-do card.
type TodoRowView struct {
	UID     string
	Summary string
	Due     string
	Late    bool
	Ticked  bool
	Action  ActionState
}

// TodoView is the rendered snapshot of a to-do list card.
type TodoView struct {
	Title string
	Open  string
	Items []TodoRowView
}

// SheetView is the rendered snapshot of an entity or weather detail sheet.
type SheetView = look.SheetData
