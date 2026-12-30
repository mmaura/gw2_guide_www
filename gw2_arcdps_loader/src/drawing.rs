// Icons drawn by the code. Also included by build.rs, for the icon of the .exe.

#[derive(Clone, Copy, PartialEq, Eq)]
#[allow(dead_code)] // build.rs only uses one
pub enum Drawing {
    /// Upward arrow: the logs are leaving.
    Upload,
    Pause,
    /// Exclamation mark.
    Warning,
}

/// Square of `n` pixels per side, in RGBA.
pub fn draw(drawing: Drawing, n: u32) -> Vec<u8> {
    const OVERSAMPLING: u32 = 4;
    let (outline, sign) = match drawing {
        Drawing::Upload => ([201, 162, 75], [230, 201, 127]),
        Drawing::Pause => ([138, 147, 168], [231, 233, 239]),
        Drawing::Warning => ([208, 87, 79], [242, 163, 156]),
    };
    let inside = |x: f32, y: f32| match drawing {
        Drawing::Upload => (x.abs() < 0.13 && (-0.2..0.52).contains(&y)) || ((-0.55..0.0).contains(&y) && x.abs() < (y + 0.55) * 0.85),
        Drawing::Pause => (0.13..0.36).contains(&x.abs()) && y.abs() < 0.42,
        Drawing::Warning => (x.abs() < 0.12 && (-0.55..0.15).contains(&y)) || (x.abs() < 0.13 && (0.3..0.54).contains(&y)),
    };
    let mut image = Vec::with_capacity((n * n * 4) as usize);
    for py in 0..n {
        for px in 0..n {
            let (mut sum, mut full) = ([0u32; 3], 0u32);
            for s in 0..OVERSAMPLING * OVERSAMPLING {
                let place = |p: u32, d: u32| ((p * OVERSAMPLING + d) as f32 + 0.5) / (n * OVERSAMPLING) as f32 * 2.0 - 1.0;
                let (x, y) = (place(px, s % OVERSAMPLING), place(py, s / OVERSAMPLING));
                let r = x.hypot(y);
                if r > 0.98 {
                    continue;
                }
                let c: [u32; 3] = if r > 0.8 {
                    outline
                } else if inside(x, y) {
                    sign
                } else {
                    [18, 23, 34]
                };
                (0..3).for_each(|i| sum[i] += c[i]);
                full += 1;
            }
            image.extend(sum.map(|v| v.checked_div(full).unwrap_or(0) as u8));
            image.push((full * 255 / (OVERSAMPLING * OVERSAMPLING)) as u8);
        }
    }
    image
}
