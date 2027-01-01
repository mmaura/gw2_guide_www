//! Icon of the notification area.

use std::sync::Arc;

use crate::drawing::Drawing;
use crate::i18n::{self, Language};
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
    /// Of the menu; a change redraws the icon at once.
    language: Language,
}

impl Appearance {
    fn pause_label(self) -> &'static str {
        i18n::text(self.language, if self.pause { "tray.resume" } else { "tray.pause" })
    }
}

fn appearance(app: &Arc<App>) -> Appearance {
    let i = app.lock();
    let drawing = match i.health() {
        Health::Active => Drawing::Upload,
        Health::Paused => Drawing::Pause,
        Health::Problem => Drawing::Warning,
    };
    let language = i.language();
    Appearance { drawing, summary: i18n::text(language, i.summary()), pause: i.settings.paused, language }
}
