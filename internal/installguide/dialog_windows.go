package installguide

import (
	"syscall"
	"unicode/utf16"
	"unsafe"

	"github.com/Nwflower/reims-go/internal/i18n"
)

const (
	idTitle     = 100
	idBody      = 101
	idInputHint = 102
	idCode      = 103
	idStage     = 104
	idFold      = 110
	idLeft      = 111
	idRight     = 112
	idExtra     = 113
	idJump      = 114
	wmAction    = 0x8001
)

// A standard Win32 DLGTEMPLATE in dialog units so Windows scales layout and
// controls to the monitor DPI while supporting plain `go build`.
func dialogTemplate(p page, c content, locale i18n.Locale) []uint16 {
	const (
		button = 0x80
		label  = 0x82
	)
	zh := locale == i18n.ZhCN
	width := uint16(248)
	if zh {
		width = 228
	}
	if p == compact {
		width = 82
		if zh {
			width = 62
		}
	}

	// WS_POPUP | WS_CLIPCHILDREN | DS_SETFONT, WS_EX_TOOLWINDOW | WS_EX_LAYERED.
	data := []uint16{0x40, 0x8200, 0x80, 8, 0, 0, 0, width, 20, 0, 0}
	addString := func(s string) {
		data = append(data, utf16.Encode([]rune(s))...)
		data = append(data, 0)
	}
	addString(c.title)
	data = append(data, 9)
	if zh {
		addString("Microsoft YaHei UI")
	} else {
		addString("Segoe UI")
	}
	item := func(class, id, x, y, w, h uint16, caption string) {
		if len(data)%2 != 0 {
			data = append(data, 0)
		}
		style := uint16(0x5000) // WS_CHILD | WS_VISIBLE
		var controlStyle uint16
		if class == button {
			style |= 1          // WS_TABSTOP
			controlStyle = 0x0b // BS_OWNERDRAW
		} else if id == idTitle || id == idStage || id == idCode {
			controlStyle = 0x0d // SS_OWNERDRAW
		}
		data = append(data, controlStyle, style, 0, 0, x, y, w, h, id, 0xffff, class)
		addString(caption)
		data = append(data, 0)
		data[4]++
	}

	if p == compact {
		item(button, idFold, 0, 0, width, 20, c.right)
		return data
	}

	const padX uint16 = 12
	innerW := width - padX*2
	y := uint16(10)

	// Top meta row: stage/step pill on the left, quiet Hide button on the right.
	if c.stage != "" || c.fold != "" {
		stageW := innerW
		if c.fold != "" {
			stageW -= 38
			item(button, idFold, width-padX-34, y, 34, 15, c.fold)
		}
		if c.stage != "" {
			item(label, idStage, padX, y, stageW, 15, c.stage)
		}
		y += 19
	}

	// Title
	item(label, idTitle, padX, y, innerW, 16, c.title)
	y += 20

	// Body: size tightly to the actual text so cards stay compact and balanced.
	bodyH := estimateBodyHeight(p, c.body, zh)
	item(label, idBody, padX, y, innerW, bodyH, c.body)
	y += bodyH + 5

	// Monospace command / filename box
	if c.code != "" {
		item(label, idCode, padX, y, innerW, 19, c.code)
		y += 24
	}

	// Release-keys footnote
	if c.inputHint != "" {
		item(label, idInputHint, padX, y, innerW, 13, c.inputHint)
		y += 17
	}

	// Secondary text actions: inset left by linkPadDLU so unhovered text aligns
	// flush with padX while hover pills sit symmetrically around the label.
	if c.extra != "" {
		item(button, idExtra, padX-linkPadDLU, y, innerW+linkPadDLU*2, 16, c.extra)
		y += 18
	}
	if c.jump != "" {
		item(button, idJump, padX-linkPadDLU, y, innerW+linkPadDLU*2, 16, c.jump)
		y += 18
	}

	// Footer actions
	if c.left != "" || c.right != "" {
		y += 6
		const btnH uint16 = 19
		leftW := uint16(52)
		if zh {
			leftW = 48
		}
		rightW := primaryButtonWidth(c.right, zh)
		rightX := width - padX - rightW
		leftX := padX
		if c.isConfirm {
			// Standard macOS / Reims-Go confirmation order: Cancel left of Confirm.
			leftX = rightX - 6 - leftW
		} else if c.right == "" {
			leftX = width - padX - leftW
		}
		if c.left != "" {
			item(button, idLeft, leftX, y, leftW, btnH, c.left)
		}
		if c.right != "" {
			item(button, idRight, rightX, y, rightW, btnH, c.right)
		}
		y += btnH + 11
	} else {
		y += 8
	}

	data[8] = y
	return data
}

func estimateBodyHeight(p page, body string, zh bool) uint16 {
	if p == failed {
		return 54
	}
	// Estimate visual width in half-width units (CJK = 2, ASCII = 1).
	units := 0
	for _, r := range body {
		if r > 0x7f {
			units += 2
		} else {
			units++
		}
	}
	unitsPerLine := 56
	if zh {
		unitsPerLine = 48
	}
	lines := max(1, (units+unitsPerLine-1)/unitsPerLine)
	return uint16(lines*10 + 3)
}

func primaryButtonWidth(label string, zh bool) uint16 {
	runes := len([]rune(label))
	if zh {
		if runes <= 3 {
			return 54
		}
		if runes <= 5 {
			return 72
		}
		return 88
	}
	if runes <= 8 {
		return 64
	}
	if runes <= 14 {
		return 88
	}
	return 108
}

var dialogProc = syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 0x0110: // WM_INITDIALOG
		stylePanel(hwnd, lp)
	case 0x0005: // WM_SIZE (including DPI changes)
		roundPanel(hwnd)
	case 0x000f: // WM_PAINT
		paintDialogFrame(hwnd)
		return 1
	case 0x0014: // WM_ERASEBKGND (WM_PAINT fills the client area)
		return 1
	case 0x0318: // WM_PRINTCLIENT
		if wp != 0 {
			paintDialogDC(hwnd, wp)
			return 1
		}
	case 0x0136, 0x0138: // WM_CTLCOLORDLG, WM_CTLCOLORSTATIC
		return panelBrush(hwnd, wp, lp)
	case 0x002b: // WM_DRAWITEM
		if lp != 0 {
			var it drawItem
			rtlMoveMemory.Call(uintptr(unsafe.Pointer(&it)), lp, unsafe.Sizeof(it))
			paintItem(&it)
			return 1
		}
	case 0x0111: // WM_COMMAND
		id := wp & 0xffff
		if wp>>16 == 0 && (id == idFold || id == idLeft || id == idRight || id == idExtra || id == idJump || id == 2) {
			postMessage.Call(hwnd, wmAction, id, 0)
			return 1
		}
	case 0x0010: // WM_CLOSE: leave a way to reopen the guide.
		postMessage.Call(hwnd, wmAction, 2, 0)
		return 1
	}
	return 0
})
