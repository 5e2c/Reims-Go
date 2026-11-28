package reims

import (
	"reflect"
	"testing"
)

func TestBuildCreateArgs(t *testing.T) {
	logs := true
	args, err := BuildCreateArgs(CreateOpts{
		Name:     "dev-mac",
		Dir:      `D:\VMs\dev-mac`,
		MacOS:    "tahoe",
		CPUs:     8,
		Memory:   "16G",
		DiskSize: "128G",
		GPU:      `C:\nv-vk64.json`,
		Logs:     &logs,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{
		"create", "dev-mac",
		"--dir", `D:\VMs\dev-mac`,
		"--macos", "tahoe",
		"--cpus", "8",
		"--memory", "16G",
		"--disk-size", "128G",
		"--gpu", `C:\nv-vk64.json`,
		"--logs", "true",
	}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args mismatch:\n got: %v\nwant: %v", args, want)
	}
}

func TestParseShowRedactsMACAndDetectsInstaller(t *testing.T) {
	sample := `m0
  state         stopped
  kind          x86-64 macOS guest (q35 and OpenCore, WHPX)
  directory     D:\Data\vms\m0
  cpus          8
  memory        12G
  disk          disk.qcow2 (qcow2, SATA)
  graphics      reims-vgpu, its own GPU device and macOS drivers
  display       one, in a window opening at 1920x1080, whose size the guest follows
  gpu           automatic: the only GPU, or a discrete one before an integrated one
  opencore      D:\Data\vms\m0\opencore.qcow2
  installer     D:\Data\vms\m0\installer.img
  cpu model     Skylake-Client-noTSX-IBRS
  audio         on
  network       user, mac 52:54:00:12:34:56
  logs          on (info)
  stop timeout  90 s`
	d := ParseShow("m0", sample)
	if d.CPUs != 8 || d.Memory != "12G" || d.Resolution != "1920x1080" || !d.HasInstaller {
		t.Fatalf("unexpected parsed detail: %+v", d)
	}
	if d.NetworkSummary == "" || d.NetworkSummary == "user, mac 52:54:00:12:34:56" {
		t.Fatalf("expected MAC to be redacted, got %q", d.NetworkSummary)
	}
}
