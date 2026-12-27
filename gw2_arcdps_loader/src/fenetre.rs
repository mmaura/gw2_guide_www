//! La fenêtre. Couleurs : THEME-GUILDE.md.

use std::io::{BufRead, Write};
use std::process::ExitCode;
use std::sync::mpsc::{Receiver, channel};

use eframe::egui::{self, Color32, CornerRadius, Frame, Margin, RichText, Stroke, Ui, ViewportCommand, vec2};

use crate::dessin::{Dessin, dessiner};
use crate::tube::{Action, Ligne, Voyant, Vue, VueChoix, VueDemande};

const FOND: Color32 = Color32::from_rgb(11, 14, 20);
const SURFACE: Color32 = Color32::from_rgb(18, 23, 34);
const SURFACE2: Color32 = Color32::from_rgb(24, 32, 48);
const SURFACE3: Color32 = Color32::from_rgb(30, 39, 56);
const TRAIT: Color32 = Color32::from_rgb(36, 45, 64);
const TRAIT2: Color32 = Color32::from_rgb(48, 59, 82);
const TEXTE: Color32 = Color32::from_rgb(231, 233, 239);
const DISCRET: Color32 = Color32::from_rgb(138, 147, 168);
const OR: Color32 = Color32::from_rgb(201, 162, 75);
const OR2: Color32 = Color32::from_rgb(230, 201, 127);
const BON: Color32 = Color32::from_rgb(143, 220, 174);
const ERREUR: Color32 = Color32::from_rgb(242, 163, 156);
const FOND_ERREUR: Color32 = Color32::from_rgb(45, 32, 40);

pub fn lancer() -> ExitCode {
    let (envoi, vues) = channel();
    let icone = egui::IconData { rgba: dessiner(Dessin::Envoi, 64), width: 64, height: 64 };
    let options = eframe::NativeOptions {
        viewport: egui::ViewportBuilder::default().with_app_id("gw2_arcdps_loader").with_icon(icone).with_inner_size([580.0, 640.0]).with_min_inner_size([400.0, 360.0]),
        ..Default::default()
    };
    let resultat = eframe::run_native(
        "gw2_arcdps_loader",
        options,
        Box::new(move |cc| {
            habiller(&cc.egui_ctx);
            let ctx = cc.egui_ctx.clone();
            std::thread::spawn(move || {
                for ligne in std::io::stdin().lock().lines().map_while(Result::ok).filter(|l| !l.is_empty()) {
                    if let Ok(vue) = serde_json::from_str::<Vue>(&ligne)
                        && envoi.send(vue).is_ok()
                    {
                        ctx.request_repaint();
                    }
                }
                std::process::exit(0); // le programme s'est arrêté
            });
            Ok(Box::new(Fenetre {
                vues,
                vue: None,
                onglet: Onglet::Etat,
                chemin: None,
                selecteur: None,
                anciens: false,
                appareil: None,
                compris: false,
                dialogue: None,
                devant: false,
                fermer: false,
            }))
        }),
    );
    match resultat {
        Ok(()) => ExitCode::SUCCESS,
        Err(e) => {
            eprintln!("fenêtre : {e}");
            ExitCode::FAILURE
        }
    }
}

fn habiller(ctx: &egui::Context) {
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
        v.override_text_color = Some(TEXTE);
        v.panel_fill = FOND;
        v.window_fill = SURFACE;
        v.window_stroke = Stroke::new(1.0, TRAIT2);
        v.extreme_bg_color = SURFACE2;
        v.selection.bg_fill = Color32::from_rgb(92, 76, 40);
        v.selection.stroke = Stroke::new(1.0, OR2);
        let coins = CornerRadius::same(8);
        for (w, fond, trait_) in [
            (&mut v.widgets.noninteractive, SURFACE, TRAIT),
            (&mut v.widgets.inactive, SURFACE2, TRAIT2),
            (&mut v.widgets.hovered, SURFACE3, OR),
            (&mut v.widgets.active, SURFACE3, OR2),
            (&mut v.widgets.open, SURFACE3, OR),
        ] {
            w.bg_fill = fond;
            w.weak_bg_fill = fond;
            w.bg_stroke = Stroke::new(1.0, trait_);
            w.corner_radius = coins;
            w.expansion = 0.0;
        }
    });
}

#[derive(PartialEq, Clone, Copy)]
enum Onglet {
    Etat,
    Reglages,
}

