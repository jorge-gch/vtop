package collector

import (
	"math"
	"strings"

	"github.com/jorge-gch/vtop/internal/format"
)

// winCPUSample captures cumulative CPU time in seconds (as reported by gopsutil).
type winCPUSample struct {
	user   float64
	system float64
	idle   float64
	irq    float64
}

func computeWindowsCPUDelta(prev, cur winCPUSample) (float64, CPUBreakdown) {
	dUser := math.Max(0, cur.user-prev.user)
	dSys := math.Max(0, (cur.system+cur.irq)-(prev.system+prev.irq))
	dIdle := math.Max(0, cur.idle-prev.idle)
	dTotal := dUser + dSys + dIdle
	if dTotal <= 0 {
		return 0, CPUBreakdown{IOWaitUnavailable: true}
	}

	busy := format.ClampPercent((dTotal - dIdle) / dTotal * 100.0)
	return busy, CPUBreakdown{
		User:              format.ClampPercent(dUser / dTotal * 100.0),
		System:            format.ClampPercent(dSys / dTotal * 100.0),
		IOWait:            0,
		Idle:              format.ClampPercent(dIdle / dTotal * 100.0),
		Steal:             0,
		IOWaitUnavailable: true,
	}
}

func computeWindowsProcCPUPercent(prevTimeSec, curTimeSec, dtSec float64) float64 {
	if dtSec <= 0 || curTimeSec < prevTimeSec {
		return 0
	}
	pct := ((curTimeSec - prevTimeSec) / dtSec) * 100.0
	if math.IsNaN(pct) || math.IsInf(pct, 0) || pct < 0 {
		return 0
	}
	return pct
}

func buildWindowsDistribution(platform, displayVersion string) Distribution {
	name := strings.TrimSpace(platform)
	if name == "" {
		name = "Microsoft Windows"
	}
	version := strings.TrimSpace(displayVersion)
	pretty := name
	if version != "" && !strings.Contains(strings.ToLower(pretty), strings.ToLower(version)) {
		pretty = name + " " + version
	}
	return Distribution{
		Name:       name,
		Version:    version,
		PrettyName: pretty,
	}
}

func normalizeWindowsNetStatus(protocol, status string) string {
	s := strings.ToUpper(strings.TrimSpace(status))
	if protocol == "udp" {
		if s == "ESTABLISHED" {
			return "ESTABLISHED"
		}
		return "NONE"
	}
	switch s {
	case "LISTEN", "ESTABLISHED", "SYN_SENT", "SYN_RECV",
		"FIN_WAIT1", "FIN_WAIT2", "TIME_WAIT", "CLOSE",
		"CLOSE_WAIT", "LAST_ACK", "CLOSING":
		return s
	case "CLOSED", "DELETE_TCB":
		return "CLOSE"
	case "FIN_WAIT_1":
		return "FIN_WAIT1"
	case "FIN_WAIT_2":
		return "FIN_WAIT2"
	default:
		return "NONE"
	}
}

func isWindowsLoopbackInterface(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	return lower == "lo" || strings.Contains(lower, "loopback")
}

func computeSwapFromTotals(usedBytes, freeBytes uint64) *SwapInfo {
	total := usedBytes + freeBytes
	var pct float64
	if total > 0 {
		pct = format.ClampPercent(float64(usedBytes) / float64(total) * 100.0)
	}
	return &SwapInfo{
		TotalBytes: total,
		UsedBytes:  usedBytes,
		FreeBytes:  freeBytes,
		Percent:    pct,
	}
}
