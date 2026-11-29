package installguide

import (
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/Nwflower/reims-go/internal/i18n"
)

// Exercise the actual Win32 controls without taking focus or starting a VM.
func TestOwnedGuide(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class, _ := syscall.UTF16PtrFromString("STATIC")
	offscreen := int32(-16000)
	owner, _, err := user32.NewProc("CreateWindowExW").Call(0x80, uintptr(unsafe.Pointer(class)), 0, 0x80000000,
		uintptr(offscreen), uintptr(offscreen), 1280, 720, 0, 0, 0, 0)
	if owner == 0 {
		t.Fatal(err)
	}
	defer destroyWindow.Call(owner)
	g := Guide{Name: "test-vm", PID: uint32(os.Getpid()), Kind: Offline, Locale: i18n.ZhCN, Theme: ThemeLight}
	var w panel
	defer w.close()
	getItem := user32.NewProc("GetDlgItem")
	send := user32.NewProc("SendMessageW")
	peek := user32.NewProc("PeekMessageW")
	for _, step := range []struct {
		from   page
		button uintptr
		want   page
	}{
		{boot, idFold, compact}, {compact, idFold, boot},
		{boot, idRight, terminal}, {terminal, idRight, command}, {command, idRight, typingCommand},
		{command, idExtra, verifyCommand}, {verifyCommand, idRight, waitInstall}, {waitInstall, idRight, confirm},
		{confirm, idLeft, waitInstall}, {confirm, idRight, working}, {failed, idLeft, command},
		{setup, idRight, network}, {network, idRight, account}, {account, idRight, localUser},
		{localUser, idRight, preferences}, {preferences, idRight, desktop}, {desktop, idRight, done},
	} {
		if err := w.sync(owner, g, step.from, "test failure"); err != nil {
			t.Fatal(err)
		}
		if actual, _, _ := user32.NewProc("GetWindow").Call(w.hwnd, 4); actual != owner {
			t.Fatal("guide has wrong owner")
		}
		var guest, overlay rect
		getWindowRect.Call(owner, uintptr(unsafe.Pointer(&guest)))
		getWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&overlay)))
		if overlay.right > guest.right || overlay.left < guest.left || overlay.top < guest.top || overlay.bottom > guest.bottom {
			t.Fatalf("guide outside guest: %+v vs %+v", overlay, guest)
		}
		button, _, _ := getItem.Call(w.hwnd, step.button)
		if button == 0 {
			t.Fatalf("missing button %d on page %s", step.button, step.from)
		}
		send.Call(button, 0x00f5, 0, 0) // BM_CLICK
		var msg message
		ok, _, _ := peek.Call(uintptr(unsafe.Pointer(&msg)), w.hwnd, wmAction, wmAction, 1)
		if ok == 0 || (session{current: step.from, unfolded: boot, returnTo: command}).target(g, msg.wp) != step.want {
			t.Fatalf("click on page %s: %+v", step.from, msg)
		}
		if err := w.sync(0, g, step.from, ""); err != nil {
			t.Fatal(err)
		}
		if visible, _, _ := user32.NewProc("IsWindowVisible").Call(w.hwnd); visible != 0 {
			t.Fatal("guide still visible over another application")
		}
		w.close()
	}

	// Live theme switch & atomic swap rebuild the panel and destroy the old HWND.
	g.Theme = ThemeLight
	if err := w.sync(owner, g, command, ""); err != nil {
		t.Fatal(err)
	}
	firstHWND := w.hwnd
	if getDialogMeta(firstHWND).dark {
		t.Fatal("expected light dialog meta")
	}
	// Verify link control hugs its label symmetrically instead of spanning the whole card.
	if extra, _, _ := getItem.Call(firstHWND, idExtra); extra != 0 {
		var linkRect, cardRect rect
		getClientRect.Call(extra, uintptr(unsafe.Pointer(&linkRect)))
		getClientRect.Call(firstHWND, uintptr(unsafe.Pointer(&cardRect)))
		if linkRect.right >= cardRect.right/2 {
			t.Fatalf("extra link was not shrunk to text width: link=%d card=%d", linkRect.right, cardRect.right)
		}
	}
	g.Theme = ThemeDark
	if err := w.sync(owner, g, command, ""); err != nil {
		t.Fatal(err)
	}
	if w.hwnd == firstHWND || !getDialogMeta(w.hwnd).dark {
		t.Fatal("theme switch did not rebuild dialog in dark mode")
	}
	if ok, _, _ := isWindow.Call(firstHWND); ok != 0 {
		t.Fatal("atomic swap leaked previous dialog HWND")
	}
	// Verify stale atomic swap (page change) destroys old HWND and shows new page.
	secondHWND := w.hwnd
	w.markStale()
	if err := w.sync(owner, g, failed, "stop timed out"); err != nil {
		t.Fatal(err)
	}
	if w.hwnd == secondHWND || getDialogMeta(w.hwnd).stageTone != toneDanger {
		t.Fatalf("failed page swap: hwnd=%#x tone=%d", w.hwnd, getDialogMeta(w.hwnd).stageTone)
	}
	if ok, _, _ := isWindow.Call(secondHWND); ok != 0 {
		t.Fatal("page swap leaked previous dialog HWND")
	}

	// Verify an owned/small QEMU modal dialog (like "Turn off the VM?") hides
	// the guide instead of stealing ownership and getting covered by it.
	modal, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0x80000000,
		uintptr(offscreen), uintptr(offscreen), 360, 160, owner, 0, 0, 0)
	if modal == 0 {
		t.Fatal(err)
	}
	defer destroyWindow.Call(modal)
	if err := w.sync(modal, g, failed, "stop timed out"); err != nil {
		t.Fatal(err)
	}
	if w.owner != owner {
		t.Fatal("guide re-parented onto guest modal dialog")
	}
	if visible, _, _ := user32.NewProc("IsWindowVisible").Call(w.hwnd); visible != 0 {
		t.Fatal("guide remained visible over guest modal dialog")
	}
	if err := w.sync(owner, g, failed, "stop timed out"); err != nil {
		t.Fatal(err)
	}
	if visible, _, _ := user32.NewProc("IsWindowVisible").Call(w.hwnd); visible == 0 {
		t.Fatal("guide did not reappear after guest modal dialog closed")
	}
	w.close()

	if (session{current: working}).target(g, idRight) != working {
		t.Fatal("double click repeated the action")
	}

	// Verify body and control labels fit cleanly across locales, themes, kinds and pages.
	for _, loc := range []i18n.Locale{i18n.ZhCN, i18n.EnUS} {
		g.Locale = loc
		g.Theme = ThemeLight
		g.ReleaseKeys = "Ctrl+Alt+Win"
		for _, kind := range []Kind{Offline, Online, BuiltIn} {
			g.Kind = kind
			for _, p := range []page{boot, terminal, command, verifyCommand, selectDisk, formatDisk, reinstall, waitInstall, recoverMenu, mediaChoice, confirmImage, confirm, confirmRepair, restartPending, setup, network, account, localUser, preferences, desktop, restored, confirmTools, toolsTerminal, toolsVerify, working, typingTools, failed, compact} {
				detail := "offline-installer-tahoe-26.7.3.img"
				if p == failed {
					detail = "stop timed out waiting for guest shutdown"
				}
				if err := w.sync(owner, g, p, detail); err != nil {
					t.Fatal(err)
				}
				c := g.content(p, detail)
				if p == compact {
					if ctrl, _, _ := getItem.Call(w.hwnd, idFold); ctrl != 0 {
						checkSingleLineFits(t, ctrl, c.right, 500, 1, 1, 22)
					}
				} else {
					if body, _, _ := getItem.Call(w.hwnd, idBody); body != 0 {
						checkTextFits(t, body, c.body)
					}
					if title, _, _ := getItem.Call(w.hwnd, idTitle); title != 0 {
						checkSingleLineFits(t, title, c.title, 600, 6, 5, 0)
					}
					if right, _, _ := getItem.Call(w.hwnd, idRight); right != 0 && c.right != "" {
						checkSingleLineFits(t, right, c.right, 600, 1, 1, 12)
					}
					if left, _, _ := getItem.Call(w.hwnd, idLeft); left != 0 && c.left != "" {
						checkSingleLineFits(t, left, c.left, 500, 1, 1, 12)
					}
					if hint, _, _ := getItem.Call(w.hwnd, idInputHint); hint != 0 && c.inputHint != "" {
						checkSingleLineFits(t, hint, c.inputHint, 400, 1, 1, 0)
					}
				}
				w.close()
			}
		}
	}
}