#[derive(PartialEq, Clone, Copy)]
enum Dialogue {
    Fermeture,
    Dissocier,
}

struct Fenetre {
    vues: Receiver<Vue>,
    vue: Option<Vue>,
    onglet: Onglet,
    /// Saisie du chemin, tant qu'elle n'est pas envoyée.
    chemin: Option<String>,
    selecteur: Option<Receiver<Option<String>>>,
    anciens: bool,
    appareil: Option<String>,
    compris: bool,
    dialogue: Option<Dialogue>,
    /// Placée au-dessus des autres, le temps d'une demande d'association.
    devant: bool,
    fermer: bool,
}

fn agir(action: Action) {
    if let Ok(ligne) = serde_json::to_string(&action) {
        let mut sortie = std::io::stdout().lock();
        let _ = writeln!(sortie, "{ligne}").and_then(|()| sortie.flush());
    }
}

impl eframe::App for Fenetre {
    fn logic(&mut self, ctx: &egui::Context, _frame: &mut eframe::Frame) {
        while let Ok(v) = self.vues.try_recv() {
            let (avant, apres) = (self.vue.as_ref(), &v);
            let id = |v: &Vue| (v.demande.as_ref().map(|d| d.id), v.choix.as_ref().map(|c| c.id));
            if avant.map(id) != Some(id(apres)) {
                self.compris = false;
                self.anciens = false;
                self.appareil = None;
            }
            // Premiers réglages : montrer d'abord ce qui reste à faire.
            if avant.is_none() && (!apres.associe || apres.dossier.is_empty()) {
                self.onglet = Onglet::Reglages;
            }
            self.vue = Some(v);
        }
        if let Some(r) = self.selecteur.as_ref().and_then(|s| s.try_recv().ok()) {
            self.selecteur = None;
            if let Some(chemin) = r {
                agir(Action::VerifierDossier(chemin));
            }
        }
        let devant = self.vue.as_ref().is_some_and(|v| v.demande.is_some());
        if devant != self.devant {
            self.devant = devant;
            ctx.send_viewport_cmd(ViewportCommand::WindowLevel(if devant { egui::WindowLevel::AlwaysOnTop } else { egui::WindowLevel::Normal }));
            if devant {
                ctx.send_viewport_cmd(ViewportCommand::Focus);
                ctx.send_viewport_cmd(ViewportCommand::RequestUserAttention(egui::UserAttentionType::Informational));
            }
        }
        if ctx.input(|i| i.viewport().close_requested()) && !self.fermer && self.vue.as_ref().is_some_and(|v| !v.fermeture_expliquee || !v.icone) {
            ctx.send_viewport_cmd(ViewportCommand::CancelClose);
            self.dialogue = Some(Dialogue::Fermeture);
        }
    }

    fn ui(&mut self, ui: &mut Ui, _frame: &mut eframe::Frame) {
        let Some(vue) = self.vue.take() else {
            egui::CentralPanel::default().show(ui, |ui| ui.centered_and_justified(|ui| ui.label("Ouverture…")));
            return;
        };
        let marge = Margin::symmetric(18, 14);
        if let Some(d) = &vue.demande {
            egui::CentralPanel::default().frame(Frame::new().fill(FOND).inner_margin(marge)).show(ui, |ui| defiler(ui, |ui| self.association(ui, d, &vue)));
        } else if let Some(c) = &vue.choix {
            egui::CentralPanel::default().frame(Frame::new().fill(FOND).inner_margin(marge)).show(ui, |ui| defiler(ui, |ui| self.dossier(ui, c, &vue)));
        } else {
            egui::Panel::top("onglets").frame(Frame::new().fill(FOND).inner_margin(Margin { left: 18, right: 18, top: 12, bottom: 8 })).show(ui, |ui| {
                ui.horizontal(|ui| {
                    for (o, nom) in [(Onglet::Etat, "État"), (Onglet::Reglages, "Réglages")] {
                        let actif = self.onglet == o;
                        let (fond, texte, trait_) = if actif { (Color32::from_rgb(38, 35, 32), OR2, OR) } else { (Color32::TRANSPARENT, DISCRET, Color32::TRANSPARENT) };
                        if ui.add(egui::Button::new(RichText::new(nom).color(texte)).fill(fond).stroke(Stroke::new(1.0, trait_))).clicked() {
                            self.onglet = o;
                        }
                    }
                });
            });
            egui::CentralPanel::default().frame(Frame::new().fill(FOND).inner_margin(marge)).show(ui, |ui| {
                defiler(ui, |ui| match self.onglet {
                    Onglet::Etat => self.etat(ui, &vue),
                    Onglet::Reglages => self.reglages(ui, &vue),
                });
            });
        }
        self.dialogues(ui.ctx(), &vue);
        self.vue = Some(vue);
    }
}

