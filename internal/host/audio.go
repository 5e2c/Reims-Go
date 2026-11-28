package host

// AudioInfo summarizes host audio playback and recording devices detected via
// the same OS primitives upstream reims-ctl checks (Windows waveOut/waveIn).
// Upstream reims-ctl (3731afd, qemu.rs:635-690) routes QEMU DirectSound to
// `none` when no output device exists, and routes the VM microphone alone to
// `none` (silence) when no recording device exists.
type AudioInfo struct {
	OutputCount    int      `json:"output_count"`
	InputCount     int      `json:"input_count"`
	OutputDevices  []string `json:"output_devices,omitempty"`
	InputDevices   []string `json:"input_devices,omitempty"`
	DefaultBackend string   `json:"default_backend,omitempty"`
}
