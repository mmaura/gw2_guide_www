//! What depends on the system: folders, secret, automatic startup, messages.

use std::path::PathBuf;

#[cfg(target_os = "linux")]
mod linux;
#[cfg(target_os = "linux")]
pub use linux::*;
#[cfg(windows)]
mod windows;
#[cfg(windows)]
pub use windows::*;

/// Removes the paths that lead to the same folder, through links.
fn distinct(folders: Vec<PathBuf>) -> Vec<String> {
    let mut seen = Vec::new();
    let mut list = Vec::new();
    for d in folders {
        let real = dunce::canonicalize(&d).unwrap_or_else(|_| d.clone());
        if !seen.contains(&real) {
            seen.push(real);
            list.extend(d.to_str().map(str::to_owned));
        }
    }
    list
}
