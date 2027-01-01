//! The window. Colors: THEME-GUILDE.md.

use std::io::{BufRead, Write};
use std::process::ExitCode;
use std::sync::mpsc::{Receiver, channel};

use eframe::egui::{self, Color32, CornerRadius, Frame, Margin, RichText, Stroke, Ui, ViewportCommand, vec2};

use crate::drawing::{Drawing, draw};
use crate::i18n::{self, Language};
use crate::pipe::{Action, FolderChoiceView, Indicator, LogRow, PairingView, View};

const BACKGROUND: Color32 = Color32::from_rgb(11, 14, 20);
const SURFACE: Color32 = Color32::from_rgb(18, 23, 34);
const SURFACE2: Color32 = Color32::from_rgb(24, 32, 48);
const SURFACE3: Color32 = Color32::from_rgb(30, 39, 56);
const LINE: Color32 = Color32::from_rgb(36, 45, 64);
const LINE2: Color32 = Color32::from_rgb(48, 59, 82);
const TEXT: Color32 = Color32::from_rgb(231, 233, 239);
const MUTED: Color32 = Color32::from_rgb(138, 147, 168);
const GOLD: Color32 = Color32::from_rgb(201, 162, 75);
const GOLD2: Color32 = Color32::from_rgb(230, 201, 127);
const GOOD: Color32 = Color32::from_rgb(143, 220, 174);
const ERROR: Color32 = Color32::from_rgb(242, 163, 156);
const ERROR_BACKGROUND: Color32 = Color32::from_rgb(45, 32, 40);

pub fn launch() -> ExitCode {
    let (sender, views) = channel();
    let icon = egui::IconData { rgba: draw(Drawing::Upload, 64), width: 64, height: 64 };
    let options = eframe::NativeOptions {
        viewport: egui::ViewportBuilder::default().with_app_id("gw2_arcdps_loader").with_icon(icon).with_inner_size([580.0, 640.0]).with_min_inner_size([400.0, 360.0]),
        ..Default::default()
    };
    let result = eframe::run_native(
        "gw2_arcdps_loader",
        options,
        Box::new(move |cc| {
            style(&cc.egui_ctx);
            let ctx = cc.egui_ctx.clone();
            std::thread::spawn(move || {
                for line in std::io::stdin().lock().lines().map_while(Result::ok).filter(|l| !l.is_empty()) {
                    if let Ok(view) = serde_json::from_str::<View>(&line)
                        && sender.send(view).is_ok()
                    {
                        ctx.request_repaint();
                    }
                }
                std::process::exit(0); // the program has stopped
            });
            Ok(Box::new(Window {
                views,
                view: None,
                language: i18n::choose("", i18n::system_language()),
                tab: Tab::State,
                path: None,
                selector: None,
                old: false,
                device: None,
                understood: false,
                dialog: None,
                in_front: false,
                close: false,
            }))
        }),
    );
    match result {
        Ok(()) => ExitCode::SUCCESS,
        Err(e) => {
            eprintln!("window: {e}");
            ExitCode::FAILURE
        }
    }
}

fn style(ctx: &egui::Context) {
    ctx.set_theme(egui::Theme::Dark);
    ctx.all_styles_mut(|s| {
        use egui::{FontFamily::Proportional, FontId, TextStyle};
        s.text_styles.insert(TextStyle::Body, FontId::new(15.0, Proportional));
        s.text_styles.insert(TextStyle::Button, FontId::new(15.0, Proportional));
        s.text_styles.insert(TextStyle::Small, FontId::new(13.0, Proportional));
        s.text_styles.insert(TextStyle::Heading, FontId::new(20.0, Proportional));
        s.spacing.item_spacing = vec2(8.0, 8.0);
        s.spacing.button_padding = vec2(14.0, 8.0);
        s.spacing.icon_width = 18.0;
        let v = &mut s.visuals;
        v.override_text_color = Some(TEXT);
        v.panel_fill = BACKGROUND;
        v.window_fill = SURFACE;
        v.window_stroke = Stroke::new(1.0, LINE2);
        v.extreme_bg_color = SURFACE2;
        v.selection.bg_fill = Color32::from_rgb(92, 76, 40);
        v.selection.stroke = Stroke::new(1.0, GOLD2);
        let corners = CornerRadius::same(8);
        for (w, background, border) in [
            (&mut v.widgets.noninteractive, SURFACE, LINE),
            (&mut v.widgets.inactive, SURFACE2, LINE2),
            (&mut v.widgets.hovered, SURFACE3, GOLD),
            (&mut v.widgets.active, SURFACE3, GOLD2),
            (&mut v.widgets.open, SURFACE3, GOLD),
        ] {
            w.bg_fill = background;
            w.weak_bg_fill = background;
            w.bg_stroke = Stroke::new(1.0, border);
            w.corner_radius = corners;
            w.expansion = 0.0;
        }
    });
}

