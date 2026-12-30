use std::path::PathBuf;
use std::{env, io, ptr, slice};

use windows_sys::Win32::Foundation::{ERROR_FILE_NOT_FOUND, LocalFree};
use windows_sys::Win32::Security::Cryptography::{CRYPT_INTEGER_BLOB, CRYPTPROTECT_UI_FORBIDDEN, CryptProtectData, CryptUnprotectData};
use windows_sys::Win32::System::Com::CoTaskMemFree;
use windows_sys::Win32::System::Registry::{HKEY_CURRENT_USER, REG_SZ, RRF_RT_REG_SZ, RegDeleteKeyValueW, RegGetValueW, RegSetKeyValueW};
use windows_sys::Win32::UI::Shell::{FOLDERID_Documents, SHGetKnownFolderPath, SetCurrentProcessExplicitAppUserModelID};
use windows_sys::Win32::UI::WindowsAndMessaging::{AllowSetForegroundWindow, MB_ICONWARNING, MB_OK, MessageBoxW};

const IDENTITE: &str = "gw2_arcdps_loader";

fn large(s: &str) -> Vec<u16> {
    s.encode_utf16().chain([0]).collect()
}

pub fn dossier_config() -> Option<PathBuf> {
    env::var_os("APPDATA").map(PathBuf::from).filter(|p| p.is_absolute())
}

/// Sans console sous Windows : un message passe par une boîte de dialogue.
pub fn avertir(message: &str) {
    let (texte, titre) = (large(message), large(IDENTITE));
    // SAFETY : deux chaînes terminées par zéro, vivantes pendant l'appel.
    unsafe { MessageBoxW(ptr::null_mut(), texte.as_ptr(), titre.as_ptr(), MB_OK | MB_ICONWARNING) };
}

pub fn notifier(message: &str) {
    if let Err(e) = notify_rust::Notification::new().app_id(IDENTITE).summary(IDENTITE).body(message).show() {
        crate::logger::log_line!("notification : {e}");
    }
}

/// Donne au programme son nom dans les notifications et la barre des tâches.
pub fn preparer() {
    let _ = ecrire_registre(&format!("Software\\Classes\\AppUserModelId\\{IDENTITE}"), "DisplayName", IDENTITE);
    // SAFETY : chaîne terminée par zéro, vivante pendant l'appel.
    unsafe { SetCurrentProcessExplicitAppUserModelID(large(IDENTITE).as_ptr()) };
}

/// Permet à la fenêtre, un autre processus, de passer devant.
pub fn laisser_passer_devant(processus: u32) {
    // SAFETY : sans pointeur.
    unsafe { AllowSetForegroundWindow(processus) };
}

pub fn nom_du_pc() -> String {
    env::var("COMPUTERNAME").unwrap_or_default()
}

type Dpapi = unsafe extern "system" fn(*const CRYPT_INTEGER_BLOB, *mut CRYPT_INTEGER_BLOB) -> i32;

unsafe extern "system" fn chiffrer(entree: *const CRYPT_INTEGER_BLOB, sortie: *mut CRYPT_INTEGER_BLOB) -> i32 {
    // SAFETY : pointeurs fournis par `dpapi`.
    unsafe { CryptProtectData(entree, ptr::null(), ptr::null(), ptr::null(), ptr::null(), CRYPTPROTECT_UI_FORBIDDEN, sortie) }
}

unsafe extern "system" fn dechiffrer(entree: *const CRYPT_INTEGER_BLOB, sortie: *mut CRYPT_INTEGER_BLOB) -> i32 {
    // SAFETY : pointeurs fournis par `dpapi`.
    unsafe { CryptUnprotectData(entree, ptr::null_mut(), ptr::null(), ptr::null(), ptr::null(), CRYPTPROTECT_UI_FORBIDDEN, sortie) }
}

/// DPAPI : seul ce compte Windows peut relire le jeton.
fn dpapi(entree: &[u8], f: Dpapi) -> io::Result<Vec<u8>> {
    let e = CRYPT_INTEGER_BLOB { cbData: entree.len() as u32, pbData: entree.as_ptr().cast_mut() };
    let mut s = CRYPT_INTEGER_BLOB { cbData: 0, pbData: ptr::null_mut() };
    // SAFETY : l'entrée n'est que lue ; la sortie est allouée par Windows, copiée, puis rendue.
    unsafe {
        if f(&e, &mut s) == 0 {
            return Err(io::Error::last_os_error());
        }
        let v = slice::from_raw_parts(s.pbData, s.cbData as usize).to_vec();
        LocalFree(s.pbData.cast());
        Ok(v)
    }
}

