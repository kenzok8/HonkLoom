#!/usr/bin/env python3
"""Build .deb, OpenWrt .ipk/.apk, self-extracting .run, and .tar.gz packages for HonkLoom."""

import argparse
import hashlib
import io
import json
import os
import shutil
import stat
import subprocess
import tarfile
import tempfile
import time
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DIST = ROOT / "dist"
CACHE = ROOT / ".cache" / "bundle"
LOCK = json.loads((ROOT / "scripts/bundle.lock.json").read_text(encoding="utf-8"))
BUILD_TIME = int(time.time())
GEO_DIR = "usr/share/honkloom/geo"


def fetch(url: str, name: str, sha256: str) -> bytes:
    CACHE.mkdir(parents=True, exist_ok=True)
    path = CACHE / name
    if not path.exists() or hashlib.sha256(path.read_bytes()).hexdigest() != sha256:
        print(f"Downloading {url}")
        with urllib.request.urlopen(url, timeout=120) as resp:
            path.write_bytes(resp.read())
    data = path.read_bytes()
    got = hashlib.sha256(data).hexdigest()
    if got != sha256:
        path.unlink()
        raise SystemExit(f"SHA256 mismatch for {name}: {got} != {sha256}")
    return data


def load_bundle(arch: str) -> dict[str, bytes]:
    """Return honk-core, its LICENSE and Geo data pinned in bundle.lock.json."""
    core = LOCK["core"]
    asset = core["assets"][arch]
    url = f"https://github.com/{core['repo']}/releases/download/{core['tag']}/{asset['name']}"
    raw = fetch(url, asset["name"], asset["sha256"])
    files: dict[str, bytes] = {}
    with tarfile.open(fileobj=io.BytesIO(raw), mode="r:gz") as tf:
        for member in tf.getmembers():
            base = member.name.rsplit("/", 1)[-1]
            if member.isfile() and base in ("honk-core", "LICENSE"):
                files[base] = tf.extractfile(member).read()
    if "honk-core" not in files or "LICENSE" not in files:
        raise SystemExit(f"{asset['name']} lacks honk-core or LICENSE")
    geo = LOCK["geo"]
    for name, sha in geo["assets"].items():
        url = f"https://github.com/{geo['repo']}/releases/download/{geo['tag']}/{name}"
        files[name] = fetch(url, f"{geo['tag']}-{name}", sha)
    return files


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


def build_deb(version: str, arch: str, bin_path: Path, bundle: dict[str, bytes]) -> Path:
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
            f" Bundles honk-core {LOCK['core']['commit'][:12]} (AGPL-3.0) and Geo data {LOCK['geo']['tag']}.\n"
        ).encode("utf-8")
        postinst = (
            "#!/bin/sh\nset -e\n"
            "mkdir -p /etc/honkloom /etc/honk\n"
            "chmod 0700 /etc/honk\n"
            "if command -v systemctl >/dev/null 2>&1; then\n"
            "  systemctl daemon-reload || true\n"
            "  systemctl enable --now honkloom || true\n"
            "fi\n"
        ).encode("utf-8")
        prerm = (
            "#!/bin/sh\nset -e\n"
            "if [ \"$1\" = \"remove\" ] && command -v systemctl >/dev/null 2>&1; then\n"
            "  systemctl disable --now honk || true\n"
            "  systemctl disable --now honkloom || true\n"
            "fi\n"
        ).encode("utf-8")
        add_bytes(tf, "./control", control, 0o644)
        add_bytes(tf, "./postinst", postinst, 0o755)
        add_bytes(tf, "./prerm", prerm, 0o755)

    # data.tar.gz
    data_buf = io.BytesIO()
    with tarfile.open(fileobj=data_buf, mode="w:gz", format=tarfile.USTAR_FORMAT) as tf:
        for d in [
            "./usr", "./usr/bin", "./usr/share", "./usr/share/honkloom", f"./{GEO_DIR}",
            "./usr/share/licenses", "./usr/share/licenses/honk-core",
            "./lib", "./lib/systemd", "./lib/systemd/system", "./etc", "./etc/honkloom",
        ]:
            add_dir(tf, d)
        add_bytes(tf, "./usr/bin/honkloom", bin_path.read_bytes(), 0o755)
        add_bytes(tf, "./usr/bin/honk-core", bundle["honk-core"], 0o755)
        add_bytes(tf, "./usr/share/licenses/honk-core/LICENSE", bundle["LICENSE"], 0o644)
        for name in LOCK["geo"]["assets"]:
            add_bytes(tf, f"./{GEO_DIR}/{name}", bundle[name], 0o644)
        for unit in ("honkloom.service", "honk.service"):
            add_bytes(tf, f"./lib/systemd/system/{unit}", (ROOT / "deploy" / unit).read_bytes(), 0o644)

    deb_bytes = (
        b"!<arch>\n"
        + ar_entry("debian-binary", b"2.0\n")
        + ar_entry("control.tar.gz", ctrl_buf.getvalue())
        + ar_entry("data.tar.gz", data_buf.getvalue())
    )
    out_path.write_bytes(deb_bytes)
    return out_path


