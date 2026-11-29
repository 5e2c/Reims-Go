//go:build !windows

package host

type mouseWheelHook struct{}

func startMouseWheelHook(_ *InputService) (*mouseWheelHook, error) {
	return &mouseWheelHook{}, nil
}

func (h *mouseWheelHook) Close() {}