pub fn proteger(clair: &[u8]) -> io::Result<Vec<u8>> {
    dpapi(clair, chiffrer)
}
pub fn devoiler(secret: &[u8]) -> io::Result<Vec<u8>> {
    dpapi(secret, dechiffrer)
}

/// Le vrai dossier Documents, même déplacé ou repris par OneDrive.
fn documents() -> Option<PathBuf> {
    let mut p = ptr::null_mut();
    // SAFETY : Windows alloue une chaîne terminée par zéro, lue puis rendue.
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

pub fn dossiers_possibles() -> Vec<String> {
    let mut liste: Vec<PathBuf> = documents().into_iter().collect();
    liste.extend(env::home_dir().map(|m| m.join("Documents")));
    liste.extend(env::var_os("OneDrive").filter(|o| !o.is_empty()).map(|o| PathBuf::from(o).join("Documents")));
    super::uniques(liste.into_iter().map(|d| d.join("Guild Wars 2").join("addons").join("arcdps").join("arcdps.cbtlogs")).filter(|d| d.is_dir()).collect())
}

const CLE_AUTO: &str = "Software\\Microsoft\\Windows\\CurrentVersion\\Run";
const NOM_AUTO: &str = "GW2ArcdpsLoader";

fn ecrire_registre(cle: &str, nom: &str, valeur: &str) -> io::Result<()> {
    let (cle, nom, valeur) = (large(cle), large(nom), large(valeur));
    // SAFETY : chaînes terminées par zéro ; la taille est celle de `valeur`, en octets.
    let code = unsafe { RegSetKeyValueW(HKEY_CURRENT_USER, cle.as_ptr(), nom.as_ptr(), REG_SZ, valeur.as_ptr().cast(), (valeur.len() * 2) as u32) };
    if code == 0 { Ok(()) } else { Err(io::Error::from_raw_os_error(code as i32)) }
}

fn auto(nom: &str) -> bool {
    // SAFETY : chaînes terminées par zéro ; aucune valeur demandée en retour.
    unsafe { RegGetValueW(HKEY_CURRENT_USER, large(CLE_AUTO).as_ptr(), large(nom).as_ptr(), RRF_RT_REG_SZ, ptr::null_mut(), ptr::null_mut(), ptr::null_mut()) == 0 }
}

pub fn demarrage_auto() -> bool {
    auto(NOM_AUTO)
}

/// L'ancien programme se lance encore avec la session.
pub fn demarrage_auto_ancien() -> bool {
    auto("GW2Surveillance")
}

pub fn regler_demarrage_auto(actif: bool) -> io::Result<()> {
    if actif {
        let programme = env::current_exe()?;
        let programme = programme.to_str().ok_or_else(|| io::Error::other("chemin du programme illisible"))?;
        return ecrire_registre(CLE_AUTO, NOM_AUTO, &format!("\"{programme}\" --background"));
    }
    // SAFETY : chaînes terminées par zéro.
    match unsafe { RegDeleteKeyValueW(HKEY_CURRENT_USER, large(CLE_AUTO).as_ptr(), large(NOM_AUTO).as_ptr()) } {
        0 | ERROR_FILE_NOT_FOUND => Ok(()),
        code => Err(io::Error::from_raw_os_error(code as i32)),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    // À lancer sous Windows, ou dans un préfixe Wine jetable.
    #[test]
    fn dpapi_et_demarrage_auto() {
        let secret = proteger(b"jeton").unwrap();
        assert!(!secret.windows(5).any(|f| f == b"jeton"));
        assert_eq!(devoiler(&secret).unwrap(), b"jeton");
        assert!(devoiler(b"abime").is_err());
        if demarrage_auto() {
            return; // déjà réglé sur cette session
        }
        regler_demarrage_auto(true).unwrap();
        assert!(demarrage_auto());
        regler_demarrage_auto(false).unwrap();
        regler_demarrage_auto(false).unwrap();
        assert!(!demarrage_auto());
    }
}
