//go:build windows

package collector

import (
	"context"
	"strings"

	"github.com/jorge-gch/vtop/internal/format"
	"github.com/shirou/gopsutil/v4/disk"
)

// DiskUsage enumerates mounted Windows volumes/drives via gopsutil/v4 and
// queries space usage for each ready filesystem.
func (c *WindowsCollector) DiskUsage(ctx context.Context) []DiskUsage {
	if ctx.Err() != nil {
		return nil
	}

	parts, err := disk.PartitionsWithContext(ctx, false)
	if err != nil && len(parts) == 0 {
		return nil
	}

	seen := make(map[string]struct{}, len(parts))
	disks := make([]DiskUsage, 0, len(parts))

	for _, p := range parts {
		if ctx.Err() != nil {
			break
		}
		mp := strings.TrimSpace(p.Mountpoint)
		if mp == "" {
			continue
		}
		normKey := strings.ToUpper(strings.TrimRight(mp, `\`))
		if _, dup := seen[normKey]; dup {
			continue
		}

		usage, uerr := disk.UsageWithContext(ctx, mp)
		if uerr != nil || usage == nil || usage.Total == 0 {
			continue
		}

		seen[normKey] = struct{}{}
		dev := strings.TrimSpace(p.Device)
		if dev == "" {
			dev = mp
		}
		disks = append(disks, DiskUsage{
			Device:     dev,
			Mountpoint: mp,
			FSType:     p.Fstype,
			TotalBytes: usage.Total,
			UsedBytes:  usage.Used,
			FreeBytes:  usage.Free,
			Percent:    format.ClampPercent(usage.UsedPercent),
		})
	}

	sortDisks(disks)
	return disks
}
