package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/saanuregh/hapanel/internal/dashboard"
	"github.com/saanuregh/hapanel/internal/ha"
	"github.com/saanuregh/hapanel/internal/icons"
	"github.com/saanuregh/hapanel/internal/sys"
	"github.com/saanuregh/hapanel/internal/ui"
	"github.com/saanuregh/hapanel/internal/view"
)

const (
	shotWidth  = 1080
	shotHeight = 2246
	shotScale  = 2.5
)

func readJSON(dir, name string) any {
	path := filepath.Join(dir, name)
	raw, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", path, err)
		os.Exit(1)
	}
	var val any
	if err := json.Unmarshal(raw, &val); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", path, err)
		os.Exit(1)
	}
	return val
}

func fixedNow() time.Time {
	if text := os.Getenv("SCREENSHOT_NOW"); text != "" {
		t, err := time.Parse(time.RFC3339, text)
		if err != nil {
			fmt.Fprintf(os.Stderr, "SCREENSHOT_NOW=%q: %v\n", text, err)
			os.Exit(1)
		}
		return t.In(time.Local)
	}
	return time.Now()
}

func parseSeconds(raw any) float64 {
	s, ok := raw.(string)
	if !ok || s == "" {
		return 0
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return 0
	}
	return float64(t.UnixMilli()) / 1000.0
}

func demoStats() []view.StatTileView {
	cpu := float32(14.0)
	memUsed := uint64(1840)
	memTotal := uint64(5526)
	cpuC := float32(74.0)
	wifi := uint8(24)
	uptime := uint64(3*86400 + 4*3600)
	appMem := uint64(117)
	batC := float32(33.0)
	rows := sys.Rows(sys.Stats{
		CPUPercent:     &cpu,
		MemoryUsedMiB:  &memUsed,
		MemoryTotalMiB: &memTotal,
		CPUCelsius:     &cpuC,
		WiFiPercent:    &wifi,
		UptimeSeconds:  &uptime,
		AppMemoryMiB:   &appMem,
	}, &sys.Battery{
		Percent:  82,
		Charging: true,
		Celsius:  &batC,
	}, true)
	tiles := make([]view.StatTileView, len(rows))
	for i, r := range rows {
		glyph, _ := icons.Glyph(r.Icon)
		tiles[i] = view.StatTileView{
			Label: r.Label,
			Value: r.Value,
			Glyph: glyph,
			Tone:  r.Tone,
		}
	}
	return tiles
}