func checkTextFits(t *testing.T, label uintptr, text string) {
	t.Helper()
	dc, _, _ := user32.NewProc("GetDC").Call(label)
	defer user32.NewProc("ReleaseDC").Call(label, dc)
	font, _, _ := sendMessage.Call(label, 0x0031, 0, 0) // WM_GETFONT
	old, _, _ := selectGDI.Call(dc, font)
	defer selectGDI.Call(dc, old)
	var available rect
	getClientRect.Call(label, uintptr(unsafe.Pointer(&available)))
	needed := available
	s, _ := syscall.UTF16FromString(text)
	drawText.Call(dc, uintptr(unsafe.Pointer(&s[0])), uintptr(len(s)-1), uintptr(unsafe.Pointer(&needed)), 0x410) // DT_CALCRECT | DT_WORDBREAK
	if needed.bottom > available.bottom || needed.right > available.right {
		t.Errorf("text needs %+v, have %+v: %s", needed, available, text)
	}
}

func checkSingleLineFits(t *testing.T, ctrl uintptr, text string, weight, num, den, padX int32) {
	t.Helper()
	dc, _, _ := user32.NewProc("GetDC").Call(ctrl)
	defer user32.NewProc("ReleaseDC").Call(ctrl, dc)
	font, _, _ := sendMessage.Call(ctrl, 0x0031, 0, 0)
	useFont := font
	var custom uintptr
	if font != 0 {
		var lf logFontW
		if n, _, _ := getObjectW.Call(font, unsafe.Sizeof(lf), uintptr(unsafe.Pointer(&lf))); n != 0 {
			lf.weight = weight
			lf.height = lf.height * num / den
			if f, _, _ := createFontIndirectW.Call(uintptr(unsafe.Pointer(&lf))); f != 0 {
				custom = f
				useFont = f
				defer deleteGDI.Call(custom)
			}
		}
	}
	old, _, _ := selectGDI.Call(dc, useFont)
	defer selectGDI.Call(dc, old)
	var available rect
	getClientRect.Call(ctrl, uintptr(unsafe.Pointer(&available)))
	needed := available
	s, _ := syscall.UTF16FromString(text)
	drawText.Call(dc, uintptr(unsafe.Pointer(&s[0])), uintptr(len(s)-1), uintptr(unsafe.Pointer(&needed)), 0x400|0x820)
	if needed.right+padX > available.right || needed.bottom > available.bottom {
		t.Errorf("single-line needs %+v (+%dpx pad), have %+v: %q", needed, padX, available, text)
	}
}