#[derive(PartialEq, Clone, Copy)]
enum Tab {
    State,
    Settings,
}

#[derive(PartialEq, Clone, Copy)]
enum Dialog {
    Closing,
    Unpair,
}

struct Window {
    views: Receiver<View>,
    view: Option<View>,
    /// That of the last view; before the first one, that of the system.
    language: Language,
    tab: Tab,
    /// Path being typed, as long as it is not sent.
    path: Option<String>,
    selector: Option<Receiver<Option<String>>>,
    old: bool,
    device: Option<String>,
    understood: bool,
    dialog: Option<Dialog>,
    /// Placed above the others, for the duration of a pairing request.
    in_front: bool,
    close: bool,
}

fn act(action: Action) {
    if let Ok(line) = serde_json::to_string(&action) {
        let mut output = std::io::stdout().lock();
        let _ = writeln!(output, "{line}").and_then(|()| output.flush());
    }
}

impl eframe::App for Window {
    fn logic(&mut self, ctx: &egui::Context, _frame: &mut eframe::Frame) {
        while let Ok(v) = self.views.try_recv() {
            let (before, after) = (self.view.as_ref(), &v);
            let id = |v: &View| (v.request.as_ref().map(|d| d.id), v.choice.as_ref().map(|c| c.id));
            if before.map(id) != Some(id(after)) {
                self.understood = false;
                self.old = false;
                self.device = None;
            }
            // First settings: show first what remains to be done.
            if before.is_none() && (!after.paired || after.folder.is_empty()) {
                self.tab = Tab::Settings;
            }
            self.language = v.language;
            self.view = Some(v);
        }
        if let Some(r) = self.selector.as_ref().and_then(|s| s.try_recv().ok()) {
            self.selector = None;
            if let Some(path) = r {
                act(Action::CheckFolder(path));
            }
        }
        let in_front = self.view.as_ref().is_some_and(|v| v.request.is_some());
        if in_front != self.in_front {
            self.in_front = in_front;
            ctx.send_viewport_cmd(ViewportCommand::WindowLevel(if in_front { egui::WindowLevel::AlwaysOnTop } else { egui::WindowLevel::Normal }));
            if in_front {
                ctx.send_viewport_cmd(ViewportCommand::Focus);
                ctx.send_viewport_cmd(ViewportCommand::RequestUserAttention(egui::UserAttentionType::Informational));
            }
        }
        if ctx.input(|i| i.viewport().close_requested()) && !self.close && self.view.as_ref().is_some_and(|v| !v.closing_explained || !v.icon) {
            ctx.send_viewport_cmd(ViewportCommand::CancelClose);
            self.dialog = Some(Dialog::Closing);
        }
    }

