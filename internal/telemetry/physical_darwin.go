package telemetry

import (
	"context"
	"howett.net/plist"
	"os/exec"
	"strings"
)

func physicalDevice(ctx context.Context, source string) string {
	for i := 0; i < 3; i++ {
		b, e := exec.CommandContext(ctx, "/usr/sbin/diskutil", "info", "-plist", source).Output()
		if e != nil {
			return ""
		}
		var d struct {
			Whole                              bool
			VirtualOrPhysical, ParentWholeDisk string
			APFSPhysicalStores                 []struct{ DeviceIdentifier string }
		}
		if _, e = plist.Unmarshal(b, &d); e != nil {
			return ""
		}
		if len(d.APFSPhysicalStores) == 1 {
			source = "/dev/" + d.APFSPhysicalStores[0].DeviceIdentifier
			continue
		}
		if len(d.APFSPhysicalStores) > 1 {
			return ""
		}
		if d.Whole {
			if strings.EqualFold(d.VirtualOrPhysical, "Virtual") {
				return ""
			}
			return source
		}
		if d.ParentWholeDisk == "" {
			return ""
		}
		source = "/dev/" + d.ParentWholeDisk
	}
	return ""
}
