//! The window. Colors: THEME-GUILDE.md.

use std::io::{BufRead, Write};
use std::process::ExitCode;
use std::sync::mpsc::{Receiver, channel};

use eframe::egui::{self, Color32, CornerRadius, Frame, Margin, RichText, Stroke, Ui, ViewportCommand, vec2};

use crate::drawing::{Drawing, draw};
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
        let Some(view) = self.view.take() else {
            egui::CentralPanel::default().show(ui, |ui| ui.centered_and_justified(|ui| ui.label("Ouverture…")));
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
                    for (o, name) in [(Tab::State, "État"), (Tab::Settings, "Réglages")] {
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
        card(ui, |ui| {
            ui.horizontal(|ui| {
                let (place, _) = ui.allocate_exact_size(vec2(14.0, 20.0), egui::Sense::hover());
                ui.painter().circle_filled(place.center(), 6.0, color(v.indicator));
                title(ui, &v.summary);
            });
            if !v.alert.is_empty() {
                note(ui, v.alert.as_str());
                if ui.button("Compris").clicked() {
                    act(Action::EraseAlert);
                }
            }
            if !v.reading.is_empty() {
                alert(ui, &v.reading);
            }
            if !v.paired {
                alert(ui, association_help(v));
            }
            if v.folder.is_empty() && ui.button("Choisir le dossier des logs").clicked() {
                self.tab = Tab::Settings;
            }
            let mut counts = format!("{} envoyé(s), {} en attente, {} refusé(s)", v.sent, v.waiting, v.rejected);
            if v.writing > 0 {
                counts += &format!(", {} en cours d'écriture", v.writing);
            }
            paragraph(ui, counts);
            if v.paired && !v.server_wait.is_empty() && v.waiting > 0 {
                note(ui, v.server_wait.as_str());
            } else if v.paired && !v.connection.is_empty() && v.waiting > 0 {
                note(ui, format!("{} Nouvel essai automatique.", v.connection));
            }
            ui.horizontal_wrapped(|ui| {
                if v.pause {
                    if main_button(ui, "Reprendre", true) {
                        act(Action::Pause(false));
                    }
                } else if ui.button("Mettre en pause").clicked() {
                    act(Action::Pause(true));
                }
                // Trying before the time given by the server is useless.
                if v.paired && v.waiting > 0 && v.server_wait.is_empty() && ui.button("Réessayer maintenant").clicked() {
                    act(Action::Retry);
                }
            });
        });
        card(ui, |ui| {
            title(ui, "Derniers logs");
            if v.logs.is_empty() {
                paragraph(ui, "Aucun log pour le moment.");
                return;
            }
            for l in &v.logs {
                log(ui, l);
            }
            note(ui, "Le résultat des combats, down ou try, est sur le site : ce programme a seulement le droit d'envoyer.");
        });
    }

    fn settings(&mut self, ui: &mut Ui, v: &View) {
        card(ui, |ui| {
            title(ui, "1. Compte");
            if v.paired {
                field(ui, "Serveur", &v.server);
                field(ui, "Compte", &v.account);
                if danger(ui, "Dissocier ce PC") {
                    self.dialog = Some(Dialog::Unpair);
                }
            } else {
                alert(ui, association_help(v));
            }
        });
        card(ui, |ui| {
            title(ui, "2. Dossier des logs");
            if v.folder.is_empty() {
                for p in &v.possible {
                    field(ui, "Dossier trouvé", p);
                    if main_button(ui, "Choisir ce dossier", true) {
                        act(Action::CheckFolder(p.clone()));
                    }
                }
                if v.possible.is_empty() {
                    paragraph(ui, "Dossier non trouvé. En général : Documents/Guild Wars 2/addons/arcdps/arcdps.cbtlogs");
                }
            } else {
                field(ui, "Dossier surveillé", &v.folder);
            }
            if ui.add_enabled(self.selector.is_none(), egui::Button::new("Parcourir…")).clicked() {
                self.browse(ui.ctx().clone(), v);
            }
            note(ui, "Ou donner son chemin complet :");
            let path = self.path.get_or_insert_with(|| v.folder.clone());
            let input = ui.add(egui::TextEdit::singleline(path).desired_width(f32::INFINITY).margin(Margin::symmetric(10, 8)));
            let valid = input.lost_focus() && ui.input(|i| i.key_pressed(egui::Key::Enter));
            if ui.add_enabled(!path.trim().is_empty(), egui::Button::new("Vérifier ce dossier")).clicked() || (valid && !path.trim().is_empty()) {
                act(Action::CheckFolder(path.clone()));
            }
        });
        card(ui, |ui| {
            title(ui, "Programme");
            let mut auto = v.auto;
            if ui.checkbox(&mut auto, "Lancer avec la session").changed() {
                act(Action::Auto(auto));
            }
            if v.auto {
                note(ui, "Si le programme change de place, décocher puis cocher de nouveau.");
            }
            note(ui, format!("Version {}. Fermer cette fenêtre n'arrête pas la surveillance.", env!("CARGO_PKG_VERSION")));
            note(ui, "Portail Guild Wars 2, © 2026 mmaura, licence AGPL 3 : github.com/mmaura/gw2_guide_www. Programme non officiel, sans lien avec ArenaNet.");
            if danger(ui, "Quitter le programme") {
                act(Action::Quit);
            }
        });
    }

    fn browse(&mut self, ctx: egui::Context, v: &View) {
        let (sender, choice) = channel();
        self.selector = Some(choice);
        let start = Some(&v.folder).filter(|d| !d.is_empty()).or(v.possible.first()).cloned();
        std::thread::spawn(move || {
            let mut d = rfd::FileDialog::new().set_title("Dossier des logs d'arcdps");
            if let Some(p) = start {
                d = d.set_directory(p);
            }
            let _ = sender.send(d.pick_folder().map(|p| p.to_string_lossy().into_owned()));
            ctx.request_repaint();
        });
    }

    fn folder(&mut self, ui: &mut Ui, c: &FolderChoiceView, v: &View) {
        card(ui, |ui| {
            title(ui, if c.error.is_empty() { "Surveiller ce dossier ?" } else { "Dossier refusé" });
            field(ui, "Dossier", &c.path);
            if !c.error.is_empty() {
                alert(ui, &c.error);
                if ui.button("Retour").clicked() {
                    act(Action::CancelFolder);
                }
                return;
            }
            let weight = if c.count > 0 { format!(", {} Mo au plus", c.mo) } else { String::new() };
            paragraph(ui, format!("Il contient {} log(s){weight}. Le programme y lit seulement : il n'y change et n'y efface rien.", c.count));
            ui.add_space(4.0);
            ui.label(RichText::new("Que faut-il envoyer ?").strong());
            ui.radio_value(&mut self.old, false, "Seulement les prochains combats");
            if c.count > 0 {
                ui.radio_value(&mut self.old, true, format!("Aussi les {} log(s) déjà présents", c.count));
            }
            ui.add_space(4.0);
            if v.paired {
                note(ui, format!("Envoi à {}, au nom de {}.", v.server, v.account));
            } else {
                note(ui, "Rien ne partira avant d'avoir associé ce PC depuis le site.");
            }
            ui.horizontal_wrapped(|ui| {
                if main_button(ui, "Surveiller ce dossier", true) {
                    act(Action::ConfirmFolder { id: c.id, send_old: self.old });
                    self.path = None;
                    self.tab = if v.paired { Tab::State } else { Tab::Settings };
                }
                if ui.button("Annuler").clicked() {
                    act(Action::CancelFolder);
                }
            });
        });
    }

    fn pairing(&mut self, ui: &mut Ui, d: &PairingView, v: &View) {
        card(ui, |ui| {
            title(ui, "Associer ce PC ?");
            field(ui, "Serveur", &d.server);
            if !d.error.is_empty() {
                alert(ui, &d.error);
                if ui.button("Fermer").clicked() {
                    act(Action::CancelPairing);
                }
                return;
            }
            if d.exchanging || d.account.is_empty() {
                ui.horizontal(|ui| {
                    ui.spinner();
                    ui.label(if d.exchanging { "Association en cours…" } else { "Vérification du code…" });
                });
                if !d.exchanging && ui.button("Annuler").clicked() {
                    act(Action::CancelPairing);
                }
                return;
            }
            field(ui, "Compte", &d.account);
            paragraph(ui, "Les logs de combat de ce PC seront envoyés à ce serveur, au nom de ce compte. Ils contiennent les noms de compte de tout le groupe.");
            note(ui, "Ne continuer que si vous venez de cliquer sur « Associer ce PC » sur le site de l'historique.");
            if d.change {
                alert(ui, &format!("Attention : ce n'est pas l'association actuelle. Aujourd'hui, les logs vont à {}, au nom de {}.", v.server, v.account));
                if v.waiting > 0 {
                    paragraph(ui, format!("{} log(s) en attente partiront vers le nouveau serveur.", v.waiting));
                }
                ui.checkbox(&mut self.understood, "Je veux changer de serveur ou de compte");
            }
            note(ui, "Nom de ce PC, visible dans « Mes appareils » :");
            let device = self.device.get_or_insert_with(|| v.pc_name.clone());
            ui.add(egui::TextEdit::singleline(device).char_limit(60).desired_width(f32::INFINITY).margin(Margin::symmetric(10, 8)));
            ui.horizontal_wrapped(|ui| {
                if main_button(ui, "Associer", (!d.change || self.understood) && !device.trim().is_empty()) {
                    act(Action::ConfirmPairing { id: d.id, device: device.clone(), understood: self.understood });
                }
                if ui.button("Annuler").clicked() {
                    act(Action::CancelPairing);
                }
            });
        });
    }

    fn dialogs(&mut self, ctx: &egui::Context, v: &View) {
        let Some(dialog) = self.dialog else { return };
        let frame = Frame::new().fill(SURFACE).stroke(Stroke::new(1.0, GOLD)).corner_radius(CornerRadius::same(12)).inner_margin(Margin::same(18));
        let response = egui::Modal::new(egui::Id::unique("dialog")).frame(frame).show(ctx, |ui| {
            ui.set_width((ui.ctx().content_rect().width() - 80.0).clamp(240.0, 400.0));
            match dialog {
                Dialog::Closing => {
                    title(ui, "La surveillance continue");
                    if v.icon {
                        paragraph(ui, "Fermer la fenêtre n'arrête pas le programme. Son icône reste dans la zone de notification : elle permet de rouvrir cette fenêtre, de mettre en pause ou de quitter.");
                    } else {
                        paragraph(ui, "Ce bureau n'affiche pas d'icône de notification. Sans la fenêtre, le programme continue sans être visible : le lancer de nouveau rouvre cette fenêtre.");
                    }
                    ui.horizontal_wrapped(|ui| {
                        if main_button(ui, if v.icon { "Compris" } else { "Laisser tourner" }, true) {
                            if v.icon {
                                act(Action::ClosingExplained);
                            }
                            self.close = true;
                            ui.ctx().send_viewport_cmd(ViewportCommand::Close);
                        }
                        if danger(ui, "Quitter le programme") {
                            act(Action::Quit);
                        }
                    });
                }
                Dialog::Unpair => {
                    title(ui, "Dissocier ce PC ?");
                    paragraph(ui, "Plus aucun log ne partira. Une nouvelle association se fera depuis le site.");
                    ui.horizontal_wrapped(|ui| {
                        if danger(ui, "Dissocier") {
                            act(Action::Unpair);
                            self.dialog = None;
                        }
                        if ui.button("Annuler").clicked() {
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

const PAIR_HELP: &str = "PC non associé : rien n'est envoyé. Il faut un compte vérifié sur le site (adresse mail et mot de passe). Sur la page « Mon compte » du site, se connecter avec ce mot de passe, cliquer sur « Associer ce PC », puis sur « Continuer dans gw2_arcdps_loader ». Cette fenêtre demandera alors une confirmation. Le code vaut 2 minutes.";
const BLOCKED: &str = "Le serveur a bloqué ce compte : plus rien n'est envoyé, et l'associer de nouveau ne sert à rien tant qu'il est bloqué. Vos logs restent sur ce PC. Pour en connaître la raison, contacter le responsable du site. Après un déblocage, associer de nouveau ce PC depuis la page « Mon compte » du site : les logs en attente partiront ensuite.";

/// Why nothing leaves this PC, and what to do.
fn association_help(v: &View) -> &'static str {
    if v.server.is_empty() {
        PAIR_HELP
    } else if v.blocked {
        BLOCKED
    } else {
        REPAIR_HELP
    }
}
const REPAIR_HELP: &str = "Le serveur n'accepte plus ce PC : l'accès a expiré ou a été révoqué. L'associer de nouveau depuis la page « Mon compte » du site, avec un compte vérifié. Les logs en attente partiront ensuite.";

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
