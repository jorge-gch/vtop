//go:build windows

package collector

import (
	"context"
	"os"
	"sync"
	"time"
)

type winProcCPUSample struct {
	cpuSec       float64
	createTimeMs int64
	at           time.Time
}

// WindowsCollector gathers real-time system metrics on Windows using gopsutil/v4
// combined with lightweight Win32 API calls where needed.
type WindowsCollector struct {
	nowFunc     func() time.Time
	selfPIDFunc func() int

	cpuMu        sync.Mutex
	prevTotalCPU *winCPUSample
	prevCoreCPU  map[int]winCPUSample

	staticMu      sync.RWMutex
	cachedModel   string
	cachedPhys    *int
	cachedLogical int
	cachedMaxMHz  float64
	staticLoaded  bool

	procMu      sync.Mutex
	prevProcCPU map[int]winProcCPUSample

	netRates *netRateTracker
}

// WindowsOption customizes a WindowsCollector (primarily for testing).
type WindowsOption func(*WindowsCollector)

// WithWindowsNowFunc overrides the wall clock function.
func WithWindowsNowFunc(fn func() time.Time) WindowsOption {
	return func(c *WindowsCollector) {
		if fn != nil {
			c.nowFunc = fn
		}
	}
}

// WithWindowsSelfPIDFunc overrides the current process PID lookup.
func WithWindowsSelfPIDFunc(fn func() int) WindowsOption {
	return func(c *WindowsCollector) {
		if fn != nil {
			c.selfPIDFunc = fn
		}
	}
}

// NewWindowsCollector creates a ready-to-use Windows metrics collector.
func NewWindowsCollector(opts ...WindowsOption) *WindowsCollector {
	c := &WindowsCollector{
		nowFunc:     time.Now,
		selfPIDFunc: os.Getpid,
		prevCoreCPU: make(map[int]winCPUSample),
		prevProcCPU: make(map[int]winProcCPUSample),
		netRates:    newNetRateTracker(),
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Dashboard collects system, CPU, memory, disks, and network interface rates
// concurrently using the shared Dashboard fan-out helper.
func (c *WindowsCollector) Dashboard(ctx context.Context) DashboardSnapshot {
	return collectDashboard(
		ctx,
		c.SystemInfo,
		c.CPUInfo,
		c.MemoryInfo,
		c.DiskUsage,
		c.netInterfaceStats,
	)
}
