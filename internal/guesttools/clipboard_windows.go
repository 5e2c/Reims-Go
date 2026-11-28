//go:build windows

package guesttools

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	user32                     = syscall.NewLazyDLL("user32.dll")
	procOpenClipboard          = user32.NewProc("OpenClipboard")
	procCloseClipboard         = user32.NewProc("CloseClipboard")
	procEmptyClipboard         = user32.NewProc("EmptyClipboard")
	procGetClipboardData       = user32.NewProc("GetClipboardData")
	procSetClipboardData       = user32.NewProc("SetClipboardData")
	procIsClipboardFormatAvail = user32.NewProc("IsClipboardFormatAvailable")

	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procGlobalAlloc  = kernel32.NewProc("GlobalAlloc")
	procGlobalFree   = kernel32.NewProc("GlobalFree")
	procGlobalLock   = kernel32.NewProc("GlobalLock")
	procGlobalUnlock = kernel32.NewProc("GlobalUnlock")
	procGlobalSize   = kernel32.NewProc("GlobalSize")
	procRtlMoveMem   = kernel32.NewProc("RtlMoveMemory")
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

type OSClipboard struct{}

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
