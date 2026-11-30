package guest

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/Nwflower/reims-go/internal/config"
	"github.com/Nwflower/reims-go/internal/macos/installguide"
	"github.com/Nwflower/reims-go/internal/plugin"
	"github.com/Nwflower/reims-go/internal/plugin/builtin"
)

func testCallbacks(t *testing.T, settings map[string]any) builtin.HostCallbacks {
	t.Helper()
	root := t.TempDir()
	return builtin.HostCallbacks{
		GetConfig: func() config.Config { return config.Config{DataRoot: root} },
		GetSetting: func(pluginID, _ string, key string) (any, bool) {
			if pluginID != ID {
				return nil, false
			}
			v, ok := settings[key]
			return v, ok
		},
	}
}

func TestGuestPluginOwnsStaticDriverAndInstallGuide(t *testing.T) {
	reg := plugin.NewRegistry(nil)
	if err := Register(reg, testCallbacks(t, nil), nil); err != nil {
		t.Fatal(err)
	}
	reg.Reconcile(context.Background())
	if !reg.IsActive(ID) {
		t.Fatal("guest plugin should default to active")
	}
	info, _ := reg.Info(ID)
	if info.System || !info.Enabled {
		t.Fatalf("guest plugin must be optional and enabled: %+v", info)
	}
	if !slices.Contains(reg.DeclaredDriverIDs(ID), IDDriver) {
		t.Fatal("driver is not statically declared")
	}
	if _, ok := reg.GuestDriver(IDDriver); !ok {
		t.Fatal("driver ID changed or was not registered")
	}
	if _, ok := reg.LookupService(ServiceInstallGuide); !ok {
		t.Fatal("install guide service missing")
	}
	if err := reg.SetDesired(context.Background(), ID, false); err != nil {
		t.Fatal(err)
	}
	if reg.IsActive(ID) {
		t.Fatal("optional guest plugin did not disable")
	}
	if _, ok := reg.GuestDriver(IDDriver); ok {
		t.Fatal("driver remained after guest plugin disable")
	}
}

