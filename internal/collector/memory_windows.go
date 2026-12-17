//go:build windows

package collector

import (
	"context"
	"unsafe"

	"github.com/jorge-gch/vtop/internal/format"
	"github.com/shirou/gopsutil/v4/mem"
	"golang.org/x/sys/windows"
)

var (
	modPsapi               = windows.NewLazySystemDLL("psapi.dll")
	procGetPerformanceInfo = modPsapi.NewProc("GetPerformanceInfo")
)

type winPerformanceInformation struct {
	CB                uint32
	CommitTotal       uintptr
	CommitLimit       uintptr
	CommitPeak        uintptr
	PhysicalTotal     uintptr
	PhysicalAvailable uintptr
	SystemCache       uintptr
	KernelTotal       uintptr
	KernelPaged       uintptr
	KernelNonpaged    uintptr
	PageSize          uintptr
	HandleCount       uint32
	ProcessCount      uint32
	ThreadCount       uint32
}

// MemoryInfo gathers physical RAM (via GlobalMemoryStatusEx + SystemCache from
// GetPerformanceInfo) and pagefile/swap usage (via EnumPageFilesW with PDH fallback).
func (c *WindowsCollector) MemoryInfo(ctx context.Context) MemoryInfo {
	if ctx.Err() != nil {
		return MemoryInfo{}
	}

	var out MemoryInfo

	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil && vm != nil && vm.Total > 0 {
		used := vm.Used
		if used == 0 && vm.Total >= vm.Available {
			used = vm.Total - vm.Available
		}
		pct := format.ClampPercent(float64(used) / float64(vm.Total) * 100.0)

		cachedBytes, hasCached := readWindowsSystemCacheBytes()

		out.RAM = &RAMInfo{
			TotalBytes:         vm.Total,
			UsedBytes:          used,
			AvailableBytes:     vm.Available,
			FreeBytes:          0,
			CachedBytes:        cachedBytes,
			BuffersBytes:       0,
			Percent:            pct,
			FreeUnavailable:    true,       // GlobalMemoryStatusEx does not separate zero/free from standby available.
			CachedUnavailable:  !hasCached, // Populated from GetPerformanceInfo.SystemCache when available.
			BuffersUnavailable: true,       // Windows does not expose a separate Linux-style Buffers counter.
		}
	}

	out.Swap = readWindowsSwap(ctx)
	return out
}

func readWindowsSystemCacheBytes() (uint64, bool) {
	if procGetPerformanceInfo.Find() != nil {
		return 0, false
	}
	var pi winPerformanceInformation
	pi.CB = uint32(unsafe.Sizeof(pi))
	r, _, _ := procGetPerformanceInfo.Call(uintptr(unsafe.Pointer(&pi)), uintptr(pi.CB))
	if r == 0 || pi.PageSize == 0 {
		return 0, false
	}
	return uint64(pi.SystemCache) * uint64(pi.PageSize), true
}

func readWindowsSwap(ctx context.Context) *SwapInfo {
	// Prefer EnumPageFilesW via gopsutil SwapDevicesWithContext: fast and locale-independent.
	if devices, err := mem.SwapDevicesWithContext(ctx); err == nil {
		if len(devices) == 0 {
			return &SwapInfo{}
		}
		var usedTotal, freeTotal uint64
		for _, d := range devices {
			usedTotal += d.UsedBytes
			freeTotal += d.FreeBytes
		}
		return computeSwapFromTotals(usedTotal, freeTotal)
	}

	// Fallback to gopsutil SwapMemoryWithContext (PDH + GetPerformanceInfo).
	if sw, err := mem.SwapMemoryWithContext(ctx); err == nil && sw != nil {
		return &SwapInfo{
			TotalBytes: sw.Total,
			UsedBytes:  sw.Used,
			FreeBytes:  sw.Free,
			Percent:    format.ClampPercent(sw.UsedPercent),
		}
	}
	return nil
}
