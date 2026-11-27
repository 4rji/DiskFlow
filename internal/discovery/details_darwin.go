package discovery

import (
	"context"
	"howett.net/plist"
	"os/exec"
	"time"
)

func enrich(ctx context.Context, ds []Device) {
	for i := range ds {
		d := &ds[i]
		if d.Interface != "" {
			continue
		}
		c, cancel := context.WithTimeout(ctx, 2*time.Second)
		data, e := exec.CommandContext(c, "/usr/sbin/diskutil", "info", "-plist", d.Mount).Output()
		cancel()
		if e != nil {
			continue
		}
		var v struct {
			VolumeName, MediaName, BusProtocol, SMARTStatus string
			FileVault, Encrypted                            *bool
		}
		if _, e = plist.Unmarshal(data, &v); e != nil {
			continue
		}
		if v.VolumeName != "" {
			d.Name = v.VolumeName
		}
		d.Model = v.MediaName
		d.Interface = v.BusProtocol
		d.Health = v.SMARTStatus
		for _, flag := range []*bool{v.Encrypted, v.FileVault} {
			if flag != nil {
				if *flag {
					d.Encryption = "Encrypted"
					break
				}
				d.Encryption = "Unencrypted"
			}
		}
	}
}
