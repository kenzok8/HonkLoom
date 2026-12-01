#!/usr/bin/env python3
"""Build zero-xattr .deb, self-extracting .run, and .tar.gz packages for HonkLoom."""

import argparse
import hashlib
import io
import os
import stat
import tarfile
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DIST = ROOT / "dist"
BUILD_TIME = int(time.time())


def add_bytes(tf: tarfile.TarFile, arcname: str, data: bytes, mode: int = 0o644) -> None:
    info = tarfile.TarInfo(name=arcname)
    info.size = len(data)
    info.mode = mode
    info.uid = 0
    info.gid = 0
    info.uname = "root"
    info.gname = "root"
    info.mtime = BUILD_TIME
    tf.addfile(info, io.BytesIO(data))


def add_dir(tf: tarfile.TarFile, arcname: str, mode: int = 0o755) -> None:
    info = tarfile.TarInfo(name=arcname.rstrip("/") + "/")
    info.type = tarfile.DIRTYPE
    info.mode = mode
    info.uid = 0
    info.gid = 0
    info.uname = "root"
    info.gname = "root"
    info.mtime = BUILD_TIME
    tf.addfile(info)


def ar_entry(name: str, payload: bytes) -> bytes:
    header = (
        f"{name:<16}"
        f"{BUILD_TIME:<12}"
        f"{0:<6}"
        f"{0:<6}"
        f"{'100644':<8}"
        f"{len(payload):<10}"
        "`\n"
    ).encode("ascii")
    out = header + payload
    if len(payload) % 2 == 1:
        out += b"\n"
    return out


def build_deb(version: str, arch: str, bin_path: Path) -> Path:
    deb_ver = version.lstrip("v")
    out_path = DIST / f"honkloom_{deb_ver}_{arch}.deb"

    # control.tar.gz
    ctrl_buf = io.BytesIO()
    with tarfile.open(fileobj=ctrl_buf, mode="w:gz", format=tarfile.USTAR_FORMAT) as tf:
        control = (
            "Package: honkloom\n"
            f"Version: {deb_ver}\n"
            "Section: net\n"
            "Priority: optional\n"
            f"Architecture: {arch}\n"
            "Maintainer: kenzok8 <kenzok8@gmail.com>\n"
            "Description: Minimalist Apple-style management panel for Honk eBPF proxy\n"
            " Runs on port 2027 with subscription parsing, strategy groups, routing, and System Doctor.\n"
        ).encode("utf-8")
        postinst = (
            "#!/bin/sh\nset -e\n"
            "mkdir -p /etc/honkloom /etc/honk\n"
            "if command -v systemctl >/dev/null 2>&1; then\n"
            "  systemctl daemon-reload || true\n"
            "  systemctl enable --now honkloom || true\n"
            "fi\n"
        ).encode("utf-8")
        prerm = (
            "#!/bin/sh\nset -e\n"
            "if [ \"$1\" = \"remove\" ] && command -v systemctl >/dev/null 2>&1; then\n"
            "  systemctl disable --now honkloom || true\n"
            "fi\n"
        ).encode("utf-8")
        add_bytes(tf, "./control", control, 0o644)
        add_bytes(tf, "./postinst", postinst, 0o755)
        add_bytes(tf, "./prerm", prerm, 0o755)

    # data.tar.gz
    data_buf = io.BytesIO()
    with tarfile.open(fileobj=data_buf, mode="w:gz", format=tarfile.USTAR_FORMAT) as tf:
        for d in ["./usr", "./usr/bin", "./lib", "./lib/systemd", "./lib/systemd/system", "./etc", "./etc/honkloom"]:
            add_dir(tf, d)
        add_bytes(tf, "./usr/bin/honkloom", bin_path.read_bytes(), 0o755)
        add_bytes(
            tf,
            "./lib/systemd/system/honkloom.service",
            (ROOT / "deploy/honkloom.service").read_bytes(),
            0o644,
        )

    deb_bytes = (
        b"!<arch>\n"
        + ar_entry("debian-binary", b"2.0\n")
        + ar_entry("control.tar.gz", ctrl_buf.getvalue())
        + ar_entry("data.tar.gz", data_buf.getvalue())
    )
    out_path.write_bytes(deb_bytes)
    return out_path


