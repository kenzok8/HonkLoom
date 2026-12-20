#!/bin/sh
set -eu

# HonkLoom unified installer:
#   Offline (inside .run / .tar.gz): sh ./install.sh ./honkloom
#   Online auto-detect:              wget -qO- https://cdn.jsdelivr.net/gh/kenzok8/HonkLoom@main/scripts/install.sh | sh

BIN_SRC="${1:-}"
REPO="${HONKLOOM_REPO:-kenzok8/HonkLoom}"
VERSION="${HONKLOOM_VERSION:-latest}"
GH_PROXY="${GH_PROXY-https://gh-proxy.com/}"
FORCE_LINUX66="${HONKLOOM_ALLOW_66:-0}"
CORE_MARK=/usr/share/honkloom/.bundled-core
LANE=none

if [ "$(id -u)" -ne 0 ]; then
	echo "错误：请使用 root 权限执行安装。" >&2
	exit 1
fi

check_kernel() {
	kver="$(uname -r 2>/dev/null || echo 0.0.0)"
	base="${kver%%-*}"
	maj="$(echo "$base" | cut -d. -f1)"
	min="$(echo "$base" | cut -d. -f2)"
	pat="$(echo "$base" | cut -d. -f3)"
	maj="${maj:-0}"
	min="${min:-0}"
	pat="${pat:-0}"

	if [ "$maj" -gt 6 ] || { [ "$maj" -eq 6 ] && [ "$min" -ge 12 ]; }; then
		echo "[内核检测] Linux $kver — 满足官方 honk 6.12+ 正式通道要求。"
		LANE=official
		return 0
	fi

	if [ "$maj" -eq 6 ] && { [ "$min" -gt 6 ] || { [ "$min" -eq 6 ] && [ "$pat" -ge 40 ]; }; }; then
		echo "[内核检测] Linux $kver — 处于 6.6.40~6.11 实验兼容通道。"
		echo "提示：官方 honk 要求 Linux 6.12+；当前内核需搭配 6.6 兼容版 honk-core，建议后续升级内核。"
		LANE=linux66
		return 0
	fi

	if [ "$FORCE_LINUX66" = "1" ]; then
		echo "[内核检测] 警告：Linux $kver 低于 6.6.40，因设置 HONKLOOM_ALLOW_66=1 继续安装面板。"
		return 0
	fi

	echo "错误：当前内核 Linux $kver 低于 6.6.40，无法加载 honk eBPF 程序。" >&2
	echo "请先升级到 Linux 6.12+（如 Debian 13 / Ubuntu 24.04 HWE / OpenWrt 25.12），或仅测试面板时设置 HONKLOOM_ALLOW_66=1。" >&2
	exit 1
}

detect_arch() {
	m="$(uname -m 2>/dev/null || echo unknown)"
	case "$m" in
		x86_64|amd64)
			ARCH="amd64"
			OWRT_ARCH="x86_64"
			;;
		aarch64|arm64)
			ARCH="arm64"
			OWRT_ARCH="aarch64_generic"
			;;
		armv7*)
			ARCH="armv7"
			OWRT_ARCH="arm_cortex-a7_neon-vfpv4"
			;;
		*)
			echo "错误：暂不支持当前 CPU 架构 $m（当前支持 x86_64 / arm64 / armv7）。" >&2
			exit 1
			;;
	esac
	if [ -f /etc/openwrt_release ]; then
		distrib_arch="$(sed -n "s/^DISTRIB_ARCH=['\"]\([^'\"]*\)['\"].*/\1/p" /etc/openwrt_release | head -n1)"
		if [ -n "$distrib_arch" ]; then
			OWRT_ARCH="$distrib_arch"
		fi
	fi
}

http_get() {
	fetch_to "$GH_PROXY$1" "$2" && return 0
	[ -n "$GH_PROXY" ] || return 1
	echo "[在线安装] 加速站下载失败，改用直连 GitHub 重试…" >&2
	fetch_to "$1" "$2"
}

# Checksums come from GitHub first: a mirror must not vouch for its own files
fetch_sums() {
	fetch_to "$1" "$2" || fetch_to "$GH_PROXY$1" "$2"
}

