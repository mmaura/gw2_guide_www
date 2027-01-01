use std::ptr;
use std::sync::Arc;
use std::sync::atomic::Ordering;

use tray_icon::menu::{Menu, MenuEvent, MenuItem, PredefinedMenuItem};
use tray_icon::{Icon, MouseButton, MouseButtonState, TrayIcon, TrayIconBuilder, TrayIconEvent};
use windows_sys::Win32::UI::WindowsAndMessaging::{DispatchMessageW, GetMessageW, MSG, SetTimer, TranslateMessage, WM_TIMER};

use super::{Appearance, appearance};
use crate::drawing::draw;
use crate::i18n;
use crate::logger::log_line;
use crate::state::{App, Command};

/// The icon lives in its own thread, with its message loop.
pub struct Tray;

impl Tray {
    pub fn install(app: Arc<App>) -> Tray {
        std::thread::spawn(move || {
            if let Err(e) = hold(&app) {
                log_line!("tray icon failed: {e}");
            }
            app.tray_visible.store(false, Ordering::Relaxed);
        });
        Tray
    }

    pub fn refresh(&mut self) {} // done by the timer of the thread
}

fn image(a: Appearance) -> Result<Icon, tray_icon::BadIcon> {
    Icon::from_rgba(draw(a.drawing, 32), 32, 32)
}

fn hold(app: &Arc<App>) -> Result<(), Box<dyn std::error::Error>> {
    let mut last = appearance(app);
    let t = |a: Appearance, key| i18n::text(a.language, key);
    let state = MenuItem::new(last.summary, false, None);
    let pause = MenuItem::with_id("pause", last.pause_label(), true, None);
    let open = MenuItem::with_id("open", t(last, "tray.open"), true, None);
    let quit = MenuItem::with_id("quit", t(last, "tray.quit"), true, None);
    let menu = Menu::new();
    menu.append_items(&[&state, &PredefinedMenuItem::separator(), &open, &pause, &PredefinedMenuItem::separator(), &quit])?;
    let a = app.clone();
    MenuEvent::set_event_handler(Some(Arc::new(move |e: MenuEvent| match e.id.0.as_str() {
        "open" => drop(a.commands.send(Command::Open)),
        "quit" => drop(a.commands.send(Command::Quit)),
        "pause" => {
            let pause = a.lock().settings.paused;
            a.set_pause(!pause);
        }
        _ => {}
    })));
    let a = app.clone();
    TrayIconEvent::set_event_handler(Some(move |e: TrayIconEvent| {
        if let TrayIconEvent::Click { button: MouseButton::Left, button_state: MouseButtonState::Up, .. } = e {
            let _ = a.commands.send(Command::Open);
        }
    }));
    let tooltip = |a: Appearance| i18n::translate(a.language, "tray.tooltip", &[("summary", a.summary)]);
    let icon: TrayIcon = TrayIconBuilder::new().with_menu(Box::new(menu)).with_menu_on_left_click(false).with_tooltip(tooltip(last)).with_icon(image(last)?).build()?;
    app.tray_visible.store(true, Ordering::Relaxed);
    // SAFETY: usual message loop, on the thread that created the icon.
    unsafe {
        SetTimer(ptr::null_mut(), 0, 1000, None);
        let mut m: MSG = std::mem::zeroed();
        while GetMessageW(&mut m, ptr::null_mut(), 0, 0) > 0 {
            if m.message == WM_TIMER && m.hwnd.is_null() {
                let new = appearance(app);
                if new != last {
                    last = new;
                    icon.set_icon(Some(image(new)?))?;
                    icon.set_tooltip(Some(tooltip(new)))?;
                    state.set_text(new.summary);
                    pause.set_text(new.pause_label());
                    open.set_text(t(new, "tray.open"));
                    quit.set_text(t(new, "tray.quit"));
                }
            }
            TranslateMessage(&m);
            DispatchMessageW(&m);
        }
    }
    Ok(())
}