def build_tarball(version: str, arch: str, bin_path: Path) -> Path:
    ver = version.lstrip("v")
    out_path = DIST / f"honkloom_{ver}_linux_{arch}.tar.gz"
    with tarfile.open(out_path, mode="w:gz", format=tarfile.USTAR_FORMAT) as tf:
        add_bytes(tf, "honkloom", bin_path.read_bytes(), 0o755)
        add_bytes(tf, "install.sh", (ROOT / "scripts/install.sh").read_bytes(), 0o755)
        add_bytes(tf, "uninstall.sh", (ROOT / "scripts/uninstall.sh").read_bytes(), 0o755)
        add_bytes(tf, "deploy/honkloom.service", (ROOT / "deploy/honkloom.service").read_bytes(), 0o644)
        add_bytes(tf, "deploy/openwrt/honkloom.init", (ROOT / "deploy/openwrt/honkloom.init").read_bytes(), 0o755)
        add_bytes(tf, "deploy/openwrt/luci/menu.json", (ROOT / "deploy/openwrt/luci/menu.json").read_bytes(), 0o644)
        add_bytes(tf, "deploy/openwrt/luci/acl.json", (ROOT / "deploy/openwrt/luci/acl.json").read_bytes(), 0o644)
        add_bytes(tf, "deploy/openwrt/luci/view.js", (ROOT / "deploy/openwrt/luci/view.js").read_bytes(), 0o644)
        add_bytes(tf, "LICENSE", (ROOT / "LICENSE").read_bytes(), 0o644)
    return out_path


def build_run_installer(version: str, arch: str, tar_path: Path) -> Path:
    ver = version.lstrip("v")
    out_path = DIST / f"honkloom_{ver}_linux_{arch}.run"
    header = (
        "#!/bin/sh\n"
        "set -eu\n"
        "TMPDIR=\"$(mktemp -d)\"\n"
        "trap 'rm -rf \"$TMPDIR\"' EXIT\n"
        "SKIP=\"$(awk '/^__HONKLOOM_ARCHIVE__$/ {print NR + 1; exit 0;}' \"$0\")\"\n"
        "tail -n +\"$SKIP\" \"$0\" | tar -xzf - -C \"$TMPDIR\"\n"
        "cd \"$TMPDIR\"\n"
        "exec sh ./install.sh ./honkloom\n"
        "__HONKLOOM_ARCHIVE__\n"
    ).encode("utf-8")
    out_path.write_bytes(header + tar_path.read_bytes())
    os.chmod(out_path, stat.S_IRWXU | stat.S_IRGRP | stat.S_IXGRP | stat.S_IROTH | stat.S_IXOTH)
    return out_path


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--version", default="v0.1.0")
    args = parser.parse_args()

    artifacts: list[Path] = []
    for arch in ("amd64", "arm64"):
        bin_path = DIST / f"honkloom-linux-{arch}"
        if not bin_path.exists():
            continue
        deb = build_deb(args.version, arch, bin_path)
        tar = build_tarball(args.version, arch, bin_path)
        run = build_run_installer(args.version, arch, tar)
        artifacts.extend([deb, tar, run])

    if not artifacts:
        raise SystemExit("No dist/honkloom-linux-* binaries found. Run `make build-all` first.")

    lines = []
    for p in sorted(artifacts, key=lambda x: x.name):
        h = hashlib.sha256(p.read_bytes()).hexdigest()
        lines.append(f"{h}  {p.name}")
    (DIST / "SHA256SUMS").write_text("\n".join(lines) + "\n", encoding="utf-8")
    print(f"Built {len(artifacts)} release artifacts + SHA256SUMS in {DIST}")


if __name__ == "__main__":
    main()
