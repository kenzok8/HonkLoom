#!/bin/sh
set -eu

BIN_SRC="${1:-./honkloom}"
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

check_kernel

if [ ! -f "$BIN_SRC" ]; then
	echo "错误：未找到二进制文件 $BIN_SRC" >&2
	exit 1
fi

mkdir -p /usr/bin /etc/honkloom /etc/honk
install -m 0755 "$BIN_SRC" /usr/bin/honkloom

if [ -f /etc/openwrt_release ]; then
	echo "[系统检测] 检测到 OpenWrt / iStoreOS，正在安装 procd 服务与 LuCI 入口…"
	install -m 0755 ./deploy/openwrt/honkloom.init /etc/init.d/honkloom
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
		echo "[提示] 未检测到 honk 核心包：请先通过软件包安装 honk（openwrt-honk），面板才能启停核心。"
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
