package telemetry

import (
	"context"
	"diskflow/internal/benchmark"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"

	"time"
)

type Provider interface {
	Sample(context.Context, *benchmark.Sample)
}
type Host struct {
	prev  time.Time
	bytes uint64
	cpu   cpu.TimesStat
}

func (h *Host) Sample(ctx context.Context, s *benchmark.Sample) {
	if ts, e := cpu.TimesWithContext(ctx, false); e == nil && len(ts) > 0 {
		t := ts[0]
		total := t.Total() - h.cpu.Total()
		if h.cpu.CPU != "" && total > 0 {
			v := max(0, min(100, 100*(1-(t.Idle-h.cpu.Idle+t.Iowait-h.cpu.Iowait)/total)))
			s.CPU = &v
		}
		h.cpu = t
	}
	if m, e := mem.VirtualMemoryWithContext(ctx); e == nil {
		s.Memory = &m.UsedPercent
	}
	if n, e := networkBytes(ctx); e == nil {
		now := time.Now()
		if !h.prev.IsZero() && n >= h.bytes {
			v := float64(n-h.bytes) / now.Sub(h.prev).Seconds() / 1048576
			s.Network = &v
		}
		h.bytes = n
		h.prev = now
	}
}
