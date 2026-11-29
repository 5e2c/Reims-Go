package app

import (
	"context"
	"testing"

	"github.com/Nwflower/reims-go/internal/config"
	"github.com/Nwflower/reims-go/internal/driver/reims"
	"github.com/Nwflower/reims-go/internal/i18n"
	"github.com/Nwflower/reims-go/internal/installguide"
	"github.com/Nwflower/reims-go/internal/vmstart"
)

func TestInstallGuideFollowsBootMedia(t *testing.T) {
	d := reims.VMDetail{Directory: t.TempDir()}
	for _, test := range []struct {
		marker, path string
		want         installguide.Kind
		show         bool
	}{
		{"", "", installguide.BuiltIn, false}, {"want", "", installguide.BuiltIn, false},
		{"on", "", installguide.BuiltIn, true}, {"restore", "", installguide.BuiltIn, false},
		{"", "BaseSystem.img", installguide.Online, true}, {"", "offline-installer-tahoe.img", installguide.Offline, true},
	} {
		vmstart.WriteRecoveryMarker(d.Directory, test.marker)
		d.HasInstaller, d.InstallerPath = test.path != "", test.path
		if kind, show := installGuideKind(d); kind != test.want || show != test.show {
			t.Errorf("%+v: got (%d,%t)", test, kind, show)
		}
	}
}

func TestActiveGuideTrackingAndUnfold(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	unfold := make(chan struct{}, 1)
	a := &App{
		cfg:          &config.Config{Locale: i18n.ZhCN},
		themeMode:    installguide.ThemeDark,
		activeGuides: map[string]*activeGuide{"mac": {pid: 101, unfold: unfold, cancel: cancel}},
	}
	if loc, th := a.guidePreferences(); loc != i18n.ZhCN || th != installguide.ThemeDark {
		t.Fatalf("guidePreferences = (%q, %q)", loc, th)
	}
	a.unfoldInstallGuide("mac", 999) // wrong PID should not signal
	select {
	case <-unfold:
		t.Fatal("signaled unfold for mismatched PID")
	default:
	}
	a.unfoldInstallGuide("mac", 101)
	select {
	case <-unfold:
	default:
		t.Fatal("unfold was not signaled for matching PID")
	}
	if a.cancelStoppedGuides(map[int]bool{101: true}) {
		t.Fatal("running guide was canceled")
	}
	if !a.cancelStoppedGuides(map[int]bool{}) {
		t.Fatal("stopped guide was not canceled")
	}
	if ctx.Err() == nil || len(a.activeGuides) != 0 {
		t.Fatal("stopped guide was not cleaned up")
	}
}
