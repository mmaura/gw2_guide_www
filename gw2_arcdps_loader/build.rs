//! Donne au programme Windows son icône et ses informations de version.

mod dessin {
    include!("src/dessin.rs");
}

/// Fichier .ico de plusieurs tailles, en images 32 bits non compressées.
fn ico(tailles: &[u32]) -> Vec<u8> {
    let mut tete = [0u16, 1, tailles.len() as u16].map(u16::to_le_bytes).concat();
    let mut images = Vec::new();
    for &n in tailles {
        let mut image = Vec::new();
        for v in [40, n, n * 2, 1 | 32 << 16, 0, 0, 0, 0, 0, 0] {
            image.extend(u32::to_le_bytes(v));
        }
        let rgba = dessin::dessiner(dessin::Dessin::Envoi, n);
        for ligne in rgba.chunks_exact(n as usize * 4).rev() {
            image.extend(ligne.as_chunks::<4>().0.iter().flat_map(|p| [p[2], p[1], p[0], p[3]]));
        }
        image.resize(image.len() + (n.div_ceil(32) * 4 * n) as usize, 0); // masque
        tete.extend([n as u8, n as u8, 0, 0, 1, 0, 32, 0]);
        tete.extend((image.len() as u32).to_le_bytes());
        tete.extend((6 + 16 * tailles.len() as u32 + images.len() as u32).to_le_bytes());
        images.extend(image);
    }
    [tete, images].concat()
}

fn main() {
    println!("cargo::rerun-if-changed=build.rs");
    println!("cargo::rerun-if-changed=src/dessin.rs");
    if std::env::var_os("CARGO_CFG_WINDOWS").is_none() {
        return;
    }
    let icone = std::path::Path::new(&std::env::var_os("OUT_DIR").expect("OUT_DIR")).join("icone.ico");
    std::fs::write(&icone, ico(&[16, 24, 32, 48, 64, 128])).expect("icône");
    winresource::WindowsResource::new()
        .set_icon(icone.to_str().expect("chemin"))
        .set("ProductName", "gw2_arcdps_loader")
        .set("FileDescription", "gw2_arcdps_loader : envoi des logs arcdps")
        .set_manifest(r#"<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0"><trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security></trustInfo><compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1"><application><supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/></application></compatibility><application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings><longPathAware xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">true</longPathAware></windowsSettings></application></assembly>"#)
        .compile()
        .expect("ressources Windows");
}
