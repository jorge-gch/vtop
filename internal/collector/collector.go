// Package collector gathers real-time operating system metrics and performs
// safe process signaling. It is completely independent of any user interface.
package collector

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/jorge-gch/vtop/internal/format"
)

// SystemCollector collects host, OS, kernel, uptime, load, and process count data.
type SystemCollector interface {
	SystemInfo(ctx context.Context) SystemInfo
}

// CPUCollector collects total/per-core CPU utilization, topology, frequency, and temperature.
type CPUCollector interface {
	CPUInfo(ctx context.Context) CPUInfo
}

// MemoryCollector collects physical RAM and swap/pagefile metrics.
type MemoryCollector interface {
	MemoryInfo(ctx context.Context) MemoryInfo
}

// DiskCollector collects mounted filesystem/volume capacity metrics.
type DiskCollector interface {
	DiskUsage(ctx context.Context) []DiskUsage
}

// ProcessCollector enumerates running processes and inspects individual process details.
type ProcessCollector interface {
	Processes(ctx context.Context) []ProcessInfo
	ProcessDetails(ctx context.Context, pid int) (*ProcessDetails, bool)
}

// NetworkCollector collects active TCP/UDP sockets and per-interface traffic rates.
type NetworkCollector interface {
	NetworkInfo(ctx context.Context) NetworkInfo
}

// ProcessSignaler delivers termination or control actions to a target PID.
type ProcessSignaler interface {
	SendSignal(pid int, sig Signal) ActionResult
}

// Provider defines the UI-independent contract for system monitoring and
// process control. Implementations must tolerate partial read failures and
// permission errors gracefully without panicking.
type Provider interface {
	SystemCollector
	CPUCollector
	MemoryCollector
	DiskCollector
	ProcessCollector
	NetworkCollector
	ProcessSignaler
	Dashboard(ctx context.Context) DashboardSnapshot
}

// Distribution identifies the operating system name and version.
type Distribution struct {
	Name       string `json:"name"`
	Version    string `json:"version"`
	PrettyName string `json:"pretty_name"`
}

// LoadAverage holds the 1-, 5-, and 15-minute system load averages.
type LoadAverage struct {
	One     float64 `json:"one"`
	Five    float64 `json:"five"`
	Fifteen float64 `json:"fifteen"`
}

// SystemInfo is an immutable snapshot of general host information.
type SystemInfo struct {
	Hostname      string       `json:"hostname"`
	Distribution  Distribution `json:"distribution"`
	Kernel        string       `json:"kernel"`
	Architecture  string       `json:"architecture"`
	BootTime      *time.Time   `json:"boot_time,omitempty"`
	UptimeSeconds *float64     `json:"uptime_seconds,omitempty"`
	LoadAverage   *LoadAverage `json:"load_average,omitempty"`
	ProcessCount  *int         `json:"process_count,omitempty"`
}

// CPUFrequency represents CPU clock frequencies in MHz.
type CPUFrequency struct {
	CurrentMHz *float64 `json:"current_mhz,omitempty"`
	MinMHz     *float64 `json:"min_mhz,omitempty"`
	MaxMHz     *float64 `json:"max_mhz,omitempty"`
}

// CPUTemperature represents a CPU temperature sensor reading in Celsius.
type CPUTemperature struct {
	CurrentCelsius  float64  `json:"current_celsius"`
	HighCelsius     *float64 `json:"high_celsius,omitempty"`
	CriticalCelsius *float64 `json:"critical_celsius,omitempty"`
	Label           string   `json:"label"`
}

// CPUBreakdown holds percentage breakdown of CPU time across execution states.
type CPUBreakdown struct {
	User              float64 `json:"user"`
	System            float64 `json:"system"`
	IOWait            float64 `json:"iowait"`
	Idle              float64 `json:"idle"`
	Steal             float64 `json:"steal"`
	IOWaitUnavailable bool    `json:"iowait_unavailable,omitempty"`
}

// CPUInfo is an immutable snapshot of CPU usage and hardware capabilities.
type CPUInfo struct {
	TotalPercent   float64         `json:"total_percent"`
	PerCorePercent []float64       `json:"per_core_percent"`
	PhysicalCores  *int            `json:"physical_cores,omitempty"`
	LogicalCores   int             `json:"logical_cores"`
	Frequency      *CPUFrequency   `json:"frequency,omitempty"`
	Temperature    *CPUTemperature `json:"temperature,omitempty"`
	Breakdown      CPUBreakdown    `json:"breakdown"`
	ModelName      string          `json:"model_name,omitempty"`
}

