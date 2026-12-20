<div align="center">

<img src="web/logo.png" alt="HonkLoom" width="96" />

# HonkLoom

**Minimalist Apple-inspired Web Control Panel for the Honk eBPF Transparent Proxy**

[![Release](https://img.shields.io/github/v/release/kenzok8/HonkLoom?display_name=tag&style=flat-square)](https://github.com/kenzok8/HonkLoom/releases)
[![Downloads](https://img.shields.io/github/downloads/kenzok8/HonkLoom/total?style=flat-square)](https://github.com/kenzok8/HonkLoom/releases)
[![CI](https://img.shields.io/github/actions/workflow/status/kenzok8/HonkLoom/ci.yml?label=CI&style=flat-square)](https://github.com/kenzok8/HonkLoom/actions/workflows/ci.yml)
[![Last Commit](https://img.shields.io/github/last-commit/kenzok8/HonkLoom?style=flat-square)](https://github.com/kenzok8/HonkLoom/commits/main)
[![Stars](https://img.shields.io/github/stars/kenzok8/HonkLoom?style=flat-square)](https://github.com/kenzok8/HonkLoom/stargazers)
[![Closed Issues](https://img.shields.io/github/issues-closed/kenzok8/HonkLoom?style=flat-square)](https://github.com/kenzok8/HonkLoom/issues?q=is%3Aissue+is%3Aclosed)
[![License](https://img.shields.io/github/license/kenzok8/HonkLoom?style=flat-square)](LICENSE)

Single zero-dependency Go binary · Standalone Web UI (default port `:2027`) · Built for OpenWrt / iStoreOS / Debian / Ubuntu

[简体中文](README.md) | **English**

</div>

---

## Overview & Key Features

HonkLoom is a lightweight control panel designed for the [daeuniverse/honk](https://github.com/daeuniverse/honk) eBPF transparent proxy core. It compiles `config.dae` from a single source of truth (`state.json`) and isolates credentials into `secrets.dae` (`0600`), keeping daily routing, subscription management, connectivity probing, and system diagnostics clean and intuitive.

- Single-Screen Overview & Fiber-Style Topology: Master toggle, seamless Rule / Global / Direct mode switching, 4-site connectivity checks (ByteDance / Cloudflare / YouTube / Claude), quick policy-group selection, and an interactive node traffic flow topology.
- Real-Time Traffic Monitor: Native SVG dual-line throughput charts (5m / 30m / 1h) with side-by-side Top Outbound Nodes and Top Domains rankings — zero database, zero external CDN.
- Multi-Format Subscriptions & Custom Nodes: Supports Clash YAML, Surge INI, Sing-box JSON, Base64, and share links; automatically filters expiry/traffic notice nodes, skips SSR / Snell unsupported by Honk, and preserves region counts with vector flags.
- Clean Drag-and-Drop Routing: Reorder common scenarios and custom rules via mouse or touch drag-and-drop; the main list stays code-free while clicking any scenario opens a side inspector drawer to manage domains, quick adds, and collapsible raw DAE expressions.
- Smart NIC Detection & Anti-Lockout Guard: Automatically enumerates physical host interfaces (filtering out Docker / `veth` / Tailscale virtual NICs), offers one-click presets for Main Router / Side Router / Local-Only modes, and includes 60-second outage auto-rollback plus 15 config snapshots.
- System Doctor & Rule Data Updates: Compact 6-card health check covering Kernel / BTF / bpffs / NFQUEUE / IPv4 forwarding / conflicting proxies, with online GeoIP / GeoSite updates and version detection.

---

## Screenshots

<table>
  <tr>
    <td><img src="https://raw.githubusercontent.com/kenzok8/kenzok8/main/screenshot/honkloom/overview-dark.png" alt="Overview (Dark Mode)" /></td>
    <td><img src="https://raw.githubusercontent.com/kenzok8/kenzok8/main/screenshot/honkloom/overview-light.png" alt="Overview (Light Mode)" /></td>
  </tr>
  <tr>
    <td align="center">Overview · Dark Mode (Connectivity + Routing + Flow Topology)</td>
    <td align="center">Overview · Light Mode</td>
  </tr>
  <tr>
    <td><img src="https://raw.githubusercontent.com/kenzok8/kenzok8/main/screenshot/honkloom/traffic-dark.png" alt="Real-time Traffic" /></td>
    <td><img src="https://raw.githubusercontent.com/kenzok8/kenzok8/main/screenshot/honkloom/nodes-dark.png" alt="Nodes & Groups" /></td>
  </tr>
  <tr>
    <td align="center">Traffic · SVG Speed Chart & Top Outbounds / Domains</td>
    <td align="center">Nodes & Groups · Subscriptions & Custom Nodes</td>
  </tr>
  <tr>
    <td><img src="https://raw.githubusercontent.com/kenzok8/kenzok8/main/screenshot/honkloom/routing-inspector-dark.png" alt="Routing Scenario Drawer" /></td>
    <td><img src="https://raw.githubusercontent.com/kenzok8/kenzok8/main/screenshot/honkloom/settings-nics-dark.png" alt="Smart NIC & Deployment Presets" /></td>
  </tr>
  <tr>
    <td align="center">Routing · Drag Reordering & Side Scenario Inspector Drawer</td>
    <td align="center">Settings · 3 Deployment Presets & Smart NIC Picker</td>
  </tr>
</table>

---

## Installation & Usage

> **Kernel Requirement**: Official `honk-core` requires Linux `6.12+` with BTF and `bpffs` enabled. OpenWrt 24.10 (Linux `6.6.40+`) requires the 6.6-compatible core from [openwrt-honk](https://github.com/kenzok8/openwrt-honk).

### 1. One-Line Auto-Detect Installer (Recommended)

Automatically detects the OS/package manager (OpenWrt 25.12 `apk` / OpenWrt 24.10 `opkg` / Debian & Ubuntu `dpkg` / Generic Linux) and CPU architecture (`x86_64` / `arm64`), downloads the matching package, and verifies `SHA256SUMS`:

```sh
wget -qO- https://cdn.jsdelivr.net/gh/kenzok8/HonkLoom@main/scripts/install.sh | sh
```

Once installed, open: `http://<device-ip>:2027`

To upgrade, run the same command again. To uninstall (config is kept):

```sh
wget -qO- https://cdn.jsdelivr.net/gh/kenzok8/HonkLoom@main/scripts/uninstall.sh | sh
```

### 2. Manual Packages ([Releases](https://github.com/kenzok8/HonkLoom/releases))

| Platform | Format | Architectures | Bundled `honk-core` | Install Command |
| :--- | :---: | :---: | :---: | :--- |
| **OpenWrt 25.12** | `.apk` | `x86_64` · `aarch64_generic` · `aarch64_cortex-a53/a72/a76` · `arm_cortex-a7_neon-vfpv4` · `arm_cortex-a9` | No (pair with `openwrt-honk`) | `apk add --allow-untrusted ./honkloom_*_openwrt-25.12_*.apk` |
| **OpenWrt 24.10** | `.ipk` | `x86_64` · `aarch64_generic` · `aarch64_cortex-a53/a72/a76` · `arm_cortex-a7_neon-vfpv4` · `arm_cortex-a9` | No (pair with `openwrt-honk`) | `opkg install ./honkloom_*_openwrt-24.10_*.ipk` |
| **iStoreOS / OpenWrt** | `.run` | `amd64` / `arm64` | No (pair with `openwrt-honk`) | Upload via iStoreOS web UI, or `sh ./honkloom_*_linux_*.run` |
| **Debian / Ubuntu** | `.deb` | `amd64` / `arm64` | Yes (with GeoIP / GeoSite) | `sudo dpkg -i ./honkloom_*_*.deb` |
| **Generic Linux** | `.tar.gz` | `amd64` / `arm64` | Yes (with GeoIP / GeoSite) | Extract and run `sudo sh ./install.sh ./honkloom` |

### 3. Docker Deployment (Experimental, Linux 6.12+ Host Only)

Because eBPF transparent proxying requires host kernel privileges and BTF mounts, native packages above are preferred for production routers and Debian / Ubuntu side routers. Advanced users can refer to [docker-compose.yml](docker-compose.yml):

```sh
docker compose up -d --build
```

---

## Checksum Verification

Every release ships with `SHA256SUMS`. After downloading, verify package integrity with:

```sh
sha256sum -c SHA256SUMS --ignore-missing
```

---

## Credits & License

- Transparent proxy core: [daeuniverse/honk](https://github.com/daeuniverse/honk) (AGPL-3.0)
- GeoIP / GeoSite rule databases: [Loyalsoldier/v2ray-rules-dat](https://github.com/Loyalsoldier/v2ray-rules-dat)
- OpenWrt core & LuCI integration: [kenzok8/openwrt-honk](https://github.com/kenzok8/openwrt-honk)

HonkLoom panel source code is licensed under the [MIT License](LICENSE). The `honk-core` binary bundled inside Linux `.deb` / `.tar.gz` release packages follows its upstream AGPL-3.0 license, installed alongside the package at `/usr/share/licenses/honk-core/LICENSE`.
