//go:build linux

package collector

// New returns the native metrics Provider for the current operating system (Linux).
func New() Provider {
	return NewLinuxCollector()
}

func isProtectedSystemPID(pid int) bool {
	return pid <= 1
}