fn defiler(ui: &mut Ui, contenu: impl FnOnce(&mut Ui)) {
    egui::ScrollArea::vertical().auto_shrink(false).show(ui, |ui| {
        ui.set_max_width(ui.available_width() - 10.0); // place de la barre
        contenu(ui);
    });
}

fn carte(ui: &mut Ui, contenu: impl FnOnce(&mut Ui)) {
    Frame::new().fill(SURFACE).stroke(Stroke::new(1.0, TRAIT)).corner_radius(CornerRadius::same(12)).inner_margin(Margin::symmetric(18, 16)).show(ui, |ui| {
        ui.set_width(ui.available_width());
        contenu(ui);
    });
    ui.add_space(6.0);
}

/// Espaces insécables : pas de « : » seul en début de ligne.
fn insecable(texte: &str) -> String {
    [" :", " ?", " »"].iter().fold(texte.replace("« ", "«\u{a0}"), |t, s| t.replace(s, &format!("\u{a0}{}", &s[1..])))
}

fn titre(ui: &mut Ui, texte: &str) {
    ui.add(egui::Label::new(RichText::new(insecable(texte)).heading().strong().color(OR2)).wrap());
}

fn paragraphe(ui: &mut Ui, texte: impl Into<String>) {
    ui.add(egui::Label::new(insecable(&texte.into())).wrap());
}

fn note(ui: &mut Ui, texte: impl Into<String>) {
    ui.add(egui::Label::new(RichText::new(insecable(&texte.into())).small().color(DISCRET)).wrap());
}

fn alerte(ui: &mut Ui, texte: &str) {
    Frame::new().fill(FOND_ERREUR).stroke(Stroke::new(1.0, Color32::from_rgb(110, 58, 60))).corner_radius(CornerRadius::same(8)).inner_margin(Margin::symmetric(12, 10)).show(
        ui,
        |ui| {
            ui.set_width(ui.available_width());
            ui.add(egui::Label::new(RichText::new(insecable(texte)).color(ERREUR)).wrap());
        },
    );
}

fn principal(ui: &mut Ui, texte: &str, actif: bool) -> bool {
    let b = egui::Button::new(RichText::new(texte).strong().color(Color32::from_rgb(23, 18, 10))).fill(OR).stroke(Stroke::new(1.0, OR2));
    ui.add_enabled(actif, b).clicked()
}

fn danger(ui: &mut Ui, texte: &str) -> bool {
    ui.add(egui::Button::new(RichText::new(texte).color(ERREUR)).fill(SURFACE).stroke(Stroke::new(1.0, Color32::from_rgb(110, 58, 60)))).clicked()
}

fn couleur(v: Voyant) -> Color32 {
    match v {
        Voyant::Bon => BON,
        Voyant::Neutre => DISCRET,
        Voyant::Erreur => ERREUR,
    }
}

fn champ(ui: &mut Ui, nom: &str, valeur: &str) {
    note(ui, nom);
    ui.add(egui::Label::new(RichText::new(valeur).strong()).wrap());
}

