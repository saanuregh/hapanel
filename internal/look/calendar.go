package look

import (
	"fmt"
	"sort"
	"time"
)

// Date is a calendar date without time-of-day or timezone.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// DateOf extracts the local calendar date of t.
func DateOf(t time.Time) Date {
	return Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}
}

// Weekday returns the day of the week for d.
func (d Date) Weekday() time.Weekday {
	return time.Date(d.Year, d.Month, d.Day, 12, 0, 0, 0, time.UTC).Weekday()
}

// AddDays returns d shifted by n calendar days.
func (d Date) AddDays(n int) Date {
	return DateOf(time.Date(d.Year, d.Month, d.Day+n, 12, 0, 0, 0, time.UTC))
}

// Before reports whether d is strictly earlier than other.
func (d Date) Before(other Date) bool {
	if d.Year != other.Year {
		return d.Year < other.Year
	}
	if d.Month != other.Month {
		return d.Month < other.Month
	}
	return d.Day < other.Day
}

// When represents either a whole calendar day or a specific local instant.
type When struct {
	IsTime bool
	Day    Date
	Time   time.Time
}

// DayWhen constructs a whole-day When.
func DayWhen(d Date) When {
	return When{IsTime: false, Day: d}
}

// AtWhen constructs a timed When in local time.
func AtWhen(t time.Time) When {
	return When{IsTime: true, Time: t.Local()}
}

// CalendarEvent is a single event from a Home Assistant calendar.
type CalendarEvent struct {
	Calendar int
	Summary  string
	Start    When
	// End is exclusive for all-day events, matching HA.
	End When
}

// ParseCalendar parses a calendar/event/subscribe event body. All events start
// with Calendar = 0; malformed entries are skipped.
func ParseCalendar(event map[string]any) []CalendarEvent {
	raw, ok := event["events"].([]any)
	if !ok {
		return nil
	}
	var out []CalendarEvent
	for _, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		summary, ok := m["summary"].(string)
		if !ok {
			continue
		}
		startStr, ok := m["start"].(string)
		if !ok {
			continue
		}
		endStr, ok := m["end"].(string)
		if !ok {
			continue
		}
		start, ok := ParseWhen(startStr)
		if !ok {
			continue
		}
		end, ok := ParseWhen(endStr)
		if !ok {
			continue
		}
		out = append(out, CalendarEvent{
			Calendar: 0,
			Summary:  summary,
			Start:    start,
			End:      end,
		})
	}
	return out
}

// ParseWhen parses a date ("2026-11-27") or an RFC 3339 timestamp into a When.
func ParseWhen(text string) (When, bool) {
	if len(text) == 10 {
		if d, err := time.Parse("2006-01-02", text); err == nil {
			return DayWhen(DateOf(d)), true
		}
	}
	t, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return When{}, false
	}
	return AtWhen(t), true
}

// FirstOfMonth returns the 1st of day's month.
func FirstOfMonth(day Date) Date {
	return Date{Year: day.Year, Month: day.Month, Day: 1}
}

// ShortDate formats a date as "Fri 27 Nov".
func ShortDate(day Date) string {
	return time.Date(day.Year, day.Month, day.Day, 12, 0, 0, 0, time.UTC).Format("Mon 2 Jan")
}

// GridStart returns the first day of the Sunday-first month grid for month.
func GridStart(month Date) Date {
	first := FirstOfMonth(month)
	return first.AddDays(-int(first.Weekday()))
}

// GridDays returns the number of cells in month's Sunday-first grid (28, 35, or 42).
func GridDays(month Date) int {
	first := FirstOfMonth(month)
	leading := int(first.Weekday())
	firstUTC := time.Date(first.Year, first.Month, 1, 12, 0, 0, 0, time.UTC)
	nextUTC := time.Date(first.Year, first.Month+1, 1, 12, 0, 0, 0, time.UTC)
	length := int(nextUTC.Sub(firstUTC).Hours() / 24)
	return ((leading + length + 6) / 7) * 7
}

// LocalMidnight returns when day starts in local time: 00:00, or 01:00 if DST skips midnight.
func LocalMidnight(day Date) time.Time {
	t := time.Date(day.Year, day.Month, day.Day, 0, 0, 0, 0, time.Local)
	if t.Year() != day.Year || t.Month() != day.Month || t.Day() != day.Day {
		return time.Date(day.Year, day.Month, day.Day, 1, 0, 0, 0, time.Local)
	}
	return t
}

func startTime(w When) time.Time {
	if w.IsTime {
		return w.Time
	}
	return LocalMidnight(w.Day)
}

func dayOfWhen(w When) Date {
	if w.IsTime {
		return DateOf(w.Time)
	}
	return w.Day
}

// OnDay returns the events occurring on day: all-day events first, then sorted by start.
func OnDay(events []CalendarEvent, day Date) []CalendarEvent {
	dayStart := LocalMidnight(day)
	nextStart := LocalMidnight(day.AddDays(1))
	var found []CalendarEvent
	for _, ev := range events {
		if !ev.Start.IsTime && !ev.End.IsTime {
			if !day.Before(ev.Start.Day) && day.Before(ev.End.Day) {
				found = append(found, ev)
			}
			continue
		}
		s := startTime(ev.Start)
		e := startTime(ev.End)
		if s.Before(nextStart) && (e.After(dayStart) || (s.Equal(e) && !s.Before(dayStart))) {
			found = append(found, ev)
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].Start.IsTime != found[j].Start.IsTime {
			return !found[i].Start.IsTime
		}
		return startTime(found[i].Start).Before(startTime(found[j].Start))
	})
	return found
}

// Upcoming returns the first count events starting after today, ordered by start.
func Upcoming(events []CalendarEvent, now time.Time, count int) []CalendarEvent {
	tomorrow := LocalMidnight(DateOf(now).AddDays(1))
	var found []CalendarEvent
	for _, ev := range events {
		if !startTime(ev.Start).Before(tomorrow) {
			found = append(found, ev)
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		return startTime(found[i].Start).Before(startTime(found[j].Start))
	})
	if len(found) > count {
		found = found[:count]
	}
	return found
}

// EventDetail formats "All day · Family" or "17:30 – 18:15 · Personal",
// prefixed with "Fri 27 Nov · " when withDate is true.
func EventDetail(ev CalendarEvent, calendarName string, withDate bool) string {
	var times string
	switch {
	case ev.Start.IsTime && ev.End.IsTime:
		times = fmt.Sprintf("%s – %s", ev.Start.Time.Format("15:04"), ev.End.Time.Format("15:04"))
	case ev.Start.IsTime:
		times = ev.Start.Time.Format("15:04")
	default:
		times = "All day"
	}
	if withDate {
		return fmt.Sprintf("%s · %s · %s", ShortDate(dayOfWhen(ev.Start)), times, calendarName)
	}
	return fmt.Sprintf("%s · %s", times, calendarName)
}
