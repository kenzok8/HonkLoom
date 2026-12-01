<p align="center">
  <h1>HonkLoom</h1>
  <p>面向 <strong>Honk</strong> eBPF 透明代理核心的极简 Apple 风格独立控制面板（默认端口 <code>:2027</code>）</p>
</p>

## 核心特性

- **单二进制零依赖**：Go 1.24 标准库 + `//go:embed` 内嵌静态前端，无需 Node.js、数据库或外部 CDN。
- **Honk 原生语法编译**：支持 `score` / `urltest` / `selector` / `fallback` / `loadbalance`，自动隔离 `secrets.dae`（`0600`）不触发 `honk-core` 只读模式，自动注入防环路与 `:2027` 面板端口直连保护。
- **通用订阅解析**：兼容 Clash YAML、Sing-box JSON、Base64 与分享链接；自动过滤到期/流量信息节点，自动跳过 Honk 不支持的 SSR 与 Snell。
- **System Doctor 智能体检**：自动识别 Linux `6.12+` 官方通道与 `6.6.40~6.11` 兼容通道，以及 BTF、bpffs、NFQUEUE、IPv4 转发与冲突代理。
- **60 秒断网自动回滚**：应用新配置后等待浏览器回连确认，超时未确认自动回滚至上一份可用快照。
- **安全鉴权**：可选 PBKDF2-SHA256 登录保护与防暴力破解限速。

## 本地极简预览（无需 Linux 内核）

```bash
make preview
# 浏览器打开 http://127.0.0.1:2027
```

## 常用构建与打包命令

```bash
# 运行全部单元测试
make test

# 编译本机单二进制
make build

# 交叉编译并生成 .deb / .run / .tar.gz 与 SHA256SUMS
make package VERSION=v0.1.0
```

## 平台安装说明

- **Debian / Ubuntu / PVE（推荐 Linux 6.12+）**：安装 `honkloom_<version>_<arch>.deb`，访问 `http://<IP>:2027`。
- **iStoreOS / OpenWrt**：运行 `sh honkloom_<version>_linux_<arch>.run`，自动注册 procd 服务与 LuCI 快捷入口。
- **内核兼容性说明**：上游 `honk` 核心要求 Linux `6.12+`；`6.6.40~6.11` 仅作为实验兼容通道提示，低于 `6.6.40` 安装脚本将安全中止。

## 许可证

[MIT License](./LICENSE)
