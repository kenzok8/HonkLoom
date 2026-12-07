package daemon

import "testing"

func TestParseApkPolicyAndOpkgVersion(t *testing.T) {
	apkOut := `honkloom policy:
  0.1.5-r1:
    lib/apk/db/installed
  0.2.0-r1:
    https://down.dllkids.xyz/openwrt-feed/25.12/x86_64/packages.adb
`
	inst, cand := parseApkPolicy(apkOut)
	if inst != "0.1.5-r1" || cand != "0.2.0-r1" {
		t.Fatalf("unexpected apk policy parse: inst=%q cand=%q", inst, cand)
	}
	if comparePkgVersions(inst, cand) >= 0 {
		t.Fatalf("expected %s < %s", inst, cand)
	}

	opkgOut := "dae - 2026.11.28-r1 - A lightweight transparent proxy\ndae - 2026.12.06-r1 - newer\n"
	got := parseOpkgVersionLine(opkgOut, "dae")
	if got != "2026.12.06-r1" {
		t.Fatalf("expected 2026.12.06-r1, got %q", got)
	}
}

func TestSelectReleaseAssetByPlatform(t *testing.T) {
	sums := `aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  honkloom_0.2.0_openwrt-25.12_x86_64.apk
bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb  honkloom_0.2.0_openwrt-24.10_x86_64.ipk
cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc  honkloom_0.2.0_amd64.deb
dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd  honkloom_0.2.0_linux_arm64.tar.gz
`
	f1, _, m1 := selectReleaseAsset(sums, "openwrt-apk", "amd64")
	if f1 != "honkloom_0.2.0_openwrt-25.12_x86_64.apk" || m1 != "apk" {
		t.Fatalf("unexpected openwrt-apk asset: %s (%s)", f1, m1)
	}
	f2, _, m2 := selectReleaseAsset(sums, "openwrt-opkg", "amd64")
	if f2 != "honkloom_0.2.0_openwrt-24.10_x86_64.ipk" || m2 != "ipk" {
		t.Fatalf("unexpected openwrt-opkg asset: %s (%s)", f2, m2)
	}
	f3, _, m3 := selectReleaseAsset(sums, "debian", "amd64")
	if f3 != "honkloom_0.2.0_amd64.deb" || m3 != "deb" {
		t.Fatalf("unexpected debian asset: %s (%s)", f3, m3)
	}
	f4, _, m4 := selectReleaseAsset(sums, "linux", "arm64")
	if f4 != "honkloom_0.2.0_linux_arm64.tar.gz" || m4 != "tar" {
		t.Fatalf("unexpected generic linux asset: %s (%s)", f4, m4)
	}
}
