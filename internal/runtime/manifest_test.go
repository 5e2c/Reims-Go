package runtime

import (
	"os"
	"path/filepath"
	"testing"
)

func TestManifestAcceptsWholeNumberFloats(t *testing.T) {
	p := filepath.Join(t.TempDir(), "manifest.json")
	os.WriteFile(p, []byte("\ufeff"+`{"schema_version":2,"commit":"3731afd","raw_bytes":962466926.0,"patches":[{"name":"a.patch","target":"vendor/qemu","sha256":"ab"}],"channel":"candidate"}`), 0o644)
	m, err := readManifest(p)
	if err != nil {
		t.Fatal(err)
	}
	if m.RawBytes != 962466926 || m.Channel != "candidate" || len(m.Patches) != 1 {
		t.Fatalf("manifest = %+v", m)
	}
}
