//! Shapes decoded album art for the media card. Rounding and the fade are baked into the pixels
//! because a rounded `clip` costs a screen-sized GPU texture.

pub struct Shaped {
    pub width: u32,
    pub height: u32,
    pub rgba: Vec<u8>,
    pub tint: [u8; 3],
}

/// The card's text colour, #f3f4f7; the tint is darkened until this reads on it.
const TEXT: [u8; 3] = [0xf3, 0xf4, 0xf7];
const MIN_CONTRAST: f64 = 4.5;
/// The largest side kept: the 124 px art box at the panel's 2.5 scale. Bigger art costs memory
/// and a bigger GPU texture for no visible gain.
const MAX_SIDE: u32 = 320;

/// Centre-crops straight RGBA8 art to a square no bigger than `MAX_SIDE`, fades its left 60 % in,
/// cuts its right corners and picks a tint that keeps the text readable. Bad input gives an empty
/// result.
pub fn shape(rgba: &[u8], width: u32, height: u32) -> Shaped {
    let empty = Shaped {
        width: 0,
        height: 0,
        rgba: Vec::new(),
        tint: [0, 0, 0],
    };
    let (w, h) = (width as usize, height as usize);
    if w == 0 || h == 0 || w.checked_mul(h).and_then(|n| n.checked_mul(4)) != Some(rgba.len()) {
        return empty;
    }
    let (square, side) = square(rgba, w, h);
    let fade_width = 0.6 * side as f32;
    let radius = side as f32 * 20.0 / 124.0;
    let corner = radius.ceil() as usize;
    let mut out = Vec::with_capacity(side * side * 4);
    let mut sums = [0u64; 3];
    for y in 0..side {
        let row = y * side * 4;
        for (x, pixel) in square[row..row + side * 4]
            .as_chunks::<4>()
            .0
            .iter()
            .enumerate()
        {
            for (sum, &channel) in sums.iter_mut().zip(pixel) {
                *sum += u64::from(channel);
            }
            let mut factor = ((x as f32 + 0.5) / fade_width).min(1.0);
            if x + corner >= side && (y < corner || y + corner >= side) {
                let centre_x = side as f32 - radius;
                let centre_y = if y < corner {
                    radius
                } else {
                    side as f32 - radius
                };
                let dx = (x as f32 + 0.5 - centre_x).max(0.0);
                let dy = if y < corner {
                    (centre_y - (y as f32 + 0.5)).max(0.0)
                } else {
                    (y as f32 + 0.5 - centre_y).max(0.0)
                };
                factor *= (radius - dx.hypot(dy) + 0.5).clamp(0.0, 1.0);
            }
            let alpha = (f32::from(pixel[3]) * factor).round() as u8;
            out.extend_from_slice(&[pixel[0], pixel[1], pixel[2], alpha]);
        }
    }
    let count = (side * side) as u64;
    let average = sums.map(|sum| ((sum + count / 2) / count) as u8);
    Shaped {
        width: side as u32,
        height: side as u32,
        rgba: out,
        tint: readable(average),
    }
}

/// The centred square of `rgba`, box-averaged down to `MAX_SIDE` when larger, and its side.
fn square(rgba: &[u8], w: usize, h: usize) -> (Vec<u8>, usize) {
    let crop = w.min(h);
    let (left, top) = ((w - crop) / 2, (h - crop) / 2);
    let side = crop.min(MAX_SIDE as usize);
    let mut out = Vec::with_capacity(side * side * 4);
    // Output pixel i covers source pixels span(i).0 .. span(i).1 along each axis.
    let span = |i: usize| {
        (
            i * crop / side,
            ((i + 1) * crop / side).max(i * crop / side + 1),
        )
    };
    for y in 0..side {
        let (y0, y1) = span(y);
        for x in 0..side {
            let (x0, x1) = span(x);
            let mut sums = [0u32; 4];
            for sy in y0..y1 {
                let row = ((top + sy) * w + left) * 4;
                for pixel in rgba[row + x0 * 4..row + x1 * 4].as_chunks::<4>().0 {
                    for (sum, &channel) in sums.iter_mut().zip(pixel) {
                        *sum += u32::from(channel);
                    }
                }
            }
            let count = ((y1 - y0) * (x1 - x0)) as u32;
            out.extend(sums.map(|sum| ((sum + count / 2) / count) as u8));
        }
    }
    (out, side)
}

