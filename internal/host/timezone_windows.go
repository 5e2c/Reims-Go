package host

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	icu                     = windows.NewLazySystemDLL("icu.dll")
	icuDefaultTimezone      = icu.NewProc("ucal_getDefaultTimeZone")
	icuTimezoneForWindowsID = icu.NewProc("ucal_getTimeZoneIDForWindowsID")
	getDynamicTimezone      = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetDynamicTimeZoneInformation")
)

var initialWindowsTimezone struct {
	sync.Once
	key  [128]uint16
	iana string
}

type dynamicTimezoneInformation struct {
	Bias                        int32
	StandardName                [32]uint16
	StandardDate                windows.Systemtime
	StandardBias                int32
	DaylightName                [32]uint16
	DaylightDate                windows.Systemtime
	DaylightBias                int32
	TimeZoneKeyName             [128]uint16
	DynamicDaylightTimeDisabled uint8
}

func DetectHostTimezone() string {
	var buf [65]uint16
	var status int32

	var info dynamicTimezoneInformation
	result, _, _ := getDynamicTimezone.Call(uintptr(unsafe.Pointer(&info)))
	// ICU caches the default zone for the process. Use the live Windows key
	// for lookups if the system setting has changed since the first probe.
	initialWindowsTimezone.Do(func() {
		initialWindowsTimezone.key = info.TimeZoneKeyName
		if icuDefaultTimezone.Find() == nil {
			n, _, _ := icuDefaultTimezone.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&status)))
			initialWindowsTimezone.iana = readICUTimezone(buf[:], int32(n), status)
		}
	})
	if initialWindowsTimezone.key == info.TimeZoneKeyName && initialWindowsTimezone.iana != "" {
		return initialWindowsTimezone.iana
	}
	if uint32(result) == 0xffffffff {
		return ""
	}
	if icuTimezoneForWindowsID.Find() == nil {
		status = 0
		n, _, _ := icuTimezoneForWindowsID.Call(uintptr(unsafe.Pointer(&info.TimeZoneKeyName[0])), uintptr(^uint32(0)), 0,
			uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&status)))
		if tz := readICUTimezone(buf[:], int32(n), status); tz != "" {
			return tz
		}
	}
	tz := windowsIANATimezones[windows.UTF16ToString(info.TimeZoneKeyName[:])]
	if ValidateIANATimezone(tz) {
		return tz
	}
	return ""
}

func readICUTimezone(buf []uint16, n, status int32) string {
	if status > 0 || n <= 0 || int(n) >= len(buf) {
		return ""
	}
	tz := windows.UTF16ToString(buf[:n])
	if tz == "Etc/Unknown" || !ValidateIANATimezone(tz) {
		return ""
	}
	return tz
}
