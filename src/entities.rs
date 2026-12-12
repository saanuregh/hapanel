use std::collections::{BTreeSet, HashMap};

use serde_json::{Map, Value};

/// "light.desk" → "light".
pub fn domain(entity_id: &str) -> &str {
    entity_id.split('.').next().unwrap_or_default()
}

#[derive(Debug, Clone, PartialEq)]
pub struct EntityState {
    pub state: String,
    pub attributes: Map<String, Value>,
    /// When the state last changed, in seconds since the Unix epoch; 0 when HA didn't say.
    pub last_changed: f64,
}

/// A state or history value as a finite number, if it is one.
pub fn numeric(value: &str) -> Option<f64> {
    value.parse::<f64>().ok().filter(|v| v.is_finite())
}

impl EntityState {
    pub fn attribute(&self, name: &str) -> Option<&Value> {
        self.attributes.get(name)
    }

    pub fn number(&self, name: &str) -> Option<f64> {
        self.attribute(name).and_then(Value::as_f64)
    }

    pub fn text(&self, name: &str) -> Option<&str> {
        self.attribute(name).and_then(Value::as_str)
    }

    pub fn numeric(&self) -> Option<f64> {
        numeric(&self.state)
    }

    #[cfg(test)]
    pub fn fake(state: &str, attributes: Value) -> Self {
        Self {
            state: state.into(),
            attributes: attributes.as_object().cloned().unwrap_or_default(),
            last_changed: 0.0,
        }
    }
}

#[derive(Debug, Clone, Default)]
pub struct Entities(HashMap<String, EntityState>);

impl Entities {
    pub fn new() -> Self {
        Self::default()
    }

    pub fn get(&self, entity_id: &str) -> Option<&EntityState> {
        self.0.get(entity_id)
    }

