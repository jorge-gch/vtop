//go:build linux

package collector

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jorge-gch/vtop/internal/format"
)

type parsedStat struct {
	pid        int
	name       string
	status     string
	ppid       int
	utime      uint64
	stime      uint64
	nice       int
	numThreads int
	startTicks uint64
	rssPages   uint64
}

// Processes collects a snapshot of all visible processes, computing per-process
// CPU percentages from deltas since the previous scan.
func (c *LinuxCollector) Processes(ctx context.Context) []ProcessInfo {
	if ctx.Err() != nil {
		return nil
	}

	entries, err := os.ReadDir(c.procRoot)
	if err != nil {
		return nil
	}

	pids := make([]int, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || !isNumeric(entry.Name()) {
			continue
		}
		if pid, err := strconv.Atoi(entry.Name()); err == nil && pid > 0 {
			pids = append(pids, pid)
		}
	}
	if len(pids) == 0 {
		return nil
	}

	now := c.nowFunc()
	bootTime := c.readBootTime()
	totalMem := c.readTotalMemoryBytes()

	type procResult struct {
		info  ProcessInfo
		ticks uint64
		ok    bool
	}

	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}
	if len(pids) < workers {
		workers = len(pids)
	}

	jobs := make(chan int, len(pids))
	for _, pid := range pids {
		jobs <- pid
	}
	close(jobs)

	results := make([]procResult, len(pids))
	var (
		mu  sync.Mutex
		idx int
		wg  sync.WaitGroup
	)

	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for pid := range jobs {
				if ctx.Err() != nil {
					return
				}
				info, ticks, ok := c.readProcessSummary(pid, now, bootTime, totalMem)
				if !ok {
					continue
				}
				mu.Lock()
				results[idx] = procResult{info: info, ticks: ticks, ok: true}
				idx++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	// Compute per-PID CPU% deltas and prune stale entries under procMu.
	c.procMu.Lock()
	nextSamples := make(map[int]procCPUSample, idx)
	out := make([]ProcessInfo, 0, idx)
	for i := 0; i < idx; i++ {
		r := results[i]
		if !r.ok {
			continue
		}
		if prev, exists := c.prevProcCPU[r.info.PID]; exists {
			dt := now.Sub(prev.at).Seconds()
			if dt > 0 && r.ticks >= prev.ticks {
				deltaSec := float64(r.ticks-prev.ticks) / c.clkTck
				r.info.CPUPercent = (deltaSec / dt) * 100.0
				if r.info.CPUPercent < 0 {
					r.info.CPUPercent = 0
				}
			}
		}
		nextSamples[r.info.PID] = procCPUSample{ticks: r.ticks, at: now}
		out = append(out, r.info)
	}
	c.prevProcCPU = nextSamples
	c.procMu.Unlock()

	sort.Slice(out, func(i, j int) bool {
		return out[i].PID < out[j].PID
	})
	return out
}

// ProcessDetails returns a richer snapshot for the Process Inspector modal.
// Returns (nil, false) when the process no longer exists or cannot be read.
func (c *LinuxCollector) ProcessDetails(ctx context.Context, pid int) (*ProcessDetails, bool) {
	if ctx.Err() != nil || pid <= 0 {
		return nil, false
	}

	dir := filepath.Join(c.procRoot, strconv.Itoa(pid))
	st, ok := c.readProcStat(dir, pid)
	if !ok {
		return nil, false
	}

	now := c.nowFunc()
	bootTime := c.readBootTime()
	totalMem := c.readTotalMemoryBytes()

	rssBytes := st.rssPages * c.pageSize
	var memPct float64
	if totalMem > 0 {
		memPct = format.ClampPercent(float64(rssBytes) / float64(totalMem) * 100.0)
	}

	_, runtimeSec := computeProcessTiming(st.startTicks, c.clkTck, bootTime, now)

	// Look up most recent CPU% if available.
	var cpuPct float64
	curTicks := st.utime + st.stime
	c.procMu.Lock()
	if prev, exists := c.prevProcCPU[pid]; exists {
		dt := now.Sub(prev.at).Seconds()
		if dt > 0 && curTicks >= prev.ticks {
			cpuPct = (float64(curTicks-prev.ticks) / c.clkTck / dt) * 100.0
		}
	}
	c.procMu.Unlock()

	ppid := st.ppid
	threads := st.numThreads
	nice := st.nice

	details := &ProcessDetails{
		PID:            st.pid,
		PPID:           &ppid,
		Name:           st.name,
		Username:       c.readProcessUsername(dir),
		Status:         st.status,
		CPUPercent:     cpuPct,
		MemoryRSSBytes: rssBytes,
		MemoryPercent:  memPct,
		RuntimeSeconds: runtimeSec,
		Cmdline:        readProcCmdline(filepath.Join(dir, "cmdline")),
		Executable:     readLinkSafe(filepath.Join(dir, "exe")),
		CWD:            readLinkSafe(filepath.Join(dir, "cwd")),
		NumThreads:     &threads,
		Nice:           &nice,
	}

	if fds, err := os.ReadDir(filepath.Join(dir, "fd")); err == nil {
		n := len(fds)
		details.NumFDs = &n
	}
	if rBytes, wBytes, ok := readProcIO(filepath.Join(dir, "io")); ok {
		details.ReadBytes = &rBytes
		details.WriteBytes = &wBytes
	}

	return details, true
}

