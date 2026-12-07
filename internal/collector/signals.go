package collector

import (
	"errors"
	"fmt"
	"syscall"
)

// SendSignal delivers a POSIX signal to pid with safety guards:
// invalid PIDs (<= 0) and vtop's own PID are always rejected.
func (c *LinuxCollector) SendSignal(pid int, sig Signal) ActionResult {
	if pid <= 0 {
		return ActionResult{
			PID:     pid,
			Signal:  sig,
			Success: false,
			Message: "Invalid PID",
		}
	}
	if pid == c.selfPIDFunc() {
		return ActionResult{
			PID:     pid,
			Signal:  sig,
			Success: false,
			Message: "Refusing to signal vtop itself",
		}
	}

	err := c.killFunc(pid, syscall.Signal(sig))
	if err != nil {
		switch {
		case errors.Is(err, syscall.ESRCH):
			return ActionResult{
				PID:     pid,
				Signal:  sig,
				Success: false,
				Message: fmt.Sprintf("PID %d no longer exists", pid),
			}
		case errors.Is(err, syscall.EPERM):
			return ActionResult{
				PID:     pid,
				Signal:  sig,
				Success: false,
				Message: fmt.Sprintf("Permission denied for PID %d", pid),
			}
		default:
			return ActionResult{
				PID:     pid,
				Signal:  sig,
				Success: false,
				Message: err.Error(),
			}
		}
	}

	return ActionResult{
		PID:     pid,
		Signal:  sig,
		Success: true,
		Message: fmt.Sprintf("Sent %s to PID %d", sig.Name(), pid),
	}
}
