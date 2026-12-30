//! PC program: watches the arcdps log folder and sends each
//! finished fight to the history server. Contract: memoire/programme-pc.md.
#![windows_subsystem = "windows"]

mod archive;
mod client;
mod dessin;
mod fenetre;
mod icone;
mod local_port;
mod logger;
mod pairing;
mod pipe;
mod state;
mod systeme;
#[cfg(test)]
mod tests;
mod upload;
mod watcher;

use std::process::ExitCode;
use std::sync::Arc;
use std::sync::mpsc;
use std::time::{Duration, Instant};
use std::{fs, thread};

use local_port::PortOwner;
use logger::log_line;
use state::{App, Command};

const NAME: &str = "gw2_arcdps_loader";

fn main() -> ExitCode {
    let mut background = false;
    for a in std::env::args().skip(1) {
        match a.as_str() {
            "--background" | "--discret" => background = true, // automatic startup: no window
            "--window" => return fenetre::lancer(),
            "--version" => {
                println!("{}", env!("CARGO_PKG_VERSION"));
                return ExitCode::SUCCESS;
            }
            _ => {
                eprintln!("Usage : {NAME} [--background | --version]");
                return ExitCode::from(2);
            }
        }
    }
    match launch(background) {
        Ok(()) => ExitCode::SUCCESS,
        Err(message) => {
            systeme::avertir(&message);
            ExitCode::FAILURE
        }
    }
}

fn launch(background: bool) -> Result<(), String> {
    let config = systeme::dossier_config().ok_or("Dossier de configuration introuvable.")?;
    let folder = config.join(NAME);
    let problem = |e: std::io::Error| format!("Dossier de réglages inutilisable ({}) : {}.", folder.display(), state::describe_error(&e));
    let mut builder = fs::DirBuilder::new();
    builder.recursive(true);
    #[cfg(unix)]
    std::os::unix::fs::DirBuilderExt::mode(&mut builder, 0o700);
    builder.create(&folder).map_err(problem)?;

    let listener = match local_port::open() {
        Ok(e) => e,
        Err(e) => match local_port::port_owner() {
            // The instance already running sees this file and opens its window.
            PortOwner::Ourselves if !background => return fs::write(folder.join("open"), "").map_err(problem),
            PortOwner::Ourselves => return Ok(()),
            PortOwner::Other => return Err(format!("Le port {} est déjà pris par un autre programme ({e}). Fermer celui-ci, puis relancer {NAME}.", local_port::PORT)),
        },
    };

    systeme::preparer();
    logger::open(&folder.join("log.txt"));
    let _ = fs::remove_file(folder.join("open"));
    let (commands, received) = mpsc::channel();
    let app = Arc::new(App::new(&folder, commands).map_err(problem)?);
    log_line!("started {}", env!("CARGO_PKG_VERSION"));

    let a = app.clone();
    thread::spawn(move || local_port::serve(listener, a));
    let a = app.clone();
    thread::spawn(move || a.watch());
    let a = app.clone();
    thread::spawn(move || a.upload_loop());
    let a = app.clone();
    thread::spawn(move || tick(&a));
    if !background {
        let _ = app.commands.send(Command::Open);
    }
    run_loop(&app, &received);
    // The lock guarantees that no setting is being written. An interrupted
    // upload stays waiting and will leave again.
    let _lock = app.lock();
    log_line!("stopped");
    std::process::exit(0);
}

/// Holds the window, one at most, until the order to quit.
fn run_loop(app: &Arc<App>, received: &mpsc::Receiver<Command>) {
    let mut window: Option<pipe::Window> = None;
    let mut number = 0;
    for order in received {
        match order {
            Command::Open => {
                // A new window comes in front of the others, which a program
                // cannot ask for a window already open.
                if let Some(f) = window.take() {
                    f.close();
                }
                number += 1;
                match pipe::Window::open(app, number) {
                    Ok(f) => window = Some(f),
                    Err(e) => log_line!("window: {e}"),
                }
            }
            Command::Closed(id) => {
                if let Some(f) = window.take_if(|f| f.id == id) {
                    f.conclude();
                    app.cancel_pairing();
                    app.lock().folder_choice = None;
                }
            }
            Command::Quit => {
                if let Some(f) = window.take() {
                    f.close();
                }
                return;
            }
        }
    }
}

/// Every second: icon, notifications, request to open from another instance.
fn tick(app: &Arc<App>) {
    const BETWEEN_REJECTIONS: Duration = Duration::from_secs(60);
    let mut icon = icone::Icone::poser(app.clone());
    let mut last_rejection: Option<Instant> = None;
    loop {
        icon.actualiser();
        if fs::remove_file(app.file_path("open")).is_ok() {
            let _ = app.commands.send(Command::Open);
        }
        let mut messages: Vec<String> = Vec::new();
        {
            let mut i = app.lock();
            messages.extend(i.pending_notices.drain(..));
            // Grouped: a folder full of old damaged logs makes only one message.
            if i.unreported_rejections > 0 && last_rejection.is_none_or(|t| t.elapsed() >= BETWEEN_REJECTIONS) {
                last_rejection = Some(Instant::now());
                messages.push(match std::mem::take(&mut i.unreported_rejections) {
                    1 => "Un log n'a pas pu être pris en compte. Le détail est dans la fenêtre du programme.".into(),
                    n => format!("{n} logs n'ont pas pu être pris en compte. Le détail est dans la fenêtre du programme."),
                });
            }
        }
        for m in messages {
            systeme::notifier(&m);
        }
        thread::sleep(Duration::from_secs(1));
    }
}