    fn ui(&mut self, ui: &mut Ui, _frame: &mut eframe::Frame) {
        let language = self.language;
        let t = |key| i18n::text(language, key);
        let Some(view) = self.view.take() else {
            egui::CentralPanel::default().show(ui, |ui| ui.centered_and_justified(|ui| ui.label(t("window.opening"))));
            return;
        };
        let margin = Margin::symmetric(18, 14);
        if let Some(d) = &view.request {
            egui::CentralPanel::default().frame(Frame::new().fill(BACKGROUND).inner_margin(margin)).show(ui, |ui| scroll(ui, |ui| self.pairing(ui, d, &view)));
        } else if let Some(c) = &view.choice {
            egui::CentralPanel::default().frame(Frame::new().fill(BACKGROUND).inner_margin(margin)).show(ui, |ui| scroll(ui, |ui| self.folder(ui, c, &view)));
        } else {
            egui::Panel::top("tabs").frame(Frame::new().fill(BACKGROUND).inner_margin(Margin { left: 18, right: 18, top: 12, bottom: 8 })).show(ui, |ui| {
                ui.horizontal(|ui| {
                    for (o, name) in [(Tab::State, t("window.tabState")), (Tab::Settings, t("window.tabSettings"))] {
                        let active = self.tab == o;
                        let (background, text, border) = if active { (Color32::from_rgb(38, 35, 32), GOLD2, GOLD) } else { (Color32::TRANSPARENT, MUTED, Color32::TRANSPARENT) };
                        if ui.add(egui::Button::new(RichText::new(name).color(text)).fill(background).stroke(Stroke::new(1.0, border))).clicked() {
                            self.tab = o;
                        }
                    }
                });
            });
            egui::CentralPanel::default().frame(Frame::new().fill(BACKGROUND).inner_margin(margin)).show(ui, |ui| {
                scroll(ui, |ui| match self.tab {
                    Tab::State => self.state(ui, &view),
                    Tab::Settings => self.settings(ui, &view),
                });
            });
        }
        self.dialogs(ui.ctx(), &view);
        self.view = Some(view);
    }
}

fn scroll(ui: &mut Ui, content: impl FnOnce(&mut Ui)) {
    egui::ScrollArea::vertical().auto_shrink(false).show(ui, |ui| {
        ui.set_max_width(ui.available_width() - 10.0); // room for the scroll bar
        content(ui);
    });
}

fn card(ui: &mut Ui, content: impl FnOnce(&mut Ui)) {
    Frame::new().fill(SURFACE).stroke(Stroke::new(1.0, LINE)).corner_radius(CornerRadius::same(12)).inner_margin(Margin::symmetric(18, 16)).show(ui, |ui| {
        ui.set_width(ui.available_width());
        content(ui);
    });
    ui.add_space(6.0);
}

/// Non-breaking spaces: no lone colon at the start of a line.
fn nonbreaking(text: &str) -> String {
    [" :", " ?", " »"].iter().fold(text.replace("« ", "«\u{a0}"), |t, s| t.replace(s, &format!("\u{a0}{}", &s[1..])))
}

fn title(ui: &mut Ui, text: &str) {
    ui.add(egui::Label::new(RichText::new(nonbreaking(text)).heading().strong().color(GOLD2)).wrap());
}

fn paragraph(ui: &mut Ui, text: impl Into<String>) {
    ui.add(egui::Label::new(nonbreaking(&text.into())).wrap());
}

fn note(ui: &mut Ui, text: impl Into<String>) {
    ui.add(egui::Label::new(RichText::new(nonbreaking(&text.into())).small().color(MUTED)).wrap());
}

fn alert(ui: &mut Ui, text: &str) {
    Frame::new().fill(ERROR_BACKGROUND).stroke(Stroke::new(1.0, Color32::from_rgb(110, 58, 60))).corner_radius(CornerRadius::same(8)).inner_margin(Margin::symmetric(12, 10)).show(
        ui,
        |ui| {
            ui.set_width(ui.available_width());
            ui.add(egui::Label::new(RichText::new(nonbreaking(text)).color(ERROR)).wrap());
        },
    );
}

fn main_button(ui: &mut Ui, text: &str, active: bool) -> bool {
    let b = egui::Button::new(RichText::new(text).strong().color(Color32::from_rgb(23, 18, 10))).fill(GOLD).stroke(Stroke::new(1.0, GOLD2));
    ui.add_enabled(active, b).clicked()
}

fn danger(ui: &mut Ui, text: &str) -> bool {
    ui.add(egui::Button::new(RichText::new(text).color(ERROR)).fill(SURFACE).stroke(Stroke::new(1.0, Color32::from_rgb(110, 58, 60)))).clicked()
}

fn color(v: Indicator) -> Color32 {
    match v {
        Indicator::Good => GOOD,
        Indicator::Neutral => MUTED,
        Indicator::Error => ERROR,
    }
}

fn field(ui: &mut Ui, name: &str, value: &str) {
    note(ui, name);
    ui.add(egui::Label::new(RichText::new(value).strong()).wrap());
}

