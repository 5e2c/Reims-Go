//go:build windows

package tray

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	user32                       = syscall.NewLazyDLL("user32.dll")
	procRegisterClassExW         = user32.NewProc("RegisterClassExW")
	procCreateWindowExW          = user32.NewProc("CreateWindowExW")
	procDestroyWindow            = user32.NewProc("DestroyWindow")
	procDefWindowProcW           = user32.NewProc("DefWindowProcW")
	procGetMessageW              = user32.NewProc("GetMessageW")
	procTranslateMessage         = user32.NewProc("TranslateMessage")
	procDispatchMessageW         = user32.NewProc("DispatchMessageW")
	procPostMessageW             = user32.NewProc("PostMessageW")
	procPostQuitMessage          = user32.NewProc("PostQuitMessage")
	procRegisterWindowMessageW   = user32.NewProc("RegisterWindowMessageW")
	procCreatePopupMenu          = user32.NewProc("CreatePopupMenu")
	procAppendMenuW              = user32.NewProc("AppendMenuW")
	procSetMenuDefaultItem       = user32.NewProc("SetMenuDefaultItem")
	procTrackPopupMenu           = user32.NewProc("TrackPopupMenu")
	procDestroyMenu              = user32.NewProc("DestroyMenu")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procGetCursorPos             = user32.NewProc("GetCursorPos")
	procLoadIconW                = user32.NewProc("LoadIconW")
	procDestroyIcon              = user32.NewProc("DestroyIcon")
	procCreateIconFromResourceEx = user32.NewProc("CreateIconFromResourceEx")

	kernel32            = syscall.NewLazyDLL("kernel32.dll")
	procGetModuleHandle = kernel32.NewProc("GetModuleHandleW")

	shell32              = syscall.NewLazyDLL("shell32.dll")
	procShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")
)

const (
	wmDestroy     = 0x0002
	wmClose       = 0x0010
	wmNull        = 0x0000
	wmContextMenu = 0x007B
	wmCommand     = 0x0111
	wmLButtonUp   = 0x0202
	wmLButtonDbl  = 0x0203
	wmRButtonUp   = 0x0205
	wmUser        = 0x0400
	wmTrayIcon    = wmUser + 1

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	mfString    = 0x00000000
	mfPopup     = 0x00000010
	mfSeparator = 0x00000800

	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020
	tpmReturnCmd   = 0x0100
	tpmNonotify    = 0x0080

	idiApplication = 32512

	cmdShow        = 1001
	cmdQuit        = 1002
	cmdVMBase      = 2000 // per-VM slots: base + i*10 + {0: start/stop, 1: shared folder}
	maxTrayVMs     = 16
	trayIconUID    = 1
)

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type winPoint struct {
	X, Y int32
}

type winMsg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      winPoint
}

type notifyIconDataW struct {
	CbSize            uint32
	HWnd              uintptr
	UID               uint32
	UFlags            uint32
	UCallbackMessage  uint32
	HIcon             uintptr
	SzTip             [128]uint16
	DwState           uint32
	DwStateMask       uint32
	SzInfo            [256]uint16
	UVersionOrTimeout uint32
	SzInfoTitle       [64]uint16
	DwInfoFlags       uint32
	GuidItem          [16]byte
	HBalloonIcon      uintptr
}

var (
	activeMu  sync.RWMutex
	activeMgr *Manager
)

// Manager owns the Windows notification area (system tray) icon and context menu.
type Manager struct {
	mu             sync.Mutex
	cb             Callbacks
	iconPNG        []byte
	hwnd           uintptr
	hicon          uintptr
	customIcon     bool
	taskbarCreated uint32
	tooltip        string
	closed         bool
	done           chan struct{}
	menuVMs        []VMItem
}