fetch_to() {
	url="$1"
	dst="$2"
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL --connect-timeout 10 "$url" -o "$dst"
	elif command -v wget >/dev/null 2>&1; then
		wget -T 30 -qO "$dst" "$url"
	else
		echo "错误：需要 curl 或 wget 以下载安装包。" >&2
		exit 1
	fi
}

verify_sha256() {
	sums_file="$1"
	target_name="$2"
	target_path="$3"
	expected="$(awk -v f="$target_name" '$2 == f {print $1; exit}' "$sums_file")"
	if [ -z "$expected" ]; then
		echo "[校验] 未在 SHA256SUMS 中找到 $target_name，中止安装。" >&2
		exit 1
	fi
	if command -v sha256sum >/dev/null 2>&1; then
		got="$(sha256sum "$target_path" | awk '{print $1}')"
	elif command -v openssl >/dev/null 2>&1; then
		got="$(openssl dgst -sha256 "$target_path" | awk '{print $NF}')"
	else
		echo "[校验] 警告：系统缺少 sha256sum/openssl，跳过校验。"
		return 0
	fi
	if [ "$got" != "$expected" ]; then
		echo "错误：$target_name SHA-256 校验失败（期望 $expected，实际 $got）。" >&2
		exit 1
	fi
	echo "[校验] $target_name SHA-256 校验通过。"
}

online_install() {
	detect_arch
	TMPDIR="$(mktemp -d)"
	trap 'rm -rf "$TMPDIR"' EXIT

	if [ "$VERSION" = "latest" ]; then
		BASE_URL="https://github.com/${REPO}/releases/latest/download"
	else
		BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
	fi

	echo "[在线安装] 正在获取校验清单（架构：$ARCH / $OWRT_ARCH）…"
	fetch_sums "${BASE_URL}/SHA256SUMS" "${TMPDIR}/SHA256SUMS"

	pick_asset() {
		pat="$1"
		awk -v p="$pat" '$2 ~ p {print $2; exit}' "${TMPDIR}/SHA256SUMS"
	}

	ASSET=""
	MODE=""
	if [ -f /etc/openwrt_release ]; then
		if command -v apk >/dev/null 2>&1; then
			ASSET="$(pick_asset "^honkloom_.*_openwrt-25\\.12_${OWRT_ARCH}\\.apk$")"
			[ -n "$ASSET" ] && MODE="apk"
		elif command -v opkg >/dev/null 2>&1; then
			ASSET="$(pick_asset "^honkloom_.*_openwrt-24\\.10_${OWRT_ARCH}\\.ipk$")"
			[ -n "$ASSET" ] && MODE="ipk"
		fi
		if [ -z "$ASSET" ]; then
			ASSET="$(pick_asset "^honkloom_.*_linux_${ARCH}\\.run$")"
			MODE="run"
		fi
	elif [ -f /etc/debian_version ] && command -v dpkg >/dev/null 2>&1; then
		ASSET="$(pick_asset "^honkloom_.*_${ARCH}\\.deb$")"
		MODE="deb"
	else
		ASSET="$(pick_asset "^honkloom_.*_linux_${ARCH}\\.tar\\.gz$")"
		MODE="tar"
	fi

	if [ -z "$ASSET" ]; then
		echo "错误：未在发行版清单中找到匹配当前设备（$ARCH）的安装包。" >&2
		exit 1
	fi

	echo "[在线安装] 匹配到安装包：$ASSET（方式：$MODE）"
	http_get "${BASE_URL}/${ASSET}" "${TMPDIR}/${ASSET}"
	verify_sha256 "${TMPDIR}/SHA256SUMS" "$ASSET" "${TMPDIR}/${ASSET}"

	case "$MODE" in
		apk)
			apk add --allow-untrusted "${TMPDIR}/${ASSET}"
			;;
		ipk)
			opkg install "${TMPDIR}/${ASSET}"
			;;
		deb)
			dpkg -i "${TMPDIR}/${ASSET}"
			;;
		run)
			sh "${TMPDIR}/${ASSET}"
			;;
		tar)
			mkdir -p "${TMPDIR}/unpack"
			tar -xzf "${TMPDIR}/${ASSET}" -C "${TMPDIR}/unpack"
			cd "${TMPDIR}/unpack"
			sh ./install.sh ./honkloom
			;;
	esac
	echo ""
	echo "HonkLoom 安装完成！默认访问地址：http://<本机IP>:2027"
	exit 0
}