impl Fenetre {
    fn etat(&mut self, ui: &mut Ui, v: &Vue) {
        carte(ui, |ui| {
            ui.horizontal(|ui| {
                let (place, _) = ui.allocate_exact_size(vec2(14.0, 20.0), egui::Sense::hover());
                ui.painter().circle_filled(place.center(), 6.0, couleur(v.voyant));
                titre(ui, &v.resume);
            });
            if !v.alerte.is_empty() {
                note(ui, v.alerte.as_str());
                if ui.button("Compris").clicked() {
                    agir(Action::EffacerAlerte);
                }
            }
            if !v.lecture.is_empty() {
                alerte(ui, &v.lecture);
            }
            if !v.associe {
                alerte(ui, association_help(v));
            }
            if v.dossier.is_empty() && ui.button("Choisir le dossier des logs").clicked() {
                self.onglet = Onglet::Reglages;
            }
            let mut compte = format!("{} envoyé(s), {} en attente, {} refusé(s)", v.envoyes, v.attente, v.refuses);
            if v.en_ecriture > 0 {
                compte += &format!(", {} en cours d'écriture", v.en_ecriture);
            }
            paragraphe(ui, compte);
            if v.associe && !v.server_wait.is_empty() && v.attente > 0 {
                note(ui, v.server_wait.as_str());
            } else if v.associe && !v.liaison.is_empty() && v.attente > 0 {
                note(ui, format!("{} Nouvel essai automatique.", v.liaison));
            }
            ui.horizontal_wrapped(|ui| {
                if v.pause {
                    if principal(ui, "Reprendre", true) {
                        agir(Action::Pause(false));
                    }
                } else if ui.button("Mettre en pause").clicked() {
                    agir(Action::Pause(true));
                }
                // Trying before the time given by the server is useless.
                if v.associe && v.attente > 0 && v.server_wait.is_empty() && ui.button("Réessayer maintenant").clicked() {
                    agir(Action::Reessayer);
                }
            });
        });
        carte(ui, |ui| {
            titre(ui, "Derniers logs");
            if v.logs.is_empty() {
                paragraphe(ui, "Aucun log pour le moment.");
                return;
            }
            for l in &v.logs {
                log(ui, l);
            }
            note(ui, "Le résultat des combats, down ou try, est sur le site : ce programme a seulement le droit d'envoyer.");
        });
    }

    fn reglages(&mut self, ui: &mut Ui, v: &Vue) {
        carte(ui, |ui| {
            titre(ui, "1. Compte");
            if v.associe {
                champ(ui, "Serveur", &v.serveur);
                champ(ui, "Compte", &v.compte);
                if danger(ui, "Dissocier ce PC") {
                    self.dialogue = Some(Dialogue::Dissocier);
                }
            } else {
                alerte(ui, association_help(v));
            }
        });
        carte(ui, |ui| {
            titre(ui, "2. Dossier des logs");
            if v.dossier.is_empty() {
                for p in &v.possibles {
                    champ(ui, "Dossier trouvé", p);
                    if principal(ui, "Choisir ce dossier", true) {
                        agir(Action::VerifierDossier(p.clone()));
                    }
                }
                if v.possibles.is_empty() {
                    paragraphe(ui, "Dossier non trouvé. En général : Documents/Guild Wars 2/addons/arcdps/arcdps.cbtlogs");
                }
            } else {
                champ(ui, "Dossier surveillé", &v.dossier);
            }
            if ui.add_enabled(self.selecteur.is_none(), egui::Button::new("Parcourir…")).clicked() {
                self.parcourir(ui.ctx().clone(), v);
            }
            note(ui, "Ou donner son chemin complet :");
            let chemin = self.chemin.get_or_insert_with(|| v.dossier.clone());
            let champ = ui.add(egui::TextEdit::singleline(chemin).desired_width(f32::INFINITY).margin(Margin::symmetric(10, 8)));
            let valide = champ.lost_focus() && ui.input(|i| i.key_pressed(egui::Key::Enter));
            if ui.add_enabled(!chemin.trim().is_empty(), egui::Button::new("Vérifier ce dossier")).clicked() || (valide && !chemin.trim().is_empty()) {
                agir(Action::VerifierDossier(chemin.clone()));
            }
        });
        carte(ui, |ui| {
            titre(ui, "Programme");
            let mut auto = v.auto;
            if ui.checkbox(&mut auto, "Lancer avec la session").changed() {
                agir(Action::Auto(auto));
            }
            if v.auto {
                note(ui, "Si le programme change de place, décocher puis cocher de nouveau.");
            }
            if v.auto_ancien {
                alerte(ui, "L'ancien programme, gw2-surveillance, se lance encore avec la session : le désactiver depuis sa page avant de le supprimer.");
            }
            note(ui, format!("Version {}. Fermer cette fenêtre n'arrête pas la surveillance.", env!("CARGO_PKG_VERSION")));
            note(ui, "Portail Guild Wars 2, © 2026 mmaura, licence AGPL 3 : github.com/mmaura/gw2_guide_www. Programme non officiel, sans lien avec ArenaNet.");
            if danger(ui, "Quitter le programme") {
                agir(Action::Quitter);
            }
        });
    }

