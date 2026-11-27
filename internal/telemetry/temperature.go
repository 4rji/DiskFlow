package telemetry

import (
	"context"
	"diskflow/internal/discovery"
	"encoding/json"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"
)

// SMART polling runs off the measurement path. Missing hardware or permissions
// leave the sample absent. Only the sensor for the selected volume is eligible.
func MonitorDisk(ctx context.Context, d discovery.Device) func() *float64 {
	var current atomic.Pointer[float64]
	tool, e := exec.LookPath("smartctl")
	if e != nil || !strings.HasPrefix(d.Source, "/dev/") {
		return current.Load
	}
	go func() {
		dev := physicalDevice(ctx, d.Source)
		if dev == "" {
			return
		}
		tick := time.NewTicker(5 * time.Second)
		defer tick.Stop()
		for {
			p, cancel := context.WithTimeout(ctx, 2*time.Second)
			raw, _ := exec.CommandContext(p, tool, "-A", "-j", dev).Output()
			cancel()
			var s struct{ Temperature *struct{ Current float64 } }
			if json.Unmarshal(raw, &s) == nil && s.Temperature != nil {
				current.Store(&s.Temperature.Current)
			} else {
				current.Store(nil)
			}
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
	return current.Load
}
