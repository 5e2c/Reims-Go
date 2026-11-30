package guest

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/Nwflower/reims-go/internal/driver"
	"github.com/Nwflower/reims-go/internal/i18n"
	"github.com/Nwflower/reims-go/internal/macos/installer"
	"github.com/Nwflower/reims-go/internal/macos/macosdriver"
	"github.com/Nwflower/reims-go/internal/macos/opencore"
	"github.com/Nwflower/reims-go/internal/macos/reims"
	"github.com/Nwflower/reims-go/internal/plugin"
	"github.com/Nwflower/reims-go/internal/plugin/builtin"
	"github.com/Nwflower/reims-go/internal/qmp"
	rt "github.com/Nwflower/reims-go/internal/runtime"
	"github.com/Nwflower/reims-go/internal/vmstart"
)

func guestLocale(cb builtin.HostCallbacks) i18n.Locale {
	if cb.GetConfig != nil {
		cfg := cb.GetConfig()
		return i18n.EffectiveLocale(cfg.Locale)
	}
	return i18n.Detect()
}

// ID is the builtin plugin that owns macOS VM support. It is optional:
// disabling it leaves the host usable and existing VMs report their driver
// as unavailable until it is enabled again.
const ID = "builtin.guest.macos"

// IDDriver is persisted in VM ownership markers and must not be renamed.
const IDDriver = driver.BuiltinReimsMacOSDriverID

const (
	SettingWHPXFallback    = "whpx_fallback"
	SettingWin10ColdReboot = "win10_cold_reboot"
	SettingInstallGuide    = "install_guide"
)

// SettingOn reads a boolean setting, defaulting to true when absent.
func SettingOn(vals map[string]any, key string) bool {
	if v, ok := vals[key].(bool); ok {
		return v
	}
	return true
}

// SettingOnInState reads a setting without starting a Manager. Explicit
// values on the new plugin win over the former core and retired records.
func SettingOnInState(st *plugin.StateFile, key string) bool {
	if st == nil {
		return true
	}
	for _, id := range []string{ID, builtin.IDCore} {
		if rec := st.Plugins[id]; rec != nil {
			if _, ok := rec.AppSettings[key]; ok {
				return SettingOn(rec.AppSettings, key)
			}
		}
	}
	for id, k := range retiredSettings {
		if rec := st.Plugins[id]; k == key && rec != nil && !rec.Enabled {
			return false
		}
	}
	if key == SettingInstallGuide {
		if rec := st.Plugins[LegacyInstallGuideID]; rec != nil {
			return rec.Enabled
		}
	}
	return true
}

func settingOn(cb builtin.HostCallbacks, key string) bool {
	if cb.GetSetting == nil {
		return true
	}
	v, ok := cb.GetSetting(ID, "", key)
	return !ok || SettingOn(map[string]any{key: v}, key)
}