/// Scales `colour` toward black in 10 % steps until `TEXT` reaches `MIN_CONTRAST` on it.
fn readable(colour: [u8; 3]) -> [u8; 3] {
    let mut tint = colour;
    let mut scale = 1.0f64;
    while contrast(TEXT, tint) < MIN_CONTRAST && tint != [0, 0, 0] {
        scale *= 0.9;
        tint = colour.map(|channel| (f64::from(channel) * scale).round() as u8);
    }
    tint
}

/// WCAG 2 contrast ratio between two sRGB colours.
fn contrast(a: [u8; 3], b: [u8; 3]) -> f64 {
    let (la, lb) = (luminance(a), luminance(b));
    (la.max(lb) + 0.05) / (la.min(lb) + 0.05)
}

/// WCAG 2 relative luminance.
fn luminance(colour: [u8; 3]) -> f64 {
    let [r, g, b] = colour.map(|channel| {
        let c = f64::from(channel) / 255.0;
        if c <= 0.04045 {
            c / 12.92
        } else {
            ((c + 0.055) / 1.055).powf(2.4)
        }
    });
    0.2126 * r + 0.7152 * g + 0.0722 * b
}

#[cfg(test)]
mod tests {
    use super::*;

    fn solid(side: u32, colour: [u8; 3]) -> Vec<u8> {
        (0..side * side)
            .flat_map(|_| [colour[0], colour[1], colour[2], 255])
            .collect()
    }

    fn alpha(shaped: &Shaped, x: u32, y: u32) -> u8 {
        shaped.rgba[((y * shaped.width + x) * 4 + 3) as usize]
    }

    #[test]
    fn crops_to_the_centred_square() {
        let mut rgba = Vec::new();
        for _y in 0..2 {
            for x in 0..4u8 {
                rgba.extend([x * 10, 0, 0, 255]);
            }
        }
        let shaped = shape(&rgba, 4, 2);
        assert_eq!((shaped.width, shaped.height), (2, 2));
        assert_eq!(shaped.rgba[0], 10);
        assert_eq!(shaped.rgba[4], 20);
    }

    #[test]
    fn fades_the_left_and_keeps_the_right_opaque() {
        let shaped = shape(&solid(124, [200, 100, 50]), 124, 124);
        for y in 0..124 {
            assert!(alpha(&shaped, 0, y) <= 3);
        }
        let r = 20;
        for y in r..124 - r {
            for x in 75..124 {
                assert_eq!(alpha(&shaped, x, y), 255, "({x}, {y})");
            }
        }
    }

    #[test]
    fn cuts_the_right_corners() {
        let shaped = shape(&solid(124, [200, 100, 50]), 124, 124);
        assert_eq!(alpha(&shaped, 123, 0), 0);
        assert_eq!(alpha(&shaped, 123, 123), 0);
        assert_eq!(alpha(&shaped, 123, 62), 255);
    }

    #[test]
    fn darkens_a_light_tint_until_text_reads() {
        let shaped = shape(&solid(8, [255, 255, 255]), 8, 8);
        assert!(contrast(TEXT, shaped.tint) >= 4.5);
    }

    #[test]
    fn keeps_a_dark_tint() {
        let shaped = shape(&solid(8, [0x20, 0x30, 0x40]), 8, 8);
        assert_eq!(shaped.tint, [0x20, 0x30, 0x40]);
    }

    #[test]
    fn large_art_is_scaled_down_to_the_drawn_size() {
        // A 2 × 2 checker of 400 px blocks: each output pixel averages one block's colour.
        let side = 800u32;
        let rgba: Vec<u8> = (0..side * side)
            .flat_map(|i| {
                let (x, y) = (i % side, i / side);
                let v = if (x < 400) == (y < 400) { 200 } else { 0 };
                [v, v, v, 255]
            })
            .collect();
        let shaped = shape(&rgba, side, side);
        assert_eq!((shaped.width, shaped.height), (MAX_SIDE, MAX_SIDE));
        let red = |x: u32, y: u32| shaped.rgba[((y * shaped.width + x) * 4) as usize];
        assert_eq!((red(80, 80), red(240, 80), red(240, 240)), (200, 0, 200));
        assert_eq!(shaped.tint, [100, 100, 100]);
    }

    #[test]
    fn wrong_length_is_empty() {
        let shaped = shape(&[0; 7], 2, 2);
        assert_eq!((shaped.width, shaped.height, shaped.rgba.len()), (0, 0, 0));
        assert_eq!(shaped.tint, [0, 0, 0]);
    }
}
