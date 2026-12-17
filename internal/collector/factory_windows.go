//go:build windows

package collector

// New returns the native metrics Provider for the current operating system (Windows).
func New() Provider {
	return NewWindowsCollector()
}

func isProtectedSystemPID(pid int) bool {
	// PID 0 (System Idle Process) and PID 4 (NT Kernel System) are protected Windows PIDs.
	return pid <= 4
}
