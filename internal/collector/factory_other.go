//go:build !linux && !windows

package collector

import "runtime"

// New returns a graceful fallback Provider on operating systems without a
// dedicated collector yet (e.g., macOS / darwin can add factory_darwin.go).
func New() Provider {
	return NewUnsupportedCollector(runtime.GOOS)
}

func isProtectedSystemPID(pid int) bool {
	return pid <= 1
}
