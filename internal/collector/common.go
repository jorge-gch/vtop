package collector

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

type netDevSample struct {
	rxBytes uint64
	txBytes uint64
	at      time.Time
}

type rawNetInterface struct {
	name       string
	rxBytes    uint64
	txBytes    uint64
	isLoopback bool
}

// netRateTracker computes per-interface RX/TX byte rates from consecutive
// cumulative counter snapshots across any operating system.
type netRateTracker struct {
	mu   sync.Mutex
	prev map[string]netDevSample
}

func newNetRateTracker() *netRateTracker {
	return &netRateTracker{
		prev: make(map[string]netDevSample),
	}
}

func (t *netRateTracker) update(raw []rawNetInterface, now time.Time) []NetInterfaceStats {
	t.mu.Lock()
	defer t.mu.Unlock()

	out := make([]NetInterfaceStats, 0, len(raw))
	next := make(map[string]netDevSample, len(raw))
	loopbackByName := make(map[string]bool, len(raw))

	for _, iface := range raw {
		var rxRate, txRate float64
		if prev, ok := t.prev[iface.name]; ok {
			dt := now.Sub(prev.at).Seconds()
			if dt > 0 {
				if iface.rxBytes >= prev.rxBytes {
					rxRate = float64(iface.rxBytes-prev.rxBytes) / dt
				}
				if iface.txBytes >= prev.txBytes {
					txRate = float64(iface.txBytes-prev.txBytes) / dt
				}
			}
		}
		next[iface.name] = netDevSample{
			rxBytes: iface.rxBytes,
			txBytes: iface.txBytes,
			at:      now,
		}
		loopbackByName[iface.name] = iface.isLoopback
		out = append(out, NetInterfaceStats{
			Name:          iface.name,
			RxBytes:       iface.rxBytes,
			TxBytes:       iface.txBytes,
			RxBytesPerSec: rxRate,
			TxBytesPerSec: txRate,
		})
	}
	t.prev = next

	sort.Slice(out, func(i, j int) bool {
		li := loopbackByName[out[i].Name]
		lj := loopbackByName[out[j].Name]
		if li != lj {
			return !li // non-loopback interfaces first
		}
		return out[i].Name < out[j].Name
	})

	return out
}

// collectDashboard executes all five dashboard collectors concurrently using a
// WaitGroup so Linux, Windows, and future OS providers share identical fan-out.
func collectDashboard(
	ctx context.Context,
	sysFn func(context.Context) SystemInfo,
	cpuFn func(context.Context) CPUInfo,
	memFn func(context.Context) MemoryInfo,
	diskFn func(context.Context) []DiskUsage,
	ifaceFn func(context.Context) []NetInterfaceStats,
) DashboardSnapshot {
	var (
		snap DashboardSnapshot
		wg   sync.WaitGroup
	)

	wg.Add(5)
	go func() {
		defer wg.Done()
		snap.System = sysFn(ctx)
	}()
	go func() {
		defer wg.Done()
		snap.CPU = cpuFn(ctx)
	}()
	go func() {
		defer wg.Done()
		snap.Memory = memFn(ctx)
	}()
	go func() {
		defer wg.Done()
		snap.Disks = diskFn(ctx)
	}()
	go func() {
		defer wg.Done()
		snap.Interfaces = ifaceFn(ctx)
	}()
	wg.Wait()

	return snap
}

