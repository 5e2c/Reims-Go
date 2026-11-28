//go:build !windows

package guesttools

import "sync"

type OSClipboard struct {
	mu   sync.Mutex
	kind ClipKind
	data []byte
	seq  uint32
}

func (c *OSClipboard) SequenceNumber() uint32 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.seq
}

func (c *OSClipboard) ReadText() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.kind != ClipText {
		return "", nil
	}
	return string(c.data), nil
}

func (c *OSClipboard) WriteText(text string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.kind = ClipText
	c.data = []byte(text)
	c.seq++
	return nil
}

func (c *OSClipboard) Read() (ClipPayload, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cp := make([]byte, len(c.data))
	copy(cp, c.data)
	return ClipPayload{Kind: c.kind, Data: cp}, nil
}

func (c *OSClipboard) WritePNG(pngBytes []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.kind = ClipPNG
	c.data = append([]byte(nil), pngBytes...)
	c.seq++
	return nil
}
