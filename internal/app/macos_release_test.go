package app

import "testing"

func TestVMMacOSRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if got := readVMMacOS(dir); got != "" {
		t.Fatalf("empty dir: got %q", got)
	}
	if err := writeVMMacOS(dir, ""); err != nil {
		t.Fatal(err)
	}
	if got := readVMMacOS(dir); got != "" {
		t.Fatalf("empty release wrote %q", got)
	}
	if err := writeVMMacOS(dir, " 26.7.3\r\n"); err != nil {
		t.Fatal(err)
	}
	if got := readVMMacOS(dir); got != "26.7.3" {
		t.Fatalf("got %q, want 26.7.3", got)
	}
	if err := writeVMMacOS("", "tahoe"); err != nil {
		t.Fatalf("no dir should be a no-op, got %v", err)
	}
}
