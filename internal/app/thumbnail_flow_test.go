package app

import "testing"

func TestReleaseVMThumbnailRemovesLock(t *testing.T) {
	const name = "thumbnail-release-test"
	t.Cleanup(func() { releaseVMThumbnail(name) })
	first := vmThumbLock(name)
	if got := vmThumbLock(name); got != first {
		t.Fatal("same VM should share a thumbnail lock")
	}
	releaseVMThumbnail(name)
	thumbLocks.mu.Lock()
	remaining := len(thumbLocks.locks)
	thumbLocks.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("thumbnail locks remain after release: %d", remaining)
	}
	if got := vmThumbLock(name); got == first {
		t.Fatal("released lock was reused")
	}
}
