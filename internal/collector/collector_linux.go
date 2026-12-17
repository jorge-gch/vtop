//go:build linux

package collector

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const defaultClockTicks = 100.0 // Standard Linux USER_HZ (sysconf(_SC_CLK_TCK))

type cpuTickSample struct {
	user, nice, system, idle, iowait, irq, softirq, steal uint64
}

func (c cpuTickSample) total() uint64 {
	return c.user + c.nice + c.system + c.idle + c.iowait + c.irq + c.softirq + c.steal
}

func (c cpuTickSample) idleTotal() uint64 {
	return c.idle + c.iowait
}

type procCPUSample struct {
	ticks uint64
	at    time.Time
}

// LinuxCollector gathers real system data from Linux /proc, /sys, and /etc.
// All root paths and syscalls are injectable for deterministic unit tests.
type LinuxCollector struct {
	procRoot string
	sysRoot  string
	etcRoot  string

	nowFunc     func() time.Time
	statfsFunc  func(path string, buf *syscall.Statfs_t) error
	killFunc    func(pid int, sig syscall.Signal) error
	selfPIDFunc func() int
	clkTck      float64
	pageSize    uint64

	cpuMu        sync.Mutex
	prevTotalCPU *cpuTickSample
	prevCoreCPU  map[int]cpuTickSample

	procMu      sync.Mutex
	prevProcCPU map[int]procCPUSample

	netRates *netRateTracker

	userMu     sync.RWMutex
	userCache  map[int]string
	userLoaded bool
}

// Option customizes a LinuxCollector (primarily for testing).
type Option func(*LinuxCollector)

// WithRoots overrides /proc, /sys, and /etc root directories.
func WithRoots(procRoot, sysRoot, etcRoot string) Option {
	return func(c *LinuxCollector) {
		if procRoot != "" {
			c.procRoot = procRoot
		}
		if sysRoot != "" {
			c.sysRoot = sysRoot
		}
		if etcRoot != "" {
			c.etcRoot = etcRoot
		}
	}
}

// WithNowFunc overrides the wall clock function.
func WithNowFunc(fn func() time.Time) Option {
	return func(c *LinuxCollector) {
		if fn != nil {
			c.nowFunc = fn
		}
	}
}

// WithKillFunc overrides the signal delivery function.
func WithKillFunc(fn func(pid int, sig syscall.Signal) error) Option {
	return func(c *LinuxCollector) {
		if fn != nil {
			c.killFunc = fn
		}
	}
}

// WithSelfPIDFunc overrides the current process PID lookup.
func WithSelfPIDFunc(fn func() int) Option {
	return func(c *LinuxCollector) {
		if fn != nil {
			c.selfPIDFunc = fn
		}
	}
}

// WithStatfsFunc overrides filesystem usage queries.
func WithStatfsFunc(fn func(path string, buf *syscall.Statfs_t) error) Option {
	return func(c *LinuxCollector) {
		if fn != nil {
			c.statfsFunc = fn
		}
	}
}

// NewLinuxCollector creates a ready-to-use Linux metrics collector.
func NewLinuxCollector(opts ...Option) *LinuxCollector {
	ps := os.Getpagesize()
	if ps <= 0 {
		ps = 4096
	}
	c := &LinuxCollector{
		procRoot:    "/proc",
		sysRoot:     "/sys",
		etcRoot:     "/etc",
		nowFunc:     time.Now,
		statfsFunc:  syscall.Statfs,
		killFunc:    syscall.Kill,
		selfPIDFunc: os.Getpid,
		clkTck:      defaultClockTicks,
		pageSize:    uint64(ps),
		prevCoreCPU: make(map[int]cpuTickSample),
		prevProcCPU: make(map[int]procCPUSample),
		netRates:    newNetRateTracker(),
		userCache:   make(map[int]string),
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Dashboard collects system, CPU, memory, disks, and network interface rates
// concurrently using the shared Dashboard fan-out helper.
func (c *LinuxCollector) Dashboard(ctx context.Context) DashboardSnapshot {
	return collectDashboard(
		ctx,
		c.SystemInfo,
		c.CPUInfo,
		c.MemoryInfo,
		c.DiskUsage,
		c.netInterfaceStats,
	)
}

func (c *LinuxCollector) lookupUsername(uid int) string {
	c.userMu.RLock()
	if c.userLoaded {
		name := c.userCache[uid]
		c.userMu.RUnlock()
		return name
	}
	c.userMu.RUnlock()

	c.userMu.Lock()
	defer c.userMu.Unlock()
	if !c.userLoaded {
		c.loadPasswdLocked()
		c.userLoaded = true
	}
	if name, ok := c.userCache[uid]; ok {
		return name
	}
	return strconv.Itoa(uid)
}

func (c *LinuxCollector) loadPasswdLocked() {
	f, err := os.Open(filepath.Join(c.etcRoot, "passwd"))
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, ":")
		if len(parts) < 3 {
			continue
		}
		uid, err := strconv.Atoi(parts[2])
		if err != nil {
			continue
		}
		if _, exists := c.userCache[uid]; !exists {
			c.userCache[uid] = parts[0]
		}
	}
}