    pub fn apply(&mut self, event: &Value, replace: bool) -> Vec<String> {
        let mut touched = BTreeSet::new();
        if replace {
            touched.extend(self.0.drain().map(|(id, _)| id));
        }

        if let Some(added) = event.get("a").and_then(Value::as_object) {
            for (id, entry) in added {
                let Some(state) = entry.get("s").and_then(Value::as_str) else {
                    continue;
                };
                let attributes = entry
                    .get("a")
                    .and_then(Value::as_object)
                    .cloned()
                    .unwrap_or_default();
                self.0.insert(
                    id.clone(),
                    EntityState {
                        state: state.to_owned(),
                        attributes,
                        last_changed: entry.get("lc").and_then(Value::as_f64).unwrap_or(0.0),
                    },
                );
                touched.insert(id.clone());
            }
        }

        if let Some(removed) = event.get("r").and_then(Value::as_array) {
            for id in removed.iter().filter_map(Value::as_str) {
                if self.0.remove(id).is_some() {
                    touched.insert(id.to_owned());
                }
            }
        }

        if let Some(changes) = event.get("c").and_then(Value::as_object) {
            for (id, change) in changes {
                let Some(entity) = self.0.get_mut(id) else {
                    continue;
                };
                let before = entity.clone();
                if let Some(plus) = change.get("+") {
                    if let Some(state) = plus.get("s").and_then(Value::as_str) {
                        entity.state = state.to_owned();
                    }
                    if let Some(time) = plus.get("lc").and_then(Value::as_f64) {
                        entity.last_changed = time;
                    }
                    if let Some(attributes) = plus.get("a").and_then(Value::as_object) {
                        entity
                            .attributes
                            .extend(attributes.iter().map(|(k, v)| (k.clone(), v.clone())));
                    }
                }
                if let Some(names) = change
                    .get("-")
                    .and_then(|minus| minus.get("a"))
                    .and_then(Value::as_array)
                {
                    for name in names.iter().filter_map(Value::as_str) {
                        entity.attributes.remove(name);
                    }
                }
                if *entity != before {
                    touched.insert(id.clone());
                }
            }
        }

        touched.into_iter().collect()
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    fn seeded() -> Entities {
        let mut entities = Entities::new();
        entities.apply(
            &json!({"a": {
                "light.desk": {"s": "on", "a": {"brightness": 100, "friendly_name": "Desk"}, "c": "x", "lc": 1.0},
                "switch.fan": {"s": "off", "a": {}, "c": {"id": "y"}, "lu": 2.0}
            }}),
            true,
        );
        entities
    }

    #[test]
    fn first_event_with_replace_adds_entities() {
        let entities = seeded();
        let desk = entities.get("light.desk").unwrap();
        assert_eq!(desk.state, "on");
        assert_eq!(desk.attributes["brightness"], json!(100));
        assert_eq!(desk.last_changed, 1.0);
        assert_eq!(entities.get("switch.fan").unwrap().state, "off");
    }

    #[test]
    fn change_sets_state_and_merges_attributes() {
        let mut entities = seeded();
        let changed = entities.apply(
            &json!({"c": {"light.desk": {"+": {"s": "off", "lc": 9.5, "a": {"brightness": 0, "color_mode": "hs"}}}}}),
            false,
        );
        assert_eq!(changed, vec!["light.desk"]);
        let desk = entities.get("light.desk").unwrap();
        assert_eq!(desk.state, "off");
        assert_eq!(desk.attributes["brightness"], json!(0));
        assert_eq!(desk.attributes["color_mode"], json!("hs"));
        assert_eq!(desk.last_changed, 9.5);
        assert_eq!(desk.attributes["friendly_name"], json!("Desk"));
    }

    #[test]
    fn change_removes_attributes() {
        let mut entities = seeded();
        entities.apply(
            &json!({"c": {"light.desk": {"-": {"a": ["brightness"]}}}}),
            false,
        );
        let desk = entities.get("light.desk").unwrap();
        assert!(!desk.attributes.contains_key("brightness"));
        assert_eq!(desk.state, "on");
    }

    #[test]
    fn removal_drops_entity() {
        let mut entities = seeded();
        let changed = entities.apply(&json!({"r": ["switch.fan"]}), false);
        assert_eq!(changed, vec!["switch.fan"]);
        assert!(entities.get("switch.fan").is_none());
        assert!(entities.get("light.desk").is_some());
    }

    #[test]
    fn change_for_unknown_id_is_ignored() {
        let mut entities = seeded();
        let changed = entities.apply(&json!({"c": {"light.ghost": {"+": {"s": "on"}}}}), false);
        assert!(changed.is_empty());
        assert!(entities.get("light.ghost").is_none());
    }

    #[test]
    fn replace_after_reconnect_drops_stale_ids() {
        let mut entities = seeded();
        let changed = entities.apply(&json!({"a": {"sensor.temp": {"s": "21", "a": {}}}}), true);
        assert_eq!(changed, vec!["light.desk", "sensor.temp", "switch.fan"]);
        assert!(entities.get("light.desk").is_none());
        assert!(entities.get("switch.fan").is_none());
        assert_eq!(entities.get("sensor.temp").unwrap().state, "21");
    }

    #[test]
    fn returns_sorted_deduplicated_ids() {
        let mut entities = seeded();
        let changed = entities.apply(
            &json!({
                "a": {"sensor.b": {"s": "1", "a": {}}},
                "c": {"sensor.b": {"+": {"s": "2"}}, "light.desk": {"+": {"s": "off"}}},
                "r": ["switch.fan"]
            }),
            false,
        );
        assert_eq!(changed, vec!["light.desk", "sensor.b", "switch.fan"]);
        assert_eq!(entities.get("sensor.b").unwrap().state, "2");
    }

    #[test]
    fn malformed_parts_are_skipped() {
        let mut entities = seeded();
        let changed = entities.apply(
            &json!({
                "a": {"bad.one": "nope", "bad.two": {"s": 5}, "good.one": {"s": "x"}},
                "r": [1, "light.desk"],
                "c": {"switch.fan": {"+": {"s": 3, "a": []}, "-": {"a": "x"}}}
            }),
            false,
        );
        assert_eq!(changed, vec!["good.one", "light.desk"]);
        assert!(entities.get("good.one").unwrap().attributes.is_empty());
        assert_eq!(entities.get("switch.fan").unwrap().state, "off");
        assert!(entities.apply(&json!("garbage"), false).is_empty());
    }
}