// RAMInfo represents physical memory usage, including page cache and buffers.
type RAMInfo struct {
	TotalBytes         uint64  `json:"total_bytes"`
	UsedBytes          uint64  `json:"used_bytes"`
	AvailableBytes     uint64  `json:"available_bytes"`
	FreeBytes          uint64  `json:"free_bytes"`
	CachedBytes        uint64  `json:"cached_bytes"`
	BuffersBytes       uint64  `json:"buffers_bytes"`
	Percent            float64 `json:"percent"`
	FreeUnavailable    bool    `json:"free_unavailable,omitempty"`
	CachedUnavailable  bool    `json:"cached_unavailable,omitempty"`
	BuffersUnavailable bool    `json:"buffers_unavailable,omitempty"`
}

// SwapInfo represents swap or pagefile space usage.
type SwapInfo struct {
	TotalBytes uint64  `json:"total_bytes"`
	UsedBytes  uint64  `json:"used_bytes"`
	FreeBytes  uint64  `json:"free_bytes"`
	Percent    float64 `json:"percent"`
}

// MemoryInfo bundles RAM and SWAP snapshots independently.
type MemoryInfo struct {
	RAM  *RAMInfo  `json:"ram,omitempty"`
	Swap *SwapInfo `json:"swap,omitempty"`
}

// DiskUsage represents usage of a mounted physical filesystem or volume.
type DiskUsage struct {
	Device     string  `json:"device"`
	Mountpoint string  `json:"mountpoint"`
	FSType     string  `json:"fs_type"`
	TotalBytes uint64  `json:"total_bytes"`
	UsedBytes  uint64  `json:"used_bytes"`
	FreeBytes  uint64  `json:"free_bytes"`
	Percent    float64 `json:"percent"`
}

// ProcessInfo is a lightweight snapshot of a single running process.
type ProcessInfo struct {
	PID            int      `json:"pid"`
	Name           string   `json:"name"`
	Username       string   `json:"username,omitempty"`
	CPUPercent     float64  `json:"cpu_percent"`
	MemoryRSSBytes uint64   `json:"memory_rss_bytes"`
	MemoryPercent  float64  `json:"memory_percent"`
	Status         string   `json:"status"`
	CreateTime     *float64 `json:"create_time,omitempty"`
	RuntimeSeconds *float64 `json:"runtime_seconds,omitempty"`
}

// IsDangerous reports whether signaling this process merits an elevated warning
// (system/init PID or owned by root/SYSTEM/service accounts).
func (p ProcessInfo) IsDangerous() bool {
	if isProtectedSystemPID(p.PID) {
		return true
	}
	user := strings.ToUpper(strings.TrimSpace(p.Username))
	if user == "" {
		return false
	}
	switch user {
	case "ROOT", "SYSTEM", "NT AUTHORITY\\SYSTEM",
		"NT AUTHORITY\\LOCAL SERVICE", "NT AUTHORITY\\NETWORK SERVICE",
		"LOCAL SERVICE", "NETWORK SERVICE":
		return true
	}
	return strings.HasSuffix(user, "\\SYSTEM")
}

// ProcessDetails is a richer snapshot used by the Process Inspector modal.
type ProcessDetails struct {
	PID            int      `json:"pid"`
	PPID           *int     `json:"ppid,omitempty"`
	Name           string   `json:"name"`
	Username       string   `json:"username,omitempty"`
	Status         string   `json:"status"`
	CPUPercent     float64  `json:"cpu_percent"`
	MemoryRSSBytes uint64   `json:"memory_rss_bytes"`
	MemoryPercent  float64  `json:"memory_percent"`
	RuntimeSeconds *float64 `json:"runtime_seconds,omitempty"`
	Cmdline        []string `json:"cmdline,omitempty"`
	Executable     string   `json:"executable,omitempty"`
	CWD            string   `json:"cwd,omitempty"`
	NumThreads     *int     `json:"num_threads,omitempty"`
	Nice           *int     `json:"nice,omitempty"`
	NumFDs         *int     `json:"num_fds,omitempty"`
	ReadBytes      *uint64  `json:"read_bytes,omitempty"`
	WriteBytes     *uint64  `json:"write_bytes,omitempty"`
}

