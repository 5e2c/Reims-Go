//go:build !windows

package app

func hasQQProtocolHandler() bool {
	return false
}

func launchQQProtocol(string) error {
	return errQQNotInstalled
}