func (c *LinuxCollector) readProcessSummary(pid int, now time.Time, bootTime *time.Time, totalMem uint64) (ProcessInfo, uint64, bool) {
	dir := filepath.Join(c.procRoot, strconv.Itoa(pid))
	st, ok := c.readProcStat(dir, pid)
	if !ok {
		return ProcessInfo{}, 0, false
	}

	rssBytes := st.rssPages * c.pageSize
	var memPct float64
	if totalMem > 0 {
		memPct = format.ClampPercent(float64(rssBytes) / float64(totalMem) * 100.0)
	}

	createTime, runtimeSec := computeProcessTiming(st.startTicks, c.clkTck, bootTime, now)

	info := ProcessInfo{
		PID:            st.pid,
		Name:           st.name,
		Username:       c.readProcessUsername(dir),
		CPUPercent:     0,
		MemoryRSSBytes: rssBytes,
		MemoryPercent:  memPct,
		Status:         st.status,
		CreateTime:     createTime,
		RuntimeSeconds: runtimeSec,
	}
	return info, st.utime + st.stime, true
}

func (c *LinuxCollector) readProcStat(dir string, pid int) (parsedStat, bool) {
	data, err := os.ReadFile(filepath.Join(dir, "stat"))
	if err != nil {
		return parsedStat{}, false
	}
	return parseProcStatLine(string(data), pid)
}

func parseProcStatLine(line string, fallbackPID int) (parsedStat, bool) {
	openIdx := strings.IndexByte(line, '(')
	closeIdx := strings.LastIndexByte(line, ')')
	if openIdx < 0 || closeIdx <= openIdx || closeIdx+2 > len(line) {
		return parsedStat{}, false
	}

	pidStr := strings.TrimSpace(line[:openIdx])
	pid, err := strconv.Atoi(pidStr)
	if err != nil {
		pid = fallbackPID
	}

	name := line[openIdx+1 : closeIdx]
	if name == "" {
		name = fmt.Sprintf("PID %d", pid)
	}

	fields := strings.Fields(line[closeIdx+2:])
	if len(fields) < 22 {
		return parsedStat{}, false
	}

	ppid, _ := strconv.Atoi(fields[1])
	utime, _ := strconv.ParseUint(fields[11], 10, 64)
	stime, _ := strconv.ParseUint(fields[12], 10, 64)
	nice, _ := strconv.Atoi(fields[16])
	threads, _ := strconv.Atoi(fields[17])
	startTicks, _ := strconv.ParseUint(fields[19], 10, 64)
	rssPages, _ := strconv.ParseUint(fields[21], 10, 64)

	return parsedStat{
		pid:        pid,
		name:       name,
		status:     mapProcState(fields[0]),
		ppid:       ppid,
		utime:      utime,
		stime:      stime,
		nice:       nice,
		numThreads: threads,
		startTicks: startTicks,
		rssPages:   rssPages,
	}, true
}

func mapProcState(code string) string {
	switch code {
	case "R":
		return "running"
	case "S":
		return "sleeping"
	case "D":
		return "disk-sleep"
	case "Z":
		return "zombie"
	case "T":
		return "stopped"
	case "t":
		return "tracing-stop"
	case "X", "x":
		return "dead"
	case "I":
		return "idle"
	default:
		return "unknown"
	}
}

func computeProcessTiming(startTicks uint64, clkTck float64, bootTime *time.Time, now time.Time) (createTime *float64, runtimeSec *float64) {
	if bootTime == nil || clkTck <= 0 {
		return nil, nil
	}
	ct := float64(bootTime.Unix()) + float64(startTicks)/clkTck
	rt := float64(now.UnixNano())/1e9 - ct
	if rt < 0 {
		rt = 0
	}
	return &ct, &rt
}

func (c *LinuxCollector) readTotalMemoryBytes() uint64 {
	vals, err := c.readMemInfo()
	if err != nil {
		return 0
	}
	return vals["MemTotal"]
}

func (c *LinuxCollector) readProcessUsername(dir string) string {
	if f, err := os.Open(filepath.Join(dir, "status")); err == nil {
		defer f.Close()
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "Uid:") {
				fields := strings.Fields(line)
				if len(fields) >= 2 {
					if uid, err := strconv.Atoi(fields[1]); err == nil {
						return c.lookupUsername(uid)
					}
				}
				break
			}
		}
	}

	if fi, err := os.Stat(dir); err == nil {
		if st, ok := fi.Sys().(*syscall.Stat_t); ok {
			return c.lookupUsername(int(st.Uid))
		}
	}
	return ""
}

func readProcCmdline(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil
	}
	rawParts := bytes.Split(data, []byte{0})
	out := make([]string, 0, len(rawParts))
	for _, part := range rawParts {
		if len(part) == 0 {
			continue
		}
		out = append(out, string(part))
	}
	return out
}

func readLinkSafe(path string) string {
	target, err := os.Readlink(path)
	if err != nil {
		return ""
	}
	return target
}

func readProcIO(path string) (readBytes, writeBytes uint64, ok bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()

	var gotRead, gotWrite bool
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		key, val, found := strings.Cut(scanner.Text(), ":")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		switch key {
		case "read_bytes":
			if v, err := strconv.ParseUint(val, 10, 64); err == nil {
				readBytes = v
				gotRead = true
			}
		case "write_bytes":
			if v, err := strconv.ParseUint(val, 10, 64); err == nil {
				writeBytes = v
				gotWrite = true
			}
		}
	}
	return readBytes, writeBytes, gotRead || gotWrite
}
