package i18n

import (
	"fmt"
	"os"
	"strings"
)

type Locale string

const (
	ZhCN Locale = "zh-CN"
	EnUS Locale = "en-US"
)

// Normalize maps user or OS locale strings to supported locales.
func Normalize(raw string) Locale {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.HasPrefix(s, "zh"):
		return ZhCN
	case strings.HasPrefix(s, "en"):
		return EnUS
	default:
		return ZhCN
	}
}

// Detect returns the preferred locale from REIMS_GO_LANG / LANG / LC_ALL,
// defaulting to zh-CN.
func Detect() Locale {
	for _, k := range []string{"REIMS_GO_LANG", "LC_ALL", "LANG"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return Normalize(v)
		}
	}
	return ZhCN
}

var catalog = map[Locale]map[string]string{
	ZhCN: {
		"doctor.title":               "Reims-Go 宿主机环境体检",
		"doctor.os":                  "操作系统",
		"doctor.cpu":                 "处理器与核心拓扑",
		"doctor.pcores":              "P-Core 性能核",
		"doctor.ecores":              "E-Core 能效核",
		"doctor.ram":                 "宿主机内存",
		"doctor.disk":                "数据盘剩余空间",
		"doctor.whpx":                "Windows 虚拟机监控程序平台 (WHPX)",
		"doctor.whpx.ok":             "可用（WinHvPlatform.dll 已就绪，hypervisor 运行中）",
		"doctor.whpx.no_hv":          "已加载 WinHvPlatform.dll，但未检测到虚拟化（请在 BIOS 开启 VT-x/AMD-V）",
		"doctor.whpx.missing":        "未启用（请点击一键启用 HypervisorPlatform 并重启 Windows）",
		"doctor.whpx.unsupported":    "非 Windows 宿主（当前处于跨平台开发模式）",
		"doctor.gpu":                 "Vulkan 显卡列表",
		"doctor.gpu.none":            "未检测到已注册的 Vulkan ICD 显卡驱动",
		"doctor.gpu.recommended":     "推荐独显",
		"doctor.runtime":             "便携运行时",
		"doctor.runtime.none":        "尚未安装（运行 reims-go runtime install <压缩包> 导入）",
		"doctor.runtime.active":      "当前激活：%s（%s）",
		"runtime.installed":          "便携运行时已安装：%s -> %s",
		"runtime.activated":          "已切换激活运行时：%s",
		"runtime.empty":              "尚未安装任何便携运行时。",
		"vm.empty":                   "当前没有已创建的虚拟机。",
		"vm.typed":                   "已敲入 %d 个键。",
		"vm.install_guide.title":     "macOS 装机步骤（简体中文恢复界面）：",
		"vm.install_guide.step1":     "1. 打开「磁盘工具」，选中「QEMU HARDDISK Media」并点「抹掉」（格式选 APFS）。",
		"vm.install_guide.step2":     "2. 回到「恢复」窗口，选「重新安装 macOS」，装到刚抹掉的磁盘上（中途会自动重启几次）。",
		"vm.install_guide.step3":     "3. 看到「设置助理」后，运行 `reims-go vm eject %s`（或在界面点「完成安装」）移除安装盘，下次启动生效。",
		"err.runtime_not_installed":  "未找到已激活的便携运行时，请先执行 `reims-go runtime install <归档路径>`",
		"err.commit_memory":          "内存不够启动：这台虚拟机要 %.0f GB，Windows 现在只能再分配 %.1f GB。关掉一些程序再试，或在设置里把内存改为 %.0f GB",
		"installer.paused":           "已暂停。再次运行 `reims-go installer download %s` 会从中断处继续。",
		"installer.done":             "离线安装包已就绪：macOS %s -> %s",
		"installer.cached.empty":     "还没有下载任何安装包。",
		"installer.cached.total":     "共 %s，位于 %s",
		"installer.partial":          "（未下载完）",
		"runtime.remote.empty":       "当前通道还没有发布运行时（候选版需要加 --candidate）。",
		"runtime.remote.downloading": "下载运行时 %s（%s，%s）",
		"runtime.remote.paused":      "已暂停。再次运行同一命令会从中断处继续。",
	},
	EnUS: {
		"doctor.title":               "Reims-Go Host Environment Check",
		"doctor.os":                  "Operating System",
		"doctor.cpu":                 "CPU & Core Topology",
		"doctor.pcores":              "P-Cores (Performance)",
		"doctor.ecores":              "E-Cores (Efficiency)",
		"doctor.ram":                 "Host Memory",
		"doctor.disk":                "Data Drive Free Space",
		"doctor.whpx":                "Windows Hypervisor Platform (WHPX)",
		"doctor.whpx.ok":             "Ready (WinHvPlatform.dll active, hypervisor running)",
		"doctor.whpx.no_hv":          "WinHvPlatform.dll present, but no hypervisor detected (enable VT-x/AMD-V in BIOS)",
		"doctor.whpx.missing":        "Not enabled (enable Windows Hypervisor Platform and restart Windows)",
		"doctor.whpx.unsupported":    "Non-Windows host (cross-platform dev mode)",
		"doctor.gpu":                 "Vulkan GPUs",
		"doctor.gpu.none":            "No registered Vulkan ICD driver found",
		"doctor.gpu.recommended":     "Recommended discrete GPU",
		"doctor.runtime":             "Portable Runtime",
		"doctor.runtime.none":        "Not installed (run `reims-go runtime install <archive>`)",
		"doctor.runtime.active":      "Active: %s (%s)",
		"runtime.installed":          "Portable runtime installed: %s -> %s",
		"runtime.activated":          "Active runtime switched to: %s",
		"runtime.empty":              "No portable runtimes installed.",
		"vm.empty":                   "No virtual machines found.",
		"vm.typed":                   "Typed %d keys.",
		"vm.install_guide.title":     "macOS Setup Steps (Recovery UI):",
		"vm.install_guide.step1":     "1. Open 'Disk Utility', select 'QEMU HARDDISK Media', and Erase as APFS.",
		"vm.install_guide.step2":     "2. Back in the Recovery window, choose 'Reinstall macOS' and install onto the disk you erased (it restarts a few times).",
		"vm.install_guide.step3":     "3. When Setup Assistant appears, run `reims-go vm eject %s` (or click 'Finish install') to remove the installer at next start.",
		"err.runtime_not_installed":  "no active portable runtime found; run `reims-go runtime install <archive>` first",
		"err.commit_memory":          "Not enough memory to start: this VM needs %.0f GB and Windows can commit only %.1f GB more. Close some programs, or set its memory to %.0f GB",
		"installer.paused":           "Paused. Run `reims-go installer download %s` again to continue where it stopped.",
		"installer.done":             "Offline installer ready: macOS %s -> %s",
		"installer.cached.empty":     "No installers downloaded yet.",
		"installer.cached.total":     "%s in %s",
		"installer.partial":          "(partly downloaded)",
		"runtime.remote.empty":       "No runtime is published on this channel yet (add --candidate for candidates).",
		"runtime.remote.downloading": "Downloading runtime %s (%s, %s)",
		"runtime.remote.paused":      "Paused. Run the same command again to continue where it stopped.",
	},
}

// T looks up a localized template and formats optional args.
func T(loc Locale, key string, args ...any) string {
	table, ok := catalog[loc]
	if !ok {
		table = catalog[EnUS]
	}
	tmpl, ok := table[key]
	if !ok {
		if fallback, ok2 := catalog[EnUS][key]; ok2 {
			tmpl = fallback
		} else {
			return key
		}
	}
	if len(args) == 0 {
		return tmpl
	}
	return fmt.Sprintf(tmpl, args...)
}
