//go:build linux

package collector

import (
	"errors"
	"fmt"
	"syscall"
)

func toSyscallSignal(sig Signal) (syscall.Signal, bool) {
	switch sig {
	case SigTERM:
		return syscall.SIGTERM, true
	case SigKILL:
		return syscall.SIGKILL, true
	case SigHUP:
		return syscall.SIGHUP, true
	case SigSTOP:
		return syscall.SIGSTOP, true
	case SigCONT:
		return syscall.SIGCONT, true
	default:
		return 0, false
	}
}

// SendSignal delivers a POSIX signal to pid with safety guards:
// invalid PIDs (<= 0) and vtop's own PID are always rejected.
func (c *LinuxCollector) SendSignal(pid int, sig Signal) ActionResult {
	if res, ok := validateSignalTarget(pid, sig, c.selfPIDFunc()); !ok {
		return res
	}

	sysSig, ok := toSyscallSignal(sig)
	if !ok {
		return ActionResult{
			PID:     pid,
			Signal:  sig,
			Success: false,
			Message: fmt.Sprintf("Unsupported signal %s", sig.Name()),
		}
	}

	err := c.killFunc(pid, sysSig)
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