// sortDisks orders disks deterministically, placing the primary root volume
// ("/" on Unix or "C:\"/"C:" on Windows) first.
func sortDisks(disks []DiskUsage) {
	isPrimary := func(mp string) bool {
		u := strings.ToUpper(strings.TrimSpace(mp))
		return u == "/" || u == "C:" || u == `C:\`
	}
	sort.Slice(disks, func(i, j int) bool {
		pi := isPrimary(disks[i].Mountpoint)
		pj := isPrimary(disks[j].Mountpoint)
		if pi != pj {
			return pi
		}
		return disks[i].Mountpoint < disks[j].Mountpoint
	})
}

// sortNetworkConnections orders sockets deterministically across platforms.
func sortNetworkConnections(connections []NetworkConnection) {
	sort.Slice(connections, func(i, j int) bool {
		a, b := connections[i], connections[j]
		if a.Protocol != b.Protocol {
			return a.Protocol < b.Protocol
		}
		if a.LocalPort != b.LocalPort {
			return a.LocalPort < b.LocalPort
		}
		if a.LocalIP != b.LocalIP {
			return a.LocalIP < b.LocalIP
		}
		if a.RemoteIP != b.RemoteIP {
			return a.RemoteIP < b.RemoteIP
		}
		if a.RemotePort != b.RemotePort {
			return a.RemotePort < b.RemotePort
		}
		ap, bp := 0, 0
		if a.PID != nil {
			ap = *a.PID
		}
		if b.PID != nil {
			bp = *b.PID
		}
		return ap < bp
	})
}

// validateSignalTarget enforces OS-independent safety guards before signaling.
func validateSignalTarget(pid int, sig Signal, selfPID int) (ActionResult, bool) {
	if pid <= 0 {
		return ActionResult{
			PID:     pid,
			Signal:  sig,
			Success: false,
			Message: "Invalid PID",
		}, false
	}
	if pid == selfPID {
		return ActionResult{
			PID:     pid,
			Signal:  sig,
			Success: false,
			Message: "Refusing to signal vtop itself",
		}, false
	}
	return ActionResult{}, true
}

func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// UnsupportedCollector is a safe fallback Provider for operating systems that
// do not yet have a native collector implementation (e.g., future macOS/BSD).
type UnsupportedCollector struct {
	goos string
}

// NewUnsupportedCollector creates a fallback collector for an unsupported OS.
func NewUnsupportedCollector(goos string) *UnsupportedCollector {
	if goos == "" {
		goos = runtime.GOOS
	}
	return &UnsupportedCollector{goos: goos}
}

func (u *UnsupportedCollector) SystemInfo(_ context.Context) SystemInfo {
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "unknown"
	}
	return SystemInfo{
		Hostname: host,
		Distribution: Distribution{
			Name:       u.goos,
			PrettyName: fmt.Sprintf("%s (unsupported)", u.goos),
		},
		Kernel:       "N/A",
		Architecture: runtime.GOARCH,
	}
}

func (u *UnsupportedCollector) CPUInfo(_ context.Context) CPUInfo {
	return CPUInfo{
		LogicalCores: max(1, runtime.NumCPU()),
		Breakdown:    CPUBreakdown{IOWaitUnavailable: true},
	}
}

func (u *UnsupportedCollector) MemoryInfo(_ context.Context) MemoryInfo {
	return MemoryInfo{}
}

func (u *UnsupportedCollector) DiskUsage(_ context.Context) []DiskUsage {
	return nil
}

func (u *UnsupportedCollector) Processes(_ context.Context) []ProcessInfo {
	return nil
}

func (u *UnsupportedCollector) ProcessDetails(_ context.Context, _ int) (*ProcessDetails, bool) {
	return nil, false
}

func (u *UnsupportedCollector) NetworkInfo(_ context.Context) NetworkInfo {
	return NetworkInfo{
		Error: fmt.Sprintf("network monitoring is not supported on %s", u.goos),
	}
}

func (u *UnsupportedCollector) Dashboard(ctx context.Context) DashboardSnapshot {
	return DashboardSnapshot{
		System: u.SystemInfo(ctx),
		CPU:    u.CPUInfo(ctx),
		Memory: u.MemoryInfo(ctx),
	}
}

func (u *UnsupportedCollector) SendSignal(pid int, sig Signal) ActionResult {
	if res, ok := validateSignalTarget(pid, sig, os.Getpid()); !ok {
		return res
	}
	return ActionResult{
		PID:     pid,
		Signal:  sig,
		Success: false,
		Message: fmt.Sprintf("process signaling is not supported on %s", u.goos),
	}
}
