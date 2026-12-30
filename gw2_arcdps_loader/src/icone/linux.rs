use std::sync::Arc;
use std::sync::atomic::Ordering;

use ksni::blocking::{Handle, TrayMethods};
use ksni::menu::{MenuItem, StandardItem};

use super::{Apparence, apparence};
use crate::dessin::dessiner;
use crate::logger::log_line;
use crate::state::{App, Command};

struct Objet {
    app: Arc<App>,
    apparence: Apparence,
}

impl ksni::Tray for Objet {
    fn id(&self) -> String {
        "gw2_arcdps_loader".into()
    }
    fn title(&self) -> String {
        "gw2_arcdps_loader".into()
    }
    fn tool_tip(&self) -> ksni::ToolTip {
        ksni::ToolTip { title: "gw2_arcdps_loader".into(), description: self.apparence.resume.into(), ..Default::default() }
    }
    fn icon_pixmap(&self) -> Vec<ksni::Icon> {
        let image = |n: u32| {
            let mut data = dessiner(self.apparence.dessin, n);
            data.as_chunks_mut::<4>().0.iter_mut().for_each(|p| p.rotate_right(1)); // RGBA vers ARGB
            ksni::Icon { width: n as i32, height: n as i32, data }
        };
        [22, 32, 48].map(image).into()
    }
    fn activate(&mut self, _x: i32, _y: i32, _token: Option<String>) {
        let _ = self.app.commands.send(Command::Open);
    }
    fn menu(&self) -> Vec<MenuItem<Self>> {
        let pause = self.apparence.pause;
        vec![
            StandardItem { label: self.apparence.resume.into(), enabled: false, ..Default::default() }.into(),
            MenuItem::Separator,
            StandardItem { label: "Ouvrir".into(), activate: Box::new(|o: &mut Self, _| drop(o.app.commands.send(Command::Open))), ..Default::default() }.into(),
            StandardItem {
                label: if pause { "Reprendre" } else { "Mettre en pause" }.into(),
                activate: Box::new(move |o: &mut Self, _| {
                    o.app.regler_pause(!pause);
                    o.apparence = apparence(&o.app);
                }),
                ..Default::default()
            }
            .into(),
            MenuItem::Separator,
            StandardItem { label: "Quitter".into(), activate: Box::new(|o: &mut Self, _| drop(o.app.commands.send(Command::Quit))), ..Default::default() }.into(),
        ]
    }
    fn tray_available(&self) {
        self.app.tray_visible.store(true, Ordering::Relaxed);
    }
    fn tray_unavailable(&self, raison: ksni::Error) -> bool {
        log_line!("pas de zone de notification : {raison}");
        self.app.tray_visible.store(false, Ordering::Relaxed);
        true // reste à l'écoute : elle peut arriver plus tard
    }
}

pub struct Icone {
    prise: Option<Handle<Objet>>,
    app: Arc<App>,
    derniere: Apparence,
}

impl Icone {
    pub fn poser(app: Arc<App>) -> Icone {
        let derniere = apparence(&app);
        app.tray_visible.store(true, Ordering::Relaxed);
        let prise = match (Objet { app: app.clone(), apparence: derniere }).assume_sni_available(true).spawn() {
            Ok(p) => Some(p),
            Err(e) => {
                log_line!("icône impossible : {e}");
                app.tray_visible.store(false, Ordering::Relaxed);
                None
            }
        };
        Icone { prise, app, derniere }
    }

    pub fn actualiser(&mut self) {
        let nouvelle = apparence(&self.app);
        if nouvelle != self.derniere {
            self.derniere = nouvelle;
            if let Some(p) = &self.prise {
                p.update(|o| o.apparence = nouvelle);
            }
        }
    }
}
