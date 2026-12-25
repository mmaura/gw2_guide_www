// Icônes dessinées par le code. Aussi inclus par build.rs, pour l'icône du .exe.

#[derive(Clone, Copy, PartialEq, Eq)]
#[allow(dead_code)] // build.rs n'en utilise qu'un
pub enum Dessin {
    /// Flèche vers le haut : les logs partent.
    Envoi,
    Pause,
    /// Point d'exclamation.
    Attention,
}

/// Carré de `n` pixels de côté, en RGBA.
pub fn dessiner(dessin: Dessin, n: u32) -> Vec<u8> {
    const FINESSE: u32 = 4;
    let (contour, signe) = match dessin {
        Dessin::Envoi => ([201, 162, 75], [230, 201, 127]),
        Dessin::Pause => ([138, 147, 168], [231, 233, 239]),
        Dessin::Attention => ([208, 87, 79], [242, 163, 156]),
    };
    let dans = |x: f32, y: f32| match dessin {
        Dessin::Envoi => (x.abs() < 0.13 && (-0.2..0.52).contains(&y)) || ((-0.55..0.0).contains(&y) && x.abs() < (y + 0.55) * 0.85),
        Dessin::Pause => (0.13..0.36).contains(&x.abs()) && y.abs() < 0.42,
        Dessin::Attention => (x.abs() < 0.12 && (-0.55..0.15).contains(&y)) || (x.abs() < 0.13 && (0.3..0.54).contains(&y)),
    };
    let mut image = Vec::with_capacity((n * n * 4) as usize);
    for py in 0..n {
        for px in 0..n {
            let (mut somme, mut plein) = ([0u32; 3], 0u32);
            for s in 0..FINESSE * FINESSE {
                let place = |p: u32, d: u32| ((p * FINESSE + d) as f32 + 0.5) / (n * FINESSE) as f32 * 2.0 - 1.0;
                let (x, y) = (place(px, s % FINESSE), place(py, s / FINESSE));
                let r = x.hypot(y);
                if r > 0.98 {
                    continue;
                }
                let c: [u32; 3] = if r > 0.8 {
                    contour
                } else if dans(x, y) {
                    signe
                } else {
                    [18, 23, 34]
                };
                (0..3).for_each(|i| somme[i] += c[i]);
                plein += 1;
            }
            image.extend(somme.map(|v| v.checked_div(plein).unwrap_or(0) as u8));
            image.push((plein * 255 / (FINESSE * FINESSE)) as u8);
        }
    }
    image
}
