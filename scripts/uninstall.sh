#!/bin/sh
set -eu

if [ "$(id -u)" -ne 0 ]; then
	echo "错误：请使用 root 权限执行卸载。" >&2
	exit 1
fi

# Let the package manager remove packaged installs; deleting files directly corrupts its database
if command -v apk >/dev/null 2>&1 && apk info -e honkloom >/dev/null 2>&1; then
	apk del honkloom
elif command -v opkg >/dev/null 2>&1 && opkg list-installed honkloom | grep -q '^honkloom '; then
	opkg remove honkloom
elif command -v dpkg >/dev/null 2>&1 && dpkg -s honkloom >/dev/null 2>&1; then
	dpkg -r honkloom
fi

if [ -f /etc/init.d/honkloom ]; then
	/etc/init.d/honkloom stop >/dev/null 2>&1 || true
	/etc/init.d/honkloom disable >/dev/null 2>&1 || true
	rm -f /etc/init.d/honkloom /lib/upgrade/keep.d/honkloom
	rm -f /usr/share/luci/menu.d/luci-app-honkloom.json \
		/usr/share/rpcd/acl.d/luci-app-honkloom.json \
		/www/luci-static/resources/view/honkloom/panel.js
	rm -rf /tmp/luci-indexcache* /tmp/luci-modulecache
fi

if command -v systemctl >/dev/null 2>&1 && [ -f /etc/systemd/system/honkloom.service ]; then
	systemctl disable --now honkloom >/dev/null 2>&1 || true
	rm -f /etc/systemd/system/honkloom.service
	systemctl daemon-reload
fi

if [ -f /usr/share/honkloom/.bundled-core ]; then
	if command -v systemctl >/dev/null 2>&1; then
		systemctl disable --now honk >/dev/null 2>&1 || true
		rm -f /etc/systemd/system/honk.service
		systemctl daemon-reload
	fi
	rm -f /usr/bin/honk-core
	rm -rf /usr/share/licenses/honk-core
fi
rm -rf /usr/share/honkloom

rm -f /usr/bin/honkloom

echo "HonkLoom 已卸载（保留 /etc/honkloom 与 /etc/honk 数据目录，如需彻底清理请手动删除）。"