    fn parcourir(&mut self, ctx: egui::Context, v: &Vue) {
        let (envoi, choix) = channel();
        self.selecteur = Some(choix);
        let depart = Some(&v.dossier).filter(|d| !d.is_empty()).or(v.possibles.first()).cloned();
        std::thread::spawn(move || {
            let mut d = rfd::FileDialog::new().set_title("Dossier des logs d'arcdps");
            if let Some(p) = depart {
                d = d.set_directory(p);
            }
            let _ = envoi.send(d.pick_folder().map(|p| p.to_string_lossy().into_owned()));
            ctx.request_repaint();
        });
    }

    fn dossier(&mut self, ui: &mut Ui, c: &VueChoix, v: &Vue) {
        carte(ui, |ui| {
            titre(ui, if c.erreur.is_empty() { "Surveiller ce dossier ?" } else { "Dossier refusé" });
            champ(ui, "Dossier", &c.chemin);
            if !c.erreur.is_empty() {
                alerte(ui, &c.erreur);
                if ui.button("Retour").clicked() {
                    agir(Action::AnnulerDossier);
                }
                return;
            }
            let poids = if c.nombre > 0 { format!(", {} Mo au plus", c.mo) } else { String::new() };
            paragraphe(ui, format!("Il contient {} log(s){poids}. Le programme y lit seulement : il n'y change et n'y efface rien.", c.nombre));
            ui.add_space(4.0);
            ui.label(RichText::new("Que faut-il envoyer ?").strong());
            ui.radio_value(&mut self.anciens, false, "Seulement les prochains combats");
            if c.nombre > 0 {
                ui.radio_value(&mut self.anciens, true, format!("Aussi les {} log(s) déjà présents", c.nombre));
            }
            ui.add_space(4.0);
            if v.associe {
                note(ui, format!("Envoi à {}, au nom de {}.", v.serveur, v.compte));
            } else {
                note(ui, "Rien ne partira avant d'avoir associé ce PC depuis le site.");
            }
            ui.horizontal_wrapped(|ui| {
                if principal(ui, "Surveiller ce dossier", true) {
                    agir(Action::ConfirmerDossier { id: c.id, anciens: self.anciens });
                    self.chemin = None;
                    self.onglet = if v.associe { Onglet::Etat } else { Onglet::Reglages };
                }
                if ui.button("Annuler").clicked() {
                    agir(Action::AnnulerDossier);
                }
            });
        });
    }

    fn association(&mut self, ui: &mut Ui, d: &VueDemande, v: &Vue) {
        carte(ui, |ui| {
            titre(ui, "Associer ce PC ?");
            champ(ui, "Serveur", &d.serveur);
            if !d.erreur.is_empty() {
                alerte(ui, &d.erreur);
                if ui.button("Fermer").clicked() {
                    agir(Action::AnnulerAssociation);
                }
                return;
            }
            if d.en_echange || d.compte.is_empty() {
                ui.horizontal(|ui| {
                    ui.spinner();
                    ui.label(if d.en_echange { "Association en cours…" } else { "Vérification du code…" });
                });
                if !d.en_echange && ui.button("Annuler").clicked() {
                    agir(Action::AnnulerAssociation);
                }
                return;
            }
            champ(ui, "Compte", &d.compte);
            paragraphe(ui, "Les logs de combat de ce PC seront envoyés à ce serveur, au nom de ce compte. Ils contiennent les noms de compte de tout le groupe.");
            note(ui, "Ne continuer que si vous venez de cliquer sur « Associer ce PC » sur le site de l'historique.");
            if d.change {
                alerte(ui, &format!("Attention : ce n'est pas l'association actuelle. Aujourd'hui, les logs vont à {}, au nom de {}.", v.serveur, v.compte));
                if v.attente > 0 {
                    paragraphe(ui, format!("{} log(s) en attente partiront vers le nouveau serveur.", v.attente));
                }
                ui.checkbox(&mut self.compris, "Je veux changer de serveur ou de compte");
            }
            note(ui, "Nom de ce PC, visible dans « Mes appareils » :");
            let appareil = self.appareil.get_or_insert_with(|| v.nom_pc.clone());
            ui.add(egui::TextEdit::singleline(appareil).char_limit(60).desired_width(f32::INFINITY).margin(Margin::symmetric(10, 8)));
            ui.horizontal_wrapped(|ui| {
                if principal(ui, "Associer", (!d.change || self.compris) && !appareil.trim().is_empty()) {
                    agir(Action::ConfirmerAssociation { id: d.id, appareil: appareil.clone(), compris: self.compris });
                }
                if ui.button("Annuler").clicked() {
                    agir(Action::AnnulerAssociation);
                }
            });
        });
    }

