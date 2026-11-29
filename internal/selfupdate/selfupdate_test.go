package selfupdate

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSwapAndCleanup(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "reims-go.exe")
	newExe := filepath.Join(t.TempDir(), "reims-go-v9.9.9-windows-amd64.exe")
	write(t, exe, "old build")
	write(t, newExe, "new build")
	write(t, exe+".old", "left over from an earlier update")

	if err := Swap(exe, newExe); err != nil {
		t.Fatal(err)
	}
	if got := read(t, exe); got != "new build" {
		t.Fatalf("exe = %q, want the new build at the original path", got)
	}
	if got := read(t, exe+".old"); got != "old build" {
		t.Fatalf(".old = %q, want the replaced build", got)
	}
	if _, err := os.Stat(exe + ".new"); !os.IsNotExist(err) {
		t.Fatal("staged .new must not remain")
	}

	Cleanup(exe)
	if _, err := os.Stat(exe + ".old"); !os.IsNotExist(err) {
		t.Fatal("Cleanup must remove .old")
	}
	if got := read(t, exe); got != "new build" {
		t.Fatal("Cleanup must not touch the executable")
	}
}

func TestSwapLeavesExeOnFailure(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "reims-go.exe")
	write(t, exe, "old build")
	if err := Swap(exe, filepath.Join(dir, "missing.exe")); err == nil {
		t.Fatal("a missing download must fail")
	}
	if got := read(t, exe); got != "old build" {
		t.Fatalf("exe changed after a failed swap: %q", got)
	}
	for _, p := range []string{exe + ".new", exe + ".old"} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s left behind after a failed swap", filepath.Base(p))
		}
	}
}

func TestWritable(t *testing.T) {
	if err := Writable(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := Writable(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("a missing folder is not writable")
	}
}
