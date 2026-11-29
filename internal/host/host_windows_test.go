//go:build windows

package host

import (
	"os"
	"testing"
)

func TestWindowsProcessAffinityAndTopology(t *testing.T) {
	pid := uint32(os.Getpid())
	procMask, sysMask, err := GetProcessAffinityMask(pid)
	if err != nil {
		t.Fatalf("GetProcessAffinityMask(self=%d): %v", pid, err)
	}
	if procMask == 0 || sysMask == 0 {
		t.Fatalf("unexpected zero masks: proc=0x%X sys=0x%X", procMask, sysMask)
	}
	if procMask&sysMask != procMask {
		t.Fatalf("procMask 0x%X is not subset of sysMask 0x%X", procMask, sysMask)
	}

	rep := Inspect(t.TempDir())
	if len(rep.CPUTopology) == 0 {
		t.Fatalf("expected non-empty CPUTopology on Windows")
	}
	for i, c := range rep.CPUTopology {
		if i > 0 && c.Index <= rep.CPUTopology[i-1].Index {
			t.Fatalf("CPUTopology not strictly sorted at %d: %+v", i, rep.CPUTopology)
		}
		if c.Tier == "" {
			t.Fatalf("empty tier for CPU %d", c.Index)
		}
	}
}

func TestProbeDisplaysNoCallbackLeak(t *testing.T) {
	// Go's Windows syscall callback table holds at most 2000 permanent entries.
	// Exceeding 2000 iterations verifies probeDisplays reuses a single callback slot.
	for i := 0; i < 2100; i++ {
		_ = probeDisplays()
	}
}
