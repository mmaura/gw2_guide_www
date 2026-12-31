//! Checks that a file is a complete arcdps log. Same rules as the server
//! (`serveur/evtc/evtc.go`): keep them identical.

use std::fs::File;
use std::io::{self, Read, Seek};
use std::path::Path;

/// Largest content, uncompressed, as on the server.
pub const MAX_SIZE: u64 = 512 << 20;

/// Why a content is not a whole log. The variant names are written to the log of the program.
#[derive(Debug, Clone, Copy)]
pub enum Defect {
    TooShort,
    TooLarge,
    UnknownFormat,
    BrokenArchive,
    NotSingleFile,
    UnreadableEntry,
    NoLogInside,
    Corrupted,
    UncompressedTooLarge,
}

impl Defect {
    /// Key of the sentence shown to the user.
    pub fn key(self) -> &'static str {
        match self {
            Defect::TooShort => "defect.tooShort",
            Defect::TooLarge => "defect.tooLarge",
            Defect::UnknownFormat => "defect.unknownFormat",
            Defect::BrokenArchive => "defect.brokenArchive",
            Defect::NotSingleFile => "defect.notSingleFile",
            Defect::UnreadableEntry => "defect.unreadableEntry",
            Defect::NoLogInside => "defect.noLogInside",
            Defect::Corrupted => "defect.corrupted",
            Defect::UncompressedTooLarge => "defect.uncompressedTooLarge",
        }
    }
}

#[derive(Debug)]
pub enum Error {
    /// The content is not a whole log. May change if it is still being written.
    Invalid(Defect),
    /// The cause is only printed by the tests: the file is read again later.
    Reading(#[cfg_attr(not(test), expect(dead_code))] io::Error),
}

/// Reads the whole archive, keeping nothing, and stops at `max_size`: the size
/// announced by an archive may lie.
pub fn check(path: &Path, max_size: u64) -> Result<(), Error> {
    use Error::{Invalid, Reading};
    let mut f = File::open(path).map_err(Reading)?;
    let mut start = [0; 4];
    f.read_exact(&mut start).map_err(|_| Invalid(Defect::TooShort))?;
    match &start {
        b"EVTC" => {
            let size = f.metadata().map_err(Reading)?.len();
            return if size > max_size { Err(Invalid(Defect::TooLarge)) } else { Ok(()) };
        }
        b"PK\x03\x04" => {}
        _ => return Err(Invalid(Defect::UnknownFormat)),
    }
    f.rewind().map_err(Reading)?;
    let mut archive = zip::ZipArchive::new(io::BufReader::new(f)).map_err(|_| Invalid(Defect::BrokenArchive))?;
    if archive.len() != 1 {
        return Err(Invalid(Defect::NotSingleFile));
    }
    let mut content = archive.by_index(0).map_err(|_| Invalid(Defect::UnreadableEntry))?;
    if content.read_exact(&mut start).is_err() || &start != b"EVTC" {
        return Err(Invalid(Defect::NoLogInside));
    }
    // Reading to the end also checks the CRC.
    let read = io::copy(&mut content.take(max_size - 4 + 1), &mut io::sink()).map_err(|_| Invalid(Defect::Corrupted))?;
    if read + 4 > max_size {
        return Err(Invalid(Defect::UncompressedTooLarge));
    }
    Ok(())
}
