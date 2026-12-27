"""Builds one archive per system in dist/, with the notice and every licence text.

Runs in the build container (construire.sh). The list of linked crates comes from
Cargo.lock through cargo itself. A crate without any usable licence text stops the build.
"""

import io
import json
import re
import subprocess
import sys
import tarfile
import time
import zipfile
from pathlib import Path

NAME = "gw2_arcdps_loader"
ROOT = Path("/src")
DIST = ROOT / "dist"
LEGAL = Path("/legal")  # LICENSE and NOTICE.md of the repository
APACHE = Path("/usr/share/common-licenses/Apache-2.0")
LICENSE_FILE = re.compile(r"(un)?licen[cs]e|copying|copyright|notice", re.I)
FONTS = {".ttf", ".otf", ".ttc", ".woff", ".woff2"}
# Static libraries added by the MinGW linker to the Windows program.
MINGW_NOTICES = [Path(f"/usr/share/doc/{p}/copyright") for p in ("mingw-w64-common", "gcc-mingw-w64-base")]


def run(*command):
    return subprocess.run(command, check=True, stdout=subprocess.PIPE, text=True, cwd=ROOT).stdout


def linked_crates(target, packages):
    """Crates that end up in the program: no build script, macro or test dependency."""
    tree = run("cargo", "tree", "--locked", "-e", "normal,no-proc-macro", "--prefix", "none", "--target", target, "-f", "{p}")
    found = {tuple(re.match(r"(\S+) v(\S+)", line).groups()) for line in tree.splitlines() if line}
    return [packages[key] for key in sorted(found) if key[0] != NAME]


def license_files(crate):
    """Licence files at any depth, plus the texts placed next to embedded fonts."""
    root = Path(crate["manifest_path"]).parent
    files = [p for p in root.rglob("*") if p.is_file()]
    font_dirs = {p.parent for p in files if p.suffix.lower() in FONTS}
    skipped = {".rs", ".c", ".h", ".py", ".go"}
    chosen = {p for p in files if LICENSE_FILE.match(p.name) and p.suffix.lower() not in skipped}
    chosen |= {p for p in files if p.parent in font_dirs and p.suffix.lower() in (".txt", ".md")}
    if crate["license_file"]:
        chosen.add(root / crate["license_file"])
    covers_crate = any(p.parent == root for p in chosen) or bool(crate["license_file"])
    fonts_without_text = [d for d in font_dirs if not any(p.parent == d for p in chosen)]
    return root, sorted(chosen), covers_crate, fonts_without_text


def third_party_text(target, crates):
    """One text for all crates. Identical licence files are printed once."""
    texts, index, fallback, missing = {}, [], [], []

    def number(content):
        return texts.setdefault(content.replace("\r\n", "\n").strip("\n"), len(texts) + 1)

    for crate in crates:
        label = f"{crate['name']} {crate['version']}"
        root, files, covers_crate, bare_fonts = license_files(crate)
        numbers = {number(p.read_text("utf-8", "replace")) for p in files}
        note = ""
        if not covers_crate:
            # Published without its licence file: we use it under Apache-2.0, whose text is the same for all.
            if "Apache-2.0" in re.split(r"[\s()/]+", crate["license"] or ""):
                numbers.add(number(APACHE.read_text("utf-8")))
                fallback.append(label)
                note = " (Apache-2.0 chosen instead of MIT)"
            else:
                missing.append(label)
        missing += [f"{label} ({d.relative_to(root)})" for d in bare_fonts]
        authors = ", ".join(re.sub(r"\s*<[^>]*>", "", a) for a in crate["authors"])
        index.append(f"{label}\n    License: {crate['license']}{note}\n    Authors: {authors or 'see the source'}\n"
                     f"    Source: {crate['repository'] or 'https://crates.io/crates/' + crate['name']}\n    Texts: {', '.join(map(str, sorted(numbers)))}")
    if missing:
        sys.exit(f"{target}: no licence text for {', '.join(missing)}")
    if "windows" in target:
        numbers = sorted({number(p.read_text("utf-8")) for p in MINGW_NOTICES})
        index.append(f"MinGW-w64 and GCC runtime libraries\n    Texts: {', '.join(map(str, numbers))}")
    print(f"{target}: {len(crates)} crates, {len(texts)} texts, Apache-2.0 text added for {len(fallback)}: {', '.join(fallback)}")
    rule = "=" * 78
    body = "\n\n".join(f"{rule}\nText {n}\n{rule}\n\n{content}" for content, n in texts.items())
    return (f"Third-party software in {NAME} ({target})\n\nThe Rust standard library is covered by LICENSES-RUST.html.\n\n" + "\n\n".join(index) + f"\n\n{body}\n")


def write_zip(path, files):
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED) as archive:
        for name, (content, _) in files.items():
            if name.endswith(".txt"):
                content = content.replace(b"\r\n", b"\n").replace(b"\n", b"\r\n")
            archive.writestr(zipfile.ZipInfo(f"{NAME}/{name}", time.localtime()[:6]), content, zipfile.ZIP_DEFLATED)


def write_tar(path, files):
    with tarfile.open(path, "w:gz") as archive:
        for name, (content, mode) in files.items():
            info = tarfile.TarInfo(f"{NAME}/{name}")
            info.size, info.mode, info.mtime = len(content), mode, int(time.time())
            archive.addfile(info, io.BytesIO(content))


def main():
    metadata = json.loads(run("cargo", "metadata", "--locked", "--format-version", "1"))
    packages = {(p["name"], p["version"]): p for p in metadata["packages"]}
    version = next(p["version"] for p in metadata["packages"] if p["name"] == NAME)
    rust_notices = Path(run("rustc", "--print", "sysroot").strip()) / "share/doc/rust/COPYRIGHT-library.html"
    notice = (ROOT / "packaging/notice.fr.txt").read_text("utf-8").replace("{version}", version)
    for old in [*DIST.glob(f"{NAME}-*.zip"), *DIST.glob(f"{NAME}-*.tar.gz")]:
        old.unlink()
    for target, program, archive, write in [
        ("x86_64-pc-windows-gnu", f"{NAME}.exe", f"{NAME}-{version}-windows-x86_64.zip", write_zip),
        ("x86_64-unknown-linux-gnu", NAME, f"{NAME}-{version}-linux-x86_64.tar.gz", write_tar),
    ]:
        write(DIST / archive, {
            program: ((DIST / program).read_bytes(), 0o755),
            "LISEZ-MOI.txt": (notice.encode(), 0o644),
            "LICENSE.txt": ((LEGAL / "LICENSE").read_bytes(), 0o644),
            "NOTICE.txt": ((LEGAL / "NOTICE.md").read_bytes(), 0o644),
            "LICENSES-THIRD-PARTY.txt": (third_party_text(target, linked_crates(target, packages)).encode(), 0o644),
            "LICENSES-RUST.html": (rust_notices.read_bytes(), 0o644),
        })


main()