// Start launches the Windows system tray icon on a dedicated locked OS thread.
func Start(iconPNG []byte, tooltip string, cb Callbacks) (*Manager, error) {
	if tooltip == "" {
		tooltip = "Reims-Go"
	}
	m := &Manager{
		cb:      cb,
		iconPNG: iconPNG,
		tooltip: tooltip,
		done:    make(chan struct{}),
	}
	ready := make(chan error, 1)
	go m.runLoop(ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	return m, nil
}

// UpdateTooltip refreshes the hover tooltip text of the tray icon.
func (m *Manager) UpdateTooltip(text string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if m.closed || m.hwnd == 0 {
		m.mu.Unlock()
		return
	}
	m.tooltip = text
	nid := m.buildNID(nifTip)
	m.mu.Unlock()
	_, _, _ = procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

// Close removes the tray icon and stops the hidden window message loop.
func (m *Manager) Close() {
	if m == nil {
		return
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	hwnd := m.hwnd
	m.mu.Unlock()
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, wmClose, 0, 0)
		<-m.done
	}
}

func (m *Manager) buildNID(flags uint32) notifyIconDataW {
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = m.hwnd
	nid.UID = trayIconUID
	nid.UFlags = flags
	nid.UCallbackMessage = wmTrayIcon
	nid.HIcon = m.hicon
	tipU16, _ := syscall.UTF16FromString(m.tooltip)
	for i := 0; i < len(tipU16) && i < len(nid.SzTip)-1; i++ {
		nid.SzTip[i] = tipU16[i]
	}
	return nid
}

func (m *Manager) addTrayIcon() {
	nid := m.buildNID(nifMessage | nifIcon | nifTip)
	_, _, _ = procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
}

func (m *Manager) removeTrayIcon() {
	nid := m.buildNID(0)
	_, _, _ = procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

func (m *Manager) loadIcon() (uintptr, bool) {
	if scaled, err := resizePNGIcon(m.iconPNG, 32); err == nil && len(scaled) > 0 {
		h, _, _ := procCreateIconFromResourceEx.Call(
			uintptr(unsafe.Pointer(&scaled[0])),
			uintptr(len(scaled)),
			1, // fIcon = TRUE
			0x00030000,
			32,
			32,
			0,
		)
		if h != 0 {
			return h, true
		}
	}
	h, _, _ := procLoadIconW.Call(0, uintptr(idiApplication))
	return h, false
}

func (m *Manager) runLoop(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(m.done)

	hInst, _, _ := procGetModuleHandle.Call(0)
	className, _ := syscall.UTF16PtrFromString("ReimsGoTrayWindowClass")
	tbMsgName, _ := syscall.UTF16PtrFromString("TaskbarCreated")
	tbMsg, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(tbMsgName)))
	m.taskbarCreated = uint32(tbMsg)

	activeMu.Lock()
	activeMgr = m
	activeMu.Unlock()
	defer func() {
		activeMu.Lock()
		if activeMgr == m {
			activeMgr = nil
		}
		activeMu.Unlock()
	}()

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(trayWndProc),
		HInstance:     hInst,
		LpszClassName: className,
	}
	_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	winTitle, _ := syscall.UTF16PtrFromString("Reims-Go Tray")
	hwnd, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(winTitle)),
		0,
		0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		ready <- fmt.Errorf("CreateWindowExW: %w", err)
		return
	}

	hicon, custom := m.loadIcon()
	m.mu.Lock()
	m.hwnd = hwnd
	m.hicon = hicon
	m.customIcon = custom
	m.mu.Unlock()

	m.addTrayIcon()
	ready <- nil

	var msg winMsg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}

	m.removeTrayIcon()
	if m.customIcon && m.hicon != 0 {
		_, _, _ = procDestroyIcon.Call(m.hicon)
	}
}

func appendMenuString(menu uintptr, flags uintptr, id uintptr, label string) {
	u16, _ := syscall.UTF16PtrFromString(label)
	_, _, _ = procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(u16)))
}

