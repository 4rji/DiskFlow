package service

import (
	"bytes"
	"context"
	"diskflow/internal/benchmark"
	"diskflow/internal/connections"
	"diskflow/internal/database"
	"diskflow/internal/discovery"
	"diskflow/internal/filesystem"
	"diskflow/internal/telemetry"
	"diskflow/internal/transport"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type Event struct {
	Sample *benchmark.Sample
	Result *benchmark.Result
}
type Service struct{ Store *database.Store }

func (s Service) Run(ctx context.Context, c benchmark.Config, g *benchmark.Gate, emit func(*benchmark.Sample)) (benchmark.Result, error) {
	if e := c.Validate(); e != nil {
		return benchmark.Result{}, e
	}
	target := c.Target
	var p connections.Profile
	if strings.HasPrefix(target, "@") {
		ps, e := s.Store.Profiles()
		if e != nil {
			return benchmark.Result{}, e
		}
		for _, v := range ps {
			if v.Name == target[1:] {
				p = v
				break
			}
		}
		if p.Name == "" {
			return benchmark.Result{}, fmt.Errorf("profile not found")
		}
		target = p.Target
	}
	u, e := connections.Parse(target)
	if e != nil {
		return benchmark.Result{}, e
	}
	c.Target = target
	r := benchmark.Result{Started: time.Now().UTC(), Config: c, Status: "completed"}
	switch u.Scheme {
	case "ssh":
		r.Scope = "remote disk"
		var remote benchmark.Result
		remote, e = runSSH(ctx, u, p, c, emit)
		if !remote.Started.IsZero() {
			r = remote
			r.Config = c
			r.Scope = "remote disk"
		}
	case "iperf3":
		r.Scope = "network only"
		e = iperf(ctx, u, &r, emit)
	default:
		scope := u.Scheme + " end-to-end"
		thermal := func() *float64 { return nil }
		if u.Scheme == "file" {
			scope = "mounted filesystem"
			if d, ok := discovery.Target(ctx, u.Path); ok {
				scope = d.FS + " filesystem"
				monitor, stop := context.WithCancel(ctx)
				defer stop()
				thermal = telemetry.MonitorDisk(monitor, d)
			}
		}
		var st filesystem.Storage
		var closeFn func() error
		st, closeFn, e = transport.Connect(ctx, u, p)
		if e == nil {
			host := &telemetry.Host{}
			host.Sample(ctx, &benchmark.Sample{})
			r, e = (benchmark.Runner{Gate: g}).Run(ctx, st, c, func(v *benchmark.Sample) {
				host.Sample(ctx, v)
				v.Temperature = thermal()
				if emit != nil {
					emit(v)
				}
			})
			e = errors.Join(e, closeFn())
		}
		r.Scope = scope
	}
	if ctx.Err() != nil {
		e = errors.Join(e, ctx.Err())
	}
	if e != nil {
		r.Status = "failed"
		if errors.Is(e, context.Canceled) {
			r.Status = "cancelled"
		}
		r.Error = e.Error()
	}
	saveErr := s.Store.Save(&r)
	return r, errors.Join(e, saveErr)
}
func runSSH(ctx context.Context, u *url.URL, p connections.Profile, c benchmark.Config, emit func(*benchmark.Sample)) (benchmark.Result, error) {
	var result benchmark.Result
	client, e := transport.SSH(ctx, u, p)
	if e != nil {
		return result, e
	}
	defer client.Close()
	session, e := client.NewSession()
	if e != nil {
		return result, e
	}
	defer session.Close()
	in, e := session.StdinPipe()
	if e != nil {
		return result, e
	}
	out, e := session.StdoutPipe()
	if e != nil {
		return result, e
	}
	var log bytes.Buffer
	session.Stderr = &log
	if e = session.Start("diskflow worker"); e != nil {
		return result, e
	}
	c.Target = u.Path
	if c.Target == "" {
		c.Target = "."
	}
	if e = json.NewEncoder(in).Encode(c); e != nil {
		return result, e
	}
	stop := context.AfterFunc(ctx, func() { in.Close() })
	defer stop()
	dec := json.NewDecoder(out)
	for {
		var ev Event
		e = dec.Decode(&ev)
		if e == io.EOF {
			break
		}
		if e != nil {
			return result, e
		}
		if ev.Sample != nil && emit != nil {
			emit(ev.Sample)
		}
		if ev.Result != nil {
			result = *ev.Result
		}
	}
	if e = session.Wait(); e != nil {
		return result, fmt.Errorf("remote worker: %w %s", e, strings.TrimSpace(log.String()))
	}
	if result.Started.IsZero() {
		return result, fmt.Errorf("remote worker returned no result")
	}
	if result.Error != "" {
		return result, errors.New(result.Error)
	}
	return result, nil
}
func iperf(ctx context.Context, u *url.URL, r *benchmark.Result, emit func(*benchmark.Sample)) error {
	if r.Config.Pattern == "write-read" || r.Config.Direct || r.Config.Durable || r.Config.Verify || r.Config.Compressible || r.Config.Mode != "sequential" || r.Config.Iterations != 1 {
		return fmt.Errorf("iperf3 accepts network stream count, direction and duration; storage workload options are unsupported")
	}
	if r.Config.Seconds != float64(int(r.Config.Seconds)) {
		return fmt.Errorf("iperf3 duration must be a whole number of seconds")
	}
	seconds := int(r.Config.Seconds)
	if seconds == 0 {
		seconds = 10
	}
	args := []string{"-c", u.Hostname(), "-J", "-t", strconv.Itoa(seconds), "-P", strconv.Itoa(r.Config.Threads)}
	if port := u.Port(); port != "" {
		args = append(args, "-p", port)
	}
	if r.Config.Pattern == "read" {
		args = append(args, "-R")
	}
	data, e := exec.CommandContext(ctx, "iperf3", args...).Output()
	if e != nil {
		return fmt.Errorf("iperf3: %w %s", e, string(data))
	}
	type stats struct {
		Seconds float64
		Bytes   int64
		Bits    float64 `json:"bits_per_second"`
		End     float64
	}
	var report struct {
		Error string
		End   struct {
			Recv stats `json:"sum_received"`
		}
		Intervals []struct{ Sum stats }
	}
	if e = json.Unmarshal(data, &report); e != nil {
		return e
	}
	if report.Error != "" {
		return errors.New(report.Error)
	}
	v := report.End.Recv
	if v.Seconds <= 0 {
		return fmt.Errorf("iperf3 missing receiver summary")
	}
	r.Summary.Seconds = v.Seconds
	reading := r.Config.Pattern == "read"
	if reading {
		r.Summary.ReadBytes = v.Bytes
		r.Summary.Read = v.Bits / 8 / 1048576
	} else {
		r.Summary.WriteBytes = v.Bytes
		r.Summary.Write = v.Bits / 8 / 1048576
	}
	for _, i := range report.Intervals {
		s := benchmark.Sample{Seconds: i.Sum.End, Progress: min(1, i.Sum.End/v.Seconds)}
		if reading {
			s.Read = i.Sum.Bits / 8 / 1048576
		} else {
			s.Write = i.Sum.Bits / 8 / 1048576
		}
		r.Samples = append(r.Samples, s)
		if emit != nil {
			emit(&s)
		}
	}
	return nil
}
