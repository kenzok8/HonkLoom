include $(TOPDIR)/rules.mk

PKG_NAME:=honkloom
PKG_VERSION:=0.4.0
PKG_RELEASE:=1

PKG_MAINTAINER:=kenzok8 <kenzok8@gmail.com>
PKG_LICENSE:=MIT

PKG_SOURCE_PROTO:=git
PKG_SOURCE_URL:=https://github.com/kenzok8/HonkLoom.git
PKG_SOURCE_VERSION:=v$(PKG_VERSION)
PKG_MIRROR_HASH:=skip

PKG_BUILD_DEPENDS:=golang/host
PKG_BUILD_PARALLEL:=1
PKG_USE_MIPS16:=0

GO_PKG:=honkloom
GO_PKG_BUILD_PKG:=honkloom/cmd/honkloom
GO_PKG_LDFLAGS:=-s -w

include $(INCLUDE_DIR)/package.mk
include $(TOPDIR)/feeds/packages/lang/golang/golang-package.mk

define Package/honkloom
  SECTION:=net
  CATEGORY:=Network
  TITLE:=Minimalist Apple-style web panel for Honk eBPF proxy
  URL:=https://github.com/kenzok8/HonkLoom
  DEPENDS:=@(x86_64||aarch64||arm)
endef

define Package/honkloom/description
  HonkLoom is a standalone minimalist control panel (:2027) for honk-core.
  Pairs with honk-core from openwrt-honk without bundling duplicate kernels.
endef

define Package/honkloom/install
	$(INSTALL_DIR) $(1)/usr/bin $(1)/etc/init.d $(1)/etc/honkloom $(1)/lib/upgrade/keep.d
	$(INSTALL_BIN) $(GO_PKG_BUILD_BIN_DIR)/honkloom $(1)/usr/bin/honkloom
	$(INSTALL_BIN) ./honkloom.init $(1)/etc/init.d/honkloom
	$(INSTALL_DATA) ./honkloom.keep $(1)/lib/upgrade/keep.d/honkloom
	$(INSTALL_DIR) $(1)/usr/share/luci/menu.d $(1)/usr/share/rpcd/acl.d $(1)/www/luci-static/resources/view/honkloom
	$(INSTALL_DATA) ./luci/menu.json $(1)/usr/share/luci/menu.d/luci-app-honkloom.json
	$(INSTALL_DATA) ./luci/acl.json $(1)/usr/share/rpcd/acl.d/luci-app-honkloom.json
	$(INSTALL_DATA) ./luci/view.js $(1)/www/luci-static/resources/view/honkloom/panel.js
endef

define Package/honkloom/postinst
#!/bin/sh
[ -n "$${IPKG_INSTROOT}" ] && exit 0
mkdir -p /etc/honkloom /etc/honk
chmod 0700 /etc/honk
rm -rf /tmp/luci-indexcache* /tmp/luci-modulecache
[ -x /etc/init.d/rpcd ] && /etc/init.d/rpcd reload >/dev/null 2>&1 || true
[ -x /etc/init.d/honkloom ] && /etc/init.d/honkloom enable >/dev/null 2>&1 || true
[ -x /etc/init.d/honkloom ] && /etc/init.d/honkloom restart >/dev/null 2>&1 || true
exit 0
endef

define Package/honkloom/prerm
#!/bin/sh
[ -n "$${IPKG_INSTROOT}" ] && exit 0
[ -x /etc/init.d/honkloom ] && /etc/init.d/honkloom stop >/dev/null 2>&1 || true
[ -x /etc/init.d/honkloom ] && /etc/init.d/honkloom disable >/dev/null 2>&1 || true
exit 0
endef

$(eval $(call BuildPackage,honkloom))