impl Window {
    fn state(&mut self, ui: &mut Ui, v: &View) {
        let language = self.language;
        let t = |key| i18n::text(language, key);
        card(ui, |ui| {
            ui.horizontal(|ui| {
                let (place, _) = ui.allocate_exact_size(vec2(14.0, 20.0), egui::Sense::hover());
                ui.painter().circle_filled(place.center(), 6.0, color(v.indicator));
                title(ui, &v.summary);
            });
            if !v.alert.is_empty() {
                note(ui, v.alert.as_str());
                if ui.button(t("window.understood")).clicked() {
                    act(Action::EraseAlert);
                }
            }
            if !v.reading.is_empty() {
                alert(ui, &v.reading);
            }
            if !v.paired {
                alert(ui, t(association_help(v)));
            }
            if v.folder.is_empty() && ui.button(t("window.chooseLogFolder")).clicked() {
                self.tab = Tab::Settings;
            }
            let [sent, waiting, rejected, writing] = [v.sent, v.waiting, v.rejected, v.writing].map(|n| n.to_string());
            let key = if v.writing > 0 { "window.countsWriting" } else { "window.counts" };
            paragraph(ui, i18n::translate(language, key, &[("sent", &sent), ("waiting", &waiting), ("rejected", &rejected), ("writing", &writing)]));
            if v.paired && !v.server_wait.is_empty() && v.waiting > 0 {
                note(ui, v.server_wait.as_str());
            } else if v.paired && !v.connection.is_empty() && v.waiting > 0 {
                note(ui, i18n::translate(language, "window.retrying", &[("error", &v.connection)]));
            }
            ui.horizontal_wrapped(|ui| {
                if v.pause {
                    if main_button(ui, t("tray.resume"), true) {
                        act(Action::Pause(false));
                    }
                } else if ui.button(t("tray.pause")).clicked() {
                    act(Action::Pause(true));
                }
                // Trying before the time given by the server is useless.
                if v.paired && v.waiting > 0 && v.server_wait.is_empty() && ui.button(t("window.retry")).clicked() {
                    act(Action::Retry);
                }
            });
        });
        card(ui, |ui| {
            title(ui, t("window.lastLogs"));
            if v.logs.is_empty() {
                paragraph(ui, t("window.noLog"));
                return;
            }
            for l in &v.logs {
                log(ui, l);
            }
            note(ui, t("window.resultOnSite"));
        });
    }

    fn settings(&mut self, ui: &mut Ui, v: &View) {
        let language = self.language;
        let t = |key| i18n::text(language, key);
        card(ui, |ui| {
            title(ui, t("window.sectionAccount"));
            if v.paired {
                field(ui, t("window.server"), &v.server);
                field(ui, t("window.account"), &v.account);
                if danger(ui, t("window.unpairThisPc")) {
                    self.dialog = Some(Dialog::Unpair);
                }
            } else {
                alert(ui, t(association_help(v)));
            }
        });
        card(ui, |ui| {
            title(ui, t("window.sectionFolder"));
            if v.folder.is_empty() {
                for p in &v.possible {
                    field(ui, t("window.folderFound"), p);
                    if main_button(ui, t("window.chooseFolder"), true) {
                        act(Action::CheckFolder(p.clone()));
                    }
                }
                if v.possible.is_empty() {
                    paragraph(ui, t("window.noFolderFound"));
                }
            } else {
                field(ui, t("window.watchedFolder"), &v.folder);
            }
            if ui.add_enabled(self.selector.is_none(), egui::Button::new(t("window.browse"))).clicked() {
                self.browse(ui.ctx().clone(), v);
            }
            note(ui, t("window.orFullPath"));
            let path = self.path.get_or_insert_with(|| v.folder.clone());
            let input = ui.add(egui::TextEdit::singleline(path).desired_width(f32::INFINITY).margin(Margin::symmetric(10, 8)));
            let valid = input.lost_focus() && ui.input(|i| i.key_pressed(egui::Key::Enter));
            if ui.add_enabled(!path.trim().is_empty(), egui::Button::new(t("window.checkFolder"))).clicked() || (valid && !path.trim().is_empty()) {
                act(Action::CheckFolder(path.clone()));
            }
        });
        card(ui, |ui| {
            title(ui, t("window.sectionProgram"));
            note(ui, t("window.language"));
            ui.horizontal_wrapped(|ui| {
                for (setting, key) in [("", "window.languageSystem"), ("fr", "window.languageFrench"), ("en", "window.languageEnglish")] {
                    if ui.radio(v.language_setting == setting, t(key)).clicked() && v.language_setting != setting {
                        act(Action::Language(setting.into()));
                    }
                }
            });
            let mut auto = v.auto;
            if ui.checkbox(&mut auto, t("window.autoStart")).changed() {
                act(Action::Auto(auto));
            }
            if v.auto {
                note(ui, t("window.autoStartMoved"));
            }
            note(ui, i18n::translate(language, "window.version", &[("version", env!("CARGO_PKG_VERSION"))]));
            note(ui, t("window.about"));
            if danger(ui, t("window.quit")) {
                act(Action::Quit);
            }
        });
    }