func main() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	args := os.Args
	if len(args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: screenshot <dir> <out.png> [entity_id | weather | stats | held:p,s,c | page:N | action:p,s,c,name,value] [seconds]")
		os.Exit(2)
	}
	dir := args[1]
	outPath := args[2]
	sheetSpec := ""
	if len(args) > 3 {
		sheetSpec = args[3]
	}
	runFor := 3.0
	if len(args) > 4 {
		if v, err := strconv.ParseFloat(args[4], 64); err == nil {
			runFor = v
		}
	}

	panel, err := ui.New(shotWidth, shotHeight, shotScale, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "screenshot: %v\n", err)
		os.Exit(1)
	}
	defer panel.Close()

	nowVal := fixedNow()
	cmds := make(chan ha.Command, 64)
	ctrl := view.NewController(panel, cmds, view.WithClock(func() time.Time { return nowVal }), view.WithStats(true, "", ""))

	layout, layoutErr := dashboard.ParseLayoutValue(readJSON(dir, "config.json"))
	ids := make(map[string]struct{})
	var layoutPtr *dashboard.Layout
	var layoutErrPtr *dashboard.LayoutError
	if layoutErr == nil {
		layoutPtr = &layout
		for _, id := range layout.EntityIDs() {
			ids[id] = struct{}{}
		}
	} else if le, ok := layoutErr.(*dashboard.LayoutError); ok {
		layoutErrPtr = le
	}
	ctrl.Apply(ha.Update{
		Kind:      ha.UpdateLayout,
		Layout:    layoutPtr,
		LayoutErr: layoutErrPtr,
	})

	allStatesRaw := readJSON(dir, "states.json")
	var changes []ha.EntityChange
	pictures := make(map[string]string)
	if arr, ok := allStatesRaw.([]any); ok {
		for _, item := range arr {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			id, _ := m["entity_id"].(string)
			if _, wanted := ids[id]; !wanted {
				continue
			}
			stateStr, _ := m["state"].(string)
			attrs, _ := m["attributes"].(map[string]any)
			if attrs == nil {
				attrs = map[string]any{}
			}
			if pic, ok := attrs["entity_picture"].(string); ok && pic != "" {
				pictures[id] = pic
			}
			st := &ha.EntityState{
				State:       stateStr,
				Attributes:  attrs,
				LastChanged: parseSeconds(m["last_changed"]),
			}
			changes = append(changes, ha.EntityChange{EntityID: id, State: st})
		}
	}
	ctrl.Apply(ha.Update{Kind: ha.UpdateStates, States: changes})

	history := ha.ParseHistory(readJSON(dir, "history.json"))
	ctrl.Apply(ha.Update{Kind: ha.UpdateHistory, History: history})

	if fMap, ok := readJSON(dir, "forecasts.json").(map[string]any); ok {
		for entityID, kindsRaw := range fMap {
			kinds, ok := kindsRaw.(map[string]any)
			if !ok {
				continue
			}
			for kindKey, evRaw := range kinds {
				ev, ok := evRaw.(map[string]any)
				if !ok {
					continue
				}
				fk := dashboard.ForecastDaily
				if kindKey == "hourly" {
					fk = dashboard.ForecastHourly
				}
				ctrl.Apply(ha.Update{
					Kind:         ha.UpdateForecast,
					EntityID:     entityID,
					ForecastKind: fk,
					Forecast:     ev,
				})
			}
		}
	}

	if _, err := os.Stat(filepath.Join(dir, "lists.json")); err == nil {
		if lMap, ok := readJSON(dir, "lists.json").(map[string]any); ok {
			for entityID, bodyRaw := range lMap {
				body, ok := bodyRaw.(map[string]any)
				if !ok {
					continue
				}
				if strings.HasPrefix(entityID, "todo.") {
					ctrl.Apply(ha.Update{
						Kind:     ha.UpdateTodoItems,
						EntityID: entityID,
						Items:    body,
					})
				} else {
					ctrl.Apply(ha.Update{
						Kind:     ha.UpdateCalendarEvents,
						EntityID: entityID,
						Events:   body,
					})
				}
			}
		}
	}

	for id, picURL := range pictures {
		for _, ext := range []string{"jpg", "png"} {
			artPath := filepath.Join(dir, "art", id+"."+ext)
			if raw, err := os.ReadFile(artPath); err == nil {
				ctrl.Apply(ha.Update{
					Kind:     ha.UpdateArt,
					EntityID: id,
					ArtURL:   picURL,
					ArtBytes: raw,
				})
				break
			}
		}
	}

	panel.Advance(500)
	ctrl.Tick(nowVal)

	drainCmds := func() {
		for len(cmds) > 0 {
			<-cmds
		}
	}

	switch {
	case sheetSpec == "weather":
		ctrl.HandleEvent(view.Event{Kind: view.EventHold, Page: 0, Section: 0, Card: 0})
	case sheetSpec == "stats":
		ctrl.ShowPage(ctrl.PageCount() - 1)
		panel.SetStats(demoStats())
	case strings.HasPrefix(sheetSpec, "held:"):
		parts := strings.Split(sheetSpec[5:], ",")
		if len(parts) == 3 {
			p, _ := strconv.Atoi(parts[0])
			s, _ := strconv.Atoi(parts[1])
			c, _ := strconv.Atoi(parts[2])
			ctrl.HandleEvent(view.Event{Kind: view.EventHold, Page: p, Section: s, Card: c})
			ctrl.Apply(ha.Update{Kind: ha.UpdateHistory, History: history})
		}
	case strings.HasPrefix(sheetSpec, "page:"):
		p, _ := strconv.Atoi(sheetSpec[5:])
		ctrl.ShowPage(p)
	case strings.HasPrefix(sheetSpec, "action:"):
		parts := strings.Split(sheetSpec[7:], ",")
		if len(parts) == 5 {
			p, _ := strconv.Atoi(parts[0])
			s, _ := strconv.Atoi(parts[1])
			c, _ := strconv.Atoi(parts[2])
			ctrl.ShowPage(p)
			panel.Advance(500)
			ctrl.HandleEvent(view.Event{
				Kind:    view.EventCardAction,
				Page:    p,
				Section: s,
				Card:    c,
				Name:    parts[3],
				Value:   parts[4],
			})
		}
	case sheetSpec == "demo-actions-home":
		drainCmds()
		ctrl.HandleEvent(view.Event{Kind: view.EventTap, Page: 0, Section: 1, Card: 0})
		ctrl.HandleEvent(view.Event{Kind: view.EventTap, Page: 0, Section: 1, Card: 1})
		ctrl.HandleEvent(view.Event{Kind: view.EventTap, Page: 0, Section: 1, Card: 3})
		_, _, c3 := <-cmds, <-cmds, <-cmds
		nowVal = nowVal.Add(300 * time.Millisecond)
		ctrl.Tick(nowVal)
		ctrl.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: c3.ActionID, ActionOK: false, ActionErr: "Device unreachable"})
	case sheetSpec == "demo-actions-media":
		ctrl.ShowPage(1)
		panel.Advance(300)
		drainCmds()
		ctrl.HandleEvent(view.Event{Kind: view.EventCardAction, Page: 1, Section: 0, Card: 0, Name: "media", Value: "media_play_pause"})
		ctrl.HandleEvent(view.Event{Kind: view.EventCardAction, Page: 1, Section: 0, Card: 3, Name: "done", Value: "1"})
		ctrl.HandleEvent(view.Event{Kind: view.EventCardAction, Page: 1, Section: 0, Card: 3, Name: "done", Value: "2"})
		_, _, c3 := <-cmds, <-cmds, <-cmds
		nowVal = nowVal.Add(300 * time.Millisecond)
		ctrl.Tick(nowVal)
		ctrl.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: c3.ActionID, ActionOK: false, ActionErr: "Failed"})
	case sheetSpec == "demo-actions-sheet":
		ctrl.HandleEvent(view.Event{Kind: view.EventHold, Page: 0, Section: 1, Card: 0})
		ctrl.Apply(ha.Update{Kind: ha.UpdateHistory, History: history})
		panel.Advance(300)
		drainCmds()
		ctrl.HandleEvent(view.Event{Kind: view.EventSheetToggle})
		ctrl.HandleEvent(view.Event{Kind: view.EventSheetLevel, Level: 0.71})
		ctrl.HandleEvent(view.Event{Kind: view.EventSheetSwatch, Index: 5})
		drainCmds()
		nowVal = nowVal.Add(300 * time.Millisecond)
		ctrl.Tick(nowVal)
	case sheetSpec != "":
		ctrl.HandleEvent(view.Event{Kind: view.EventHoldEntity, Name: sheetSpec})
		ctrl.Apply(ha.Update{Kind: ha.UpdateHistory, History: history})
	}

	advanceMs := uint32(runFor * 1000)
	if advanceMs < 20 {
		advanceMs = 20
	}
	panel.Advance(advanceMs)

	pngBytes, err := panel.CapturePNG()
	if err != nil {
		fmt.Fprintf(os.Stderr, "screenshot capture: %v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile(outPath, pngBytes, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", outPath, err)
		os.Exit(1)
	}
}
