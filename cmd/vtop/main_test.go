package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jorge-gch/vtop/internal/collector"
	"github.com/jorge-gch/vtop/internal/config"
	"github.com/jorge-gch/vtop/internal/tui"
)

type stubProvider struct{}

func (stubProvider) SystemInfo(context.Context) collector.SystemInfo {
	return collector.SystemInfo{Hostname: "cli-host", Kernel: "6.8.0"}
}
func (stubProvider) CPUInfo(context.Context) collector.CPUInfo {
	return collector.CPUInfo{TotalPercent: 22.5, LogicalCores: 4}
}
func (stubProvider) MemoryInfo(context.Context) collector.MemoryInfo {
	return collector.MemoryInfo{RAM: &collector.RAMInfo{TotalBytes: 8 << 30, UsedBytes: 4 << 30, Percent: 50}}
}
func (stubProvider) DiskUsage(context.Context) []collector.DiskUsage { return nil }
func (stubProvider) Processes(context.Context) []collector.ProcessInfo {
	return []collector.ProcessInfo{{PID: 1, Name: "init", Status: "sleeping"}}
}
func (stubProvider) ProcessDetails(context.Context, int) (*collector.ProcessDetails, bool) {
	return nil, false
}
func (stubProvider) NetworkInfo(context.Context) collector.NetworkInfo {
	return collector.NetworkInfo{}
}
func (stubProvider) Dashboard(ctx context.Context) collector.DashboardSnapshot {
	return collector.DashboardSnapshot{
		System: (stubProvider{}).SystemInfo(ctx),
		CPU:    (stubProvider{}).CPUInfo(ctx),
		Memory: (stubProvider{}).MemoryInfo(ctx),
	}
}
func (stubProvider) SendSignal(pid int, sig collector.Signal) collector.ActionResult {
	return collector.ActionResult{PID: pid, Signal: sig, Success: true, Message: "ok"}
}

func TestCLIVersionAndHelp(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{"--version"}, &out, &errBuf, stubProvider{}, func(tui.Model) error { return nil })
	if code != 0 {
		t.Fatalf("--version exit = %d", code)
	}
	if !strings.Contains(out.String(), "vtop "+config.Version) {
		t.Errorf("unexpected version output: %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	code = run([]string{"--help"}, &out, &errBuf, stubProvider{}, func(tui.Model) error { return nil })
	if code != 0 {
		t.Fatalf("--help exit = %d", code)
	}
	if !strings.Contains(errBuf.String(), "--interval") {
		t.Errorf("expected help text, got: %q", errBuf.String())
	}
}

func TestCLIIntervalValidationAndLaunch(t *testing.T) {
	var out, errBuf bytes.Buffer
	launched := false
	code := run([]string{"-i", "5", "-s", "cpu", "-t", "ocean"}, &out, &errBuf, stubProvider{}, func(m tui.Model) error {
		launched = true
		return nil
	})
	if code != 0 || !launched {
		t.Fatalf("expected launch success, code=%d launched=%v stderr=%s", code, launched, errBuf.String())
	}

	// Negative interval rejected with exit code 2.
	errBuf.Reset()
	code = run([]string{"--interval", "-1"}, &out, &errBuf, stubProvider{}, func(tui.Model) error { return nil })
	if code != 2 {
		t.Fatalf("negative interval exit = %d, want 2", code)
	}

	// Invalid section rejected.
	errBuf.Reset()
	code = run([]string{"--section", "invalid"}, &out, &errBuf, stubProvider{}, func(tui.Model) error { return nil })
	if code != 2 {
		t.Fatalf("invalid section exit = %d, want 2", code)
	}
}

func TestCLIJSONSnapshot(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{"--json"}, &out, &errBuf, stubProvider{}, func(tui.Model) error {
		t.Fatal("launcher should not be called in --json mode")
		return nil
	})
	if code != 0 {
		t.Fatalf("--json exit = %d stderr=%s", code, errBuf.String())
	}
	var snap collector.FullSnapshot
	if err := json.Unmarshal(out.Bytes(), &snap); err != nil {
		t.Fatalf("invalid JSON output: %v\n%s", err, out.String())
	}
	if snap.System.Hostname != "cli-host" || len(snap.Processes) != 1 {
		t.Errorf("unexpected JSON snapshot: %+v", snap)
	}
}
