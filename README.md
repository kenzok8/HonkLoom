<div align="center">

<img src="web/logo.png" alt="HonkLoom" width="96" />

# HonkLoom

**极简苹果风 Honk eBPF 透明代理控制面板**

[![Release](https://img.shields.io/github/v/release/kenzok8/HonkLoom?display_name=tag&style=flat-square)](https://github.com/kenzok8/HonkLoom/releases)
[![Downloads](https://img.shields.io/github/downloads/kenzok8/HonkLoom/total?style=flat-square)](https://github.com/kenzok8/HonkLoom/releases)
[![CI](https://img.shields.io/github/actions/workflow/status/kenzok8/HonkLoom/ci.yml?label=CI&style=flat-square)](https://github.com/kenzok8/HonkLoom/actions/workflows/ci.yml)
[![Last Commit](https://img.shields.io/github/last-commit/kenzok8/HonkLoom?style=flat-square)](https://github.com/kenzok8/HonkLoom/commits/main)
[![Stars](https://img.shields.io/github/stars/kenzok8/HonkLoom?style=flat-square)](https://github.com/kenzok8/HonkLoom/stargazers)
[![Closed Issues](https://img.shields.io/github/issues-closed/kenzok8/HonkLoom?style=flat-square)](https://github.com/kenzok8/HonkLoom/issues?q=is%3Aissue+is%3Aclosed)
[![License](https://img.shields.io/github/license/kenzok8/HonkLoom?style=flat-square)](LICENSE)

纯 Go 零外部依赖单二进制 · 独立 Web 服务（默认端口 `:2027`）· 适配 OpenWrt / iStoreOS / Debian / Ubuntu

**简体中文** | [English](README_EN.md)

</div>

---

## 简介与核心特性

HonkLoom 是面向 [daeuniverse/honk](https://github.com/daeuniverse/honk) eBPF 透明代理内核设计的轻量化控制面板，采用 `state.json` 单一配置真源编译 `config.dae` 并自动隔离密钥至 `secrets.dae`（`0600`），让日常分流、订阅管理、连通性探测与系统体检都回归清晰直觉。

- 一屏总览与光纤流向拓扑：主控开关、规则 / 全局 / 直连无感切换、4 站连通性（字节跳动 / Cloudflare / YouTube / Claude）、策略组快捷选路与交互式节点流向拓扑。
- 实时流量监控：原生 SVG 双线速率走势（5 分钟 / 30 分钟 / 1 小时）与 Top 出口节点 / Top 域名双栏占比排行，零数据库、零外部 CDN。
- 全格式订阅与自有节点：支持 Clash YAML、Surge INI、Sing-box JSON、Base64 与分享链接；自动过滤到期/流量信息节点，自动跳过 Honk 不支持的 SSR / Snell，保留地区统计与矢量国旗。
- 表里分离的拖拽分流：常用场景与自定义规则均支持桌面鼠标与移动端触摸上下拖拽排序；主列表零代码外露，点击任意场景滑出右侧编辑抽屉管理域名、快捷添加与折叠高级 DAE 表达式。
- 智能网卡探测与防断网保护：自动枚举宿主机真实网卡（过滤 Docker / veth / tailscale 等虚拟口），支持主路由 / 旁路由 / 仅本机代理三场景一键匹配，并内置 60 秒断网自动回滚与 15 份配置快照。
- 系统体检与数据更新：精简 6 格内核 / BTF / bpffs / NFQUEUE / IPv4 转发 / 冲突代理体检，支持 GeoIP / GeoSite 规则库在线更新与版本检测。

---

## 界面预览

<table>
  <tr>
    <td><img src="https://raw.githubusercontent.com/kenzok8/kenzok8/main/screenshot/honkloom/overview-dark.png" alt="总览（深色）" /></td>
    <td><img src="https://raw.githubusercontent.com/kenzok8/kenzok8/main/screenshot/honkloom/overview-light.png" alt="总览（浅色）" /></td>
  </tr>
  <tr>
    <td align="center">总览 · 深色模式（连通性 + 选路 + 流向拓扑）</td>
    <td align="center">总览 · 浅色模式</td>
  </tr>
  <tr>
    <td><img src="https://raw.githubusercontent.com/kenzok8/kenzok8/main/screenshot/honkloom/traffic-dark.png" alt="实时流量" /></td>
    <td><img src="https://raw.githubusercontent.com/kenzok8/kenzok8/main/screenshot/honkloom/nodes-dark.png" alt="节点与分组" /></td>
  </tr>
  <tr>
    <td align="center">流量 · SVG 速率走势与 Top 出口 / 域名</td>
    <td align="center">节点与分组 · 机场订阅与自有节点</td>
  </tr>
  <tr>
    <td><img src="https://raw.githubusercontent.com/kenzok8/kenzok8/main/screenshot/honkloom/routing-inspector-dark.png" alt="分流场景抽屉" /></td>
    <td><img src="https://raw.githubusercontent.com/kenzok8/kenzok8/main/screenshot/honkloom/settings-nics-dark.png" alt="智能网卡与部署场景" /></td>
  </tr>
  <tr>
    <td align="center">分流 · 拖拽排序与右侧场景规则编辑抽屉</td>
    <td align="center">设置 · 部署场景三选一与智能网卡点选</td>
  </tr>
</table>

---

## 安装与使用

> **内核要求**：官方 `honk-core` 要求 Linux `6.12+` 且启用 BTF 与 bpffs；OpenWrt 24.10（Linux `6.6.40+`）需搭配 [openwrt-honk](https://github.com/kenzok8/openwrt-honk) 的 6.6 兼容核心。

### 1. 一键自动识别架构与平台安装（推荐）

脚本会自动检测系统类型（OpenWrt 25.12 `apk` / OpenWrt 24.10 `opkg` / Debian & Ubuntu `dpkg` / 通用 Linux）与 CPU / OpenWrt `DISTRIB_ARCH` 架构，下载匹配安装包并完成 `SHA256SUMS` 校验：

```sh
curl -fsSL https://raw.githubusercontent.com/kenzok8/HonkLoom/main/scripts/install.sh | sh
```

安装完成后访问：`http://<设备IP>:2027`

### 2. OpenWrt 独立软件源（长期通过 `apk` / `opkg` 升级，不干扰官方包）

仅包含 `honkloom` 包，使用与 `openwrt-feed` 同一把签名公钥（`dllkids-feed.pub.pem` / `dllkids-feed.pub`）：

- **OpenWrt 25.12 (`apk`)**：先安装公钥到 `/etc/apk/keys/dllkids-feed.pub.pem`，再在 `/etc/apk/repositories.d/customfeeds.list` 添加：
  ```text
  https://down.dllkids.xyz/openwrt-feed/honkloom/25.12/<你的DISTRIB_ARCH>/packages.adb
  ```
- **OpenWrt 24.10 (`opkg`)**：先安装公钥到 `/etc/opkg/keys/`，再在 `/etc/opkg/customfeeds.conf` 添加：
  ```text
  src/gz honkloom https://down.dllkids.xyz/openwrt-feed/honkloom/24.10/<你的DISTRIB_ARCH>
  ```

公钥地址：`https://down.dllkids.xyz/openwrt-feed/keys/dllkids-feed.pub.pem`（25.12）/ `https://down.dllkids.xyz/openwrt-feed/keys/dllkids-feed.pub`（24.10）。

### 3. 各平台手动安装包（[Releases](https://github.com/kenzok8/HonkLoom/releases)）

| 平台 | 包格式 | 支持架构 | 是否内置 `honk-core` | 安装命令 |
| :--- | :---: | :---: | :---: | :--- |
| **OpenWrt 25.12** | `.apk` | `x86_64` · `aarch64_generic` · `aarch64_cortex-a53/a72/a76` · `arm_cortex-a7_neon-vfpv4` · `arm_cortex-a9` | 否（搭配 `openwrt-honk`） | `apk add --allow-untrusted ./honkloom_*_openwrt-25.12_*.apk` |
| **OpenWrt 24.10** | `.ipk` | `x86_64` · `aarch64_generic` · `aarch64_cortex-a53/a72/a76` · `arm_cortex-a7_neon-vfpv4` · `arm_cortex-a9` | 否（搭配 `openwrt-honk`） | `opkg install ./honkloom_*_openwrt-24.10_*.ipk` |
| **iStoreOS / OpenWrt** | `.run` | `amd64` / `arm64` | 否（搭配 `openwrt-honk`） | iStoreOS 网页手动上传，或 `sh ./honkloom_*_linux_*.run` |
| **Debian / Ubuntu** | `.deb` | `amd64` / `arm64` | 是（含 GeoIP / GeoSite） | `sudo dpkg -i ./honkloom_*_*.deb` |
| **通用 Linux** | `.tar.gz` | `amd64` / `arm64` | 是（含 GeoIP / GeoSite） | 解压后执行 `sudo sh ./install.sh ./honkloom` |

### 4. Docker 部署（实验性，仅限 Linux 6.12+ 宿主机）

由于 eBPF 透明代理需要宿主机内核权限与 BTF 挂载，生产路由器与 Debian / Ubuntu 旁路由优先推荐使用上方原生包；进阶用户可参考 [docker-compose.yml](docker-compose.yml)：

```sh
docker compose up -d --build
```

---

## 完整性校验

每次发布均随资产附带 `SHA256SUMS`，下载后可执行以下任一命令校验：

```sh
sha256sum -c SHA256SUMS --ignore-missing
```

---

## 致谢与许可证

- 透明代理内核：[daeuniverse/honk](https://github.com/daeuniverse/honk)（AGPL-3.0）
- 规则数据库：[Loyalsoldier/v2ray-rules-dat](https://github.com/Loyalsoldier/v2ray-rules-dat)
- OpenWrt 核心与 LuCI 配套：[kenzok8/openwrt-honk](https://github.com/kenzok8/openwrt-honk)

HonkLoom 面板源代码采用 [MIT License](LICENSE) 开源；Linux `.deb` / `.tar.gz` 发行包中捆绑的 `honk-core` 二进制遵循其上游 AGPL-3.0 协议，对应许可证文件已随包安装于 `/usr/share/licenses/honk-core/LICENSE`。
