//! A grid or stack card of tiles, drawn as one compact card.

use super::View;
use crate::dashboard::{COLUMNS, Card, Section, Tile};
use crate::entities::domain;
use crate::{CardData, CardKind, GroupData, TileData, format};

/// The domains whose entity can head a group card, giving it an on/off state; further ones in the
/// group become toggles.
const SWITCHES: [&str; 4] = ["light", "switch", "fan", "input_boolean"];

impl View {
    /// The group of `cards` (indices in `section`) as one card: the first switch heads it, a lone
    /// graph is its headline, further switches are toggles, and the rest are stats, each drawing its
    /// own graph when there are several.
    pub(super) fn group_card(&self, section: &Section, cards: &[usize]) -> CardData {
        let tiles: Vec<&Tile> = cards
            .iter()
            .filter_map(|&index| match &section.cards[index] {
                Card::Tile(tile) => Some(tile),
                _ => None,
            })
            .collect();
        let data = self.tiles(section, cards);
        let switch = |at: usize| SWITCHES.contains(&domain(&tiles[at].entity_id));
        let header = (0..tiles.len()).find(|&at| switch(at));
        let graphs: Vec<usize> = (0..tiles.len())
            .filter(|&at| Some(at) != header && tiles[at].trend_hours.is_some())
            .collect();
        let headline = (graphs.len() == 1).then(|| graphs[0]);
        let pick = |keep: &dyn Fn(usize) -> bool| -> Vec<TileData> {
            (0..tiles.len())
                .filter(|&at| Some(at) != header && Some(at) != headline && keep(at))
                .map(|at| data[at].clone())
                .collect()
        };
        let part = |at: Option<usize>| at.map(|at| data[at].clone()).unwrap_or_default();
        let title = header.or((!data.is_empty()).then_some(0));
        let mut head = part(header);
        // A live reading already shows the card is on; a plain "On" under the name repeats it.
        if headline.is_some() && head.on && head.available && head.value == "On" {
            head.value = "".into();
        }
        CardData {
            kind: CardKind::Group,
            card: cards.first().map_or(0, |&index| index as i32),
            span: COLUMNS,
            group: GroupData {
                title: part(title).name,
                header: head,
                has_header: header.is_some(),
                headline: part(headline),
                has_headline: headline.is_some(),
                stat_graphs: graphs.len() > 1,
                toggles: format::model(pick(&switch)),
                stats: format::model(pick(&|at| !switch(at))),
            },
            ..CardData::default()
        }
    }
}
