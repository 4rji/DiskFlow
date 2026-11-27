package discovery

import (
	"context"
	"github.com/shirou/gopsutil/v4/disk"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

type Device struct {
	Name, Model, Mount, Source, FS, Interface, Encryption, Health, Speed string
	Total, Used, Free                                                    uint64
	ReadOnly                                                             bool
	Temperature                                                          *float64
}

func List(ctx context.Context) ([]Device, error) {
	parts, e := disk.PartitionsWithContext(ctx, true)
	if e != nil {
		return nil, e
	}
	out := []Device{}
	seen := map[string]bool{}
	for _, p := range parts {
		network := slices.Contains([]string{"smbfs", "cifs", "smb3", "nfs", "nfs4", "fuse.sshfs"}, p.Fstype)
		if !network && !strings.HasPrefix(p.Device, "/dev/") && p.Mountpoint != "/" {
			continue
		}
		if seen[p.Mountpoint] || strings.HasPrefix(p.Mountpoint, "/System/Volumes/") && p.Mountpoint != "/System/Volumes/Data" {
			continue
		}
		seen[p.Mountpoint] = true
		d := Device{Name: filepath.Base(p.Mountpoint), Mount: p.Mountpoint, Source: p.Device, FS: p.Fstype, ReadOnly: slices.Contains(p.Opts, "ro")}
		if p.Mountpoint == "/" {
			d.Name = "System volume"
		}
		if network {
			d.Interface = strings.ToUpper(p.Fstype)
		}
		if s, e := disk.UsageWithContext(ctx, p.Mountpoint); e == nil {
			d.Total = s.Total
			d.Free = s.Free
			d.Used = s.Used
		}
		out = append(out, d)
	}
	enrich(ctx, out)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Mount < out[j].Mount })
	return out, nil
}