func (m *Manager) showContextMenu() {
	var snap Snapshot
	if m.cb.GetSnapshot != nil {
		snap = m.cb.GetSnapshot()
	}
	zh := snap.LocaleZh

	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	showLabel := "Show Reims-Go"
	quitLabel := "Quit Reims-Go"
	startLabel := "Start"
	stopLabel := "Stop"
	sharedLabel := "Open Shared Folder"
	runningTag := "Running"
	stoppedTag := "Stopped"
	if zh {
		showLabel = "显示 Reims-Go"
		quitLabel = "退出 Reims-Go"
		startLabel = "启动"
		stopLabel = "停止"
		sharedLabel = "打开共享目录"
		runningTag = "运行中"
		stoppedTag = "已停止"
	}

	appendMenuString(hMenu, mfString, cmdShow, showLabel)
	_, _, _ = procSetMenuDefaultItem.Call(hMenu, cmdShow, 0)

	vms := snap.VMs
	if len(vms) > maxTrayVMs {
		vms = vms[:maxTrayVMs]
	}
	m.mu.Lock()
	m.menuVMs = append([]VMItem(nil), vms...)
	m.mu.Unlock()

	if len(vms) > 0 {
		_, _, _ = procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
		for i, vm := range vms {
			sub, _, _ := procCreatePopupMenu.Call()
			if sub == 0 {
				continue
			}
			base := uintptr(cmdVMBase + i*10)
			if vm.Running {
				appendMenuString(sub, mfString, base+0, stopLabel)
			} else {
				appendMenuString(sub, mfString, base+0, startLabel)
			}
			appendMenuString(sub, mfString, base+1, sharedLabel)

			dot := "○"
			stateTag := stoppedTag
			if vm.Running {
				dot = "●"
				stateTag = runningTag
			}
			appendMenuString(hMenu, mfPopup, sub, fmt.Sprintf("%s %s (%s)", dot, vm.Name, stateTag))
		}
	}

	_, _, _ = procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
	appendMenuString(hMenu, mfString, cmdQuit, quitLabel)

	var pt winPoint
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(m.hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(
		hMenu,
		tpmRightButton|tpmBottomAlign|tpmReturnCmd|tpmNonotify,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		m.hwnd,
		0,
	)
	_, _, _ = procPostMessageW.Call(m.hwnd, wmNull, 0, 0)
	if cmd != 0 {
		m.dispatchCommand(int(cmd))
	}
}

func (m *Manager) dispatchCommand(cmd int) {
	switch cmd {
	case cmdShow:
		if m.cb.OnShow != nil {
			go m.cb.OnShow()
		}
	case cmdQuit:
		if m.cb.OnQuit != nil {
			go m.cb.OnQuit()
		}
	default:
		if cmd >= cmdVMBase {
			idx := (cmd - cmdVMBase) / 10
			act := (cmd - cmdVMBase) % 10
			m.mu.Lock()
			var item VMItem
			valid := idx >= 0 && idx < len(m.menuVMs)
			if valid {
				item = m.menuVMs[idx]
			}
			m.mu.Unlock()
			if !valid {
				return
			}
			switch act {
			case 0:
				if item.Running {
					if m.cb.OnStopVM != nil {
						go m.cb.OnStopVM(item.Name)
					}
				} else {
					if m.cb.OnStartVM != nil {
						go m.cb.OnStartVM(item.Name)
					}
				}
			case 1:
				if m.cb.OnOpenSharedDir != nil {
					go m.cb.OnOpenSharedDir(item.Name)
				}
			}
		}
	}
}

func trayWndProc(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
	activeMu.RLock()
	m := activeMgr
	activeMu.RUnlock()

	if m != nil && m.taskbarCreated != 0 && msg == m.taskbarCreated {
		m.addTrayIcon()
		return 0
	}

	switch msg {
	case wmTrayIcon:
		ev := uint32(lparam & 0xFFFF)
		switch ev {
		case wmLButtonUp, wmLButtonDbl:
			if m != nil && m.cb.OnShow != nil {
				go m.cb.OnShow()
			}
		case wmRButtonUp, wmContextMenu:
			if m != nil {
				m.showContextMenu()
			}
		}
		return 0
	case wmCommand:
		if m != nil {
			m.dispatchCommand(int(wparam & 0xFFFF))
		}
		return 0
	case wmClose:
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wparam, lparam)
	return ret
}
