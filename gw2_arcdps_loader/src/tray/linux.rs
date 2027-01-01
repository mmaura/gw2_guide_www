use std::sync::Arc;
use std::sync::atomic::Ordering;

use ksni::blocking::{Handle, TrayMethods};
use ksni::menu::{MenuItem, StandardItem};

use super::{Appearance, appearance};
use crate::drawing::draw;
use crate::i18n;
use crate::logger::log_line;
use crate::state::{App, Command};

struct Object {
    app: Arc<App>,
    appearance: Appearance,
}

impl ksni::Tray for Object {
    fn id(&self) -> String {
        "gw2_arcdps_loader".into()
    }
    fn title(&self) -> String {
        "gw2_arcdps_loader".into()
    }
    fn tool_tip(&self) -> ksni::ToolTip {
        ksni::ToolTip { title: "gw2_arcdps_loader".into(), description: self.appearance.summary.into(), ..Default::default() }
    }
    fn icon_pixmap(&self) -> Vec<ksni::Icon> {
        let image = |n: u32| {
            let mut data = draw(self.appearance.drawing, n);
            data.as_chunks_mut::<4>().0.iter_mut().for_each(|p| p.rotate_right(1)); // RGBA to ARGB
            ksni::Icon { width: n as i32, height: n as i32, data }
        };
        [22, 32, 48].map(image).into()
    }
    fn activate(&mut self, _x: i32, _y: i32, _token: Option<String>) {
        let _ = self.app.commands.send(Command::Open);
    }
    fn menu(&self) -> Vec<MenuItem<Self>> {
        let pause = self.appearance.pause;
        let t = |key| i18n::text(self.appearance.language, key).to_owned();
        vec![
            StandardItem { label: self.appearance.summary.into(), enabled: false, ..Default::default() }.into(),
            MenuItem::Separator,
            StandardItem { label: t("tray.open"), activate: Box::new(|o: &mut Self, _| drop(o.app.commands.send(Command::Open))), ..Default::default() }.into(),
            StandardItem {
                label: self.appearance.pause_label().into(),
                activate: Box::new(move |o: &mut Self, _| {
                    o.app.set_pause(!pause);
                    o.appearance = appearance(&o.app);
                }),
                ..Default::default()
            }
            .into(),
            MenuItem::Separator,
            StandardItem { label: t("tray.quit"), activate: Box::new(|o: &mut Self, _| drop(o.app.commands.send(Command::Quit))), ..Default::default() }.into(),
        ]
    }
    fn tray_available(&self) {
        self.app.tray_visible.store(true, Ordering::Relaxed);
    }
    fn tray_unavailable(&self, reason: ksni::Error) -> bool {
        log_line!("no notification area: {reason}");
        self.app.tray_visible.store(false, Ordering::Relaxed);
        true // keeps listening: it may appear later
    }
}

pub struct Tray {
    handle: Option<Handle<Object>>,
    app: Arc<App>,
    last: Appearance,
}

impl Tray {
    pub fn install(app: Arc<App>) -> Tray {
        let last = appearance(&app);
        app.tray_visible.store(true, Ordering::Relaxed);
        let handle = match (Object { app: app.clone(), appearance: last }).assume_sni_available(true).spawn() {
            Ok(p) => Some(p),
            Err(e) => {
                log_line!("tray icon failed: {e}");
                app.tray_visible.store(false, Ordering::Relaxed);
                None
            }
        };
        Tray { handle, app, last }
    }

    pub fn refresh(&mut self) {
        let new = appearance(&self.app);
        if new != self.last {
            self.last = new;
            if let Some(p) = &self.handle {
                p.update(|o| o.appearance = new);
            }
        }
    }
}
