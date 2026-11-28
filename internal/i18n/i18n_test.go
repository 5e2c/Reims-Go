package i18n

import (
	"strings"
	"testing"
)

func TestBilingualCatalog(t *testing.T) {
	if got := Normalize("zh_CN.UTF-8"); got != ZhCN {
		t.Fatalf("expected zh-CN, got %s", got)
	}
	if got := Normalize("en_US.UTF-8"); got != EnUS {
		t.Fatalf("expected en-US, got %s", got)
	}
	zhStep := T(ZhCN, "vm.install_guide.step1")
	enStep := T(EnUS, "vm.install_guide.step1")
	if !strings.Contains(zhStep, "磁盘工具") {
		t.Fatalf("zh step should reference Simplified Chinese macOS UI, got %q", zhStep)
	}
	if !strings.Contains(enStep, "Disk Utility") {
		t.Fatalf("en step should reference English macOS UI, got %q", enStep)
	}
}
