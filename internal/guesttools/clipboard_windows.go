//go:build windows

package guesttools

import (
	"fmt"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	user32                         = syscall.NewLazyDLL("user32.dll")
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procEmptyClipboard             = user32.NewProc("EmptyClipboard")
	procGetClipboardData           = user32.NewProc("GetClipboardData")
	procSetClipboardData           = user32.NewProc("SetClipboardData")
	procIsClipboardFormatAvail     = user32.NewProc("IsClipboardFormatAvailable")
	procGetClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")
	procRegisterClipboardFormatW   = user32.NewProc("RegisterClipboardFormatW")

	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procGlobalAlloc  = kernel32.NewProc("GlobalAlloc")
	procGlobalFree   = kernel32.NewProc("GlobalFree")
	procGlobalLock   = kernel32.NewProc("GlobalLock")
	procGlobalUnlock = kernel32.NewProc("GlobalUnlock")
	procGlobalSize   = kernel32.NewProc("GlobalSize")
	procRtlMoveMem   = kernel32.NewProc("RtlMoveMemory")

	pngFormatOnce sync.Once
	pngFormatID   uintptr
)

const (
	cfDIB         = 8
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

type OSClipboard struct{}

func registerPNGFormat() uintptr {
	pngFormatOnce.Do(func() {
		p, err := syscall.UTF16PtrFromString("PNG")
		if err != nil {
			return
		}
		id, _, _ := procRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(p)))
		pngFormatID = id
	})
	return pngFormatID
}

func (OSClipboard) SequenceNumber() uint32 {
	r, _, _ := procGetClipboardSequenceNumber.Call()
	return uint32(r)
}

func openClipboardWithRetry() error {
	var lastErr error
	for i := 0; i < 5; i++ {
		r, _, err := procOpenClipboard.Call(0)
		if r != 0 {
			return nil
		}
		lastErr = err
		time.Sleep(15 * time.Millisecond)
	}
	return fmt.Errorf("OpenClipboard: %w", lastErr)
}

func readClipboardRawLocked(format uintptr, maxBytes int) ([]byte, error) {
	h, _, err := procGetClipboardData.Call(format)
	if h == 0 {
		return nil, fmt.Errorf("GetClipboardData(%d): %w", format, err)
	}
	sz, _, _ := procGlobalSize.Call(h)
	if sz == 0 {
		return nil, nil
	}
	if int(sz) > maxBytes {
		return nil, fmt.Errorf("clipboard data (%d bytes) exceeds limit", sz)
	}
	ptr, _, err := procGlobalLock.Call(h)
	if ptr == 0 {
		return nil, fmt.Errorf("GlobalLock: %w", err)
	}
	defer procGlobalUnlock.Call(h)

	buf := make([]byte, int(sz))
	procRtlMoveMem.Call(uintptr(unsafe.Pointer(&buf[0])), ptr, sz)
	return buf, nil
}

func setClipboardRawLocked(format uintptr, data []byte) error {
	if len(data) == 0 {
		return nil
	}
	hMem, _, err := procGlobalAlloc.Call(gmemMoveable, uintptr(len(data)))
	if hMem == 0 {
		return fmt.Errorf("GlobalAlloc: %w", err)
	}
	ptr, _, err := procGlobalLock.Call(hMem)
	if ptr == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("GlobalLock: %w", err)
	}
	procRtlMoveMem.Call(ptr, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	procGlobalUnlock.Call(hMem)

	if r, _, err := procSetClipboardData.Call(format, hMem); r == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("SetClipboardData(%d): %w", format, err)
	}
	return nil
}

// ReadText reads UTF-8 text from the Windows clipboard, normalizing CRLF to LF
// for macOS guests. Returns ("", nil) when the clipboard has no text.
func (OSClipboard) ReadText() (string, error) {
	avail, _, _ := procIsClipboardFormatAvail.Call(cfUnicodeText)
	if avail == 0 {
		return "", nil
	}
	if err := openClipboardWithRetry(); err != nil {
		return "", err
	}
	defer procCloseClipboard.Call()
	return readUnicodeTextLocked()
}

func readUnicodeTextLocked() (string, error) {
	h, _, err := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", fmt.Errorf("GetClipboardData: %w", err)
	}
	sz, _, _ := procGlobalSize.Call(h)
	if sz < 2 {
		return "", nil
	}
	ptr, _, err := procGlobalLock.Call(h)
	if ptr == 0 {
		return "", fmt.Errorf("GlobalLock: %w", err)
	}
	defer procGlobalUnlock.Call(h)

	maxWords := int(sz / 2)
	if maxWords > MaxClipboardBytes/2 {
		maxWords = MaxClipboardBytes / 2
	}
	words := make([]uint16, maxWords)
	procRtlMoveMem.Call(uintptr(unsafe.Pointer(&words[0])), ptr, uintptr(maxWords*2))
	n := 0
	for n < len(words) && words[n] != 0 {
		n++
	}
	s := string(utf16.Decode(words[:n]))
	return strings.ReplaceAll(s, "\r\n", "\n"), nil
}