// Definition describes the optional built-in macOS guest plugin.
func Definition(ver string, cb builtin.HostCallbacks, desired bool) plugin.PluginDef {
	return plugin.PluginDef{
		Manifest: plugin.Manifest{
			Schema:  1,
			ID:      ID,
			Version: ver,
			Name:    plugin.LocalizedText{ZhCN: "macOS 虚拟机支持", EnUS: "macOS VM Support"},
			Description: plugin.LocalizedText{
				ZhCN: "macOS 客体驱动、启动准备、安装引导与宿主兼容补偿",
				EnUS: "macOS guest driver, start preparation, install guide and host workarounds",
			},
			Publisher:      "Reims-Go",
			License:        "Apache-2.0",
			Permissions:    []string{"driver:vm", "vm:control", "vm:intent", "qmp:write"},
			DefaultEnabled: true,
			Contributes: plugin.Contributes{GuestDrivers: []plugin.GuestDriverContribution{{
				ID:              IDDriver,
				Name:            plugin.LocalizedText{ZhCN: "macOS (Reims vGPU)", EnUS: "macOS (Reims vGPU)"},
				RuntimeKind:     rt.DefaultKind,
				RuntimeAPIRange: "^1.0.0",
				Capabilities:    macosdriver.ReimsMacOSCapabilities,
				VMRoots:         []string{"data/reims-ctl/vms"},
			}}},
			Settings: &plugin.SettingsSchema{
				Title: plugin.LocalizedText{ZhCN: "macOS 虚拟机", EnUS: "macOS VMs"},
				Scope: "app",
				Order: []string{SettingInstallGuide, SettingWHPXFallback, SettingWin10ColdReboot},
				Properties: map[string]plugin.SettingProperty{
					SettingInstallGuide: {
						Type:  "boolean",
						Title: plugin.LocalizedText{ZhCN: "虚拟机窗口安装引导", EnUS: "VM window install guide"},
						Description: plugin.LocalizedText{
							ZhCN: "在虚拟机窗口旁显示 macOS 安装与恢复分步引导",
							EnUS: "Shows step-by-step macOS installation and recovery guidance next to the VM window",
						},
						Default: true,
						Effect:  "immediate",
						Scope:   "app",
					},
					SettingWHPXFallback: {
						Type:  "boolean",
						Title: plugin.LocalizedText{ZhCN: "WHPX 兼容降级", EnUS: "WHPX compatibility fallback"},
						Description: plugin.LocalizedText{
							ZhCN: "宿主不支持嵌套虚拟化属性时自动加 kernel-irqchip=off，避免首次启动崩溃。只在排查问题时关闭",
							EnUS: "Adds kernel-irqchip=off when the host rejects the nested-virtualization property, avoiding a first-boot crash. Turn off only to troubleshoot",
						},
						Default: true,
						Effect:  "next_start",
						Scope:   "app",
					},
					SettingWin10ColdReboot: {
						Type:  "boolean",
						Title: plugin.LocalizedText{ZhCN: "Windows 10 冷重启补偿", EnUS: "Windows 10 cold-reboot workaround"},
						Description: plugin.LocalizedText{
							ZhCN: "Windows 10 上 macOS 重启后自动重新启动虚拟机。只在排查问题时关闭",
							EnUS: "On Windows 10, starts the VM again after macOS reboots. Turn off only to troubleshoot",
						},
						Default: true,
						Effect:  "next_start",
						Scope:   "app",
					},
				},
			},
		},
		Source:  plugin.SourceBuiltin,
		Trust:   plugin.TrustOfficial,
		Desired: desired,
		Activate: func(ctx context.Context, sc *plugin.Scope) error {
			drv := macosdriver.NewReimsMacOSDriver(cb.GetConfig)
			sc.Registry().RegisterGuestDriver(sc, IDDriver, drv)

			hooks := sc.Registry().Hooks()
			hooks.Subscribe(sc, plugin.HookRegistration{
				Event:   plugin.EventHostPreflight,
				Builtin: true,
				Handler: func(_ context.Context, raw any) (any, error) {
					p, ok := raw.(plugin.PreflightPayload)
					if !ok || !settingOn(cb, SettingWHPXFallback) {
						return nil, nil
					}
					caps, _ := p.HostFacts["runtime.capabilities"].([]string)
					if whpxFallbackNeeded(p.HostFacts) && !hasCap(caps, "nested-virt-nonfatal") {
						return plugin.PreflightResult{
							Advices: []string{i18n.T(guestLocale(cb), "core.preflight.whpx_irqchip_advice")},
						}, nil
					}
					return nil, nil
				},
			})
			// One handler runs every start step in a fixed order. Guest language
			// must follow the recovery step, which may rebuild OpenCore.
			hooks.Subscribe(sc, plugin.HookRegistration{
				Event:   plugin.EventVMBeforeStart,
				Builtin: true,
				Handler: func(ctx context.Context, raw any) (any, error) {
					p, ok := raw.(plugin.BeforeStartPayload)
					if !ok || p.DriverID != IDDriver {
						return nil, nil
					}
					in := plugin.StartIntent{PluginID: ID}
					stepOfflineHelper(cb, p, &in)
					stepRecoveryBoot(ctx, cb, p, &in)
					stepGuestLang(ctx, cb, p, &in)
					stepWHPXFallback(cb, p, &in)
					stepWin10ColdReboot(cb, p, &in)
					return in, nil
				},
			})
			hooks.Subscribe(sc, plugin.HookRegistration{
				Event:   plugin.EventVMAfterStart,
				Builtin: true,
				Handler: func(_ context.Context, raw any) (any, error) {
					// QMPAddr is only set when stepWin10ColdReboot asked for the watcher.
					ev, ok := raw.(plugin.VMEventPayload)
					if ok && ev.QMPAddr != "" && cb.StartColdReboot != nil {
						cb.StartColdReboot(ev.VMName, ev.QMPAddr)
					}
					return nil, nil
				},
			})
			hooks.Subscribe(sc, plugin.HookRegistration{
				Event:   plugin.EventVMAfterStop,
				Builtin: true,
				Handler: func(_ context.Context, raw any) (any, error) {
					ev, ok := raw.(plugin.VMEventPayload)
					if ok && cb.CancelColdReboot != nil {
						cb.CancelColdReboot(ev.VMName)
					}
					return nil, nil
				},
			})
			if settingOn(cb, SettingInstallGuide) {
				activateInstallGuide(ctx, sc, cb)
			}
			return nil
		},
	}
}

