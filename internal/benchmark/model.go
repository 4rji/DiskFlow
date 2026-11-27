package benchmark

import (
	"context"
	"diskflow/internal/filesystem"
	"fmt"
	"math"
	"math/bits"
	"sync"
	"time"
)

type Config struct {
	Target, Mode, Pattern                   string
	Size, Block                             int64
	Threads, Queue, Iterations, ReadPercent int
	Seconds                                 float64
	Direct, Durable, Compressible, Verify   bool
}

func Default() Config {
	return Config{Mode: "sequential", Pattern: "write", Size: 100 << 20, Block: 1 << 20, Threads: 1, Queue: 1, Iterations: 1, ReadPercent: 50}
}
func (c Config) Validate() error {
	switch c.Mode {
	case "sequential", "random", "mixed", "sustained", "concurrent", "small-files":
	default:
		return fmt.Errorf("unknown workload %q", c.Mode)
	}
	if c.Pattern == "write-read" {
		if c.Mode != "sequential" || c.Seconds != 0 {
			return fmt.Errorf("write then read requires sequential, full-file passes")
		}
	} else if c.Pattern != "read" && c.Pattern != "write" {
		return fmt.Errorf("choose read, write or write-read")
	}
	if c.Queue != 1 {
		return fmt.Errorf("these synchronous transports support queue depth 1 per worker")
	}
	if c.Size <= 0 || c.Size > 1<<50 || c.Block <= 0 || c.Block > 64<<20 || c.Block > c.Size {
		return fmt.Errorf("invalid file or block size (maximum block 64 MiB)")
	}
	if c.Threads < 1 || c.Threads > 128 || int64(c.Threads)*c.Block > 256<<20 || int64(c.Threads) > c.blocks() {
		return fmt.Errorf("invalid worker count or buffer budget (256 MiB)")
	}
	if c.Iterations < 1 || c.Iterations > 10000 || c.ReadPercent < 0 || c.ReadPercent > 100 || c.Seconds < 0 || c.Seconds > 86400 || math.IsNaN(c.Seconds) {
		return fmt.Errorf("invalid iteration, duration or read ratio")
	}
	if c.Direct && (c.Block%4096 != 0 || c.Size%4096 != 0) {
		return fmt.Errorf("direct I/O needs 4096-byte aligned sizes")
	}
	if c.Mode == "small-files" && c.blocks() > 20000 {
		return fmt.Errorf("small-file workload supports up to 20000 files per run")
	}
	return nil
}
func (c Config) blocks() int64 { return (c.Size + c.Block - 1) / c.Block }

type Sample struct {
	Phase                                         string   `json:"Phase,omitempty"`
	FinishedWrite                                 *float64 `json:"FinishedWrite,omitempty"`
	Seconds, Read, Write, IOPS, Latency, Progress float64
	CPU, Memory, Network, Temperature             *float64
}
type Summary struct {
	WriteSeconds                                              float64 `json:"WriteSeconds,omitempty"`
	ReadSeconds                                               float64 `json:"ReadSeconds,omitempty"`
	ReadBytes, WriteBytes, Ops                                int64
	Seconds, Read, Write, IOPS, Min, Mean, Max, P50, P95, P99 float64
}
type Result struct {
	ID                   int64
	Started              time.Time
	Config               Config
	Scope, Status, Error string
	Summary              Summary
	Samples              []Sample
	Verified             bool
}
type Engine interface {
	Run(context.Context, filesystem.Storage, Config, func(*Sample)) (Result, error)
}

// Histogram uses 16 sub-buckets per power of two, with nanosecond precision at the low end.
type counters struct {
	sync.Mutex
	r, w, ops int64
	sum       float64
	min, max  int64
	hist      [1024]int64
}

func (c *counters) add(n int, read bool, d time.Duration) {
	c.Lock()
	defer c.Unlock()
	ns := max(int64(1), d.Nanoseconds())
	if c.ops == 0 || ns < c.min {
		c.min = ns
	}
	c.max = max(c.max, ns)
	c.sum += float64(ns)
	c.ops++
	if read {
		c.r += int64(n)
	} else {
		c.w += int64(n)
	}
	order := bits.Len64(uint64(ns)) - 1
	sub := int((uint64(ns)<<(63-order))>>59) & 15
	c.hist[16*order+sub]++
}
func (c *counters) snapshot(elapsed float64) Summary {
	c.Lock()
	defer c.Unlock()
	s := Summary{ReadBytes: c.r, WriteBytes: c.w, Ops: c.ops, Seconds: elapsed}
	if elapsed <= 0 || c.ops == 0 {
		return s
	}
	s.Read = float64(c.r) / elapsed / 1048576
	s.Write = float64(c.w) / elapsed / 1048576
	s.IOPS = float64(c.ops) / elapsed
	s.Min = float64(c.min) / 1e6
	s.Max = float64(c.max) / 1e6
	s.Mean = c.sum / float64(c.ops) / 1e6
	quantile := func(p float64) float64 {
		rank := int64(math.Ceil(float64(c.ops) * p))
		for i, n := range c.hist {
			rank -= n
			if rank <= 0 {
				return min(s.Max, max(s.Min, math.Ldexp(1+float64(i%16+1)/16, i/16)/1e6))
			}
		}
		return s.Max
	}
	s.P50 = quantile(.5)
	s.P95 = quantile(.95)
	s.P99 = quantile(.99)
	return s
}
