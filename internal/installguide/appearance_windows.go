package installguide

import (
	"math"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

var (
	gdi      = syscall.NewLazyDLL("gdi32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	selectGDI           = gdi.NewProc("SelectObject")
	stockObject         = gdi.NewProc("GetStockObject")
	deleteGDI           = gdi.NewProc("DeleteObject")
	brushColor          = gdi.NewProc("SetDCBrushColor")
	textColor           = gdi.NewProc("SetTextColor")
	bkMode              = gdi.NewProc("SetBkMode")
	setDIBitsToDevice   = gdi.NewProc("SetDIBitsToDevice")
	getObjectW          = gdi.NewProc("GetObjectW")
	createFontIndirectW = gdi.NewProc("CreateFontIndirectW")
	createRoundRectRgn  = gdi.NewProc("CreateRoundRectRgn")
	gdiFlush            = gdi.NewProc("GdiFlush")

	drawText          = user32.NewProc("DrawTextW")
	sendMessage       = user32.NewProc("SendMessageW")
	getParent         = user32.NewProc("GetParent")
	getDlgCtrlID      = user32.NewProc("GetDlgCtrlID")
	getDlgItem        = user32.NewProc("GetDlgItem")
	fillRect          = user32.NewProc("FillRect")
	drawFocusRect     = user32.NewProc("DrawFocusRect")
	getWindowTextW    = user32.NewProc("GetWindowTextW")
	invalidateRect    = user32.NewProc("InvalidateRect")
	redrawWindow      = user32.NewProc("RedrawWindow")
	trackMouseEvent   = user32.NewProc("TrackMouseEvent")
	loadCursorW       = user32.NewProc("LoadCursorW")
	setCursor         = user32.NewProc("SetCursor")
	mapDialogRect     = user32.NewProc("MapDialogRect")
	setLayeredAttr    = user32.NewProc("SetLayeredWindowAttributes")
	setWindowRgn      = user32.NewProc("SetWindowRgn")
	beginPaint        = user32.NewProc("BeginPaint")
	endPaint          = user32.NewProc("EndPaint")
	getDC             = user32.NewProc("GetDC")
	releaseDC         = user32.NewProc("ReleaseDC")
	dwmSetWindowAttr  = dwmapi.NewProc("DwmSetWindowAttribute")
	setWindowSubclass = comctl32.NewProc("SetWindowSubclass")
	removeSubclass    = comctl32.NewProc("RemoveWindowSubclass")
	defSubclassProc   = comctl32.NewProc("DefSubclassProc")
	rtlMoveMemory     = kernel32.NewProc("RtlMoveMemory")
)

const (
	panelAlpha = 242 // ~95% opacity, matching --surface-2 rgba(..., 0.94)
	linkPadDLU = 4   // symmetric horizontal padding for secondary text link hover pill
)

type rgb struct{ r, g, b uint8 }

func (c rgb) colorref() uintptr {
	return uintptr(c.r) | uintptr(c.g)<<8 | uintptr(c.b)<<16
}

func blendRGB(bg, fg rgb, alpha float64) rgb {
	if alpha <= 0 {
		return bg
	}
	if alpha >= 1 {
		return fg
	}
	inv := 1 - alpha
	return rgb{
		r: uint8(float64(bg.r)*inv + float64(fg.r)*alpha + 0.5),
		g: uint8(float64(bg.g)*inv + float64(fg.g)*alpha + 0.5),
		b: uint8(float64(bg.b)*inv + float64(fg.b)*alpha + 0.5),
	}
}

// palette mirrors frontend/src/styles/tokens.css (Light & Dark).
type palette struct {
	surface         rgb
	cardBorder      rgb
	text            rgb
	text2           rgb
	text3           rgb
	accent          rgb
	accentHover     rgb
	accentPress     rgb
	accentHighlight rgb
	accentLink      rgb
	accentSoft      rgb
	accentLinkHover rgb
	btnFill         rgb
	btnHover        rgb
	btnPress        rgb
	btnBorder       rgb
	ghostHover      rgb
	ghostPress      rgb
	codeFill        rgb
	codeBorder      rgb
	codeText        rgb
	okSoft          rgb
	okText          rgb
	warnSoft        rgb
	warnText        rgb
	dangerSoft      rgb
	dangerText      rgb
}

var lightPalette = palette{
	surface:         rgb{255, 255, 255}, // --surface-2
	cardBorder:      rgb{214, 220, 229}, // ~rgba(15,23,42,0.14)
	text:            rgb{29, 29, 31},    // --text #1d1d1f
	text2:           rgb{66, 66, 71},    // --text-2 #424247
	text3:           rgb{110, 110, 115}, // --text-3 #6e6e73
	accent:          rgb{0, 122, 255},   // --accent #007aff
	accentHover:     rgb{0, 107, 230},   // --accent-hover #006be6
	accentPress:     rgb{0, 94, 196},
	accentHighlight: rgb{56, 151, 255},  // inset top highlight
	accentLink:      rgb{0, 102, 214},   // --accent-soft-text #0066d6
	accentSoft:      rgb{229, 242, 255}, // --accent-soft
	accentLinkHover: rgb{236, 245, 255},
	btnFill:         rgb{255, 255, 255}, // --surface-card-elevated
	btnHover:        rgb{243, 245, 248}, // --surface-hover
	btnPress:        rgb{232, 236, 242}, // --surface-active
	btnBorder:       rgb{207, 213, 223}, // --border-strong
	ghostHover:      rgb{241, 243, 246},
	ghostPress:      rgb{229, 232, 238},
	codeFill:        rgb{245, 246, 248}, // --surface-1 #f5f6f8
	codeBorder:      rgb{226, 229, 236}, // --border
	codeText:        rgb{44, 44, 48},    // --text-code #2c2c30
	okSoft:          rgb{227, 249, 231}, // --ok-soft
	okText:          rgb{24, 140, 44},   // --ok-text #188c2c
	warnSoft:        rgb{255, 242, 220}, // --warn-soft
	warnText:        rgb{168, 98, 0},    // --warn-text #a86200
	dangerSoft:      rgb{255, 235, 234}, // --danger-soft
	dangerText:      rgb{215, 0, 21},    // --danger-text #d70015
}

var darkPalette = palette{
	surface:         rgb{42, 43, 50},    // --surface-2 #2a2b32
	cardBorder:      rgb{68, 70, 80},    // ~rgba(255,255,255,0.12)
	text:            rgb{245, 245, 247}, // --text #f5f5f7
	text2:           rgb{194, 194, 202}, // --text-2 #c2c2ca
	text3:           rgb{146, 146, 156}, // --text-3 #92929c
	accent:          rgb{10, 132, 255},  // --accent #0a84ff
	accentHover:     rgb{36, 146, 255},  // --accent-hover #2492ff
	accentPress:     rgb{0, 110, 224},
	accentHighlight: rgb{66, 160, 255},
	accentLink:      rgb{100, 176, 255}, // --accent-soft-text #64b0ff
	accentSoft:      rgb{34, 58, 88},    // --accent-soft
	accentLinkHover: rgb{42, 60, 84},
	btnFill:         rgb{54, 56, 66},  // --surface-card-elevated
	btnHover:        rgb{65, 67, 79},  // --surface-hover
	btnPress:        rgb{75, 77, 90},  // --surface-active
	btnBorder:       rgb{83, 86, 100}, // --border-strong
	ghostHover:      rgb{56, 58, 68},
	ghostPress:      rgb{67, 69, 81},
	codeFill:        rgb{30, 31, 37},    // --surface-input
	codeBorder:      rgb{62, 64, 74},    // --border
	codeText:        rgb{212, 214, 224}, // --text-code #d4d6e0
	okSoft:          rgb{35, 65, 49},    // --ok-soft
	okText:          rgb{48, 209, 88},   // --ok-text #30d158
	warnSoft:        rgb{69, 62, 36},    // --warn-soft
	warnText:        rgb{255, 214, 10},  // --warn-text #ffd60a
	dangerSoft:      rgb{73, 40, 43},    // --danger-soft
	dangerText:      rgb{255, 139, 131}, // --danger-text #ff8b83
}

func paletteFor(dark bool) palette {
	if dark {
		return darkPalette
	}
	return lightPalette
}

func resolveDark(th Theme) bool {
	switch th {
	case ThemeDark:
		return true
	case ThemeLight:
		return false
	default:
		return windowsAppsUseDarkTheme()
	}
}

func windowsAppsUseDarkTheme() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && v == 0
}

const (
	dialogDark = 1 << iota
	dialogCompact
	dialogDWM
	dialogToneShift = 3

	// DWLP_USER is the pointer-sized data slot following DWLP_DLGPROC.
	dialogUser = 2 * unsafe.Sizeof(uintptr(0))
)

var (
	getWindowLongPtr = user32.NewProc("GetWindowLongPtrW")
	setWindowLongPtr = user32.NewProc("SetWindowLongPtrW")
	hoveredControls  sync.Map
)

type dialogMeta struct {
	dark, compact, dwm bool
	stageTone          tone
}

func getDialogMeta(hwnd uintptr) dialogMeta {
	flags, _, _ := getWindowLongPtr.Call(hwnd, dialogUser)
	return dialogMeta{
		dark:      flags&dialogDark != 0,
		compact:   flags&dialogCompact != 0,
		dwm:       flags&dialogDWM != 0,
		stageTone: tone(flags >> dialogToneShift),
	}
}

type drawItem struct {
	kind, id, index, action, state uint32
	control, dc                    uintptr
	area                           rect
	data                           uintptr
}

type trackMouseStruct struct {
	size      uint32
	flags     uint32
	hwndTrack uintptr
	hoverTime uint32
}

type paintStruct struct {
	dc        uintptr
	erase     int32
	paintRect rect
	restore   int32
	incUpdate int32
	reserved  [32]byte
}

type bitmapInfoHeader struct {
	size          uint32
	width         int32
	height        int32
	planes        uint16
	bitCount      uint16
	compression   uint32
	sizeImage     uint32
	xPelsPerMeter int32
	yPelsPerMeter int32
	clrUsed       uint32
	clrImportant  uint32
}

type logFontW struct {
	height, width, escapement, orientation, weight int32
	attributes                                     [8]byte
	face                                           [32]uint16
}

var btnSubclassProc uintptr

func init() {
	btnSubclassProc = syscall.NewCallback(func(hwnd, msg, wp, lp, id, ref uintptr) uintptr {
		switch msg {
		case 0x0014: // WM_ERASEBKGND: owner-drawn buttons paint 100% of their area; suppress white flash.
			return 1
		case 0x0200: // WM_MOUSEMOVE
			if _, alreadyHovered := hoveredControls.LoadOrStore(hwnd, struct{}{}); !alreadyHovered {
				tme := trackMouseStruct{size: uint32(unsafe.Sizeof(trackMouseStruct{})), flags: 2, hwndTrack: hwnd} // TME_LEAVE
				trackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
				invalidateRect.Call(hwnd, 0, 0)
			}
		case 0x02a3: // WM_MOUSELEAVE
			if _, wasHovered := hoveredControls.LoadAndDelete(hwnd); wasHovered {
				invalidateRect.Call(hwnd, 0, 0)
			}
		case 0x0020: // WM_SETCURSOR
			if id == idExtra || id == idJump || ref != 0 {
				cur, _, _ := loadCursorW.Call(0, 32649) // IDC_HAND
				if cur != 0 {
					setCursor.Call(cur)
					return 1
				}
			}
		case 0x0082: // WM_NCDESTROY
			hoveredControls.Delete(hwnd)
			removeSubclass.Call(hwnd, btnSubclassProc, id)
		}
		r, _, _ := defSubclassProc.Call(hwnd, msg, wp, lp)
		return r
	})
}

func stylePanel(hwnd, flags uintptr) {
	// Keep newly created dialogs at alpha=0 until synchronously painted so DWM
	// never shows an unpainted black/white frame during step transitions.
	setLayeredAttr.Call(hwnd, 0, 0, 2) // LWA_ALPHA

	dark := flags&dialogDark != 0
	pal := paletteFor(dark)

	// Prefer Windows 11 DWM smooth rounded corners + native drop shadow + dark hint.
	var darkMode int32
	if dark {
		darkMode = 1
	}
	dwmSetWindowAttr.Call(hwnd, 20, uintptr(unsafe.Pointer(&darkMode)), unsafe.Sizeof(darkMode)) // DWMWA_USE_IMMERSIVE_DARK_MODE

	corner := uint32(2)                                                                                  // DWMWCP_ROUND (8 DIPs, matching panelRadius)
	hr, _, _ := dwmSetWindowAttr.Call(hwnd, 33, uintptr(unsafe.Pointer(&corner)), unsafe.Sizeof(corner)) // DWMWA_WINDOW_CORNER_PREFERENCE
	if hr == 0 {
		flags |= dialogDWM
		border := uint32(pal.cardBorder.colorref())
		dwmSetWindowAttr.Call(hwnd, 34, uintptr(unsafe.Pointer(&border)), unsafe.Sizeof(border)) // DWMWA_BORDER_COLOR
	}
	setWindowLongPtr.Call(hwnd, dialogUser, flags)
	if hr != 0 {
		roundPanel(hwnd)
	}

	// Shrink link buttons to hug their text symmetrically so hover pills are
	// centered around the label and empty space to the right is not clickable.
	for _, id := range []uintptr{idExtra, idJump} {
		if ctrl, _, _ := getDlgItem.Call(hwnd, id); ctrl != 0 {
			fitLinkControl(hwnd, ctrl)
		}
	}

	for _, id := range []uintptr{idFold, idLeft, idRight, idExtra, idJump} {
		if ctrl, _, _ := getDlgItem.Call(hwnd, id); ctrl != 0 {
			setWindowSubclass.Call(ctrl, btnSubclassProc, id, flags&dialogCompact)
		}
	}
}

func fitLinkControl(hwnd, ctrl uintptr) {
	var caption [256]uint16
	n, _, _ := getWindowTextW.Call(ctrl, uintptr(unsafe.Pointer(&caption[0])), uintptr(len(caption)))
	if n == 0 {
		return
	}
	var avail rect
	getClientRect.Call(ctrl, uintptr(unsafe.Pointer(&avail)))
	if avail.right <= 0 || avail.bottom <= 0 {
		return
	}
	dc, _, _ := getDC.Call(ctrl)
	if dc == 0 {
		return
	}
	defer releaseDC.Call(ctrl, dc)
	font, _, _ := sendMessage.Call(ctrl, 0x0031, 0, 0) // WM_GETFONT
	if font != 0 {
		old, _, _ := selectGDI.Call(dc, font)
		defer selectGDI.Call(dc, old)
	}
	var measured rect
	drawText.Call(dc, uintptr(unsafe.Pointer(&caption[0])), n, uintptr(unsafe.Pointer(&measured)), 0x400|0x820)
	padX := dialogPixels(hwnd, linkPadDLU)
	wantW := min(avail.right, (measured.right-measured.left)+padX*2)
	if wantW > 0 && wantW < avail.right {
		// SWP_NOMOVE | SWP_NOZORDER | SWP_NOACTIVATE
		setWindowPos.Call(ctrl, 0, 0, 0, uintptr(wantW), uintptr(avail.bottom), 0x16)
	}
}

// revealPanel synchronously repaints the dialog and every child control before
// setting panelAlpha, guaranteeing the first visible DWM frame is complete.
func revealPanel(hwnd uintptr) {
	// RDW_INVALIDATE | RDW_ERASE | RDW_ALLCHILDREN | RDW_UPDATENOW | RDW_FRAME
	redrawWindow.Call(hwnd, 0, 0, 0x0585)
	gdiFlush.Call()
	setLayeredAttr.Call(hwnd, 0, panelAlpha, 2) // LWA_ALPHA
}

// Derive pixel sizes from the dialog's font-scaled layout (works across DPIs).
func dialogPixels(hwnd uintptr, units int32) int32 {
	r := rect{right: units}
	mapDialogRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return max(1, r.right)
}

func panelRadius(hwnd uintptr) int32 {
	return max(6, dialogPixels(hwnd, 5)) // ~8 DIPs, matching Win11 DWMWCP_ROUND
}

func roundPanel(hwnd uintptr) {
	if getDialogMeta(hwnd).dwm {
		return
	}
	var r rect
	getClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	if r.right <= 0 || r.bottom <= 0 {
		return
	}
	diameter := uintptr(panelRadius(hwnd) * 2)
	region, _, _ := createRoundRectRgn.Call(0, 0, uintptr(r.right+1), uintptr(r.bottom+1), diameter, diameter)
	if region != 0 {
		// SetWindowRgn takes ownership only on success.
		if ok, _, _ := setWindowRgn.Call(hwnd, region, 1); ok == 0 {
			deleteGDI.Call(region)
		}
	}
}

func panelBrush(hwnd, dc, ctrl uintptr) uintptr {
	meta := getDialogMeta(hwnd)
	pal := paletteFor(meta.dark)
	fg := pal.text2
	if ctrl != 0 {
		if id, _, _ := getDlgCtrlID.Call(ctrl); id == idInputHint {
			fg = pal.text3
		}
	}
	textColor.Call(dc, fg.colorref())
	bkMode.Call(dc, 1) // TRANSPARENT
	brushColor.Call(dc, pal.surface.colorref())
	brush, _, _ := stockObject.Call(18) // DC_BRUSH
	return brush
}

// paintDialogDC draws the fill and crisp 1px border for the rounded popup.
func paintDialogDC(hwnd, dc uintptr) {
	meta := getDialogMeta(hwnd)
	pal := paletteFor(meta.dark)
	var r rect
	getClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	if meta.compact {
		// The compact button covers the full client area and paints its own border.
		brushColor.Call(dc, pal.surface.colorref())
		brush, _, _ := stockObject.Call(18)
		fillRect.Call(dc, uintptr(unsafe.Pointer(&r)), brush)
		return
	}
	radius := float64(panelRadius(hwnd))
	paintRoundedBox(dc, r, radius, pal.surface, pal.surface, pal.cardBorder, true, rgb{}, false)
}

func paintDialogFrame(hwnd uintptr) {
	var ps paintStruct
	dc, _, _ := beginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 {
		return
	}
	defer endPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	paintDialogDC(hwnd, dc)
}

func stageColors(pal palette, tn tone) (rgb, rgb) {
	switch tn {
	case toneOK:
		return pal.okSoft, pal.okText
	case toneWarn:
		return pal.warnSoft, pal.warnText
	case toneDanger:
		return pal.dangerSoft, pal.dangerText
	default:
		return pal.accentSoft, pal.accentLink
	}
}

// The dialog retains real Win32 controls (keyboard navigation, accessible names,
// native click notifications). Only painting is custom, matching tokens.css.
func paintItem(it *drawItem) {
	parent, _, _ := getParent.Call(it.control)
	meta := getDialogMeta(parent)
	pal := paletteFor(meta.dark)

	dc := it.dc
	saved, _, _ := gdi.NewProc("SaveDC").Call(dc)
	defer gdi.NewProc("RestoreDC").Call(dc, saved)
	bkMode.Call(dc, 1) // TRANSPARENT
	brushColor.Call(dc, pal.surface.colorref())
	brush, _, _ := stockObject.Call(18) // DC_BRUSH
	fillRect.Call(dc, uintptr(unsafe.Pointer(&it.area)), brush)

	r := it.area
	h := r.bottom - r.top
	font, _, _ := sendMessage.Call(it.control, 0x0031, 0, 0) // WM_GETFONT
	if font != 0 {
		selectGDI.Call(dc, font)
	}

	var caption [256]uint16
	n, _, _ := getWindowTextW.Call(it.control, uintptr(unsafe.Pointer(&caption[0])), uintptr(len(caption)))
	if n == 0 {
		return
	}

	pressed := it.state&1 != 0
	_, hovered := hoveredControls.Load(it.control)
	btnRadius := float64(panelRadius(parent)) // ~8px (--r-md)

	// Select custom font if needed (title, stage badge, primary button, code pill).
	var ownedFont uintptr
	if font != 0 {
		var lf logFontW
		if got, _, _ := getObjectW.Call(font, unsafe.Sizeof(lf), uintptr(unsafe.Pointer(&lf))); got != 0 {
			makeFont := false
			switch it.id {
			case idTitle:
				lf.weight = 600
				lf.height = lf.height * 6 / 5
				makeFont = true
			case idStage:
				lf.weight = 600
				lf.height = lf.height * 11 / 12
				makeFont = true
			case idRight:
				lf.weight = 600
				makeFont = true
			case idLeft:
				lf.weight = 500
				makeFont = true
			case idCode:
				lf.weight = 400
				lf.height = lf.height * 11 / 12
				setFace(&lf, "Consolas")
				makeFont = true
			case idFold:
				if meta.compact {
					lf.weight = 500
					makeFont = true
				}
			}
			if makeFont {
				ownedFont, _, _ = createFontIndirectW.Call(uintptr(unsafe.Pointer(&lf)))
			}
		}
	}
	if ownedFont != 0 {
		prev, _, _ := selectGDI.Call(dc, ownedFont)
		defer func() { selectGDI.Call(dc, prev); deleteGDI.Call(ownedFont) }()
	}

	flags := uintptr(0x825) // DT_SINGLELINE | DT_VCENTER | DT_CENTER | DT_NOPREFIX
	fg := pal.text
	textRect := r

	switch it.id {
	case idStage:
		pillFill, pillFg := stageColors(pal, meta.stageTone)
		fg = pillFg
		var measured rect
		drawText.Call(dc, uintptr(unsafe.Pointer(&caption[0])), n, uintptr(unsafe.Pointer(&measured)), 0x400|0x820)
		padX := max(7, dialogPixels(parent, 5))
		pillW := min(r.right-r.left, (measured.right-measured.left)+padX*2)
		pillH := min(h, max(measured.bottom-measured.top+6, dialogPixels(parent, 12)))
		pillY := r.top + (h-pillH)/2
		pillRect := rect{left: r.left, top: pillY, right: r.left + pillW, bottom: pillY + pillH}
		paintRoundedBox(dc, pillRect, float64(pillH)/2, pal.surface, pillFill, rgb{}, false, rgb{}, false)
		textRect = rect{left: pillRect.left + padX, top: pillRect.top, right: pillRect.right - padX, bottom: pillRect.bottom}
		flags = 0x825
	case idTitle:
		flags = 0x824 | 0x8000 // left | vcenter | singleline | noprefix | DT_END_ELLIPSIS
		fg = pal.text
	case idCode:
		paintRoundedBox(dc, r, btnRadius, pal.surface, pal.codeFill, pal.codeBorder, true, rgb{}, false)
		padX := max(8, dialogPixels(parent, 6))
		textRect = rect{left: r.left + padX, top: r.top, right: r.right - padX, bottom: r.bottom}
		flags = 0x824 | 0x8000 // left | vcenter | singleline | noprefix | DT_END_ELLIPSIS
		fg = pal.codeText
	case idRight:
		fill := pal.accent
		if pressed {
			fill = pal.accentPress
		} else if hovered {
			fill = pal.accentHover
		}
		paintRoundedBox(dc, r, btnRadius, pal.surface, fill, rgb{}, false, pal.accentHighlight, !pressed)
		fg = rgb{255, 255, 255}
	case idLeft:
		fill := pal.btnFill
		if pressed {
			fill = pal.btnPress
		} else if hovered {
			fill = pal.btnHover
		}
		paintRoundedBox(dc, r, btnRadius, pal.surface, fill, pal.btnBorder, true, rgb{}, false)
		fg = pal.text
	case idFold:
		if meta.compact {
			fill := pal.surface
			if pressed {
				fill = pal.btnPress
			} else if hovered {
				fill = pal.btnHover
			}
			paintRoundedBox(dc, r, btnRadius, pal.surface, fill, pal.cardBorder, true, rgb{}, false)
			// Accent status dot on the left of the compact chip.
			dotD := max(7, dialogPixels(parent, 4))
			dotX := r.left + max(10, dialogPixels(parent, 6))
			dotY := r.top + (h-dotD)/2
			paintRoundedBox(dc, rect{left: dotX, top: dotY, right: dotX + dotD, bottom: dotY + dotD}, float64(dotD)/2, fill, pal.accent, rgb{}, false, rgb{}, false)
			textRect = rect{left: dotX + dotD + max(6, dialogPixels(parent, 4)), top: r.top, right: r.right - 8, bottom: r.bottom}
			flags = 0x824
			fg = pal.text
		} else {
			fg = pal.text3
			if pressed {
				paintRoundedBox(dc, r, max(5, btnRadius-2), pal.surface, pal.ghostPress, rgb{}, false, rgb{}, false)
				fg = pal.text
			} else if hovered {
				paintRoundedBox(dc, r, max(5, btnRadius-2), pal.surface, pal.ghostHover, rgb{}, false, rgb{}, false)
				fg = pal.text
			}
		}
	case idExtra, idJump:
		fg = pal.accentLink
		if pressed || hovered {
			fill := pal.accentLinkHover
			if pressed {
				fill = pal.accentSoft
			}
			paintRoundedBox(dc, r, max(5, btnRadius-2), pal.surface, fill, rgb{}, false, rgb{}, false)
		}
		padX := dialogPixels(parent, linkPadDLU)
		textRect = rect{left: r.left + padX, top: r.top, right: r.right - padX, bottom: r.bottom}
		flags = 0x825 | 0x8000 // center | vcenter | singleline | noprefix | DT_END_ELLIPSIS
	}

	textColor.Call(dc, fg.colorref())
	drawText.Call(dc, uintptr(unsafe.Pointer(&caption[0])), n, uintptr(unsafe.Pointer(&textRect)), flags)
	if it.state&0x10 != 0 && it.state&0x200 == 0 { // ODS_FOCUS without ODS_NOFOCUSRECT
		fr := rect{left: r.left + 3, top: r.top + 3, right: r.right - 3, bottom: r.bottom - 3}
		drawFocusRect.Call(dc, uintptr(unsafe.Pointer(&fr)))
	}
}

func setFace(lf *logFontW, name string) {
	for i := range lf.face {
		lf.face[i] = 0
	}
	for i, ch := range name {
		if i >= len(lf.face)-1 {
			break
		}
		lf.face[i] = uint16(ch)
	}
}

// paintRoundedBox renders a mathematically anti-aliased rounded rectangle using
// a signed distance field and blits it via SetDIBitsToDevice (no GDI handles,
// no float-ABI syscalls, smooth corners and 1px hairline borders at any DPI).
func paintRoundedBox(dc uintptr, r rect, radius float64, bg, fill, border rgb, hasBorder bool, hi rgb, hasHighlight bool) {
	w := int(r.right - r.left)
	h := int(r.bottom - r.top)
	if w <= 0 || h <= 0 {
		return
	}
	maxR := math.Min(float64(w), float64(h)) / 2
	if radius > maxR {
		radius = maxR
	}
	if radius < 0 {
		radius = 0
	}

	buf := make([]byte, w*h*4)
	hw := float64(w) / 2
	hh := float64(h) / 2
	bx := hw - radius
	by := hh - radius
	borderW := 1.0

	// Precompute corner bounding margin to fast-fill interior spans.
	marginX := int(math.Ceil(radius)) + 2
	marginY := int(math.Ceil(radius)) + 2

	for y := 0; y < h; y++ {
		rowOff := y * w * 4
		py := math.Abs(float64(y)+0.5-hh) - by
		inFlatY := y >= marginY && y < h-marginY
		for x := 0; x < w; x++ {
			if inFlatY && x >= marginX && x < w-marginX {
				// Fast path: deep interior pixel.
				i := rowOff + x*4
				buf[i] = fill.b
				buf[i+1] = fill.g
				buf[i+2] = fill.r
				continue
			}
			px := math.Abs(float64(x)+0.5-hw) - bx
			qx := math.Max(px, 0)
			qy := math.Max(py, 0)
			// Signed distance to outer edge (negative inside, positive outside).
			d := math.Hypot(qx, qy) + math.Min(math.Max(px, py), 0) - radius
			outerCov := clamp01(0.5 - d)

			col := bg
			if outerCov > 0 {
				inner := fill
				if hasHighlight && y == 1 && d <= -1.0 {
					inner = hi
				}
				if hasBorder {
					// Inner fill starts borderW pixels inside the outer edge.
					innerCov := clamp01(0.5 - (d + borderW))
					inner = blendRGB(border, inner, innerCov)
				}
				col = blendRGB(bg, inner, outerCov)
			}
			i := rowOff + x*4
			buf[i] = col.b
			buf[i+1] = col.g
			buf[i+2] = col.r
		}
	}

	bmi := bitmapInfoHeader{
		size:     uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		width:    int32(w),
		height:   -int32(h), // top-down
		planes:   1,
		bitCount: 32,
	}
	setDIBitsToDevice.Call(
		dc,
		uintptr(r.left), uintptr(r.top),
		uintptr(w), uintptr(h),
		0, 0,
		0, uintptr(h),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&bmi)),
		0, // DIB_RGB_COLORS
	)
}

func clamp01(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}
