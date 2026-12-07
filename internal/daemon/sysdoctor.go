package daemon

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"honkloom/internal/model"
)

type NetInterfaceInfo struct {
	Name string `json:"name"`
	IPv4 string `json:"ipv4,omitempty"`
	Up   bool   `json:"up"`
	Kind string `json:"kind"` // bridge, ethernet, wireless, ppp, other
}

type DoctorCheck struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Value  string `json:"value"`
	Status string `json:"status"` // ok, warn, err
	Hint   string `json:"hint,omitempty"`
	FixCmd string `json:"fixCmd,omitempty"`
}

type DoctorReport struct {
	OS            string             `json:"os"`
	Arch          string             `json:"arch"`
	Kernel        string             `json:"kernel"`
	Lane          string             `json:"lane"` // stable, linux66, unsupported, mock
	Interfaces    []string           `json:"interfaces"`
	NetInterfaces []NetInterfaceInfo `json:"netInterfaces"`
	Checks        []DoctorCheck      `json:"checks"`
}

func RunDoctor(mock bool, coreBin string) DoctorReport {
	return RunDoctorForEngine(mock, model.EngineHonk, coreBin)
}

func RunDoctorForEngine(mock bool, engine, coreBin string) DoctorReport {
	isDAE := strings.EqualFold(strings.TrimSpace(engine), model.EngineDAE)
	if mock || runtime.GOOS != "linux" {
		mockIfaces := []NetInterfaceInfo{
			{Name: "br-lan", IPv4: "192.168.3.252", Up: true, Kind: "bridge"},
			{Name: "eth0", IPv4: "192.168.3.240", Up: true, Kind: "ethernet"},
			{Name: "enp1s0", IPv4: "", Up: false, Kind: "ethernet"},
		}
		checks := []DoctorCheck{
			{ID: "kernel", Title: "内核与通道", Value: "6.12.103 (6.12 正式版)", Status: "ok"},
			{ID: "btf", Title: "BTF", Value: "内核 BTF", Status: "ok"},
			{ID: "bpffs", Title: "bpffs", Value: "已挂载", Status: "ok"},
			{ID: "nfqueue", Title: "NFQUEUE", Value: "可用", Status: "ok"},
			{ID: "forward", Title: "IPv4 转发", Value: "已启用", Status: "ok"},
			{ID: "conflicts", Title: "冲突代理", Value: "无", Status: "ok"},
		}
		if isDAE {
			checks[0].Value = "6.12.103 (dae 支持)"
			checks[3].Value = "无需（dae 不依赖）"
		}
		return DoctorReport{
			OS:            runtime.GOOS + " (预览模式)",
			Arch:          runtime.GOARCH,
			Kernel:        "6.12.103-mock",
			Lane:          "mock",
			Interfaces:    []string{"br-lan", "eth0", "enp1s0"},
			NetInterfaces: mockIfaces,
			Checks:        checks,
		}
	}

	kernel := readTrim("/proc/sys/kernel/osrelease")
	if kernel == "" {
		out, _ := exec.Command("uname", "-r").Output()
		kernel = strings.TrimSpace(string(out))
	}
	maj, min, pat := parseKernelVer(kernel)
	isOpenWrt := fileReadable("/etc/openwrt_release")
	lane := "unsupported"
	kCheck := DoctorCheck{ID: "kernel", Title: "内核与通道", Value: kernel}
	if isDAE {
		if maj > 5 || (maj == 5 && min >= 17) {
			lane = "dae"
			kCheck.Status = "ok"
			kCheck.Value = fmt.Sprintf("%s (dae 支持)", kernel)
		} else {
			kCheck.Status = "err"
			kCheck.Value = fmt.Sprintf("%s (不支持)", kernel)
			kCheck.Hint = "dae 要求 Linux 5.17+ 内核，当前内核过低。"
		}
	} else if maj > 6 || (maj == 6 && min >= 12) {
		lane = "stable"
		kCheck.Status = "ok"
		kCheck.Value = fmt.Sprintf("%s (6.12 正式版)", kernel)
	} else if maj == 6 && (min > 6 || (min == 6 && pat >= 40)) {
		lane = "linux66"
		kCheck.Status = "warn"
		kCheck.Value = fmt.Sprintf("%s (6.6 兼容版)", kernel)
		if isOpenWrt {
			kCheck.Hint = "当前为 6.6 兼容通道，请搭配 openwrt-honk 6.6 兼容核心，或升级至 OpenWrt 25.12。"
		} else {
			kCheck.Hint = "官方 honk 要求 Linux 6.12+；6.6.40~6.11 仅限兼容通道。"
			kCheck.FixCmd = "apt update && apt install -t bookworm-backports linux-image-amd64"
		}
	} else {
		kCheck.Status = "err"
		kCheck.Value = fmt.Sprintf("%s (不支持)", kernel)
		if isOpenWrt {
			kCheck.Hint = "内核低于 6.6.40，请升级固件至 OpenWrt 24.10+ 或 25.12。"
		} else {
			kCheck.Hint = "内核低于 6.6.40，请先升级到 Linux 6.12+。"
			kCheck.FixCmd = "apt update && apt install -t bookworm-backports linux-image-amd64"
		}
	}

	btf := DoctorCheck{ID: "btf", Title: "BTF"}
	if fileReadable("/sys/kernel/btf/vmlinux") {
		btf.Status = "ok"
		btf.Value = "内核 BTF"
	} else if fileReadable("/usr/lib/debug/boot/vmlinux-"+kernel) || fileReadable("/usr/lib/debug/boot/vmlinux") {
		btf.Status = "ok"
		btf.Value = "外部 BTF"
	} else {
		btf.Status = "err"
		btf.Value = "缺失"
		if isDAE {
			btf.Hint = "缺少 BTF 文件，dae 无法加载 CO-RE eBPF。"
		} else {
			btf.Hint = "缺少 BTF 文件，honk 无法解析内核结构。"
		}
		btf.FixCmd = "ls -lh /sys/kernel/btf/vmlinux"
	}

	bpffs := DoctorCheck{ID: "bpffs", Title: "bpffs"}
	if strings.Contains(readTrim("/proc/mounts"), " /sys/fs/bpf ") {
		bpffs.Status = "ok"
		bpffs.Value = "已挂载"
	} else {
		bpffs.Status = "err"
		bpffs.Value = "未挂载"
		bpffs.Hint = "需要挂载 bpffs 供 eBPF map 持久化。"
		bpffs.FixCmd = "mount -t bpf bpffs /sys/fs/bpf"
	}

	nfq := DoctorCheck{ID: "nfqueue", Title: "NFQUEUE"}
	if isDAE {
		nfq.Status = "ok"
		nfq.Value = "无需（dae 不依赖）"
	} else if dirExists("/sys/module/nft_queue") || dirExists("/sys/module/nfnetlink_queue") {
		nfq.Status = "ok"
		nfq.Value = "可用"
	} else {
		nfq.Status = "warn"
		nfq.Value = "未加载"
		nfq.Hint = "未检测到 nft_queue，可在高级选项关闭 nfqueue_enable。"
		nfq.FixCmd = "modprobe nfnetlink_queue"
	}

	fwd := DoctorCheck{ID: "forward", Title: "IPv4 转发"}
	if readTrim("/proc/sys/net/ipv4/ip_forward") == "1" {
		fwd.Status = "ok"
		fwd.Value = "已启用"
	} else {
		fwd.Status = "warn"
		fwd.Value = "未启用"
		fwd.Hint = "旁路由透明代理需开启 IPv4 转发。"
		fwd.FixCmd = "sysctl -w net.ipv4.ip_forward=1"
	}

	conf := DoctorCheck{ID: "conflicts", Title: "冲突代理", Status: "ok", Value: "无"}
	conflictProcs := []string{"dae", "daed", "mihomo", "sing-box", "clash"}
	if isDAE {
		conflictProcs = []string{"honk-core", "daed", "mihomo", "sing-box", "clash"}
	}
	var running []string
	for _, proc := range conflictProcs {
		if err := exec.Command("pidof", proc).Run(); err == nil {
			running = append(running, proc)
		}
	}
	if len(running) > 0 {
		conf.Status = "warn"
		conf.Value = strings.Join(running, ", ")
		conf.Hint = "同机存在其他透明代理核心，同时运行会造成 eBPF / 路由冲突，请先停止。"
	}

	coreTitle := "honk-core 核心"
	coreHint := "请安装 honk-core 二进制至 /usr/bin/honk-core。"
	if isDAE {
		coreTitle = "dae 核心"
		coreHint = "请安装 dae 二进制至 /usr/bin/dae（来自 openwrt-daede）。"
	}
	coreCheck := DoctorCheck{ID: "core", Title: coreTitle}
	if _, err := exec.LookPath(coreBin); err == nil {
		out, _ := exec.Command(coreBin, "--version").CombinedOutput()
		coreCheck.Status = "ok"
		coreCheck.Value = firstLine(string(out))
		if coreCheck.Value == "" {
			coreCheck.Value = coreBin
		}
	} else {
		coreCheck.Status = "err"
		coreCheck.Value = "未安装"
		coreCheck.Hint = coreHint
	}

	netIfaces := ListNetInterfaces()
	ifaceNames := make([]string, 0, len(netIfaces))
	for _, ni := range netIfaces {
		ifaceNames = append(ifaceNames, ni.Name)
	}
	return DoctorReport{
		OS:            detectOSPretty(),
		Arch:          runtime.GOARCH,
		Kernel:        kernel,
		Lane:          lane,
		Interfaces:    ifaceNames,
		NetInterfaces: netIfaces,
		Checks:        []DoctorCheck{kCheck, coreCheck, btf, bpffs, nfq, fwd, conf},
	}
}