    fn browse(&mut self, ctx: egui::Context, v: &View) {
        let (sender, choice) = channel();
        self.selector = Some(choice);
        let title = i18n::text(self.language, "window.folderDialogTitle");
        let start = Some(&v.folder).filter(|d| !d.is_empty()).or(v.possible.first()).cloned();
        std::thread::spawn(move || {
            let mut d = rfd::FileDialog::new().set_title(title);
            if let Some(p) = start {
                d = d.set_directory(p);
            }
            let _ = sender.send(d.pick_folder().map(|p| p.to_string_lossy().into_owned()));
            ctx.request_repaint();
        });
    }

    fn folder(&mut self, ui: &mut Ui, c: &FolderChoiceView, v: &View) {
        let language = self.language;
        let t = |key| i18n::text(language, key);
        card(ui, |ui| {
            title(ui, t(if c.error.is_empty() { "window.watchQuestion" } else { "window.folderRefused" }));
            field(ui, t("window.folder"), &c.path);
            if !c.error.is_empty() {
                alert(ui, &c.error);
                if ui.button(t("window.back")).clicked() {
                    act(Action::CancelFolder);
                }
                return;
            }
            let count = c.count.to_string();
            let key = if c.count > 0 { "window.folderContentSize" } else { "window.folderContent" };
            paragraph(ui, i18n::translate(language, key, &[("count", &count), ("size", &c.mo.to_string())]));
            ui.add_space(4.0);
            ui.label(RichText::new(t("window.whatToSend")).strong());
            ui.radio_value(&mut self.old, false, t("window.onlyFuture"));
            if c.count > 0 {
                ui.radio_value(&mut self.old, true, i18n::translate(language, "window.alsoOld", &[("count", &count)]));
            }
            ui.add_space(4.0);
            if v.paired {
                note(ui, i18n::translate(language, "window.sendTo", &[("server", &v.server), ("account", &v.account)]));
            } else {
                note(ui, t("window.notPairedYet"));
            }
            ui.horizontal_wrapped(|ui| {
                if main_button(ui, t("window.watch"), true) {
                    act(Action::ConfirmFolder { id: c.id, send_old: self.old });
                    self.path = None;
                    self.tab = if v.paired { Tab::State } else { Tab::Settings };
                }
                if ui.button(t("window.cancel")).clicked() {
                    act(Action::CancelFolder);
                }
            });
        });
    }

