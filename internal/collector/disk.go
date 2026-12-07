package collector

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"github.com/jorge-gch/vtop/internal/format"
)

var ignoredFSTypes = map[string]struct{}{
	"proc": {}, "sysfs": {}, "devpts": {}, "tmpfs": {}, "devtmpfs": {},
	"cgroup": {}, "cgroup2": {}, "pstore": {}, "securityfs": {}, "debugfs": {},
	"tracefs": {}, "configfs": {}, "fusectl": {}, "mqueue": {}, "hugetlbfs": {},
	"autofs": {}, "binfmt_misc": {}, "overlay": {}, "squashfs": {}, "nsfs": {},
	"rpc_pipefs": {}, "efivarfs": {}, "bpf": {}, "ramfs": {}, "selinuxfs": {},
	"fuse.portal": {}, "fuse.gvfsd-fuse": {},
}

// DiskUsage reads /proc/mounts and queries syscall.Statfs for mounted physical
// filesystems, deduplicated by device.
func (c *LinuxCollector) DiskUsage(ctx context.Context) []DiskUsage {
	if ctx.Err() != nil {
		return nil
	}

	f, err := os.Open(filepath.Join(c.procRoot, "mounts"))
	if err != nil {
		return nil
	}
	defer f.Close()

	seenDev := make(map[string]struct{})
	seenMount := make(map[string]struct{})
	var disks []DiskUsage

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if ctx.Err() != nil {
			break
		}
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 {
			continue
		}
		dev := fields[0]
		mount := unescapeMountPath(fields[1])
		fsType := fields[2]

		if _, skip := ignoredFSTypes[fsType]; skip {
			continue
		}
		if !strings.HasPrefix(dev, "/dev/") && fsType != "zfs" && fsType != "nfs" && fsType != "nfs4" && fsType != "cifs" {
			continue
		}
		if strings.HasPrefix(dev, "/dev/loop") {
			continue
		}
		if _, dup := seenDev[dev]; dup {
			continue
		}
		if _, dup := seenMount[mount]; dup {
			continue
		}

		var st syscall.Statfs_t
		if err := c.statfsFunc(mount, &st); err != nil {
			continue
		}
		if st.Blocks == 0 || st.Bsize <= 0 {
			continue
		}

		bsize := uint64(st.Bsize)
		total := st.Blocks * bsize
		free := st.Bfree * bsize
		avail := st.Bavail * bsize
		var used uint64
		if total >= free {
			used = total - free
		}
		var pct float64
		if total > 0 {
			pct = format.ClampPercent(float64(used) / float64(total) * 100.0)
		}

		seenDev[dev] = struct{}{}
		seenMount[mount] = struct{}{}

		disks = append(disks, DiskUsage{
			Device:     dev,
			Mountpoint: mount,
			FSType:     fsType,
			TotalBytes: total,
			UsedBytes:  used,
			FreeBytes:  avail,
			Percent:    pct,
		})
	}

	sort.Slice(disks, func(i, j int) bool {
		if disks[i].Mountpoint == "/" {
			return true
		}
		if disks[j].Mountpoint == "/" {
			return false
		}
		return disks[i].Mountpoint < disks[j].Mountpoint
	})

	return disks
}

func unescapeMountPath(s string) string {
	replacer := strings.NewReplacer(
		`\040`, " ",
		`\011`, "\t",
		`\012`, "\n",
		`\134`, `\`,
	)
	return replacer.Replace(s)
}