def build_tarball(version: str, arch: str, bin_path: Path, bundle: dict[str, bytes] | None) -> Path:
    """Full bundle for generic Linux; bundle=None gives the panel-only payload of the OpenWrt .run."""
    ver = version.lstrip("v")
    suffix = "" if bundle else "_panel"
    out_path = DIST / f"honkloom_{ver}_linux_{arch}{suffix}.tar.gz"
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
        if bundle:
            add_bytes(tf, "core/honk-core", bundle["honk-core"], 0o755)
            add_bytes(tf, "core/LICENSE", bundle["LICENSE"], 0o644)
            for name in LOCK["geo"]["assets"]:
                add_bytes(tf, f"geo/{name}", bundle[name], 0o644)
            add_bytes(tf, "deploy/honk.service", (ROOT / "deploy/honk.service").read_bytes(), 0o644)
    return out_path


OPENWRT_ARCH = {
    "amd64": "x86_64",
    "arm64": "aarch64_generic",
}

OPENWRT_FEED_ARCHES = {
    "amd64": ["x86_64"],
    "arm64": ["aarch64_generic", "aarch64_cortex-a53", "aarch64_cortex-a72", "aarch64_cortex-a76"],
    "armv7": ["arm_cortex-a7_neon-vfpv4", "arm_cortex-a9"],
}


def read_pkg_release() -> str:
    mk = ROOT / "deploy/openwrt/Makefile"
    if mk.exists():
        for line in mk.read_text(encoding="utf-8").splitlines():
            if line.startswith("PKG_RELEASE:="):
                val = line.split(":=", 1)[1].strip()
                if val:
                    return val
    return "1"


def openwrt_scripts() -> tuple[bytes, bytes]:
    postinst = (
        "#!/bin/sh\n"
        "[ -n \"${IPKG_INSTROOT:-}\" ] && exit 0\n"
        "mkdir -p /etc/honkloom /etc/honk\n"
        "chmod 0700 /etc/honk\n"
        "rm -rf /tmp/luci-indexcache* /tmp/luci-modulecache\n"
        "[ -x /etc/init.d/rpcd ] && /etc/init.d/rpcd reload >/dev/null 2>&1 || true\n"
        "[ -x /etc/init.d/honkloom ] && /etc/init.d/honkloom enable >/dev/null 2>&1 || true\n"
        "[ -x /etc/init.d/honkloom ] && /etc/init.d/honkloom restart >/dev/null 2>&1 || true\n"
        "exit 0\n"
    ).encode("utf-8")
    prerm = (
        "#!/bin/sh\n"
        "[ -n \"${IPKG_INSTROOT:-}\" ] && exit 0\n"
        "[ -x /etc/init.d/honkloom ] && /etc/init.d/honkloom stop >/dev/null 2>&1 || true\n"
        "[ -x /etc/init.d/honkloom ] && /etc/init.d/honkloom disable >/dev/null 2>&1 || true\n"
        "exit 0\n"
    ).encode("utf-8")
    return postinst, prerm


