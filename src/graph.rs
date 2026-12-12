//! Smooth line graphs as Slint `Path` commands in a `SIZE`×`SIZE` viewbox, which the UI stretches
//! to the graph's box.

use std::fmt::Write;

pub const SIZE: f64 = 1000.0;

#[derive(Debug, Clone, Default, PartialEq)]
pub struct Graph {
    pub line: String,
    /// The line closed along the bottom edge, for the fill under it.
    pub area: String,
    pub low: f64,
    pub high: f64,
    /// Each drawn point, 0..1 from the left and from the top.
    pub points: Vec<(f64, f64)>,
}

/// Time-weighted averages of a step series over `buckets` equal slices of `start..end`; each
/// value holds until the next. Slices before the first value are skipped.
pub fn buckets(series: &[(f64, f64)], start: f64, end: f64, buckets: usize) -> Vec<(f64, f64)> {
    if series.is_empty() || end <= start || buckets == 0 {
        return Vec::new();
    }
    let width = (end - start) / buckets as f64;
    let mut out = Vec::with_capacity(buckets);
    let mut next = 0;
    let mut held: Option<f64> = None;
    for bucket in 0..buckets {
        let from = start + width * bucket as f64;
        let to = from + width;
        let mut weighted = 0.0;
        let mut covered = 0.0;
        let mut at = from;
        while next < series.len() && series[next].0 < to {
            let (time, value) = series[next];
            if let Some(v) = held {
                let span = (time.max(from) - at).max(0.0);
                weighted += v * span;
                covered += span;
            }
            at = time.max(from);
            held = Some(value);
            next += 1;
        }
        if let Some(v) = held {
            weighted += v * (to - at);
            covered += to - at;
        }
        if covered > 0.0 {
            out.push((from + width / 2.0, weighted / covered));
        }
    }
    out
}

/// How a unit's values fill the graph's height.
#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub struct Scale {
    /// The smallest value range drawn, so a tiny change stays a small wiggle.
    pub min_span: f64,
    /// Whether the range always includes zero, as for power and energy.
    pub from_zero: bool,
}

pub fn scale_for(unit: &str) -> Scale {
    let min_span = |min_span| Scale {
        min_span,
        from_zero: false,
    };
    match unit {
        "%" | "µg/m³" | "V" => min_span(10.0),
        "°C" => min_span(2.0),
        "°F" => min_span(4.0),
        "W" | "kW" | "Wh" | "kWh" | "A" => Scale {
            min_span: 0.0,
            from_zero: true,
        },
        _ => Scale::default(),
    }
}

/// A smooth graph through `points` (x as time between `start` and `end`, y as value), with
/// `padding` of the height left free above and below, and the value range set by `scale`. None
/// with fewer than two points.
pub fn build(
    points: &[(f64, f64)],
    start: f64,
    end: f64,
    padding: f64,
    scale: Scale,
) -> Option<Graph> {
    if points.len() < 2 || end <= start {
        return None;
    }
    let low = points.iter().map(|p| p.1).fold(f64::INFINITY, f64::min);
    let high = points.iter().map(|p| p.1).fold(f64::NEG_INFINITY, f64::max);
    let mut bottom = if scale.from_zero { low.min(0.0) } else { low };
    let mut range = high - bottom;
    if range < scale.min_span {
        if !scale.from_zero {
            bottom = (low + high - scale.min_span) / 2.0;
        }
        range = scale.min_span;
    }
    // A flat series sits in the middle instead of on an edge.
    if range <= f64::EPSILON {
        bottom -= 1.0;
        range = 2.0;
    }
    let usable = 1.0 - 2.0 * padding;
    let scaled: Vec<(f64, f64)> = points
        .iter()
        .map(|&(x, y)| {
            (
                ((x - start) / (end - start)).clamp(0.0, 1.0),
                1.0 - padding - (y - bottom) / range * usable,
            )
        })
        .collect();
    let line = monotone_path(&scaled);
    let first = scaled[0].0 * SIZE;
    let last = scaled[scaled.len() - 1].0 * SIZE;
    let area = format!("{line} L {last:.1} {SIZE} L {first:.1} {SIZE} Z");
    Some(Graph {
        line,
        area,
        low,
        high,
        points: scaled,
    })
}