// Arg-ledger keys owned by the macOS guest plugin.
const (
	keyOfflineHelper   = "reimshelp"
	keyKernelIrqchip   = "kernel-irqchip"
	keyWin10ColdReboot = "win10-cold-reboot"
)

// stepOfflineHelper attaches the REIMSHELP helper disk while an offline
// installer is attached and clears it otherwise.
func stepOfflineHelper(cb builtin.HostCallbacks, p plugin.BeforeStartPayload, in *plugin.StartIntent) {
	if !p.HasInstaller || !reims.IsOfflineInstallerPath(p.InstallerPath) || cb.GetConfig == nil {
		in.ClearKeys = append(in.ClearKeys, keyOfflineHelper)
		return
	}
	cfg := cb.GetConfig()
	helperPath, err := installer.EnsureOfflineHelperImage(cfg.XDGCacheDir(), p.InstallerPath)
	if err != nil {
		in.Warnings = append(in.Warnings, i18n.M(guestLocale(cb), "core.start.warn.offline_helper_skipped", map[string]any{"err": err.Error()}))
		return
	}
	in.Args = append(in.Args, plugin.ArgFragment{
		PluginID: ID,
		Key:      keyOfflineHelper,
		Tokens:   plugin.SplitShellTokens(reims.MergeOfflineHelperArgs("", helperPath)),
		Builtin:  true,
		Priority: 85,
	})
}

// stepRecoveryBoot applies a recovery-mode switch recorded while the VM was
// running; updating OpenCore needs a stopped VM.
func stepRecoveryBoot(ctx context.Context, cb builtin.HostCallbacks, p plugin.BeforeStartPayload, in *plugin.StartIntent) {
	if p.VMDir == "" || cb.GetConfig == nil {
		return
	}
	marker := vmstart.ReadRecoveryMarker(p.VMDir)
	if marker != "want" && marker != "restore" {
		return
	}
	cfg := cb.GetConfig()
	active, err := rt.ResolveActive(&cfg)
	if err != nil || active == nil {
		return
	}
	show := marker == "want"
	next := ""
	if show {
		next = "on"
	}
	w := vmstart.LineWriter(func(line string) {
		if cb.Log != nil {
			cb.Log(p.VMName, line)
		}
	})
	if err := reims.NewClient(&cfg, *active).UpdateOpenCore(ctx, p.VMName, show, w, w); err != nil {
		in.Warnings = append(in.Warnings, i18n.M(guestLocale(cb), "core.start.warn.opencore_picker_failed", map[string]any{"err": err.Error()}))
		return
	}
	vmstart.WriteRecoveryMarker(p.VMDir, next)
}

