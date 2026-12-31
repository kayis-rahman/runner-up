//go:build !linux

package coordinator

// hideProcess does nothing: only Linux's /proc is closed here.
func hideProcess() error { return nil }
