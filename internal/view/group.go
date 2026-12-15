package view

import (
	"slices"

	"github.com/saanuregh/hapanel/internal/dashboard"
	"github.com/saanuregh/hapanel/internal/ha"
)

// groupSwitchDomains lists the domains whose entity can head a group card,
// giving it an on/off state; further ones in the group become toggles.
var groupSwitchDomains = []string{"light", "switch", "fan", "input_boolean"}

// buildGroupCard turns a grouped stack or grid of tiles into one GroupView:
// the first switch heads it, a lone graph is its headline, further switches
// are toggles, and the rest are stats (each drawing its own graph when >1).
func (c *Controller) buildGroupCard(page, section int, sec *dashboard.Section, cardIndices []int) CardView {
	var tiles []*dashboard.Tile
	for _, idx := range cardIndices {
		card := sec.Cards[idx]
		if card.Kind == dashboard.CardTile && card.Tile != nil {
			tiles = append(tiles, card.Tile)
		}
	}
	data := c.buildTiles(page, section, sec, cardIndices)

	isSwitch := func(at int) bool {
		return slices.Contains(groupSwitchDomains, ha.Domain(tiles[at].EntityID))
	}

	headerIdx := -1
	for at := range tiles {
		if isSwitch(at) {
			headerIdx = at
			break
		}
	}

	var graphs []int
	for at := range tiles {
		if at != headerIdx && tiles[at].TrendHours > 0 {
			graphs = append(graphs, at)
		}
	}
	headlineIdx := -1
	if len(graphs) == 1 {
		headlineIdx = graphs[0]
	}

	var toggles, stats []TileView
	for at := range tiles {
		if at == headerIdx || at == headlineIdx {
			continue
		}
		if isSwitch(at) {
			toggles = append(toggles, data[at])
		} else {
			stats = append(stats, data[at])
		}
	}

	var head TileView
	hasHeader := headerIdx >= 0
	if hasHeader {
		head = data[headerIdx]
	}

	var headline TileView
	hasHeadline := headlineIdx >= 0
	if hasHeadline {
		headline = data[headlineIdx]
	}

	var title string
	if hasHeader {
		title = head.Name
	} else if len(data) > 0 {
		title = data[0].Name
	}

	// A live reading already shows the card is on; a plain "On" under the name repeats it.
	if hasHeadline && head.On && head.Available && head.Value == "On" {
		head.Value = ""
	}

	firstCard := 0
	if len(cardIndices) > 0 {
		firstCard = cardIndices[0]
	}
	return CardView{
		Kind: CardGroup,
		Card: firstCard,
		Span: dashboard.Columns,
		Group: GroupView{
			Title:       title,
			Header:      head,
			HasHeader:   hasHeader,
			Headline:    headline,
			HasHeadline: hasHeadline,
			StatGraphs:  len(graphs) > 1,
			Toggles:     toggles,
			Stats:       stats,
		},
	}
}
