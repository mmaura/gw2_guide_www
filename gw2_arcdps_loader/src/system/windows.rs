use std::path::PathBuf;
use std::{env, io, ptr, slice};

use crate::i18n::Message;
use crate::state::describe_error;

use windows_sys::Win32::Foundation::{ERROR_FILE_NOT_FOUND, LocalFree};
use windows_sys::Win32::Security::Cryptography::{CRYPT_INTEGER_BLOB, CRYPTPROTECT_UI_FORBIDDEN, CryptProtectData, CryptUnprotectData};
use windows_sys::Win32::System::Com::CoTaskMemFree;
use windows_sys::Win32::System::Registry::{HKEY_CURRENT_USER, REG_SZ, RRF_RT_REG_SZ, RegDeleteKeyValueW, RegGetValueW, RegSetKeyValueW};
use windows_sys::Win32::UI::Shell::{FOLDERID_Documents, SHGetKnownFolderPath, SetCurrentProcessExplicitAppUserModelID};
use windows_sys::Win32::UI::WindowsAndMessaging::{AllowSetForegroundWindow, MB_ICONWARNING, MB_OK, MessageBoxW};

const IDENTITY: &str = "gw2_arcdps_loader";

fn wide(s: &str) -> Vec<u16> {
    s.encode_utf16().chain([0]).collect()
}

pub fn config_folder() -> Option<PathBuf> {
    env::var_os("APPDATA").map(PathBuf::from).filter(|p| p.is_absolute())
}

/// No console under Windows: a message goes through a dialog box.
pub fn show_error(message: &str) {
    let (text, title) = (wide(message), wide(IDENTITY));
    // SAFETY: two zero-terminated strings, alive during the call.
    unsafe { MessageBoxW(ptr::null_mut(), text.as_ptr(), title.as_ptr(), MB_OK | MB_ICONWARNING) };
}

pub fn notify(message: &str) {
    if let Err(e) = notify_rust::Notification::new().app_id(IDENTITY).summary(IDENTITY).body(message).show() {
        crate::logger::log_line!("notification: {e}");
    }
}

/// Gives the program its name in the notifications and the taskbar.
pub fn prepare() {
    let _ = write_registry(&format!("Software\\Classes\\AppUserModelId\\{IDENTITY}"), "DisplayName", IDENTITY);
    // SAFETY: zero-terminated string, alive during the call.
    unsafe { SetCurrentProcessExplicitAppUserModelID(wide(IDENTITY).as_ptr()) };
}

/// Allows the window, another process, to come in front.
pub fn allow_foreground(process: u32) {
    // SAFETY: no pointer.
    unsafe { AllowSetForegroundWindow(process) };
}

pub fn pc_name() -> String {
    env::var("COMPUTERNAME").unwrap_or_default()
}

type Dpapi = unsafe extern "system" fn(*const CRYPT_INTEGER_BLOB, *mut CRYPT_INTEGER_BLOB) -> i32;

unsafe extern "system" fn encrypt(input: *const CRYPT_INTEGER_BLOB, output: *mut CRYPT_INTEGER_BLOB) -> i32 {
    // SAFETY: pointers provided by `dpapi`.
    unsafe { CryptProtectData(input, ptr::null(), ptr::null(), ptr::null(), ptr::null(), CRYPTPROTECT_UI_FORBIDDEN, output) }
}

unsafe extern "system" fn decrypt(input: *const CRYPT_INTEGER_BLOB, output: *mut CRYPT_INTEGER_BLOB) -> i32 {
    // SAFETY: pointers provided by `dpapi`.
    unsafe { CryptUnprotectData(input, ptr::null_mut(), ptr::null(), ptr::null(), ptr::null(), CRYPTPROTECT_UI_FORBIDDEN, output) }
}

/// DPAPI: only this Windows account can read the token again.
fn dpapi(input: &[u8], f: Dpapi) -> io::Result<Vec<u8>> {
    let e = CRYPT_INTEGER_BLOB { cbData: input.len() as u32, pbData: input.as_ptr().cast_mut() };
    let mut s = CRYPT_INTEGER_BLOB { cbData: 0, pbData: ptr::null_mut() };
    // SAFETY: the input is only read; the output is allocated by Windows, copied, then given back.
    unsafe {
        if f(&e, &mut s) == 0 {
            return Err(io::Error::last_os_error());
        }
        let v = slice::from_raw_parts(s.pbData, s.cbData as usize).to_vec();
        LocalFree(s.pbData.cast());
        Ok(v)
    }
}