// stepGuestLang writes the saved macOS language into OpenCore NVRAM. It runs
// after stepRecoveryBoot because rebuilding OpenCore drops it.
func stepGuestLang(ctx context.Context, cb builtin.HostCallbacks, p plugin.BeforeStartPayload, in *plugin.StartIntent) {
	if p.VMDir == "" || cb.GetConfig == nil {
		return
	}
	saved := opencore.ReadSavedGuestLang(p.VMDir)
	if saved == "" {
		return
	}
	ocPath := opencore.ResolveOpenCorePath(p.VMDir)
	if ocPath == "" {
		return
	}
	cfg := cb.GetConfig()
	active, err := rt.ResolveActive(&cfg)
	if err != nil || active == nil {
		return
	}
	env := rt.BuildChildEnv(&cfg, *active)
	if _, err := opencore.PatchImagePrevLang(ctx, ocPath, saved, active.QemuImgPath(), env); err != nil {
		in.Warnings = append(in.Warnings, i18n.M(guestLocale(cb), "core.start.warn.opencore_lang_failed", map[string]any{"err": err.Error()}))
	}
}

// whpxFallbackNeeded reports whether the host rejects the nested-virt property
// while kernel-irqchip=off is available and the cold-reboot path isn't used.
func whpxFallbackNeeded(facts map[string]any) bool {
	needsCold, _ := facts["host.needs_cold_reboot"].(bool)
	irqAvail, _ := facts["host.whpx_irqchip"].(bool)
	nestedOK, _ := facts["host.whpx_nested_virt"].(bool)
	return !needsCold && irqAvail && !nestedOK
}

func hasCap(caps []string, want string) bool {
	for _, c := range caps {
		if strings.EqualFold(c, want) {
			return true
		}
	}
	return false
}

// stepWHPXFallback adds kernel-irqchip=off on hosts that reject the
// nested-virtualization property when the runtime can't tolerate that.
func stepWHPXFallback(cb builtin.HostCallbacks, p plugin.BeforeStartPayload, in *plugin.StartIntent) {
	if !settingOn(cb, SettingWHPXFallback) || !whpxFallbackNeeded(p.HostFacts) || hasCap(p.RuntimeCaps, "nested-virt-nonfatal") {
		in.ClearKeys = append(in.ClearKeys, keyKernelIrqchip)
		return
	}
	if reims.HasKernelIrqchipArg(p.ExtraArgs) {
		return // already there: ours from an earlier start, or written by the user
	}
	in.Args = append(in.Args, plugin.ArgFragment{
		PluginID: ID,
		Key:      keyKernelIrqchip,
		Tokens:   []string{"-machine", "kernel-irqchip=off"},
		Builtin:  true,
		Priority: 90,
	})
	in.Warnings = append(in.Warnings, i18n.T(guestLocale(cb), "core.start.warn.whpx_irqchip_applied"))
}

// stepWin10ColdReboot adds -no-reboot with a private QMP socket on Windows 10
// hosts without WHvResetPartition and asks for the reboot watcher.
func stepWin10ColdReboot(cb builtin.HostCallbacks, p plugin.BeforeStartPayload, in *plugin.StartIntent) {
	needs, _ := p.HostFacts["host.needs_cold_reboot"].(bool)
	if !needs || !settingOn(cb, SettingWin10ColdReboot) {
		in.ClearKeys = append(in.ClearKeys, keyWin10ColdReboot)
		return
	}
	tmpDir := ""
	if cb.GetConfig != nil {
		cfg := cb.GetConfig()
		tmpDir = cfg.TempDir()
	}
	sockPath := qmp.RebootSocketPath(p.VMDir, tmpDir, p.VMName)
	_ = os.MkdirAll(filepath.Dir(sockPath), 0o755)
	_ = os.Remove(sockPath)
	in.Args = append(in.Args, plugin.ArgFragment{
		PluginID: ID,
		Key:      keyWin10ColdReboot,
		Tokens:   plugin.SplitShellTokens(qmp.MergeWin10RebootUnixArgs("", sockPath)),
		Builtin:  true,
		Priority: 95,
	})
	in.PostStart = append(in.PostStart, plugin.PostStartAction{
		PluginID: ID,
		Kind:     "qmp.watch_cold_reboot",
		Params:   map[string]any{"qmp_addr": "unix:" + sockPath},
	})
}
