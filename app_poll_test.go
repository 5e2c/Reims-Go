package main

import (
	"context"
	"testing"
	"time"

	"github.com/Nwflower/reims-go/internal/driver/reims"
)

func TestPolledVMsReusesFreshPoll(t *testing.T) {
	pid := 42
	a := &App{pollWake: make(chan struct{}, 1)}
	a.lastVMs = []reims.VMListItem{{Name: "m0", Dir: `D:\vms\m0`, PID: &pid, State: "running"}}
	a.lastVMsAt = time.Now()

	vm, ok := a.polledVM("m0")
	if !ok || vm.State != "running" || vm.Dir != `D:\vms\m0` || *vm.PID != 42 {
		t.Fatalf("polledVM = %+v, %v", vm, ok)
	}
	if _, ok := a.polledVM("missing"); ok {
		t.Fatal("unknown VM should not be found")
	}

	vms, _ := a.polledVMs(context.Background())
	vms[0].State = "stopped"
	if a.lastVMs[0].State != "running" {
		t.Fatal("polledVMs must return a copy, not the cached slice")
	}
}

func TestWakePollMarksStaleAndWakesOnce(t *testing.T) {
	a := &App{pollWake: make(chan struct{}, 1)}
	a.lastVMsAt = time.Now()
	a.wakePoll()
	a.wakePoll() // a second wake while one is pending must not block
	if !a.lastVMsAt.IsZero() {
		t.Fatal("wakePoll should mark the polled list stale")
	}
	select {
	case <-a.pollWake:
	default:
		t.Fatal("wakePoll should signal pollVMs")
	}
	select {
	case <-a.pollWake:
		t.Fatal("pending wakes should coalesce into one")
	default:
	}
}
