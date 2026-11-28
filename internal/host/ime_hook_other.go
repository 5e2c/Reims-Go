//go:build !windows

package host

// IMEBridge is a no-op stub on non-Windows hosts.
type IMEBridge struct{}

func StartIMEBridge(onText func(target IMETarget, text string)) (*IMEBridge, error) {
	return &IMEBridge{}, nil
}

func (b *IMEBridge) SetTargets(targets []IMETarget) {}
func (b *IMEBridge) SetEnabled(enabled bool)        {}
func (b *IMEBridge) Close()                         {}
