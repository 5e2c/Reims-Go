package i18n

import (
	"regexp"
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

var fmtVerbRe = regexp.MustCompile(`%(?:\.\d+)?[sdfqv%]`)

func extractFormatVerbs(s string) []string {
	raw := fmtVerbRe.FindAllString(s, -1)
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if v != "%%" {
			out = append(out, v)
		}
	}
	return out
}

func TestCatalogKeyAndFormatParity(t *testing.T) {
	zh := catalog[ZhCN]
	en := catalog[EnUS]
	for k, zhVal := range zh {
		enVal, ok := en[k]
		if !ok {
			t.Errorf("key %q exists in zh-CN but missing in en-US", k)
			continue
		}
		zhVerbs := strings.Join(extractFormatVerbs(zhVal), ",")
		enVerbs := strings.Join(extractFormatVerbs(enVal), ",")
		if zhVerbs != enVerbs {
			t.Errorf("format verbs mismatch for %q: zh=%q en=%q", k, zhVerbs, enVerbs)
		}
	}
	for k := range en {
		if _, ok := zh[k]; !ok {
			t.Errorf("key %q exists in en-US but missing in zh-CN", k)
		}
	}
}

func TestDetectPrecedenceAndOSLocale(t *testing.T) {
	old := osLocaleFn
	t.Cleanup(func() { osLocaleFn = old })

	t.Setenv("REIMS_GO_LANG", "")
	t.Setenv("LC_ALL", "")
	t.Setenv("LANG", "")

	osLocaleFn = func() string { return "en-US" }
	if got := Detect(); got != EnUS {
		t.Fatalf("OS en-US -> %s, want en-US", got)
	}
	osLocaleFn = func() string { return "ja-JP" }
	if got := Detect(); got != EnUS {
		t.Fatalf("OS ja-JP -> %s, want en-US", got)
	}
	osLocaleFn = func() string { return "zh-TW" }
	if got := Detect(); got != ZhCN {
		t.Fatalf("OS zh-TW -> %s, want zh-CN", got)
	}
	osLocaleFn = func() string { return "" }
	if got := Detect(); got != ZhCN {
		t.Fatalf("OS empty -> %s, want zh-CN", got)
	}

	osLocaleFn = func() string { return "zh-CN" }
	t.Setenv("LANG", "en_US.UTF-8")
	if got := Detect(); got != EnUS {
		t.Fatalf("LANG env override -> %s, want en-US", got)
	}
	t.Setenv("REIMS_GO_LANG", "zh-CN")
	if got := Detect(); got != ZhCN {
		t.Fatalf("REIMS_GO_LANG override -> %s, want zh-CN", got)
	}
}