func dispatchStart(t *testing.T, settings map[string]any, facts map[string]any, caps []string) plugin.StartIntent {
	t.Helper()
	reg := plugin.NewRegistry(nil)
	if err := Register(reg, testCallbacks(t, settings), nil); err != nil {
		t.Fatal(err)
	}
	reg.Reconcile(context.Background())
	intents, err := reg.Hooks().DispatchBeforeStart(context.Background(), plugin.BeforeStartPayload{
		VMName: "mac1", VMDir: t.TempDir(), DriverID: IDDriver, RuntimeCaps: caps, HostFacts: facts,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range intents {
		if in.PluginID == ID {
			return in
		}
	}
	t.Fatalf("no guest start intent in %+v", intents)
	return plugin.StartIntent{}
}

func argKeys(in plugin.StartIntent) []string {
	var keys []string
	for _, a := range in.Args {
		keys = append(keys, a.Key)
	}
	return keys
}

var whpxHostFacts = map[string]any{
	"host.needs_cold_reboot": false, "host.whpx_irqchip": true, "host.whpx_nested_virt": false,
}

func TestStartStepsAndWorkaroundSettings(t *testing.T) {
	in := dispatchStart(t, nil, whpxHostFacts, nil)
	if !slices.Equal(argKeys(in), []string{keyKernelIrqchip}) {
		t.Fatalf("args = %v", argKeys(in))
	}
	for _, k := range []string{keyOfflineHelper, keyWin10ColdReboot} {
		if !slices.Contains(in.ClearKeys, k) {
			t.Errorf("missing clear %q", k)
		}
	}
	in = dispatchStart(t, nil, whpxHostFacts, []string{"nested-virt-nonfatal"})
	if len(in.Args) != 0 || !slices.Contains(in.ClearKeys, keyKernelIrqchip) {
		t.Fatalf("capable runtime: %+v", in)
	}
	off := map[string]any{SettingWHPXFallback: false, SettingWin10ColdReboot: false}
	win10 := map[string]any{"host.needs_cold_reboot": true}
	in = dispatchStart(t, nil, win10, nil)
	if !slices.Contains(argKeys(in), keyWin10ColdReboot) || len(in.PostStart) != 1 {
		t.Fatalf("Win10: %+v", in)
	}
	in = dispatchStart(t, off, win10, nil)
	if len(in.Args) != 0 || len(in.PostStart) != 0 {
		t.Fatalf("disabled workarounds: %+v", in)
	}
}

func TestMigrateFilesPreservesChoicesBeforeRegistration(t *testing.T) {
	root := t.TempDir()
	store := plugin.NewStateStore(plugin.NewPluginsLayout(root).Root)
	if err := store.Save(&plugin.StateFile{Plugins: map[string]*plugin.PluginRecord{
		builtin.IDCore:                 {ID: builtin.IDCore, Enabled: true, AppSettings: map[string]any{SettingWin10ColdReboot: false}},
		"builtin.compat.whpx-fallback": {ID: "builtin.compat.whpx-fallback", Enabled: false},
		LegacyInstallGuideID:           {ID: LegacyInstallGuideID, Enabled: false},
		builtin.IDClipboard:            {ID: builtin.IDClipboard, Enabled: false},
	}}); err != nil {
		t.Fatal(err)
	}
	if SettingOnInState(plugin.ReadState(root), SettingWHPXFallback) {
		t.Fatal("old off switch not honoured")
	}
	if err := MigrateFiles(root); err != nil {
		t.Fatal(err)
	}
	statePath := store.Path()
	first, _ := os.ReadFile(statePath)
	if err := MigrateFiles(root); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(statePath)
	if string(first) != string(second) {
		t.Fatal("second migration rewrote state")
	}
	st := plugin.ReadState(root)
	rec := st.Plugins[ID]
	if rec == nil || !rec.Enabled {
		t.Fatalf("guest record = %+v", rec)
	}
	if SettingOn(rec.AppSettings, SettingWHPXFallback) || SettingOn(rec.AppSettings, SettingWin10ColdReboot) || SettingOn(rec.AppSettings, SettingInstallGuide) {
		t.Fatalf("choices lost: %+v", rec.AppSettings)
	}
	if hasKey(st.Plugins[builtin.IDCore].AppSettings, SettingWHPXFallback) {
		t.Fatal("old core setting left behind")
	}
	if st.Plugins[builtin.IDClipboard] == nil || st.Plugins[builtin.IDClipboard].Enabled {
		t.Fatal("unrelated plugin changed")
	}
	for _, id := range retiredIDs {
		if _, ok := st.Plugins[id]; ok {
			t.Errorf("retired %s remains", id)
		}
	}
	mgr, err := plugin.NewManager(plugin.ManagerOptions{DataRoot: root, HostVersion: "0.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()
	if err := Register(mgr.Registry(), testCallbacks(t, rec.AppSettings), mgr.DesiredFor); err != nil {
		t.Fatal(err)
	}
	mgr.Registry().Reconcile(context.Background())
	if _, ok := mgr.Registry().LookupService(ServiceInstallGuide); ok {
		t.Fatal("disabled install guide was activated")
	}
}

func TestNewExplicitSettingsWinOverLegacy(t *testing.T) {
	st := &plugin.StateFile{Plugins: map[string]*plugin.PluginRecord{
		ID:                             {ID: ID, Enabled: true, AppSettings: map[string]any{SettingWHPXFallback: true, SettingInstallGuide: true}},
		builtin.IDCore:                 {ID: builtin.IDCore, AppSettings: map[string]any{SettingWHPXFallback: false}},
		"builtin.compat.whpx-fallback": {ID: "builtin.compat.whpx-fallback", Enabled: false},
		LegacyInstallGuideID:           {ID: LegacyInstallGuideID, Enabled: false},
	}}
	if !MigrateState(st) {
		t.Fatal("expected migration")
	}
	if !SettingOn(st.Plugins[ID].AppSettings, SettingWHPXFallback) || !SettingOn(st.Plugins[ID].AppSettings, SettingInstallGuide) {
		t.Fatalf("legacy values overwrote explicit ones: %+v", st.Plugins[ID].AppSettings)
	}
}

func TestMigrateLedgerMovesOnlyMacOSCoreKeys(t *testing.T) {
	ledger := &plugin.ArgLedger{Version: 1, Owners: map[string][]plugin.ArgFragment{
		builtin.IDCore:                {{PluginID: builtin.IDCore, Key: keyKernelIrqchip}, {PluginID: builtin.IDCore, Key: "host-other"}},
		"builtin.prep.offline-helper": {{PluginID: "builtin.prep.offline-helper", Key: keyOfflineHelper}},
	}}
	if !MigrateLedger(ledger) {
		t.Fatal("expected ledger migration")
	}
	if len(ledger.Owners[ID]) != 2 || len(ledger.Owners[builtin.IDCore]) != 1 {
		t.Fatalf("owners = %+v", ledger.Owners)
	}
	if MigrateLedger(ledger) {
		t.Fatal("second ledger migration changed data")
	}
}

func TestInstallGuideSettingAndPluginLifecycle(t *testing.T) {
	reg := plugin.NewRegistry(nil)
	cb := testCallbacks(t, nil)
	if err := Register(reg, cb, nil); err != nil {
		t.Fatal(err)
	}
	reg.Reconcile(context.Background())
	raw, ok := reg.LookupService(ServiceInstallGuide)
	if !ok {
		t.Fatal("guide service missing")
	}
	mgr := raw.(*installguide.Manager)
	if err := reg.SetDesired(context.Background(), ID, false); err != nil {
		t.Fatal(err)
	}
	if mgr.Start(context.Background(), installguide.Guide{Name: "mac", PID: 1}) {
		t.Fatal("closed guide accepted work")
	}
	offReg := plugin.NewRegistry(nil)
	if err := Register(offReg, testCallbacks(t, map[string]any{SettingInstallGuide: false}), nil); err != nil {
		t.Fatal(err)
	}
	offReg.Reconcile(context.Background())
	if _, ok := offReg.LookupService(ServiceInstallGuide); ok {
		t.Fatal("setting off still provided guide")
	}
}