func isNoiseInterface(name string) bool {
	low := strings.ToLower(name)
	for _, pfx := range []string{
		"lo", "dae", "honk", "docker", "veth", "virbr", "tailscale",
		"utun", "tun", "tap", "wg", "zt", "cni", "flannel", "cali", "kube", "podman",
		"dummy", "ifb", "sit", "gre", "ip6tnl", "ip6gre", "teql", "erspan", "miireg",
	} {
		if strings.HasPrefix(low, pfx) {
			return true
		}
	}
	// Docker user-defined bridge: br-<12 hex chars>
	if strings.HasPrefix(low, "br-") && len(low) == 15 {
		hexOnly := true
		for _, c := range low[3:] {
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
				hexOnly = false
				break
			}
		}
		if hexOnly {
			return true
		}
	}
	return false
}

func classifyInterfaceKind(name string) string {
	low := strings.ToLower(name)
	switch {
	case strings.HasPrefix(low, "br-") || strings.HasPrefix(low, "bridge"):
		return "bridge"
	case strings.HasPrefix(low, "wl") || strings.HasPrefix(low, "phy") || strings.HasPrefix(low, "ra"):
		return "wireless"
	case strings.HasPrefix(low, "ppp"):
		return "ppp"
	case strings.HasPrefix(low, "eth") || strings.HasPrefix(low, "en"):
		return "ethernet"
	default:
		return "other"
	}
}

