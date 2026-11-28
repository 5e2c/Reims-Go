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
