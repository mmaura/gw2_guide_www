//! Icon of the notification area.

use std::sync::Arc;

use crate::drawing::Drawing;
use crate::state::{App, Health};

#[cfg(target_os = "linux")]
mod linux;
#[cfg(target_os = "linux")]
use linux as system;
#[cfg(windows)]
mod windows;
#[cfg(windows)]
use windows as system;

pub use system::Tray;

#[derive(Clone, Copy, PartialEq)]
struct Appearance {
    drawing: Drawing,
    summary: &'static str,
    pause: bool,
}

fn appearance(app: &Arc<App>) -> Appearance {
    let i = app.lock();
    let drawing = match i.health() {
        Health::Active => Drawing::Upload,
        Health::Paused => Drawing::Pause,
        Health::Problem => Drawing::Warning,
    };
    Appearance { drawing, summary: crate::i18n::text(i.language(), i.summary()), pause: i.settings.paused }
}
