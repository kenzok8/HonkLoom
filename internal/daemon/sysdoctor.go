package daemon

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

type DoctorCheck struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Value  string `json:"value"`
	Status string `json:"status"` // ok, warn, err
	Hint   string `json:"hint,omitempty"`
	FixCmd string `json:"fixCmd,omitempty"`
}

type DoctorReport struct {
	OS         string        `json:"os"`
	Arch       string        `json:"arch"`
	Kernel     string        `json:"kernel"`
	Lane       string        `json:"lane"` // stable, linux66, unsupported, mock
	Interfaces []string      `json:"interfaces"`
	Checks     []DoctorCheck `json:"checks"`
}

func RunDoctor(mock bool, coreBin string) DoctorReport {
	if mock || runtime.GOOS != "linux" {
		return DoctorReport{
			OS:         runtime.GOOS + " (预览模式)",
			Arch:       runtime.GOARCH,
			Kernel:     "6.12.103-mock",
			Lane:       "mock",
			Interfaces: []string{"br-lan", "eth0", "enp1s0"},
			Checks: []DoctorCheck{
				{ID: "kernel", Title: "内核与通道", Value: "6.12.103 (6.12 官方正式通道)", Status: "ok"},
				{ID: "btf", Title: "BTF 内核类型信息", Value: "内核内置 (/sys/kernel/btf/vmlinux)", Status: "ok"},
				{ID: "bpffs", Title: "BPF 文件系统 (bpffs)", Value: "已挂载 (/sys/fs/bpf)", Status: "ok"},
				{ID: "nfqueue", Title: "NFQUEUE 支持", Value: "可用", Status: "ok"},
				{ID: "forward", Title: "IPv4 路由转发", Value: "已启用", Status: "ok"},
				{ID: "conflicts", Title: "同机代理冲突", Value: "无冲突进程", Status: "ok"},
			},
		}
	}

	kernel := readTrim("/proc/sys/kernel/osrelease")
	if kernel == "" {
		out, _ := exec.Command("uname", "-r").Output()
		kernel = strings.TrimSpace(string(out))
	}
	maj, min, pat := parseKernelVer(kernel)
	lane := "unsupported"
	kCheck := DoctorCheck{ID: "kernel", Title: "内核与通道", Value: kernel}
	if maj > 6 || (maj == 6 && min >= 12) {
		lane = "stable"
		kCheck.Status = "ok"
		kCheck.Value = fmt.Sprintf("%s (6.12+ 官方通道)", kernel)
	} else if maj == 6 && (min > 6 || (min == 6 && pat >= 40)) {
		lane = "linux66"
		kCheck.Status = "warn"
		kCheck.Value = fmt.Sprintf("%s (6.6 实验兼容通道)", kernel)
		kCheck.Hint = "官方 honk 要求 Linux 6.12+；6.6.40~6.11 仅限实验兼容核，建议升级到 Debian 13 / Ubuntu 24.04 HWE / OpenWrt 25.12。"
		kCheck.FixCmd = "apt update && apt install -t bookworm-backports linux-image-amd64"
	} else {
		kCheck.Status = "err"
		kCheck.Value = fmt.Sprintf("%s (不支持)", kernel)
		kCheck.Hint = "内核低于 6.6.40，无法加载 honk eBPF 程序。请先升级到 Linux 6.12+。"
		kCheck.FixCmd = "apt update && apt install -t bookworm-backports linux-image-amd64"
	}

	btf := DoctorCheck{ID: "btf", Title: "BTF 内核类型信息"}
	if fileReadable("/sys/kernel/btf/vmlinux") {
		btf.Status = "ok"
		btf.Value = "内核内置 BTF"
	} else if fileReadable("/usr/lib/debug/boot/vmlinux-"+kernel) || fileReadable("/usr/lib/debug/boot/vmlinux") {
		btf.Status = "ok"
		btf.Value = "外部 vmlinux-btf"
	} else {
		btf.Status = "err"
		btf.Value = "缺失"
		btf.Hint = "缺少 BTF 文件，honk 无法解析内核结构。"
		btf.FixCmd = "ls -lh /sys/kernel/btf/vmlinux"
	}

	bpffs := DoctorCheck{ID: "bpffs", Title: "BPF 文件系统"}
	if strings.Contains(readTrim("/proc/mounts"), " /sys/fs/bpf ") {
		bpffs.Status = "ok"
		bpffs.Value = "已挂载"
	} else {
		bpffs.Status = "err"
		bpffs.Value = "未挂载"
		bpffs.Hint = "需要挂载 bpffs 供 eBPF map 持久化。"
		bpffs.FixCmd = "mount -t bpf bpffs /sys/fs/bpf"
	}

	nfq := DoctorCheck{ID: "nfqueue", Title: "NFQUEUE 支持"}
	if dirExists("/sys/module/nft_queue") || dirExists("/sys/module/nfnetlink_queue") {
		nfq.Status = "ok"
		nfq.Value = "可用"
	} else {
		nfq.Status = "warn"
		nfq.Value = "未加载"
		nfq.Hint = "未检测到 nft_queue / nfnetlink_queue 模块，可在全局设置中关闭 nfqueue_enable 或安装 kmod-nft-queue。"
		nfq.FixCmd = "modprobe nfnetlink_queue"
	}

	fwd := DoctorCheck{ID: "forward", Title: "IPv4 路由转发"}
	if readTrim("/proc/sys/net/ipv4/ip_forward") == "1" {
		fwd.Status = "ok"
		fwd.Value = "已启用"
	} else {
		fwd.Status = "warn"
		fwd.Value = "未启用"
		fwd.Hint = "作为局域网网关/旁路由透明代理时需开启 IPv4 转发。"
		fwd.FixCmd = "sysctl -w net.ipv4.ip_forward=1"
	}

	conf := DoctorCheck{ID: "conflicts", Title: "同机代理冲突", Status: "ok", Value: "无"}
	var running []string
	for _, proc := range []string{"dae", "daed", "mihomo", "sing-box", "clash"} {
		if err := exec.Command("pidof", proc).Run(); err == nil {
			running = append(running, proc)
		}
	}
	if len(running) > 0 {
		conf.Status = "warn"
		conf.Value = strings.Join(running, ", ")
		conf.Hint = "同机存在其他透明代理核心，同时运行会造成 eBPF / 路由冲突，请先停止。"
	}

	coreCheck := DoctorCheck{ID: "core", Title: "honk-core 核心"}
	if _, err := exec.LookPath(coreBin); err == nil {
		out, _ := exec.Command(coreBin, "--version").CombinedOutput()
		coreCheck.Status = "ok"
		coreCheck.Value = strings.TrimSpace(string(out))
		if coreCheck.Value == "" {
			coreCheck.Value = coreBin
		}
	} else {
		coreCheck.Status = "err"
		coreCheck.Value = "未安装"
		coreCheck.Hint = "请安装 honk-core 二进制至 /usr/bin/honk-core。"
	}

	return DoctorReport{
		OS:         detectOSPretty(),
		Arch:       runtime.GOARCH,
		Kernel:     kernel,
		Lane:       lane,
		Interfaces: listLANInterfaces(),
		Checks:     []DoctorCheck{kCheck, coreCheck, btf, bpffs, nfq, fwd, conf},
	}
}

func listLANInterfaces() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return []string{"br-lan", "eth0"}
	}
	var out []string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if strings.HasPrefix(iface.Name, "dae") || strings.HasPrefix(iface.Name, "docker") || strings.HasPrefix(iface.Name, "veth") {
			continue
		}
		out = append(out, iface.Name)
	}
	if len(out) == 0 {
		return []string{"br-lan", "eth0"}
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
