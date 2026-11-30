//go:build !windows

package host

import "github.com/Nwflower/reims-go/internal/i18n"

func CheckMissingLocaleFonts(locale string) string {
	return ""
}

func CheckMissingLocaleFontsForUI(targetLocale string, uiLocale i18n.Locale) string {
	return ""
}
