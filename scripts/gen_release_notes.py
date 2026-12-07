#!/usr/bin/env python3
"""Generate categorized, clean GitHub Release notes for HonkLoom."""

import argparse
import json
import re
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
LOCK = json.loads((ROOT / "scripts/bundle.lock.json").read_text(encoding="utf-8"))
REPO = "kenzok8/HonkLoom"


def git_out(*args: str) -> str:
    res = subprocess.run(["git", *args], cwd=ROOT, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True)
    return res.stdout.strip() if res.returncode == 0 else ""


def find_prev_tag(current_tag: str) -> str:
    tags = [t for t in git_out("tag", "--sort=-v:refname").splitlines() if t.strip()]
    seen_cur = False
    for t in tags:
        if t == current_tag:
            seen_cur = True
            continue
        if seen_cur or current_tag not in tags:
            return t
    return ""


def parse_commits(prev_tag: str, head_ref: str) -> list[tuple[str, str]]:
    rev_range = f"{prev_tag}..{head_ref}" if prev_tag else head_ref
    raw = git_out("log", rev_range, "--no-merges", "--format=%s%x1f%b%x1e")
    items: list[tuple[str, str]] = []
    for rec in raw.split("\x1e"):
        rec = rec.strip()
        if not rec:
            continue
        parts = rec.split("\x1f", 1)
        subj = parts[0].strip()
        body = parts[1].strip() if len(parts) > 1 else ""
        if not subj or subj.lower().startswith("bump ") and "dependabot" in body.lower():
            continue
        # Prefer structured Chinese summary after "改动："
        desc = ""
        for ln in body.splitlines():
            t = ln.strip()
            if t.startswith("改动："):
                desc = t[len("改动："):].strip()
                break
        if not desc:
            desc = subj
        # Append any issue references ("关联：#12") if present
        refs = []
        for ln in body.splitlines():
            t = ln.strip()
            if t.startswith("关联："):
                refs.append(t[len("关联："):].strip())
        if refs:
            desc = f"{desc}（{' / '.join(refs)}）"
        items.append((subj, desc))
    return items


def classify_commit(subject: str) -> str:
    s = subject.lower()
    if re.search(r"\b(fix|bug|hotfix|patch|repair|resolve|prevent)\b", s):
        return "fix"
    if re.search(r"\b(add|feat|new|support|bundle|implement|create|initial|complete)\b", s):
        return "feat"
    if re.search(r"\b(perf|improve|refine|polish|optimi[sz]e|clean|compact|simplify|update|upgrade)\b", s):
        return "perf"
    return "other"


def dl_link(tag: str, filename: str) -> str:
    return f"[{filename}](https://github.com/{REPO}/releases/download/{tag}/{filename})"


