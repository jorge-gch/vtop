//go:build windows

package collector

import (
	"context"
	"fmt"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jorge-gch/vtop/internal/format"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/process"
)

// Processes collects a snapshot of running Windows processes using a bounded
// worker pool and computes non-blocking per-PID CPU percentages from deltas.
func (c *WindowsCollector) Processes(ctx context.Context) []ProcessInfo {
	if ctx.Err() != nil {
		return nil
	}

	procs, err := process.ProcessesWithContext(ctx)
	if err != nil || len(procs) == 0 {
		return nil
	}

	// Filter out PID <= 0 (Windows PID 0 is the System Idle pseudo-process).
	valid := make([]*process.Process, 0, len(procs))
	for _, p := range procs {
		if p != nil && p.Pid > 0 {
			valid = append(valid, p)
		}
	}
	if len(valid) == 0 {
		return nil
	}

	now := c.nowFunc()
	totalMem := readWindowsTotalMemoryBytes(ctx)

	type procResult struct {
		info         ProcessInfo
		cpuSec       float64
		hasCPUTime   bool
		createTimeMs int64
		ok           bool
	}

	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}
	if len(valid) < workers {
		workers = len(valid)
	}

	jobs := make(chan *process.Process, len(valid))
	for _, p := range valid {
		jobs <- p
	}
	close(jobs)

	results := make([]procResult, len(valid))
	var (
		mu  sync.Mutex
		idx int
		wg  sync.WaitGroup
	)

	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for p := range jobs {
				if ctx.Err() != nil {
					return
				}
				info, cpuSec, hasCPU, createMs := readWindowsProcessSummary(ctx, p, now, totalMem)
				mu.Lock()
				results[idx] = procResult{
					info:         info,
					cpuSec:       cpuSec,
					hasCPUTime:   hasCPU,
					createTimeMs: createMs,
					ok:           true,
				}
				idx++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	c.procMu.Lock()
	nextSamples := make(map[int]winProcCPUSample, idx)
	out := make([]ProcessInfo, 0, idx)
	for i := 0; i < idx; i++ {
		r := results[i]
		if !r.ok {
			continue
		}
		if r.hasCPUTime {
			if prev, exists := c.prevProcCPU[r.info.PID]; exists {
				// Avoid bogus spikes if Windows reused the PID.
				if prev.createTimeMs == 0 || r.createTimeMs == 0 || prev.createTimeMs == r.createTimeMs {
					dt := now.Sub(prev.at).Seconds()
					r.info.CPUPercent = computeWindowsProcCPUPercent(prev.cpuSec, r.cpuSec, dt)
				}
			}
			nextSamples[r.info.PID] = winProcCPUSample{
				cpuSec:       r.cpuSec,
				createTimeMs: r.createTimeMs,
				at:           now,
			}
		}
		out = append(out, r.info)
	}
	c.prevProcCPU = nextSamples
	c.procMu.Unlock()

	sort.Slice(out, func(i, j int) bool {
		return out[i].PID < out[j].PID
	})
	return out
}

