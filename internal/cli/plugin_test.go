package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCLIPluginListEnableDisableAndDoctor(t *testing.T) {
	dataRoot := t.TempDir()
	// `plugin list` should succeed and include builtins.
	if code := Main([]string{"--data-root", dataRoot, "plugin", "list", "--json"}); code != 0 {
		t.Fatalf("plugin list exited %d", code)
	}
	// Disable and re-enable builtin clipboard plugin via CLI.
	if code := Main([]string{"--data-root", dataRoot, "plugin", "disable", "builtin.bridge.clipboard"}); code != 0 {
		t.Fatalf("plugin disable clipboard exited %d", code)
	}
	if code := Main([]string{"--data-root", dataRoot, "plugin", "enable", "builtin.bridge.clipboard"}); code != 0 {
		t.Fatalf("plugin enable clipboard exited %d", code)
	}
	// Builtin cannot be removed.
	if code := Main([]string{"--data-root", dataRoot, "plugin", "remove", "builtin.bridge.clipboard"}); code == 0 {
		t.Fatal("expected removing builtin plugin to fail")
	}
	// Safe mode window flag round-trips cleanly.
	w, ok := ParseWindowArgs([]string{"--safe-mode"})
	if !ok || !w.SafeMode {
		t.Fatalf("ParseWindowArgs(--safe-mode) = %+v, %v", w, ok)
	}
	// Dev link + doctor on a local directory.
	devDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(devDir, "plugin.json"), []byte(`{
		"schema": 1,
		"id": "dev.sample.theme",
		"version": "0.1.0",
		"name": {"en-US": "Dev Theme"},
		"engines": {"pluginApi": "^1.0.0"}
	}`), 0o644)
	if code := Main([]string{"--data-root", dataRoot, "plugin", "link", devDir}); code != 0 {
		t.Fatalf("plugin link exited %d", code)
	}
	if code := Main([]string{"--data-root", dataRoot, "plugin", "doctor", devDir}); code != 0 {
		t.Fatalf("plugin doctor dir exited %d", code)
	}
}
