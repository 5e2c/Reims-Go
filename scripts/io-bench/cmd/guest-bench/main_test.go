package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExecuteAllWorkloadsSmallScale(t *testing.T) {
	root := t.TempDir()
	// Create a synthetic large file so rand-read-large works deterministically on any host.
	largePath := filepath.Join(root, "large.bin")
	if err := os.WriteFile(largePath, make([]byte, 64*1024), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := execute(config{
		workload:  "all",
		phase:     "all",
		dir:       filepath.Join(root, "work"),
		files:     25,
		fileSize:  4096,
		largeOps:  40,
		largeFile: largePath,
		seed:      42,
	})
	if err != nil {
		t.Fatalf("execute all: %v", err)
	}
	if len(out.Results) != 6 {
		t.Fatalf("len(Results) = %d, want 6", len(out.Results))
	}
	for _, r := range out.Results {
		if r.Ops <= 0 {
			t.Errorf("%s: ops = %d, want > 0", r.Workload, r.Ops)
		}
		if r.P50US < 0 || r.P99US < r.P50US {
			t.Errorf("%s: invalid percentiles p50=%.3f p99=%.3f", r.Workload, r.P50US, r.P99US)
		}
	}
}

func TestPrepareRunCleanupPhases(t *testing.T) {
	workDir := filepath.Join(t.TempDir(), "work")
	base := config{
		workload: "read-rand,stat-tree",
		dir:      workDir,
		files:    16,
		fileSize: 4096,
		largeOps: 10,
		seed:     7,
	}

	prep := base
	prep.phase = "prepare"
	if _, err := execute(prep); err != nil {
		t.Fatalf("prepare: %v", err)
	}

	run := base
	run.phase = "run"
	res, err := execute(run)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(res.Results) != 2 {
		t.Fatalf("len(Results) = %d, want 2", len(res.Results))
	}
	if res.Results[0].Ops != 16 || res.Results[0].Bytes != 16*4096 {
		t.Fatalf("read-rand unexpected result: %+v", res.Results[0])
	}
	if got := res.Results[1].Meta["files_seen"]; got != 16 {
		t.Fatalf("stat-tree files_seen = %v, want 16", got)
	}

	clean := base
	clean.phase = "cleanup"
	if _, err := execute(clean); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if _, err := os.Stat(filepath.Join(workDir, "small-read-set")); !os.IsNotExist(err) {
		t.Fatalf("small-read-set still exists after cleanup: %v", err)
	}
}

func TestRandReadLargeScanRoots(t *testing.T) {
	poolDir := t.TempDir()
	for i := 0; i < 4; i++ {
		p := filepath.Join(poolDir, "f"+string(rune('a'+i))+".bin")
		if err := os.WriteFile(p, make([]byte, 16*1024), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := execute(config{
		workload:  "rand-read-large",
		phase:     "run",
		dir:       t.TempDir(),
		files:     10,
		fileSize:  4096,
		largeOps:  32,
		scanRoots: poolDir,
		seed:      123,
	})
	if err != nil {
		t.Fatalf("rand-read-large scan-roots: %v", err)
	}
	if len(out.Results) != 1 || out.Results[0].Ops != 32 || out.Results[0].Bytes != 32*4096 {
		t.Fatalf("unexpected result: %+v", out.Results)
	}
}