// ProcessDetails returns a detailed snapshot for the Process Inspector modal.
// Tolerates ACCESS_DENIED on protected/system processes by leaving restricted
// fields empty so the UI displays "—".
func (c *WindowsCollector) ProcessDetails(ctx context.Context, pid int) (*ProcessDetails, bool) {
	if ctx.Err() != nil || pid <= 0 {
		return nil, false
	}

	p, err := process.NewProcessWithContext(ctx, int32(pid))
	if err != nil || p == nil {
		return nil, false
	}

	now := c.nowFunc()
	totalMem := readWindowsTotalMemoryBytes(ctx)
	info, cpuSec, hasCPU, createMs := readWindowsProcessSummary(ctx, p, now, totalMem)

	if hasCPU {
		c.procMu.Lock()
		if prev, exists := c.prevProcCPU[pid]; exists {
			if prev.createTimeMs == 0 || createMs == 0 || prev.createTimeMs == createMs {
				dt := now.Sub(prev.at).Seconds()
				info.CPUPercent = computeWindowsProcCPUPercent(prev.cpuSec, cpuSec, dt)
			}
		}
		c.procMu.Unlock()
	}

	details := &ProcessDetails{
		PID:            info.PID,
		Name:           info.Name,
		Username:       info.Username,
		Status:         info.Status,
		CPUPercent:     info.CPUPercent,
		MemoryRSSBytes: info.MemoryRSSBytes,
		MemoryPercent:  info.MemoryPercent,
		RuntimeSeconds: info.RuntimeSeconds,
		Nice:           nil, // POSIX nice (-20..19) does not exist on Windows.
	}

	if ppid, err := p.PpidWithContext(ctx); err == nil && ppid >= 0 {
		v := int(ppid)
		details.PPID = &v
	}
	if threads, err := p.NumThreadsWithContext(ctx); err == nil && threads > 0 {
		v := int(threads)
		details.NumThreads = &v
	}
	if handles, err := p.NumFDsWithContext(ctx); err == nil && handles >= 0 {
		v := int(handles)
		details.NumFDs = &v
	}
	if ioStats, err := p.IOCountersWithContext(ctx); err == nil && ioStats != nil {
		r, w := ioStats.ReadBytes, ioStats.WriteBytes
		details.ReadBytes = &r
		details.WriteBytes = &w
	}
	if exe, err := p.ExeWithContext(ctx); err == nil && exe != "" {
		details.Executable = exe
	}
	if cwd, err := p.CwdWithContext(ctx); err == nil && cwd != "" {
		details.CWD = cwd
	}
	if cmdline, err := p.CmdlineSliceWithContext(ctx); err == nil && len(cmdline) > 0 {
		details.Cmdline = cmdline
	}

	return details, true
}

func readWindowsProcessSummary(ctx context.Context, p *process.Process, now time.Time, totalMem uint64) (ProcessInfo, float64, bool, int64) {
	pid := int(p.Pid)
	name, err := p.NameWithContext(ctx)
	name = strings.TrimSpace(name)
	if err != nil || name == "" {
		if pid == 4 {
			name = "System"
		} else {
			name = fmt.Sprintf("PID %d", pid)
		}
	}

	username, _ := p.UsernameWithContext(ctx)
	username = strings.TrimSpace(username)

	var rss uint64
	if mi, err := p.MemoryInfoWithContext(ctx); err == nil && mi != nil {
		rss = mi.RSS
	}
	var memPct float64
	if totalMem > 0 {
		memPct = format.ClampPercent(float64(rss) / float64(totalMem) * 100.0)
	}

	var createTimePtr, runtimePtr *float64
	var createMs int64
	if ctMs, err := p.CreateTimeWithContext(ctx); err == nil && ctMs > 0 {
		createMs = ctMs
		ctSec := float64(ctMs) / 1000.0
		rt := float64(now.UnixNano())/1e9 - ctSec
		if rt < 0 {
			rt = 0
		}
		createTimePtr = &ctSec
		runtimePtr = &rt
	}

	var cpuSec float64
	hasCPU := false
	if times, err := p.TimesWithContext(ctx); err == nil && times != nil {
		cpuSec = times.User + times.System
		hasCPU = true
	}

	info := ProcessInfo{
		PID:            pid,
		Name:           name,
		Username:       username,
		CPUPercent:     0,
		MemoryRSSBytes: rss,
		MemoryPercent:  memPct,
		Status:         "running", // Windows tracks state per thread rather than per process.
		CreateTime:     createTimePtr,
		RuntimeSeconds: runtimePtr,
	}
	return info, cpuSec, hasCPU, createMs
}

func readWindowsTotalMemoryBytes(ctx context.Context) uint64 {
	vm, err := mem.VirtualMemoryWithContext(ctx)
	if err != nil || vm == nil {
		return 0
	}
	return vm.Total
}