    fn dialogues(&mut self, ctx: &egui::Context, v: &Vue) {
        let Some(dialogue) = self.dialogue else { return };
        let cadre = Frame::new().fill(SURFACE).stroke(Stroke::new(1.0, OR)).corner_radius(CornerRadius::same(12)).inner_margin(Margin::same(18));
        let reponse = egui::Modal::new(egui::Id::unique("dialogue")).frame(cadre).show(ctx, |ui| {
            ui.set_width((ui.ctx().content_rect().width() - 80.0).clamp(240.0, 400.0));
            match dialogue {
                Dialogue::Fermeture => {
                    titre(ui, "La surveillance continue");
                    if v.icone {
                        paragraphe(ui, "Fermer la fenêtre n'arrête pas le programme. Son icône reste dans la zone de notification : elle permet de rouvrir cette fenêtre, de mettre en pause ou de quitter.");
                    } else {
                        paragraphe(ui, "Ce bureau n'affiche pas d'icône de notification. Sans la fenêtre, le programme continue sans être visible : le lancer de nouveau rouvre cette fenêtre.");
                    }
                    ui.horizontal_wrapped(|ui| {
                        if principal(ui, if v.icone { "Compris" } else { "Laisser tourner" }, true) {
                            if v.icone {
                                agir(Action::FermetureExpliquee);
                            }
                            self.fermer = true;
                            ui.ctx().send_viewport_cmd(ViewportCommand::Close);
                        }
                        if danger(ui, "Quitter le programme") {
                            agir(Action::Quitter);
                        }
                    });
                }
                Dialogue::Dissocier => {
                    titre(ui, "Dissocier ce PC ?");
                    paragraphe(ui, "Plus aucun log ne partira. Une nouvelle association se fera depuis le site.");
                    ui.horizontal_wrapped(|ui| {
                        if danger(ui, "Dissocier") {
                            agir(Action::Dissocier);
                            self.dialogue = None;
                        }
                        if ui.button("Annuler").clicked() {
                            self.dialogue = None;
                        }
                    });
                }
            }
        });
        if reponse.should_close() && !self.fermer {
            self.dialogue = None;
        }
    }
}

const ASSOCIER: &str = "PC non associé : rien n'est envoyé. Il faut un compte vérifié sur le site (adresse mail et mot de passe). Sur la page « Mon compte » du site, se connecter avec ce mot de passe, cliquer sur « Associer ce PC », puis sur « Continuer dans gw2_arcdps_loader ». Cette fenêtre demandera alors une confirmation. Le code vaut 2 minutes.";
const BLOCKED: &str = "Le serveur a bloqué ce compte : plus rien n'est envoyé, et l'associer de nouveau ne sert à rien tant qu'il est bloqué. Vos logs restent sur ce PC. Pour en connaître la raison, contacter le responsable du site. Après un déblocage, associer de nouveau ce PC depuis la page « Mon compte » du site : les logs en attente partiront ensuite.";

/// Why nothing leaves this PC, and what to do.
fn association_help(v: &Vue) -> &'static str {
    if v.serveur.is_empty() {
        ASSOCIER
    } else if v.blocked {
        BLOCKED
    } else {
        REASSOCIER
    }
}
const REASSOCIER: &str = "Le serveur n'accepte plus ce PC : l'accès a expiré ou a été révoqué. L'associer de nouveau depuis la page « Mon compte » du site, avec un compte vérifié. Les logs en attente partiront ensuite.";

fn log(ui: &mut Ui, l: &Ligne) {
    ui.separator();
    ui.horizontal_top(|ui| {
        let droite = (ui.available_width() * 0.42).min(230.0);
        ui.allocate_ui(vec2(ui.available_width() - droite - 8.0, 0.0), |ui| {
            ui.vertical(|ui| {
                ui.spacing_mut().item_spacing.y = 2.0;
                ui.add(egui::Label::new(RichText::new(&l.boss).strong()).wrap());
                note(ui, format!("{}, {}", l.nom, l.heure));
            });
        });
        ui.with_layout(egui::Layout::top_down(egui::Align::Max), |ui| {
            ui.spacing_mut().item_spacing.y = 2.0;
            ui.add(egui::Label::new(RichText::new(&l.etat).color(couleur(l.voyant))).wrap());
            if !l.detail.is_empty() {
                note(ui, l.detail.as_str());
            }
        });
    });
}
