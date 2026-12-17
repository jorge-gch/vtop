//go:build windows

package collector

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWindowsCollectorSignalGuards(t *testing.T) {
	c := NewWindowsCollector(WithWindowsSelfPIDFunc(func() int { return 500 }))

	if res := c.SendSignal(0, SigTERM); res.Success || res.Message != "Invalid PID" {
		t.Errorf("PID 0: %+v", res)
	}
	if res := c.SendSignal(500, SigKILL); res.Success || res.Message != "Refusing to signal vtop itself" {
		t.Errorf("self PID: %+v", res)
	}
	if res := c.SendSignal(os.Getpid()+999999, SigHUP); res.Success {
		t.Errorf("expected failure for missing PID / unsupported SIGHUP: %+v", res)
	}
}

func TestWindowsCollectorCancelledContext(t *testing.T) {
	c := NewWindowsCollector()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	sys := c.SystemInfo(ctx)
	if sys.Hostname == "" || sys.Architecture == "" {
		t.Errorf("expected fallback host/arch on cancelled ctx: %+v", sys)
	}
	cpu := c.CPUInfo(ctx)
	if cpu.LogicalCores < 1 || !cpu.Breakdown.IOWaitUnavailable {
		t.Errorf("unexpected cancelled CPUInfo: %+v", cpu)
	}
	mem := c.MemoryInfo(ctx)
	if mem.RAM != nil || mem.Swap != nil {
		t.Errorf("expected empty MemoryInfo on cancelled ctx: %+v", mem)
	}
	if disks := c.DiskUsage(ctx); len(disks) != 0 {
		t.Errorf("expected empty disks on cancelled ctx: %+v", disks)
	}
	if procs := c.Processes(ctx); len(procs) != 0 {
		t.Errorf("expected empty processes on cancelled ctx: %+v", procs)
	}
}

func TestRealWindowsSystemIntegration(t *testing.T) {
	c := NewWindowsCollector()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Prime CPU counters.
	_ = c.CPUInfo(ctx)
	time.Sleep(150 * time.Millisecond)

	dash := c.Dashboard(ctx)
	if dash.System.Hostname == "" || dash.System.Kernel == "" {
		t.Errorf("expected real hostname and kernel, got %+v", dash.System)
	}
	if dash.System.LoadAverage != nil {
		t.Errorf("expected nil LoadAverage on Windows, got %+v", dash.System.LoadAverage)
	}
	if dash.CPU.LogicalCores < 1 {
		t.Errorf("expected >= 1 logical cores, got %d", dash.CPU.LogicalCores)
	}
	if dash.CPU.Temperature != nil {
		t.Errorf("expected nil CPU temperature on Windows, got %+v", dash.CPU.Temperature)
	}
	if !dash.CPU.Breakdown.IOWaitUnavailable {
		t.Errorf("expected IOWaitUnavailable=true on Windows")
	}
	if dash.Memory.RAM == nil || dash.Memory.RAM.TotalBytes == 0 {
		t.Errorf("expected real RAM info, got %+v", dash.Memory.RAM)
	} else if !dash.Memory.RAM.BuffersUnavailable || !dash.Memory.RAM.FreeUnavailable {
		t.Errorf("expected BuffersUnavailable and FreeUnavailable on Windows, got %+v", dash.Memory.RAM)
	}
	if len(dash.Disks) == 0 {
		t.Errorf("expected at least one mounted disk on Windows")
	}

	procs := c.Processes(ctx)
	if len(procs) == 0 {
		t.Fatalf("expected at least one running process on Windows")
	}

	selfPID := os.Getpid()
	details, ok := c.ProcessDetails(ctx, selfPID)
	if !ok || details == nil || details.PID != selfPID {
		t.Errorf("expected ProcessDetails for self PID %d, got ok=%v details=%+v", selfPID, ok, details)
	}

	// Verify SIGHUP reports unsupported cleanly on a real PID.
	res := c.SendSignal(selfPID+1, SigHUP)
	if res.Success && !strings.Contains(res.Message, "not supported") {
		t.Errorf("unexpected SIGHUP result: %+v", res)
	}

	netInfo := c.NetworkInfo(ctx)
	if netInfo.Error != "" {
		t.Logf("network info reported: %s", netInfo.Error)
	}
}
