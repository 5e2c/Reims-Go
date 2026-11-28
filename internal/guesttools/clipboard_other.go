//go:build !windows

package guesttools

import "sync"

type OSClipboard struct {
	mu   sync.Mutex
	text string
}

func (c *OSClipboard) ReadText() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.text, nil
}

func (c *OSClipboard) WriteText(text string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.text = text
	return nil
}