// Read inspects the Windows clipboard and returns either UTF-8 text or a PNG image.
func (OSClipboard) Read() (ClipPayload, error) {
	hasText, _, _ := procIsClipboardFormatAvail.Call(cfUnicodeText)
	pngFmt := registerPNGFormat()
	var hasPNG uintptr
	if pngFmt != 0 {
		hasPNG, _, _ = procIsClipboardFormatAvail.Call(pngFmt)
	}
	hasDIB, _, _ := procIsClipboardFormatAvail.Call(cfDIB)

	if hasText == 0 && hasPNG == 0 && hasDIB == 0 {
		return ClipPayload{Kind: ClipEmpty}, nil
	}
	if err := openClipboardWithRetry(); err != nil {
		return ClipPayload{}, err
	}
	defer procCloseClipboard.Call()

	if hasText != 0 {
		text, err := readUnicodeTextLocked()
		if err != nil {
			return ClipPayload{}, err
		}
		return ClipPayload{Kind: ClipText, Data: []byte(text)}, nil
	}
	if hasPNG != 0 {
		if raw, err := readClipboardRawLocked(pngFmt, MaxClipboardBytes); err == nil && IsPNG(raw) {
			return ClipPayload{Kind: ClipPNG, Data: raw}, nil
		}
	}
	if hasDIB != 0 {
		raw, err := readClipboardRawLocked(cfDIB, MaxClipboardBytes*4)
		if err != nil {
			return ClipPayload{}, err
		}
		pngBytes, err := DecodeDIBToPNG(raw)
		if err != nil {
			return ClipPayload{}, err
		}
		if len(pngBytes) > MaxClipboardBytes {
			return ClipPayload{}, fmt.Errorf("encoded PNG (%d bytes) exceeds clipboard limit", len(pngBytes))
		}
		return ClipPayload{Kind: ClipPNG, Data: pngBytes}, nil
	}
	return ClipPayload{Kind: ClipEmpty}, nil
}

// WriteText writes UTF-8 text to the Windows clipboard as CF_UNICODETEXT
// (normalizing bare LF to CRLF for Windows apps).
func (OSClipboard) WriteText(text string) error {
	if len(text) > MaxClipboardBytes {
		return fmt.Errorf("clipboard payload exceeds %d bytes", MaxClipboardBytes)
	}
	norm := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
	u16 := utf16.Encode([]rune(norm))
	u16 = append(u16, 0)
	byteLen := uintptr(len(u16) * 2)

	if err := openClipboardWithRetry(); err != nil {
		return err
	}
	defer procCloseClipboard.Call()

	if r, _, err := procEmptyClipboard.Call(); r == 0 {
		return fmt.Errorf("EmptyClipboard: %w", err)
	}
	hMem, _, err := procGlobalAlloc.Call(gmemMoveable, byteLen)
	if hMem == 0 {
		return fmt.Errorf("GlobalAlloc: %w", err)
	}
	ptr, _, err := procGlobalLock.Call(hMem)
	if ptr == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("GlobalLock: %w", err)
	}
	procRtlMoveMem.Call(ptr, uintptr(unsafe.Pointer(&u16[0])), byteLen)
	procGlobalUnlock.Call(hMem)

	if r, _, err := procSetClipboardData.Call(cfUnicodeText, hMem); r == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("SetClipboardData: %w", err)
	}
	return nil
}

// WritePNG writes a PNG image to the Windows clipboard in both native "PNG"
// and universal 32-bit CF_DIB formats.
func (OSClipboard) WritePNG(pngBytes []byte) error {
	if len(pngBytes) == 0 || len(pngBytes) > MaxClipboardBytes {
		return fmt.Errorf("clipboard PNG size %d out of bounds", len(pngBytes))
	}
	dib, err := EncodePNGToDIB(pngBytes)
	if err != nil {
		return err
	}
	if err := openClipboardWithRetry(); err != nil {
		return err
	}
	defer procCloseClipboard.Call()

	if r, _, err := procEmptyClipboard.Call(); r == 0 {
		return fmt.Errorf("EmptyClipboard: %w", err)
	}
	if pngFmt := registerPNGFormat(); pngFmt != 0 {
		_ = setClipboardRawLocked(pngFmt, pngBytes)
	}
	return setClipboardRawLocked(cfDIB, dib)
}
