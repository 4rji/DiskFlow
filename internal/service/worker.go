package service

import (
	"context"
	"diskflow/internal/benchmark"
	"diskflow/internal/discovery"
	"diskflow/internal/telemetry"
	"diskflow/internal/transport"
	"encoding/json"
	"io"
)

func Worker(ctx context.Context, input io.Reader, output io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var c benchmark.Config
	dec := json.NewDecoder(input)
	if e := dec.Decode(&c); e != nil {
		return e
	}
	go func() { io.Copy(io.Discard, input); cancel() }()
	thermal := func() *float64 { return nil }
	if d, ok := discovery.Target(ctx, c.Target); ok {
		thermal = telemetry.MonitorDisk(ctx, d)
	}
	host := &telemetry.Host{}
	host.Sample(ctx, &benchmark.Sample{})
	r, e := (benchmark.Runner{}).Run(ctx, transport.Local(c.Target), c, func(v *benchmark.Sample) {
		host.Sample(ctx, v)
		v.Temperature = thermal()
		if json.NewEncoder(output).Encode(Event{Sample: v}) != nil {
			cancel()
		}
	})
	if x := json.NewEncoder(output).Encode(Event{Result: &r}); x != nil {
		return x
	}
	return e
}
