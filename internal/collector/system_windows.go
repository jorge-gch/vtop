//go:build windows

package collector

import (
	"context"
	"os"
	"runtime"
	"time"

	"github.com/shirou/gopsutil/v4/host"
)

// SystemInfo collects host, Windows version/edition, kernel build, architecture,
// uptime, boot time, and process count. LoadAverage is nil (unsupported on Windows).
func (c *WindowsCollector) SystemInfo(ctx context.Context) SystemInfo {
	if ctx.Err() != nil {
		return SystemInfo{
			Hostname:     "unknown",
			Distribution: Distribution{Name: "Microsoft Windows", PrettyName: "Microsoft Windows"},
			Kernel:       "unknown",
			Architecture: runtime.GOARCH,
		}
	}

	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		hostname = "unknown"
	}

	info, err := host.InfoWithContext(ctx)
	if err != nil || info == nil {
		// Partial fallback if InfoWithContext fails.
		var uptimePtr *float64
		if up, uerr := host.UptimeWithContext(ctx); uerr == nil {
			sec := float64(up)
			uptimePtr = &sec
		}
		var bootPtr *time.Time
		if bt, berr := host.BootTimeWithContext(ctx); berr == nil && bt > 0 {
			t := time.Unix(int64(bt), 0).Local()
			bootPtr = &t
		}
		return SystemInfo{
			Hostname:      hostname,
			Distribution:  Distribution{Name: "Microsoft Windows", PrettyName: "Microsoft Windows"},
			Kernel:        "N/A",
			Architecture:  runtime.GOARCH,
			BootTime:      bootPtr,
			UptimeSeconds: uptimePtr,
			LoadAverage:   nil, // Windows does not provide Unix load averages.
		}
	}

	if info.Hostname != "" {
		hostname = info.Hostname
	}
	arch := info.KernelArch
	if arch == "" {
		arch = runtime.GOARCH
	}
	kernel := info.KernelVersion
	if kernel == "" {
		kernel = "N/A"
	}

	var bootPtr *time.Time
	if info.BootTime > 0 {
		t := time.Unix(int64(info.BootTime), 0).Local()
		bootPtr = &t
	}

	var uptimePtr *float64
	if info.Uptime > 0 {
		sec := float64(info.Uptime)
		uptimePtr = &sec
	} else if bootPtr != nil {
		sec := c.nowFunc().Sub(*bootPtr).Seconds()
		if sec < 0 {
			sec = 0
		}
		uptimePtr = &sec
	}

	var procCountPtr *int
	if info.Procs > 0 {
		n := int(info.Procs)
		procCountPtr = &n
	}

	return SystemInfo{
		Hostname:      hostname,
		Distribution:  buildWindowsDistribution(info.Platform, info.PlatformVersion),
		Kernel:        kernel,
		Architecture:  arch,
		BootTime:      bootPtr,
		UptimeSeconds: uptimePtr,
		LoadAverage:   nil, // Not available on Windows; TUI renders N/A.
		ProcessCount:  procCountPtr,
	}
}
