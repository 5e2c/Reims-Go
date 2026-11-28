package reims

import (
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestParseResizeTarget(t *testing.T) {
	const gib = uint64(1) << 30
	cur := 128 * gib

	got, arg, err := ParseResizeTarget(cur, "256G")
	if err != nil || got != 256*gib || arg != "256G" {
		t.Fatalf("ParseResizeTarget(256G) = (%d, %q, %v)", got, arg, err)
	}
	got, arg, err = ParseResizeTarget(cur, "+64g")
	if err != nil || got != 192*gib || arg != "+64G" {
		t.Fatalf("ParseResizeTarget(+64g) = (%d, %q, %v)", got, arg, err)
	}
	for _, bad := range []string{"128G", "64G", "-32G", "0G", "+0G", "abc", "99999G"} {
		if _, _, err := ParseResizeTarget(cur, bad); err == nil {
			t.Fatalf("ParseResizeTarget(%q) expected error", bad)
		}
	}
}

func TestHasQCOW2BackingFile(t *testing.T) {
	dir := t.TempDir()
	standalone := filepath.Join(dir, "standalone.qcow2")
	overlay := filepath.Join(dir, "overlay.qcow2")

	var h [16]byte
	copy(h[:4], "QFI\xfb")
	binary.BigEndian.PutUint32(h[4:8], 3)
	if err := os.WriteFile(standalone, h[:], 0o644); err != nil {
		t.Fatal(err)
	}
	if has, err := HasQCOW2BackingFile(standalone); err != nil || has {
		t.Fatalf("standalone HasQCOW2BackingFile = (%v, %v), want (false, nil)", has, err)
	}

	binary.BigEndian.PutUint64(h[8:16], 104)
	if err := os.WriteFile(overlay, h[:], 0o644); err != nil {
		t.Fatal(err)
	}
	if has, err := HasQCOW2BackingFile(overlay); err != nil || !has {
		t.Fatalf("overlay HasQCOW2BackingFile = (%v, %v), want (true, nil)", has, err)
	}
}

func TestParseShowAudioBackend(t *testing.T) {
	cases := []struct {
		line        string
		wantAudio   bool
		wantBackend string
	}{
		{"  audio           on", true, "auto"},
		{"  audio           off", false, "auto"},
		{"  audio           dsound", true, "dsound"},
		{"  audio           none", true, "none"},
		{"  audio           wav", true, "wav"},
	}
	for _, tc := range cases {
		d := ParseShow("vm", "vm\n"+tc.line+"\n")
		if d.Audio != tc.wantAudio || d.AudioBackend != tc.wantBackend {
			t.Fatalf("ParseShow(%q) = (Audio=%v, Backend=%q), want (%v, %q)",
				tc.line, d.Audio, d.AudioBackend, tc.wantAudio, tc.wantBackend)
		}
	}
}

func TestResizeAndCompactRealQemuImg(t *testing.T) {
	qemuImg := os.Getenv("REIMS_GO_TEST_QEMU_IMG")
	if qemuImg == "" {
		t.Skip("set REIMS_GO_TEST_QEMU_IMG to test ResizeDisk and CompactDisk with real qemu-img")
	}
	dir := t.TempDir()
	disk := filepath.Join(dir, "test.qcow2")
	if out, err := exec.Command(qemuImg, "create", "-f", "qcow2", disk, "64M").CombinedOutput(); err != nil {
		t.Fatalf("create qcow2: %v (%s)", err, string(out))
	}
	res, err := ResizeDisk(context.Background(), qemuImg, nil, disk, "+64M", nil, nil)
	if err != nil {
		t.Fatalf("ResizeDisk(+64M): %v", err)
	}
	if res.NewVirtualBytes != 128<<20 {
		t.Fatalf("NewVirtualBytes = %d, want %d", res.NewVirtualBytes, 128<<20)
	}
	cmp, err := CompactDisk(context.Background(), qemuImg, nil, disk, nil, nil)
	if err != nil {
		t.Fatalf("CompactDisk: %v", err)
	}
	if cmp.AfterBytes == 0 {
		t.Fatalf("CompactDisk AfterBytes = 0")
	}
}