check_kernel

if [ -z "$BIN_SRC" ] || [ "$BIN_SRC" = "--online" ]; then
	if [ -f "./honkloom" ] && [ "$BIN_SRC" != "--online" ]; then
		BIN_SRC="./honkloom"
	else
		online_install
	fi
fi

if [ ! -f "$BIN_SRC" ]; then
	echo "错误：未找到二进制文件 $BIN_SRC" >&2
	exit 1
fi

mkdir -p /usr/bin /etc/honkloom /etc/honk
install -m 0755 "$BIN_SRC" /usr/bin/honkloom

if [ -f /etc/openwrt_release ]; then
	echo "[系统检测] 检测到 OpenWrt / iStoreOS，正在安装 procd 服务与 LuCI 入口…"
	install -m 0755 ./deploy/openwrt/honkloom.init /etc/init.d/honkloom
	mkdir -p /lib/upgrade/keep.d
	if [ -f ./deploy/openwrt/honkloom.keep ]; then
		install -m 0644 ./deploy/openwrt/honkloom.keep /lib/upgrade/keep.d/honkloom
	else
		printf '%s\n' '/etc/honkloom' > /lib/upgrade/keep.d/honkloom
	fi
	if [ -d /usr/share/luci/menu.d ]; then
		mkdir -p /usr/share/luci/menu.d /usr/share/rpcd/acl.d /www/luci-static/resources/view/honkloom
		install -m 0644 ./deploy/openwrt/luci/menu.json /usr/share/luci/menu.d/luci-app-honkloom.json
		install -m 0644 ./deploy/openwrt/luci/acl.json /usr/share/rpcd/acl.d/luci-app-honkloom.json
		install -m 0644 ./deploy/openwrt/luci/view.js /www/luci-static/resources/view/honkloom/panel.js
		rm -rf /tmp/luci-indexcache* /tmp/luci-modulecache
		/etc/init.d/rpcd reload >/dev/null 2>&1 || true
	fi
	/etc/init.d/honkloom enable
	/etc/init.d/honkloom restart
	if [ ! -x /etc/init.d/honk ]; then
		echo "[提示] 未检测到 honk 核心包，请先安装 honk（luci-app-honk 可选）。"
	fi
elif command -v systemctl >/dev/null 2>&1; then
	if [ -f ./core/honk-core ]; then
		mkdir -p /usr/share/honkloom/geo
		install -m 0644 ./geo/geoip.dat ./geo/geosite.dat /usr/share/honkloom/geo/
		if [ -e /usr/bin/honk-core ] && [ ! -f "$CORE_MARK" ]; then
			echo "[核心] 检测到已有 /usr/bin/honk-core，保留现有核心，不覆盖。"
		elif [ "$LANE" = official ]; then
			echo "[核心] 正在安装内置 honk-core…"
			mkdir -p /usr/share/licenses/honk-core
			install -m 0755 ./core/honk-core /usr/bin/honk-core
			install -m 0644 ./core/LICENSE /usr/share/licenses/honk-core/LICENSE
			install -m 0644 ./deploy/honk.service /etc/systemd/system/honk.service
			: > "$CORE_MARK"
		else
			echo "[核心] 内置 honk-core 仅支持 Linux 6.12+，已跳过；请自行安装 6.6 兼容版核心。"
		fi
	fi
	echo "[系统检测] 检测到 systemd，正在注册 honkloom.service…"
	chmod 0700 /etc/honk
	install -m 0644 ./deploy/honkloom.service /etc/systemd/system/honkloom.service
	systemctl daemon-reload
	systemctl enable --now honkloom
else
	echo "[提示] 未检测到 systemd 或 OpenWrt procd，已将程序安装到 /usr/bin/honkloom。"
fi

echo ""
echo "HonkLoom 安装完成！默认访问地址：http://<本机IP>:2027"
