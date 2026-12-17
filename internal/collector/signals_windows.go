//go:build windows

package collector

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/shirou/gopsutil/v4/process"
	"golang.org/x/sys/windows"
)

var (
	modUser32                    = windows.NewLazySystemDLL("user32.dll")
	procEnumWindows              = modUser32.NewProc("EnumWindows")
	procGetWindowThreadProcessId = modUser32.NewProc("GetWindowThreadProcessId")
	procPostMessageW             = modUser32.NewProc("PostMessageW")

	wmCloseMu     sync.Mutex
	wmClosePID    uint32
	wmCloseCount  int
	wmCloseCbOnce sync.Once
	wmCloseCbPtr  uintptr
)

const wmCloseMsg = 0x0010

func enumWindowsCloseCallback(hwnd uintptr, _ uintptr) uintptr {
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == wmClosePID && pid != 0 {
		r, _, _ := procPostMessageW.Call(hwnd, wmCloseMsg, 0, 0)
		if r != 0 {
			wmCloseCount++
		}
	}
	return 1 // continue enumeration
}

func postWMCloseToPID(pid int) int {
	if procEnumWindows.Find() != nil || procGetWindowThreadProcessId.Find() != nil || procPostMessageW.Find() != nil {
		return 0
	}
	wmCloseCbOnce.Do(func() {
		wmCloseCbPtr = windows.NewCallback(enumWindowsCloseCallback)
	})

	wmCloseMu.Lock()
	defer wmCloseMu.Unlock()
	wmClosePID = uint32(pid)
	wmCloseCount = 0
	procEnumWindows.Call(wmCloseCbPtr, 0)
	return wmCloseCount
}

// SendSignal translates vtop process control actions to native Windows primitives:
//   - SigKILL -> TerminateProcess (forced termination)
//   - SigTERM -> WM_CLOSE to top-level windows owned by PID (graceful close)
//   - SigSTOP -> NtSuspendProcess
//   - SigCONT -> NtResumeProcess
//   - Other signals -> explicit unsupported message
func (c *WindowsCollector) SendSignal(pid int, sig Signal) ActionResult {
	if res, ok := validateSignalTarget(pid, sig, c.selfPIDFunc()); !ok {
		return res
	}

	ctx := context.Background()
	proc, err := process.NewProcessWithContext(ctx, int32(pid))
	if err != nil {
		return mapWindowsSignalError(pid, sig, err)
	}

	switch sig {
	case SigKILL:
		if err := proc.KillWithContext(ctx); err != nil {
			return mapWindowsSignalError(pid, sig, err)
		}
		return ActionResult{
			PID:     pid,
			Signal:  sig,
			Success: true,
			Message: fmt.Sprintf("Terminated PID %d (%s)", pid, sig.Name()),
		}

	case SigTERM:
		sent := postWMCloseToPID(pid)
		if sent > 0 {
			return ActionResult{
				PID:     pid,
				Signal:  sig,
				Success: true,
				Message: fmt.Sprintf("Sent graceful close (WM_CLOSE) to PID %d", pid),
			}
		}
		return ActionResult{
			PID:     pid,
			Signal:  sig,
			Success: false,
			Message: fmt.Sprintf("PID %d has no window for graceful close; use K (SIGKILL) to force terminate", pid),
		}

	case SigSTOP:
		if err := proc.SuspendWithContext(ctx); err != nil {
			return mapWindowsSignalError(pid, sig, err)
		}
		return ActionResult{
			PID:     pid,
			Signal:  sig,
			Success: true,
			Message: fmt.Sprintf("Suspended PID %d", pid),
		}

	case SigCONT:
		if err := proc.ResumeWithContext(ctx); err != nil {
			return mapWindowsSignalError(pid, sig, err)
		}
		return ActionResult{
			PID:     pid,
			Signal:  sig,
			Success: true,
			Message: fmt.Sprintf("Resumed PID %d", pid),
		}

	default:
		return ActionResult{
			PID:     pid,
			Signal:  sig,
			Success: false,
			Message: fmt.Sprintf("%s is not supported on Windows", sig.Name()),
		}
	}
}

func mapWindowsSignalError(pid int, sig Signal, err error) ActionResult {
	switch {
	case errors.Is(err, process.ErrorProcessNotRunning), errors.Is(err, windows.ERROR_INVALID_PARAMETER):
		return ActionResult{
			PID:     pid,
			Signal:  sig,
			Success: false,
			Message: fmt.Sprintf("PID %d no longer exists", pid),
		}
	case errors.Is(err, windows.ERROR_ACCESS_DENIED):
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
