use std::ptr;
use std::sync::Arc;
use std::sync::atomic::Ordering;

use tray_icon::menu::{Menu, MenuEvent, MenuItem, PredefinedMenuItem};
use tray_icon::{Icon, MouseButton, MouseButtonState, TrayIcon, TrayIconBuilder, TrayIconEvent};
use windows_sys::Win32::UI::WindowsAndMessaging::{DispatchMessageW, GetMessageW, MSG, SetTimer, TranslateMessage, WM_TIMER};

use super::{Apparence, apparence};
use crate::dessin::dessiner;
use crate::logger::log_line;
use crate::state::{App, Command};

/// L'icône vit dans son propre fil, avec sa boucle de messages.
pub struct Icone;

impl Icone {
    pub fn poser(app: Arc<App>) -> Icone {
        std::thread::spawn(move || {
            if let Err(e) = tenir(&app) {
                log_line!("icône impossible : {e}");
            }
            app.tray_visible.store(false, Ordering::Relaxed);
        });
        Icone
    }

    pub fn actualiser(&mut self) {} // fait par la minuterie du fil
}

fn image(a: Apparence) -> Result<Icon, tray_icon::BadIcon> {
    Icon::from_rgba(dessiner(a.dessin, 32), 32, 32)
}

fn tenir(app: &Arc<App>) -> Result<(), Box<dyn std::error::Error>> {
    let mut derniere = apparence(app);
    let libelle = |a: Apparence| if a.pause { "Reprendre" } else { "Mettre en pause" };
    let etat = MenuItem::new(derniere.resume, false, None);
    let pause = MenuItem::with_id("pause", libelle(derniere), true, None);
    let menu = Menu::new();
    menu.append_items(&[
        &etat,
        &PredefinedMenuItem::separator(),
        &MenuItem::with_id("ouvrir", "Ouvrir", true, None),
        &pause,
        &PredefinedMenuItem::separator(),
        &MenuItem::with_id("quitter", "Quitter", true, None),
    ])?;
    let a = app.clone();
    MenuEvent::set_event_handler(Some(Arc::new(move |e: MenuEvent| match e.id.0.as_str() {
        "ouvrir" => drop(a.commands.send(Command::Open)),
        "quitter" => drop(a.commands.send(Command::Quit)),
        "pause" => {
            let pause = a.lock().settings.paused;
            a.regler_pause(!pause);
        }
        _ => {}
    })));
    let a = app.clone();
    TrayIconEvent::set_event_handler(Some(move |e: TrayIconEvent| {
        if let TrayIconEvent::Click { button: MouseButton::Left, button_state: MouseButtonState::Up, .. } = e {
            let _ = a.commands.send(Command::Open);
        }
    }));
    let bulle = |a: Apparence| format!("gw2_arcdps_loader : {}", a.resume);
    let icone: TrayIcon = TrayIconBuilder::new().with_menu(Box::new(menu)).with_menu_on_left_click(false).with_tooltip(bulle(derniere)).with_icon(image(derniere)?).build()?;
    app.tray_visible.store(true, Ordering::Relaxed);
    // SAFETY : boucle de messages habituelle, sur le fil qui a créé l'icône.
    unsafe {
        SetTimer(ptr::null_mut(), 0, 1000, None);
        let mut m: MSG = std::mem::zeroed();
        while GetMessageW(&mut m, ptr::null_mut(), 0, 0) > 0 {
            if m.message == WM_TIMER && m.hwnd.is_null() {
                let nouvelle = apparence(app);
                if nouvelle != derniere {
                    derniere = nouvelle;
                    icone.set_icon(Some(image(nouvelle)?))?;
                    icone.set_tooltip(Some(bulle(nouvelle)))?;
                    etat.set_text(nouvelle.resume);
                    pause.set_text(libelle(nouvelle));
                }
            }
            TranslateMessage(&m);
            DispatchMessageW(&m);
        }
    }
    Ok(())
}