func ListNetInterfaces() []NetInterfaceInfo {
	ifaces, err := net.Interfaces()
	if err != nil {
		return []NetInterfaceInfo{{Name: "br-lan", Up: true, Kind: "bridge"}, {Name: "eth0", Up: true, Kind: "ethernet"}}
	}
	var out []NetInterfaceInfo
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 || isNoiseInterface(iface.Name) {
			continue
		}
		var ipv4 string
		if addrs, err := iface.Addrs(); err == nil {
			for _, a := range addrs {
				if ipn, ok := a.(*net.IPNet); ok && ipn.IP != nil {
					if v4 := ipn.IP.To4(); v4 != nil && !v4.IsLoopback() {
						ipv4 = v4.String()
						break
					}
				}
			}
		}
		out = append(out, NetInterfaceInfo{
			Name: iface.Name,
			IPv4: ipv4,
			Up:   iface.Flags&net.FlagUp != 0,
			Kind: classifyInterfaceKind(iface.Name),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name == "br-lan" && out[j].Name != "br-lan" {
			return true
		}
		if out[j].Name == "br-lan" && out[i].Name != "br-lan" {
			return false
		}
		score := func(x NetInterfaceInfo) int {
			s := 0
			if x.Up {
				s += 2
			}
			if x.IPv4 != "" {
				s += 4
			}
			return s
		}
		si, sj := score(out[i]), score(out[j])
		if si != sj {
			return si > sj
		}
		return out[i].Name < out[j].Name
	})
	if len(out) == 0 {
		return []NetInterfaceInfo{{Name: "br-lan", Up: true, Kind: "bridge"}, {Name: "eth0", Up: true, Kind: "ethernet"}}
	}
	return out
}

func parseKernelVer(k string) (int, int, int) {
	base := strings.SplitN(k, "-", 2)[0]
	parts := strings.Split(base, ".")
	var maj, min, pat int
	if len(parts) > 0 {
		maj, _ = strconv.Atoi(parts[0])
	}
	if len(parts) > 1 {
		min, _ = strconv.Atoi(parts[1])
	}
	if len(parts) > 2 {
		pat, _ = strconv.Atoi(parts[2])
	}
	return maj, min, pat
}

func detectOSPretty() string {
	for _, line := range strings.Split(readTrim("/etc/os-release"), "\n") {
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			return strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), `"`)
		}
	}
	return runtime.GOOS
}

func readTrim(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func fileReadable(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