def openwrt_panel_files(bin_path: Path) -> list[tuple[str, bytes, int]]:
    return [
        ("usr/bin/honkloom", bin_path.read_bytes(), 0o755),
        ("etc/init.d/honkloom", (ROOT / "deploy/openwrt/honkloom.init").read_bytes(), 0o755),
        ("usr/share/luci/menu.d/luci-app-honkloom.json", (ROOT / "deploy/openwrt/luci/menu.json").read_bytes(), 0o644),
        ("usr/share/rpcd/acl.d/luci-app-honkloom.json", (ROOT / "deploy/openwrt/luci/acl.json").read_bytes(), 0o644),
        ("www/luci-static/resources/view/honkloom/panel.js", (ROOT / "deploy/openwrt/luci/view.js").read_bytes(), 0o644),
    ]


def build_ipk(
    version: str,
    arch: str,
    bin_path: Path,
    owrt_arch: str | None = None,
    out_path: Path | None = None,
    pkg_release: str = "1",
) -> Path:
    """Build standard OpenWrt 24.10 opkg .ipk (panel-only; pairs with openwrt-honk core)."""
    ver = version.lstrip("v")
    target_arch = owrt_arch or OPENWRT_ARCH[arch]
    if out_path is None:
        out_path = DIST / f"honkloom_{ver}-r{pkg_release}_openwrt-24.10_{target_arch}.ipk"
    out_path.parent.mkdir(parents=True, exist_ok=True)
    postinst, prerm = openwrt_scripts()
    files = openwrt_panel_files(bin_path)
    installed_size = sum(len(data) for _, data, _ in files)

    ctrl_buf = io.BytesIO()
    with tarfile.open(fileobj=ctrl_buf, mode="w:gz", format=tarfile.USTAR_FORMAT) as tf:
        control = (
            "Package: honkloom\n"
            f"Version: {ver}-r{pkg_release}\n"
            "Section: net\n"
            "Category: Network\n"
            "Priority: optional\n"
            f"Architecture: {target_arch}\n"
            f"Installed-Size: {installed_size}\n"
            "Maintainer: kenzok8 <kenzok8@gmail.com>\n"
            "Description: Minimalist Apple-style web panel for Honk eBPF proxy (:2027)\n"
        ).encode("utf-8")
        add_bytes(tf, "./control", control, 0o644)
        add_bytes(tf, "./postinst", postinst, 0o755)
        add_bytes(tf, "./prerm", prerm, 0o755)

    data_buf = io.BytesIO()
    with tarfile.open(fileobj=data_buf, mode="w:gz", format=tarfile.USTAR_FORMAT) as tf:
        for d in [
            "./etc", "./etc/init.d", "./etc/honkloom",
            "./usr", "./usr/bin", "./usr/share", "./usr/share/luci", "./usr/share/luci/menu.d",
            "./usr/share/rpcd", "./usr/share/rpcd/acl.d",
            "./www", "./www/luci-static", "./www/luci-static/resources",
            "./www/luci-static/resources/view", "./www/luci-static/resources/view/honkloom",
        ]:
            add_dir(tf, d)
        for rel, data, mode in files:
            add_bytes(tf, f"./{rel}", data, mode)

    with tarfile.open(out_path, mode="w:gz", format=tarfile.USTAR_FORMAT) as outer:
        add_bytes(outer, "./debian-binary", b"2.0\n", 0o644)
        add_bytes(outer, "./control.tar.gz", ctrl_buf.getvalue(), 0o644)
        add_bytes(outer, "./data.tar.gz", data_buf.getvalue(), 0o644)
    return out_path


