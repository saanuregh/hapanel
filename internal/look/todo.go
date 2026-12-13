package look

import (
	"fmt"
	"time"
)

// TodoItem is an item from a Home Assistant to-do list.
type TodoItem struct {
	UID     string
	Summary string
	Done    bool
	Due     *When
}

// ParseTodo reads a todo/item/subscribe event body in HA's order, skipping
// entries without a uid or summary.
func ParseTodo(event map[string]any) []TodoItem {
	raw, ok := event["items"].([]any)
	if !ok {
		return nil
	}
	var out []TodoItem
	for _, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		uid, ok := m["uid"].(string)
		if !ok {
			continue
		}
		summary, ok := m["summary"].(string)
		if !ok {
			continue
		}
		status, _ := m["status"].(string)
		var due *When
		if dueStr, ok := m["due"].(string); ok {
			if w, ok := ParseWhen(dueStr); ok {
				due = &w
			}
		}
		out = append(out, TodoItem{
			UID:     uid,
			Summary: summary,
			Done:    status == "completed",
			Due:     due,
		})
	}
	return out
}

// DueText formats a due date/time ("Due today", "Due Fri 27 Nov", "Due 17:30")
// and reports whether it is overdue relative to now.
func DueText(due When, now time.Time) (string, bool) {
	today := DateOf(now)
	if !due.IsTime {
		var text string
		switch due.Day {
		case today:
			text = "Due today"
		case today.AddDays(-1):
			text = "Due yesterday"
		case today.AddDays(1):
			text = "Due tomorrow"
		default:
			text = "Due " + ShortDate(due.Day)
		}
		return text, due.Day.Before(today)
	}
	clock := due.Time.Format("15:04")
	var text string
	if DateOf(due.Time) == today {
		text = fmt.Sprintf("Due %s", clock)
	} else {
		text = fmt.Sprintf("Due %s %s", ShortDate(DateOf(due.Time)), clock)
	}
	return text, due.Time.Before(now)
}
