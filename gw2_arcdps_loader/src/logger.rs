//! Log of the program: on screen and in a file. Never put a code or a token in it.

use std::fs::{File, OpenOptions};
use std::io::Write;
use std::path::Path;
use std::sync::Mutex;

static FILE: Mutex<Option<File>> = Mutex::new(None);

/// Empties the log beyond 1 MB.
pub fn open(path: &Path) {
    let too_large = std::fs::metadata(path).is_ok_and(|m| m.len() > 1 << 20);
    let mut options = OpenOptions::new();
    options.create(true);
    if too_large {
        options.write(true).truncate(true)
    } else {
        options.append(true)
    };
    #[cfg(unix)]
    std::os::unix::fs::OpenOptionsExt::mode(&mut options, 0o600);
    if let Ok(mut f) = FILE.lock() {
        *f = options.open(path).ok();
    }
}

pub fn write(message: std::fmt::Arguments<'_>) {
    let line = format!("{} {}\n", jiff::Zoned::now().strftime("%Y-%m-%d %H:%M:%S"), message.to_string().replace(['\n', '\r'], " "));
    // There is no console on Windows: a failure does not matter.
    let _ = std::io::stderr().write_all(line.as_bytes());
    if let Ok(mut f) = FILE.lock()
        && let Some(f) = f.as_mut()
    {
        let _ = f.write_all(line.as_bytes());
    }
}

macro_rules! log_line {
    ($($a:tt)*) => { $crate::logger::write(format_args!($($a)*)) };
}
pub(crate) use log_line;