def has_apk_mkpkg() -> bool:
    apk_bin = shutil.which("apk")
    if not apk_bin:
        return False
    res = subprocess.run([apk_bin, "mkpkg", "--help"], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    return "Usage: apk mkpkg" in (res.stdout or "")


def build_apk(
    version: str,
    arch: str,
    bin_path: Path,
    owrt_arch: str | None = None,
    out_path: Path | None = None,
    pkg_release: str = "1",
) -> Path | None:
    """Build genuine OpenWrt 25.12 APKv3 .apk via apk-tools 3 `apk mkpkg` when available."""
    if not has_apk_mkpkg():
        return None
    ver = version.lstrip("v")
    target_arch = owrt_arch or OPENWRT_ARCH[arch]
    if out_path is None:
        out_path = DIST / f"honkloom_{ver}-r{pkg_release}_openwrt-25.12_{target_arch}.apk"
    out_path.parent.mkdir(parents=True, exist_ok=True)
    postinst, prerm = openwrt_scripts()
    files = openwrt_panel_files(bin_path)

    with tempfile.TemporaryDirectory(prefix="honkloom-apk-") as td:
        root_dir = Path(td) / "root"
        for rel, data, mode in files:
            dst = root_dir / rel
            dst.parent.mkdir(parents=True, exist_ok=True)
            dst.write_bytes(data)
            os.chmod(dst, mode)
        (root_dir / "etc/honkloom").mkdir(parents=True, exist_ok=True)
        pi_path = Path(td) / "post-install"
        pr_path = Path(td) / "pre-deinstall"
        pi_path.write_bytes(postinst)
        pr_path.write_bytes(prerm)
        os.chmod(pi_path, 0o755)
        os.chmod(pr_path, 0o755)

        cmd = [
            "apk", "mkpkg",
            "--compat", "3.0.0",
            "--info", "name:honkloom",
            "--info", f"version:{ver}-r{pkg_release}",
            "--info", f"arch:{target_arch}",
            "--info", "description:Minimalist Apple-style web panel for Honk eBPF proxy (:2027)",
            "--info", "license:MIT",
            "--info", "url:https://github.com/kenzok8/HonkLoom",
            "--script", f"post-install:{pi_path}",
            "--script", f"pre-deinstall:{pr_path}",
            "--files", str(root_dir),
            "--output", str(out_path),
        ]
        subprocess.run(cmd, check=True)
    return out_path


def build_run_installer(version: str, arch: str, tar_path: Path) -> Path:
    ver = version.lstrip("v")
    out_path = DIST / f"honkloom_{ver}_linux_{arch}.run"
    expected_uname = "x86_64" if arch == "amd64" else "aarch64|arm64"
    header = (
        "#!/bin/sh\n"
        "set -eu\n"
        "HOST_ARCH=\"$(uname -m 2>/dev/null || echo unknown)\"\n"
        f"case \"$HOST_ARCH\" in\n"
        f"  {expected_uname}) ;;\n"
        f"  *) echo \"错误：此安装包仅适用于 {arch}，当前设备架构为 $HOST_ARCH。\" >&2; exit 1 ;;\n"
        "esac\n"
        "TMPDIR=\"$(mktemp -d)\"\n"
        "trap 'rm -rf \"$TMPDIR\"' EXIT\n"
        "SKIP=\"$(awk '/^__HONKLOOM_ARCHIVE__$/ {print NR + 1; exit 0;}' \"$0\")\"\n"
        "tail -n +\"$SKIP\" \"$0\" | tar -xzf - -C \"$TMPDIR\"\n"
        "cd \"$TMPDIR\"\n"
        "sh ./install.sh ./honkloom\n"
        "exit $?\n"
        "__HONKLOOM_ARCHIVE__\n"
    ).encode("utf-8")
    out_path.write_bytes(header + tar_path.read_bytes())
    os.chmod(out_path, stat.S_IRWXU | stat.S_IRGRP | stat.S_IXGRP | stat.S_IROTH | stat.S_IXOTH)
    return out_path


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--version", default="v0.1.0")
    parser.add_argument("--feed-dir", default="", help="Optional output dir for unified OpenWrt feed layout (<sdk>/<arch>/)")
    args = parser.parse_args()

    ver = args.version.lstrip("v")
    pkg_rel = read_pkg_release()
    feed_root = Path(args.feed_dir) if args.feed_dir else None
    if feed_root is not None and feed_root.exists():
        shutil.rmtree(feed_root)

    artifacts: list[Path] = []
    feed_files: list[Path] = []
    apk_built = 0
    for arch in ("amd64", "arm64"):
        bin_path = DIST / f"honkloom-linux-{arch}"
        if not bin_path.exists():
            continue
        bundle = load_bundle(arch)
        deb = build_deb(args.version, arch, bin_path, bundle)
        tar = build_tarball(args.version, arch, bin_path, bundle)
        ipk = build_ipk(args.version, arch, bin_path, pkg_release=pkg_rel)
        panel_tar = build_tarball(args.version, arch, bin_path, None)
        run = build_run_installer(args.version, arch, panel_tar)
        panel_tar.unlink()
        artifacts.extend([deb, tar, ipk, run])
        apk = build_apk(args.version, arch, bin_path, pkg_release=pkg_rel)
        if apk is not None:
            artifacts.append(apk)
            apk_built += 1

        if feed_root is not None:
            for owrt_arch in OPENWRT_FEED_ARCHES[arch]:
                ipk_feed = feed_root / "24.10" / owrt_arch / f"honkloom_{ver}-r{pkg_rel}_{owrt_arch}.ipk"
                build_ipk(args.version, arch, bin_path, owrt_arch=owrt_arch, out_path=ipk_feed, pkg_release=pkg_rel)
                feed_files.append(ipk_feed)
                apk_feed = feed_root / "25.12" / owrt_arch / f"honkloom-{ver}-r{pkg_rel}.apk"
                built_apk = build_apk(args.version, arch, bin_path, owrt_arch=owrt_arch, out_path=apk_feed, pkg_release=pkg_rel)
                if built_apk is not None:
                    feed_files.append(built_apk)

    # OpenWrt 32-bit ARM feed packages (aligned with openwrt-honk's exact 7 supported arches;
    # Debian/Ubuntu .deb and generic Linux bundles remain amd64/arm64).
    if feed_root is not None:
        armv7_bin = DIST / "honkloom-linux-armv7"
        if armv7_bin.exists():
            for owrt_arch in OPENWRT_FEED_ARCHES["armv7"]:
                ipk_feed = feed_root / "24.10" / owrt_arch / f"honkloom_{ver}-r{pkg_rel}_{owrt_arch}.ipk"
                build_ipk(args.version, "armv7", armv7_bin, owrt_arch=owrt_arch, out_path=ipk_feed, pkg_release=pkg_rel)
                feed_files.append(ipk_feed)
                apk_feed = feed_root / "25.12" / owrt_arch / f"honkloom-{ver}-r{pkg_rel}.apk"
                built_apk = build_apk(args.version, "armv7", armv7_bin, owrt_arch=owrt_arch, out_path=apk_feed, pkg_release=pkg_rel)
                if built_apk is not None:
                    feed_files.append(built_apk)

    if not artifacts:
        raise SystemExit("No dist/honkloom-linux-* binaries found. Run `make build-all` first.")

    if apk_built == 0:
        print("Note: skipped OpenWrt 25.12 .apk (requires apk-tools 3 `apk mkpkg` in Linux CI / OpenWrt 25.12 SDK)")

    lines = []
    for p in sorted(artifacts, key=lambda x: x.name):
        h = hashlib.sha256(p.read_bytes()).hexdigest()
        lines.append(f"{h}  {p.name}")
    (DIST / "SHA256SUMS").write_text("\n".join(lines) + "\n", encoding="utf-8")
    print(f"Built {len(artifacts)} release artifacts + SHA256SUMS in {DIST}")
    if feed_root is not None:
        print(f"Built {len(feed_files)} OpenWrt feed packages in {feed_root}")


if __name__ == "__main__":
    main()
