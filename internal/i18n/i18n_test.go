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

func TestParseLocaleAndResolve(t *testing.T) {
	cases := []struct {
		in   string
		want Locale
		ok   bool
	}{
		{"zh_CN.UTF-8", ZhCN, true},
		{"zh-Hans", ZhCN, true},
		{"en_US.UTF-8", EnUS, true},
		{"ja_jp", Locale("ja-JP"), true},
		{"zh-tw", Locale("zh-TW"), true},
		{"zh-hant-hk", Locale("zh-Hant-HK"), true},
		{"ko", Locale("ko"), true},
		{"", "", false},
		{"../evil", "", false},
		{"123-45", "", false},
	}
	for _, tc := range cases {
		got, ok := ParseLocale(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ParseLocale(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
	if got := ResolveLocale("ja-JP"); got != Locale("ja-JP") {
		t.Fatalf("ResolveLocale(ja-JP) = %q, want ja-JP", got)
	}
	if got := ResolveLocale("invalid/tag"); got != ZhCN {
		t.Fatalf("ResolveLocale(invalid/tag) = %q, want zh-CN", got)
	}
}

func TestPluginCatalogOverlayAndFallback(t *testing.T) {
	t.Cleanup(func() { SetPluginCatalogs(nil) })

	SetPluginCatalogs(map[Locale]PluginCatalog{
		Locale("ja-JP"): {
			Fallback: EnUS,
			Messages: map[string]string{
				"doctor.os": "オペレーティングシステム",
			},
		},
		Locale("zh-TW"): {
			Fallback: ZhCN,
			Messages: map[string]string{
				"doctor.os": "作業系統",
			},
		},
	})

	if got := T(Locale("ja-JP"), "doctor.os"); got != "オペレーティングシステム" {
		t.Fatalf("ja-JP doctor.os = %q", got)
	}
	// Missing key falls back to en-US for ja-JP.
	if got := T(Locale("ja-JP"), "doctor.ram"); got != "Host Memory" {
		t.Fatalf("ja-JP fallback doctor.ram = %q, want Host Memory", got)
	}
	// Missing key falls back to zh-CN for zh-TW.
	if got := T(Locale("zh-TW"), "doctor.ram"); got != "宿主机内存" {
		t.Fatalf("zh-TW fallback doctor.ram = %q, want 宿主机内存", got)
	}
}