/// Fritsch–Carlson monotone cubic: smooth, and never overshoots the data between points.
fn monotone_path(points: &[(f64, f64)]) -> String {
    let n = points.len();
    let slopes: Vec<f64> = points
        .windows(2)
        .map(|w| {
            let dx = w[1].0 - w[0].0;
            if dx.abs() < f64::EPSILON {
                0.0
            } else {
                (w[1].1 - w[0].1) / dx
            }
        })
        .collect();
    let mut tangents = vec![0.0; n];
    tangents[0] = slopes[0];
    tangents[n - 1] = slopes[n - 2];
    for i in 1..n - 1 {
        tangents[i] = if slopes[i - 1] * slopes[i] <= 0.0 {
            0.0
        } else {
            (slopes[i - 1] + slopes[i]) / 2.0
        };
    }
    for i in 0..n - 1 {
        if slopes[i] == 0.0 {
            tangents[i] = 0.0;
            tangents[i + 1] = 0.0;
            continue;
        }
        let (a, b) = (tangents[i] / slopes[i], tangents[i + 1] / slopes[i]);
        let h = a.hypot(b);
        if h > 3.0 {
            tangents[i] = 3.0 / h * a * slopes[i];
            tangents[i + 1] = 3.0 / h * b * slopes[i];
        }
    }
    let p = |x: f64, y: f64| (x * SIZE, y * SIZE);
    let (x0, y0) = p(points[0].0, points[0].1);
    let mut path = format!("M {x0:.1} {y0:.1}");
    for i in 0..n - 1 {
        let (xa, ya) = points[i];
        let (xb, yb) = points[i + 1];
        let third = (xb - xa) / 3.0;
        let (c1x, c1y) = p(xa + third, ya + tangents[i] * third);
        let (c2x, c2y) = p(xb - third, yb - tangents[i + 1] * third);
        let (ex, ey) = p(xb, yb);
        let _ = write!(
            path,
            " C {c1x:.1} {c1y:.1} {c2x:.1} {c2y:.1} {ex:.1} {ey:.1}"
        );
    }
    path
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn buckets_are_time_weighted_and_hold_the_last_value() {
        // 10 until t=5, then 20: the first half-bucket averages, the second holds 20.
        let series = [(0.0, 10.0), (5.0, 20.0)];
        assert_eq!(
            buckets(&series, 0.0, 20.0, 2),
            vec![(5.0, 15.0), (15.0, 20.0)]
        );
        // Nothing before the first value.
        assert_eq!(buckets(&[(12.0, 3.0)], 0.0, 20.0, 2), vec![(15.0, 3.0)]);
        assert!(buckets(&[], 0.0, 1.0, 4).is_empty());
    }

    #[test]
    fn graph_spans_the_box_with_padding_and_closes_the_area() {
        let graph = build(
            &[(0.0, 1.0), (5.0, 3.0), (10.0, 2.0)],
            0.0,
            10.0,
            0.1,
            Scale::default(),
        )
        .unwrap();
        assert_eq!((graph.low, graph.high), (1.0, 3.0));
        assert_eq!(graph.points[0], (0.0, 0.9));
        assert!((graph.points[1].1 - 0.1).abs() < 1e-9);
        assert!(graph.line.starts_with("M 0.0 900.0 C"));
        assert!(graph.area.ends_with("L 1000.0 1000 L 0.0 1000 Z"));
        // Monotone: no control point above the peak between points 1 and 2.
        assert!(
            graph
                .line
                .split(' ')
                .filter_map(|v| v.parse::<f64>().ok())
                .all(|v| v >= 0.0)
        );
    }

    #[test]
    fn flat_series_sits_in_the_middle_and_short_ones_draw_nothing() {
        let graph = build(&[(0.0, 4.0), (1.0, 4.0)], 0.0, 1.0, 0.0, Scale::default()).unwrap();
        assert_eq!(graph.points, vec![(0.0, 0.5), (1.0, 0.5)]);
        assert_eq!(build(&[(0.0, 4.0)], 0.0, 1.0, 0.0, Scale::default()), None);
    }

    fn heights(points: &[(f64, f64)], scale: Scale) -> Vec<f64> {
        let graph = build(points, 0.0, 1.0, 0.0, scale).unwrap();
        graph.points.iter().map(|p| p.1).collect()
    }

    fn close(a: &[f64], b: &[f64]) -> bool {
        a.len() == b.len() && a.iter().zip(b).all(|(x, y)| (x - y).abs() < 1e-9)
    }

    #[test]
    fn scale_widens_small_ranges() {
        // One point of humidity in a 10-point span, centred on the data.
        let ys = heights(&[(0.0, 68.0), (1.0, 69.0)], scale_for("%"));
        assert!(close(&ys, &[0.55, 0.45]), "{ys:?}");
        // A range already wider than the minimum is drawn as it is.
        let ys = heights(&[(0.0, 20.0), (1.0, 25.0)], scale_for("°C"));
        assert!(close(&ys, &[1.0, 0.0]), "{ys:?}");
        // The labels keep the data's own extremes.
        let graph = build(&[(0.0, 68.0), (1.0, 69.0)], 0.0, 1.0, 0.0, scale_for("%")).unwrap();
        assert_eq!((graph.low, graph.high), (68.0, 69.0));
    }

    #[test]
    fn power_starts_at_zero() {
        let ys = heights(&[(0.0, 50.0), (1.0, 100.0)], scale_for("W"));
        assert!(close(&ys, &[0.5, 0.0]), "{ys:?}");
        // A flat reading spans 0..value; a flat zero still draws.
        let ys = heights(&[(0.0, 40.0), (1.0, 40.0)], scale_for("kWh"));
        assert!(close(&ys, &[0.0, 0.0]), "{ys:?}");
        let ys = heights(&[(0.0, 0.0), (1.0, 0.0)], scale_for("W"));
        assert!(ys.iter().all(|y| y.is_finite()), "{ys:?}");
    }

    #[test]
    fn default_scale_is_unchanged() {
        assert_eq!(scale_for("lx"), Scale::default());
        let ys = heights(&[(0.0, 1.0), (1.0, 2.0)], Scale::default());
        assert!(close(&ys, &[1.0, 0.0]), "{ys:?}");
        let ys = heights(&[(0.0, 7.0), (1.0, 7.0)], Scale::default());
        assert!(close(&ys, &[0.5, 0.5]), "{ys:?}");
    }
}
