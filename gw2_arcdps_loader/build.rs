//! Gives the Windows program its icon and its version information.

mod drawing {
    include!("src/drawing.rs");
}

/// .ico file of several sizes, as uncompressed 32-bit images.
fn ico(sizes: &[u32]) -> Vec<u8> {
    let mut head = [0u16, 1, sizes.len() as u16].map(u16::to_le_bytes).concat();
    let mut images = Vec::new();
    for &n in sizes {
        let mut image = Vec::new();
        for v in [40, n, n * 2, 1 | 32 << 16, 0, 0, 0, 0, 0, 0] {
            image.extend(u32::to_le_bytes(v));
        }
        let rgba = drawing::draw(drawing::Drawing::Upload, n);
        for line in rgba.chunks_exact(n as usize * 4).rev() {
            image.extend(line.as_chunks::<4>().0.iter().flat_map(|p| [p[2], p[1], p[0], p[3]]));
        }
        image.resize(image.len() + (n.div_ceil(32) * 4 * n) as usize, 0); // mask
        head.extend([n as u8, n as u8, 0, 0, 1, 0, 32, 0]);
        head.extend((image.len() as u32).to_le_bytes());
        head.extend((6 + 16 * sizes.len() as u32 + images.len() as u32).to_le_bytes());
        images.extend(image);
    }
    [head, images].concat()
}

fn main() {
    println!("cargo::rerun-if-changed=build.rs");
    println!("cargo::rerun-if-changed=src/drawing.rs");
    if std::env::var_os("CARGO_CFG_WINDOWS").is_none() {
        return;
    }
    let icon = std::path::Path::new(&std::env::var_os("OUT_DIR").expect("OUT_DIR")).join("icon.ico");
    std::fs::write(&icon, ico(&[16, 24, 32, 48, 64, 128])).expect("icon");
    winresource::WindowsResource::new()
        .set_icon(icon.to_str().expect("path"))
        .set("ProductName", "gw2_arcdps_loader")
        .set("FileDescription", "gw2_arcdps_loader : envoi des logs arcdps")
        .set_manifest(r#"<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0"><trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security></trustInfo><compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1"><application><supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/></application></compatibility><application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings><longPathAware xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">true</longPathAware></windowsSettings></application></assembly>"#)
        .compile()
        .expect("Windows resources");
}
