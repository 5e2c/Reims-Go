package app

import (
	"os"
	"testing"

	"github.com/Nwflower/reims-go/internal/driver/reims"
	rt "github.com/Nwflower/reims-go/internal/runtime"
)

func TestEnrichVMListStatesAndPopulateSuspendDetail(t *testing.T) {
	suspendedDir := t.TempDir()
	stoppedDir := t.TempDir()

	if err := os.WriteFile(reims.SuspendStatePath(suspendedDir), []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := reims.WriteSuspendInfo(suspendedDir, reims.BuildSuspendInfo(
		reims.VMDetail{Name: "mac-a", CPUs: 8, Memory: "8G", Graphics: "reims-vgpu"},
		rt.Installed{Commit: "3731afd"},
		10,
	)); err != nil {
		t.Fatal(err)
	}

	vms := []reims.VMListItem{
		{Name: "mac-a", Dir: suspendedDir, State: "stopped"},
		{Name: "mac-b", Dir: stoppedDir, State: "stopped"},
		{Name: "mac-c", Dir: suspendedDir, State: "running"},
	}
	enrichVMListStates(vms)
	if vms[0].State != "suspended" {
		t.Fatalf("mac-a state = %q, want suspended", vms[0].State)
	}
	if vms[1].State != "stopped" {
		t.Fatalf("mac-b state = %q, want stopped", vms[1].State)
	}
	if vms[2].State != "running" {
		t.Fatalf("running VM must stay running, got %q", vms[2].State)
	}

	a := &App{}
	det := reims.VMDetail{Name: "mac-a", Directory: suspendedDir, State: "stopped"}
	a.populateSuspendDetail(&det)
	if det.State != "suspended" || det.SuspendInfo == nil || det.SuspendInfo.VMStateSize != 10 {
		t.Fatalf("populateSuspendDetail failed: %+v", det)
	}
	if !a.isVMSuspended(det) {
		t.Fatal("expected isVMSuspended=true")
	}
}

func TestStripLegacyManagedExtraArgsStripsIncomingDefer(t *testing.T) {
	got := stripLegacyManagedExtraArgs("-machine kernel-irqchip=on -incoming defer")
	if got != "-machine kernel-irqchip=on" {
		t.Fatalf("stripLegacyManagedExtraArgs = %q", got)
	}
}