    fn pairing(&mut self, ui: &mut Ui, d: &PairingView, v: &View) {
        let language = self.language;
        let t = |key| i18n::text(language, key);
        card(ui, |ui| {
            title(ui, t("window.pairQuestion"));
            field(ui, t("window.server"), &d.server);
            if !d.error.is_empty() {
                alert(ui, &d.error);
                if ui.button(t("window.close")).clicked() {
                    act(Action::CancelPairing);
                }
                return;
            }
            if d.exchanging || d.account.is_empty() {
                ui.horizontal(|ui| {
                    ui.spinner();
                    ui.label(t(if d.exchanging { "window.pairingInProgress" } else { "window.checkingCode" }));
                });
                if !d.exchanging && ui.button(t("window.cancel")).clicked() {
                    act(Action::CancelPairing);
                }
                return;
            }
            field(ui, t("window.account"), &d.account);
            paragraph(ui, t("window.logsWillBeSent"));
            note(ui, t("window.onlyIfClicked"));
            if d.change {
                alert(ui, &i18n::translate(language, "window.pairingChange", &[("server", &v.server), ("account", &v.account)]));
                if v.waiting > 0 {
                    paragraph(ui, i18n::translate(language, "window.waitingWillMove", &[("count", &v.waiting.to_string())]));
                }
                ui.checkbox(&mut self.understood, t("window.confirmChange"));
            }
            note(ui, t("window.deviceName"));
            let device = self.device.get_or_insert_with(|| v.pc_name.clone());
            ui.add(egui::TextEdit::singleline(device).char_limit(60).desired_width(f32::INFINITY).margin(Margin::symmetric(10, 8)));
            ui.horizontal_wrapped(|ui| {
                if main_button(ui, t("window.pair"), (!d.change || self.understood) && !device.trim().is_empty()) {
                    act(Action::ConfirmPairing { id: d.id, device: device.clone(), understood: self.understood });
                }
                if ui.button(t("window.cancel")).clicked() {
                    act(Action::CancelPairing);
                }
            });
        });
    }

    fn dialogs(&mut self, ctx: &egui::Context, v: &View) {
        let Some(dialog) = self.dialog else { return };
        let language = self.language;
        let t = |key| i18n::text(language, key);
        let frame = Frame::new().fill(SURFACE).stroke(Stroke::new(1.0, GOLD)).corner_radius(CornerRadius::same(12)).inner_margin(Margin::same(18));
        let response = egui::Modal::new(egui::Id::unique("dialog")).frame(frame).show(ctx, |ui| {
            ui.set_width((ui.ctx().content_rect().width() - 80.0).clamp(240.0, 400.0));
            match dialog {
                Dialog::Closing => {
                    title(ui, t("window.closingTitle"));
                    if v.icon {
                        paragraph(ui, t("window.closingWithIcon"));
                    } else {
                        paragraph(ui, t("window.closingWithoutIcon"));
                    }
                    ui.horizontal_wrapped(|ui| {
                        if main_button(ui, t(if v.icon { "window.understood" } else { "window.keepRunning" }), true) {
                            if v.icon {
                                act(Action::ClosingExplained);
                            }
                            self.close = true;
                            ui.ctx().send_viewport_cmd(ViewportCommand::Close);
                        }
                        if danger(ui, t("window.quit")) {
                            act(Action::Quit);
                        }
                    });
                }
                Dialog::Unpair => {
                    title(ui, t("window.unpairQuestion"));
                    paragraph(ui, t("window.unpairExplained"));
                    ui.horizontal_wrapped(|ui| {
                        if danger(ui, t("window.unpair")) {
                            act(Action::Unpair);
                            self.dialog = None;
                        }
                        if ui.button(t("window.cancel")).clicked() {
                            self.dialog = None;
                        }
                    });
                }
            }
        });
        if response.should_close() && !self.close {
            self.dialog = None;
        }
    }
}

/// Why nothing leaves this PC, and what to do: key of the sentence.
fn association_help(v: &View) -> &'static str {
    if v.server.is_empty() {
        "window.pairHelp"
    } else if v.blocked {
        "window.blockedHelp"
    } else {
        "window.repairHelp"
    }
}

fn log(ui: &mut Ui, l: &LogRow) {
    ui.separator();
    ui.horizontal_top(|ui| {
        let right = (ui.available_width() * 0.42).min(230.0);
        ui.allocate_ui(vec2(ui.available_width() - right - 8.0, 0.0), |ui| {
            ui.vertical(|ui| {
                ui.spacing_mut().item_spacing.y = 2.0;
                ui.add(egui::Label::new(RichText::new(&l.boss).strong()).wrap());
                note(ui, format!("{}, {}", l.name, l.time));
            });
        });
        ui.with_layout(egui::Layout::top_down(egui::Align::Max), |ui| {
            ui.spacing_mut().item_spacing.y = 2.0;
            ui.add(egui::Label::new(RichText::new(&l.state).color(color(l.indicator))).wrap());
            if !l.detail.is_empty() {
                note(ui, l.detail.as_str());
            }
        });
    });
}