// Signal identifies a platform-independent process control signal.
type Signal int

const (
	SigHUP  Signal = 1
	SigKILL Signal = 9
	SigTERM Signal = 15
	SigCONT Signal = 18
	SigSTOP Signal = 19
)

// Name returns the canonical signal name (e.g., "SIGTERM").
func (s Signal) Name() string {
	switch s {
	case SigTERM:
		return "SIGTERM"
	case SigKILL:
		return "SIGKILL"
	case SigHUP:
		return "SIGHUP"
	case SigSTOP:
		return "SIGSTOP"
	case SigCONT:
		return "SIGCONT"
	default:
		return "SIGNAL"
	}
}

// ActionResult is the structured outcome of a signal delivery attempt.
type ActionResult struct {
	PID     int    `json:"pid"`
	Signal  Signal `json:"signal"`
	Success bool   `json:"success"`
	Message string `json:"message"`
}

// NetworkConnection represents one active TCP or UDP socket.
type NetworkConnection struct {
	Protocol    string `json:"protocol"`
	Family      string `json:"family"`
	LocalIP     string `json:"local_ip"`
	LocalPort   uint16 `json:"local_port"`
	RemoteIP    string `json:"remote_ip,omitempty"`
	RemotePort  uint16 `json:"remote_port,omitempty"`
	HasRemote   bool   `json:"has_remote"`
	Status      string `json:"status"`
	PID         *int   `json:"pid,omitempty"`
	ProcessName string `json:"process_name,omitempty"`
}

// NetInterfaceStats holds cumulative and rate traffic stats for one interface.
type NetInterfaceStats struct {
	Name          string  `json:"name"`
	RxBytes       uint64  `json:"rx_bytes"`
	TxBytes       uint64  `json:"tx_bytes"`
	RxBytesPerSec float64 `json:"rx_bytes_per_sec"`
	TxBytesPerSec float64 `json:"tx_bytes_per_sec"`
}

// NetworkInfo bundles sockets, interface throughput stats, and any read error.
type NetworkInfo struct {
	Connections []NetworkConnection `json:"connections"`
	Interfaces  []NetInterfaceStats `json:"interfaces,omitempty"`
	Error       string              `json:"error,omitempty"`
}

// DashboardSnapshot bundles all metrics displayed on the main Dashboard view.
type DashboardSnapshot struct {
	System     SystemInfo          `json:"system"`
	CPU        CPUInfo             `json:"cpu"`
	Memory     MemoryInfo          `json:"memory"`
	Disks      []DiskUsage         `json:"disks,omitempty"`
	Interfaces []NetInterfaceStats `json:"interfaces,omitempty"`
}

// FullSnapshot bundles every section for JSON/CLI export mode.
type FullSnapshot struct {
	Timestamp time.Time     `json:"timestamp"`
	System    SystemInfo    `json:"system"`
	CPU       CPUInfo       `json:"cpu"`
	Memory    MemoryInfo    `json:"memory"`
	Disks     []DiskUsage   `json:"disks,omitempty"`
	Processes []ProcessInfo `json:"processes,omitempty"`
	Network   NetworkInfo   `json:"network"`
}

// History is a thread-safe fixed-capacity ring buffer of percentage samples.
type History struct {
	mu      sync.RWMutex
	samples []float64
	maxLen  int
}

// NewHistory creates a History with the given positive capacity.
func NewHistory(maxLen int) *History {
	if maxLen < 1 {
		maxLen = 1
	}
	return &History{
		samples: make([]float64, 0, maxLen),
		maxLen:  maxLen,
	}
}

// Append records a percentage sample clamped to [0, 100].
func (h *History) Append(percent float64) {
	v := format.ClampPercent(percent)
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.samples) < h.maxLen {
		h.samples = append(h.samples, v)
		return
	}
	copy(h.samples, h.samples[1:])
	h.samples[h.maxLen-1] = v
}

// Samples returns a copy of stored samples from oldest to newest.
func (h *History) Samples() []float64 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]float64, len(h.samples))
	copy(out, h.samples)
	return out
}

// Len returns the number of currently stored samples.
func (h *History) Len() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.samples)
}