pub fn protect(clear: &[u8]) -> io::Result<Vec<u8>> {
    dpapi(clear, encrypt)
}
pub fn unprotect(secret: &[u8]) -> io::Result<Vec<u8>> {
    dpapi(secret, decrypt)
}

/// The real Documents folder, even moved or taken over by OneDrive.
fn documents() -> Option<PathBuf> {
    let mut p = ptr::null_mut();
    // SAFETY: Windows allocates a zero-terminated string, read then given back.
    unsafe {
        let code = SHGetKnownFolderPath(&FOLDERID_Documents, 0, ptr::null_mut(), &mut p);
        let v = (code >= 0 && !p.is_null()).then(|| {
            let n = (0..).take_while(|i| *p.add(*i) != 0).count();
            <std::ffi::OsString as std::os::windows::ffi::OsStringExt>::from_wide(slice::from_raw_parts(p, n)).into()
        });
        CoTaskMemFree(p.cast_const().cast());
        v
    }
}

pub fn possible_folders() -> Vec<String> {
    let mut list: Vec<PathBuf> = documents().into_iter().collect();
    list.extend(env::home_dir().map(|m| m.join("Documents")));
    list.extend(env::var_os("OneDrive").filter(|o| !o.is_empty()).map(|o| PathBuf::from(o).join("Documents")));
    super::distinct(list.into_iter().map(|d| d.join("Guild Wars 2").join("addons").join("arcdps").join("arcdps.cbtlogs")).filter(|d| d.is_dir()).collect())
}

const AUTO_KEY: &str = "Software\\Microsoft\\Windows\\CurrentVersion\\Run";
const AUTO_NAME: &str = "GW2ArcdpsLoader";

fn write_registry(key: &str, name: &str, value: &str) -> io::Result<()> {
    let (key, name, value) = (wide(key), wide(name), wide(value));
    // SAFETY: zero-terminated strings; the size is that of `value`, in bytes.
    let code = unsafe { RegSetKeyValueW(HKEY_CURRENT_USER, key.as_ptr(), name.as_ptr(), REG_SZ, value.as_ptr().cast(), (value.len() * 2) as u32) };
    if code == 0 { Ok(()) } else { Err(io::Error::from_raw_os_error(code as i32)) }
}

fn auto(name: &str) -> bool {
    // SAFETY: zero-terminated strings; no value asked back.
    unsafe { RegGetValueW(HKEY_CURRENT_USER, wide(AUTO_KEY).as_ptr(), wide(name).as_ptr(), RRF_RT_REG_SZ, ptr::null_mut(), ptr::null_mut(), ptr::null_mut()) == 0 }
}

pub fn auto_startup() -> bool {
    auto(AUTO_NAME)
}

pub fn set_auto_startup(active: bool) -> Result<(), Message> {
    if active {
        let program = env::current_exe().map_err(|e| describe_error(&e))?;
        let program = program.to_str().ok_or_else(|| Message::new("system.programPath"))?;
        return write_registry(AUTO_KEY, AUTO_NAME, &format!("\"{program}\" --background")).map_err(|e| describe_error(&e));
    }
    // SAFETY: zero-terminated strings.
    match unsafe { RegDeleteKeyValueW(HKEY_CURRENT_USER, wide(AUTO_KEY).as_ptr(), wide(AUTO_NAME).as_ptr()) } {
        0 | ERROR_FILE_NOT_FOUND => Ok(()),
        code => Err(describe_error(&io::Error::from_raw_os_error(code as i32))),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    // To run under Windows, or in a disposable Wine prefix.
    #[test]
    fn dpapi_and_auto_startup() {
        let secret = protect(b"token").unwrap();
        assert!(!secret.windows(5).any(|f| f == b"token"));
        assert_eq!(unprotect(&secret).unwrap(), b"token");
        assert!(unprotect(b"corrupt").is_err());
        if auto_startup() {
            return; // already set on this session
        }
        set_auto_startup(true).unwrap();
        assert!(auto_startup());
        set_auto_startup(false).unwrap();
        set_auto_startup(false).unwrap();
        assert!(!auto_startup());
    }
}