func TestWinEventFollowsOwner(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	class, _ := syscall.UTF16PtrFromString("STATIC")
	offX, offY := int32(-16000), int32(-16000)
	// WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE (0x08000080), WS_POPUP | WS_VISIBLE (0x90000000)
	// Offscreen visible window so Win32 emits EVENT_OBJECT_LOCATIONCHANGE without taking focus or showing on screen.
	owner, _, err := user32.NewProc("CreateWindowExW").Call(
		0x08000080, uintptr(unsafe.Pointer(class)), 0, 0x90000000,
		uintptr(offX), uintptr(offY), 1280, 720, 0, 0, 0, 0,
	)
	if owner == 0 {
		t.Fatal(err)
	}
	defer destroyWindow.Call(owner)

	g := Guide{Name: "test-vm", PID: uint32(os.Getpid()), Kind: Offline, Locale: i18n.ZhCN, Theme: ThemeDark}
	var w panel
	defer w.close()
	if err := w.sync(owner, g, terminal, ""); err != nil {
		t.Fatal(err)
	}

	peek := user32.NewProc("PeekMessageW")
	pump := func() {
		var msg message
		for i := 0; i < 64; i++ {
			ok, _, _ := peek.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1)
			if ok == 0 {
				break
			}
			translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}
	pump()

	beforeHooks := func() int {
		winEventMu.Lock()
		defer winEventMu.Unlock()
		return len(winEventHooks)
	}()

	unhook := w.attachHooks(g.PID, func() {})
	defer func() {
		unhook()
		winEventMu.Lock()
		afterHooks := len(winEventHooks)
		winEventMu.Unlock()
		if afterHooks != beforeHooks {
			t.Fatalf("leaked WinEvent hooks: before=%d after=%d", beforeHooks, afterHooks)
		}
	}()

	waitForOrigin := func(wantX, wantY int32, label string) {
		t.Helper()
		deadline := time.Now().Add(1 * time.Second)
		for time.Now().Before(deadline) {
			pump()
			var r rect
			getWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
			if r.left == wantX && r.top == wantY {
				return
			}
			time.Sleep(2 * time.Millisecond)
		}
		var r rect
		getWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
		t.Fatalf("%s: overlay at (%d,%d), want (%d,%d)", label, r.left, r.top, wantX, wantY)
	}

	var initial rect
	getWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&initial)))
	overlayW := initial.right - initial.left

	// 1. Move owner window: overlay should follow via EVENT_OBJECT_LOCATIONCHANGE with no timer.
	newX, newY := offX+240, offY+130
	setWindowPos.Call(owner, 0, uintptr(newX), uintptr(newY), 0, 0, 0x0015) // SWP_NOSIZE|SWP_NOZORDER|SWP_NOACTIVATE
	waitForOrigin(newX+1280-overlayW-12, newY+42, "after move")

	// 2. Resize owner window: overlay should stay pinned to the new top-right corner.
	setWindowPos.Call(owner, 0, 0, 0, 960, 600, 0x0016) // SWP_NOMOVE|SWP_NOZORDER|SWP_NOACTIVATE
	waitForOrigin(newX+960-overlayW-12, newY+42, "after resize")

	// 3. Disabling owner (e.g., guest modal dialog) causes followOwner to hide the overlay.
	enableWindow := user32.NewProc("EnableWindow")
	enableWindow.Call(owner, 0)
	defer enableWindow.Call(owner, 1)
	w.followOwner()
	if visible, _, _ := user32.NewProc("IsWindowVisible").Call(w.hwnd); visible != 0 {
		t.Fatal("overlay remained visible after owner was disabled")
	}
}
