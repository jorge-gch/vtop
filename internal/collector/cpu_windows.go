//go:build windows

package collector

import (
	"context"
	"runtime"
	"unsafe"

	"github.com/jorge-gch/vtop/internal/format"
	"github.com/shirou/gopsutil/v4/cpu"
	"golang.org/x/sys/windows"
)

var (
	modPowrProf                = windows.NewLazySystemDLL("powrprof.dll")
	procCallNtPowerInformation = modPowrProf.NewProc("CallNtPowerInformation")
)

const winProcessorInformationLevel = 11

type winProcessorPowerInfo struct {
	Number           uint32
	MaxMhz           uint32
	CurrentMhz       uint32
	MhzLimit         uint32
	MaxIdleState     uint32
	CurrentIdleState uint32
}

// CPUInfo gathers non-blocking total and per-core CPU utilization deltas,
// execution breakdown (user/sys/idle; iowait unavailable on Windows),
// core topology, live/max frequency, and model name.
// Temperature returns nil (N/A) on Windows as no unprivileged Win32 API exists.
func (c *WindowsCollector) CPUInfo(ctx context.Context) CPUInfo {
	if ctx.Err() != nil {
		return CPUInfo{
			LogicalCores: max(1, runtime.NumCPU()),
			Breakdown:    CPUBreakdown{IOWaitUnavailable: true},
		}
	}

	totalPct, perCore, breakdown := c.readCPUUsage(ctx)
	phys, logical, modelName, staticMaxMHz := c.readStaticCPUInfo(ctx, len(perCore))
	freq := readWindowsCPUFrequency(logical, staticMaxMHz)

	return CPUInfo{
		TotalPercent:   totalPct,
		PerCorePercent: perCore,
		PhysicalCores:  phys,
		LogicalCores:   logical,
		Frequency:      freq,
		Temperature:    nil, // Unsupported without elevated WMI/third-party drivers; TUI renders N/A.
		Breakdown:      breakdown,
		ModelName:      modelName,
	}
}

func (c *WindowsCollector) readCPUUsage(ctx context.Context) (float64, []float64, CPUBreakdown) {
	perCoreStats, err := cpu.TimesWithContext(ctx, true)
	if err != nil || len(perCoreStats) == 0 {
		// Fall back to total-only times (GetSystemTimes).
		totStats, totErr := cpu.TimesWithContext(ctx, false)
		if totErr != nil || len(totStats) == 0 {
			return 0, nil, CPUBreakdown{IOWaitUnavailable: true}
		}
		cur := winCPUSample{
			user:   totStats[0].User,
			system: totStats[0].System,
			idle:   totStats[0].Idle,
			irq:    totStats[0].Irq,
		}
		c.cpuMu.Lock()
		defer c.cpuMu.Unlock()
		var pct float64
		breakdown := CPUBreakdown{IOWaitUnavailable: true}
		if c.prevTotalCPU != nil {
			pct, breakdown = computeWindowsCPUDelta(*c.prevTotalCPU, cur)
		}
		copyCur := cur
		c.prevTotalCPU = &copyCur
		return pct, nil, breakdown
	}

	var totalCur winCPUSample
	for _, s := range perCoreStats {
		totalCur.user += s.User
		totalCur.system += s.System
		totalCur.idle += s.Idle
		totalCur.irq += s.Irq
	}

	c.cpuMu.Lock()
	defer c.cpuMu.Unlock()

	var totalPct float64
	breakdown := CPUBreakdown{IOWaitUnavailable: true}
	if c.prevTotalCPU != nil {
		totalPct, breakdown = computeWindowsCPUDelta(*c.prevTotalCPU, totalCur)
	}
	copyTotal := totalCur
	c.prevTotalCPU = &copyTotal

	perCore := make([]float64, len(perCoreStats))
	var sumCore float64
	hasPrev := false
	for i, s := range perCoreStats {
		cur := winCPUSample{
			user:   s.User,
			system: s.System,
			idle:   s.Idle,
			irq:    s.Irq,
		}
		if prev, ok := c.prevCoreCPU[i]; ok {
			pct, _ := computeWindowsCPUDelta(prev, cur)
			perCore[i] = pct
			sumCore += pct
			hasPrev = true
		}
		c.prevCoreCPU[i] = cur
	}

	if totalPct == 0 && hasPrev && len(perCore) > 0 {
		totalPct = format.ClampPercent(sumCore / float64(len(perCore)))
	}

	return totalPct, perCore, breakdown
}

func (c *WindowsCollector) readStaticCPUInfo(ctx context.Context, perCoreCount int) (phys *int, logical int, model string, maxMHz float64) {
	c.staticMu.RLock()
	if c.staticLoaded {
		p := c.cachedPhys
		l := c.cachedLogical
		m := c.cachedModel
		f := c.cachedMaxMHz
		c.staticMu.RUnlock()
		if l <= 0 {
			l = max(perCoreCount, max(1, runtime.NumCPU()))
		}
		return p, l, m, f
	}
	c.staticMu.RUnlock()

	if n, err := cpu.CountsWithContext(ctx, false); err == nil && n > 0 {
		val := n
		phys = &val
	}
	if n, err := cpu.CountsWithContext(ctx, true); err == nil && n > 0 {
		logical = n
	}
	if logical <= 0 {
		logical = max(perCoreCount, max(1, runtime.NumCPU()))
	}

	if infos, err := cpu.InfoWithContext(ctx); err == nil && len(infos) > 0 {
		for _, inf := range infos {
			if model == "" && inf.ModelName != "" {
				model = inf.ModelName
			}
			if inf.Mhz > maxMHz {
				maxMHz = inf.Mhz
			}
		}
	}

	c.staticMu.Lock()
	c.cachedPhys = phys
	c.cachedLogical = logical
	c.cachedModel = model
	c.cachedMaxMHz = maxMHz
	c.staticLoaded = true
	c.staticMu.Unlock()

	return phys, logical, model, maxMHz
}

func readWindowsCPUFrequency(logicalCores int, fallbackMaxMHz float64) *CPUFrequency {
	var curPtr, maxPtr *float64

	if logicalCores > 0 && procCallNtPowerInformation.Find() == nil {
		elemSize := unsafe.Sizeof(winProcessorPowerInfo{})
		buf := make([]winProcessorPowerInfo, logicalCores)
		ret, _, _ := procCallNtPowerInformation.Call(
			uintptr(winProcessorInformationLevel),
			0,
			0,
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(logicalCores)*elemSize,
		)
		if ret == 0 {
			var curSum, maxSum float64
			var curN, maxN int
			for _, ppi := range buf {
				if ppi.CurrentMhz > 0 {
					curSum += float64(ppi.CurrentMhz)
					curN++
				}
				if ppi.MaxMhz > 0 {
					maxSum += float64(ppi.MaxMhz)
					maxN++
				}
			}
			if curN > 0 {
				v := curSum / float64(curN)
				curPtr = &v
			}
			if maxN > 0 {
				v := maxSum / float64(maxN)
				maxPtr = &v
			}
		}
	}

	if maxPtr == nil && fallbackMaxMHz > 0 {
		v := fallbackMaxMHz
		maxPtr = &v
	}
	if curPtr == nil && maxPtr != nil {
		v := *maxPtr
		curPtr = &v
	}

	if curPtr == nil && maxPtr == nil {
		return nil
	}
	return &CPUFrequency{
		CurrentMHz: curPtr,
		MaxMHz:     maxPtr,
	}
}
