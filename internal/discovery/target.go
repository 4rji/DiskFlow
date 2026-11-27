package discovery

import (
	"context"
	"github.com/shirou/gopsutil/v4/disk"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Match the mount by device number as well as path, including APFS firmlinks.
func Target(ctx context.Context, path string) (Device, bool) {
	info, e := os.Stat(path)
	if e != nil {
		return Device{}, false
	}
	part, e := disk.PartitionsWithContext(ctx, true)
	if e != nil {
		return Device{}, false
	}
	abs, _ := filepath.Abs(path)
	best := -1
	var d Device
	for _, p := range part {
		fi, e := os.Stat(p.Mountpoint)
		if e != nil || fi.Sys().(*syscall.Stat_t).Dev != info.Sys().(*syscall.Stat_t).Dev {
			continue
		}
		score := 0
		if abs == p.Mountpoint || strings.HasPrefix(abs, strings.TrimSuffix(p.Mountpoint, "/")+"/") {
			score = len(p.Mountpoint)
		}
		if score <= best {
			continue
		}
		best = score
		d = Device{Source: p.Device, Mount: p.Mountpoint, FS: p.Fstype}
	}
	return d, best >= 0
}
