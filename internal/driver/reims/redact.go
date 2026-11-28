package reims

import "regexp"

var (
	reLogMac    = regexp.MustCompile(`(?i)\bmac\s+[0-9a-f]{2}(?::[0-9a-f]{2}){5}\b`)
	reLogSerial = regexp.MustCompile(`(?i)\bserial\s+[A-Z0-9]{8,}\b`)
)

// RedactLogLine removes MAC addresses and SMBIOS serial numbers before lines
// are emitted to the activity log panel (docs/shell-design.md §3).
func RedactLogLine(line string) string {
	line = reLogMac.ReplaceAllString(line, "mac [redacted]")
	line = reLogSerial.ReplaceAllString(line, "serial [redacted]")
	return line
}
