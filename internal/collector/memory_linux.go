//go:build linux

package collector

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jorge-gch/vtop/internal/format"
)

// MemoryInfo reads /proc/meminfo and computes RAM (including cached and
// buffers) and SWAP usage independently.
func (c *LinuxCollector) MemoryInfo(ctx context.Context) MemoryInfo {
	if ctx.Err() != nil {
		return MemoryInfo{}
	}

	values, err := c.readMemInfo()
	if err != nil || len(values) == 0 {
		return MemoryInfo{}
	}

	var out MemoryInfo

	if total, ok := values["MemTotal"]; ok {
		free := values["MemFree"]
		buffers := values["Buffers"]
		cached := values["Cached"] + values["SReclaimable"]
		if shmem := values["Shmem"]; cached > shmem {
			cached -= shmem
		}

		avail, hasAvail := values["MemAvailable"]
		if !hasAvail {
			avail = free + buffers + cached
			if avail > total {
				avail = total
			}
		}

		var used uint64
		if total >= avail {
			used = total - avail
		}

		var pct float64
		if total > 0 {
			pct = format.ClampPercent(float64(used) / float64(total) * 100.0)
		}

		out.RAM = &RAMInfo{
			TotalBytes:     total,
			UsedBytes:      used,
			AvailableBytes: avail,
			FreeBytes:      free,
			CachedBytes:    cached,
			BuffersBytes:   buffers,
			Percent:        pct,
		}
	}

	if swapTotal, ok := values["SwapTotal"]; ok {
		swapFree := values["SwapFree"]
		var swapUsed uint64
		if swapTotal >= swapFree {
			swapUsed = swapTotal - swapFree
		}
		var pct float64
		if swapTotal > 0 {
			pct = format.ClampPercent(float64(swapUsed) / float64(swapTotal) * 100.0)
		}
		out.Swap = &SwapInfo{
			TotalBytes: swapTotal,
			UsedBytes:  swapUsed,
			FreeBytes:  swapFree,
			Percent:    pct,
		}
	}

	return out
}

func (c *LinuxCollector) readMemInfo() (map[string]uint64, error) {
	f, err := os.Open(filepath.Join(c.procRoot, "meminfo"))
	if err != nil {
		return nil, err
	}
	defer f.Close()

	values := make(map[string]uint64, 32)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		key, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		val, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			continue
		}
		// /proc/meminfo reports KiB unless unit is omitted.
		if len(fields) >= 2 && strings.EqualFold(fields[1], "kB") {
			val *= 1024
		}
		values[strings.TrimSpace(key)] = val
	}
	return values, scanner.Err()
}