def build_notes(version: str, dist_dir: Path | None = None) -> str:
    ver = version.lstrip("v")
    prev_tag = find_prev_tag(version)
    head_ref = version if git_out("rev-parse", "--verify", f"refs/tags/{version}") else "HEAD"

    core = LOCK["core"]
    geo = LOCK["geo"]
    core_sha = core["commit"][:12]

    lines: list[str] = [f"# HonkLoom {version}", ""]

    if prev_tag:
        commits = parse_commits(prev_tag, head_ref)
        buckets: dict[str, list[str]] = {"fix": [], "feat": [], "perf": [], "other": []}
        for subj, desc in commits:
            buckets[classify_commit(subj)].append(desc)

        labels = [
            ("fix", "🐛 修复"),
            ("feat", "✨ 新增"),
            ("perf", "⚡ 优化"),
            ("other", "♻️ 其他改动"),
        ]
        summary_parts = [f"{lbl} {len(buckets[k])}" for k, lbl in labels if buckets[k]]
        total = sum(len(v) for v in buckets.values())

        lines.append(f"_自 `{prev_tag}` 以来的更新。_")
        lines.append("")
        if total > 0:
            lines.append(f"_共 {total} 项：{' · '.join(summary_parts)}。_")
            lines.append("")
            for k, lbl in labels:
                if buckets[k]:
                    lines.append(f"## {lbl}")
                    lines.append("")
                    for item in buckets[k]:
                        lines.append(f"- {item}")
                    lines.append("")
    else:
        # Clean categorized highlights for the inaugural release
        feats = [
            "总览与流向拓扑：主控启停开关、规则 / 全局 / 直连无感切换、4 站连通性探测（字节跳动 / Cloudflare / YouTube / Claude）、策略组快捷选路与扁平光纤节点流向拓扑。",
            "实时流量监控：原生 SVG 双线速率走势（5 分钟 / 30 分钟 / 1 小时）与 Top 出口节点 / Top 域名双栏占比，零外部数据库依赖。",
            "全格式订阅与节点管理：支持 Clash YAML、Surge INI、Sing-box JSON、Base64 与分享链接，自动过滤信息节点并跳过 SSR / Snell，保留地区统计与内联矢量国旗。",
            "拖拽分流与右侧抽屉编辑：常用场景与自定义规则支持桌面与移动端上下拖拽排序；主列表零代码外露，点击内置场景滑出右侧抽屉管理域名、快捷添加与折叠高级 DAE 表达式；支持 `.dae` / `.json` 导入导出。",
            "智能网卡与系统维护：自动探测宿主机真实网卡（过滤虚拟口），提供主路由 / 旁路由 / 仅本机代理三场景一键匹配；内置 6 格系统体检、GeoIP / GeoSite 在线更新、60 秒断网自动回滚与 15 份快照。",
        ]
        others = [
            "多平台发行包：同步提供 OpenWrt 25.12 `.apk`、OpenWrt 24.10 `.ipk`、iStoreOS / OpenWrt `.run`、Debian / Ubuntu `.deb`、通用 Linux `.tar.gz` 与自动识别架构的一键安装脚本 `install.sh`。",
        ]
        lines.append("_首个正式版本发布。_")
        lines.append("")
        lines.append(f"_共 {len(feats) + len(others)} 项：✨ 新增 {len(feats)} · ♻️ 其他改动 {len(others)}。_")
        lines.append("")
        lines.append("## ✨ 新增")
        lines.append("")
        for item in feats:
            lines.append(f"- {item}")
        lines.append("")
        lines.append("## ♻️ 其他改动")
        lines.append("")
        for item in others:
            lines.append(f"- {item}")
        lines.append("")

    pkg_rel = "1"
    owrt_mk = ROOT / "deploy/openwrt/Makefile"
    if owrt_mk.exists():
        for ln in owrt_mk.read_text(encoding="utf-8").splitlines():
            if ln.startswith("PKG_RELEASE:="):
                v = ln.split(":=", 1)[1].strip()
                if v:
                    pkg_rel = v
                    break

    openwrt_arches = [
        "x86_64",
        "aarch64_generic",
        "aarch64_cortex-a53",
        "aarch64_cortex-a72",
        "aarch64_cortex-a76",
        "arm_cortex-a7_neon-vfpv4",
        "arm_cortex-a9",
    ]

    # Compact version & upstream provenance table
    lines.extend([
        "## 📌 版本与上游来源",
        "",
        "| 组件 | 版本 / 来源 |",
        "| :--- | :--- |",
        f"| **Git Tag / 面板版本** | `{version}` / `{ver}-r{pkg_rel}` |",
        f"| **Linux 捆绑核心** | [`{core['repo']}`](https://github.com/{core['repo']}) `{core['tag']}` (`{core_sha}`) |",
        f"| **Geo 分流数据库** | [`{geo['repo']}`](https://github.com/{geo['repo']}) `{geo['tag']}` |",
        "",
        "## 🚀 一键安装（自动识别架构与平台）",
        "",
        "```sh",
        f"curl -fsSL https://raw.githubusercontent.com/{REPO}/main/scripts/install.sh | sh",
        "```",
        "",
        "## 📦 OpenWrt · 面板包（搭配 openwrt-honk 核心）",
        "",
        "| 架构 | OpenWrt 25.12 (APK) | OpenWrt 24.10 (IPK) |",
        "| :--- | :--- | :--- |",
        *[
            f"| `{a}` | {dl_link(version, f'honkloom_{ver}-r{pkg_rel}_openwrt-25.12_{a}.apk')} | {dl_link(version, f'honkloom_{ver}-r{pkg_rel}_openwrt-24.10_{a}.ipk')} |"
            for a in openwrt_arches
        ],
        "",
        "## 📦 iStoreOS / Debian / Ubuntu / 通用 Linux",
        "",
        "| 架构 | iStoreOS / OpenWrt (.run) | Debian / Ubuntu (.deb · 含核心) | 通用 Linux (.tar.gz · 含核心) |",
        "| :--- | :--- | :--- | :--- |",
        f"| `amd64` | {dl_link(version, f'honkloom_{ver}_linux_amd64.run')} | {dl_link(version, f'honkloom_{ver}_amd64.deb')} | {dl_link(version, f'honkloom_{ver}_linux_amd64.tar.gz')} |",
        f"| `arm64` | {dl_link(version, f'honkloom_{ver}_linux_arm64.run')} | {dl_link(version, f'honkloom_{ver}_arm64.deb')} | {dl_link(version, f'honkloom_{ver}_linux_arm64.tar.gz')} |",
        "",
    ])

    sums_path = (dist_dir / "SHA256SUMS") if dist_dir else None
    if sums_path and sums_path.exists():
        sums_content = sums_path.read_text(encoding="utf-8").strip()
        lines.extend([
            "<details>",
            "<summary>🔐 查看全部资产 SHA256SUMS 校验值</summary>",
            "",
            "```text",
            sums_content,
            "```",
            "",
            "下载 `SHA256SUMS` 与对应安装包后，可执行 `sha256sum -c SHA256SUMS --ignore-missing` 校验完整性。",
            "</details>",
            "",
        ])
    else:
        lines.extend([
            f"🔐 完整性校验文件：{dl_link(version, 'SHA256SUMS')}（下载后运行 `sha256sum -c SHA256SUMS --ignore-missing`）。",
            "",
        ])

    lines.extend([
        "## ⚠️ 已知限制",
        "",
        "- 官方 `honk-core` 要求 Linux `6.12+` 且开启内核 BTF 与 `bpffs`；OpenWrt 24.10（Linux `6.6.40+`）需搭配 [openwrt-honk](https://github.com/kenzok8/openwrt-honk) 的 6.6 兼容核心。",
        "- Docker 仅作实验性提供且需 Linux `6.12+` 宿主机 + 特权 host 网络模式，生产路由器与 Debian / Ubuntu 旁路由优先推荐使用上方原生包。",
        "",
    ])
    return "\n".join(lines)


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--version", required=True)
    parser.add_argument("--dist", default="dist")
    parser.add_argument("--output", default="release-notes.md")
    args = parser.parse_args()

    dist_dir = Path(args.dist)
    notes = build_notes(args.version, dist_dir if dist_dir.exists() else None)
    Path(args.output).write_text(notes, encoding="utf-8")


if __name__ == "__main__":
    main()
