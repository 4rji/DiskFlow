package benchmark

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	crand "crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"time"
	"unsafe"

	"diskflow/internal/filesystem"
)

// Gate accounts for pause time separately from the workload clock.
type Gate struct {
	mu     sync.Mutex
	paused time.Time
	lost   time.Duration
	wake   chan struct{}
}

func (g *Gate) Pause(on bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if on && g.paused.IsZero() {
		g.paused = time.Now()
		g.wake = make(chan struct{})
	} else if !on && !g.paused.IsZero() {
		g.lost += time.Since(g.paused)
		g.paused = time.Time{}
		close(g.wake)
	}
}
func (g *Gate) clock() time.Time {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	if !g.paused.IsZero() {
		now = g.paused
	}
	return now.Add(-g.lost)
}
func (g *Gate) wait(ctx context.Context) error {
	g.mu.Lock()
	ch := g.wake
	paused := !g.paused.IsZero()
	g.mu.Unlock()
	if paused {
		select {
		case <-ctx.Done():
		case <-ch:
		}
	}
	return ctx.Err()
}

type Runner struct{ Gate *Gate }
type worker struct {
	c            Config
	ws           filesystem.Workspace
	index        int
	first, count int64
	data         []byte
	cipher       cipher.Block
	files        []string
	file         filesystem.File
}

func newWorker(c Config, ws filesystem.Workspace, i int, key []byte) *worker {
	raw := make([]byte, int(c.Block)+4095)
	addr := uintptr(unsafe.Pointer(&raw[0]))
	skip := int((-addr) & 4095)
	b, _ := aes.NewCipher(key)
	base, rem := c.blocks()/int64(c.Threads), c.blocks()%int64(c.Threads)
	idx := int64(i)
	n := base
	if idx < rem {
		n++
	}
	return &worker{c: c, ws: ws, index: i, first: idx*base + min(idx, rem), count: n, data: raw[skip : skip+int(c.Block)], cipher: b}
}
func (w *worker) payload(block int64) []byte {
	global := w.first + block
	b := w.data[:min(w.c.Block, w.c.Size-global*w.c.Block)]
	clear(b)
	if !w.c.Compressible {
		var iv [16]byte
		binary.BigEndian.PutUint64(iv[:8], uint64(global))
		cipher.NewCTR(w.cipher, iv[:]).XORKeyStream(b, b)
	}
	return b
}
func (w *worker) prepare(ctx context.Context) error {
	small := w.c.Mode == "small-files"
	initData := w.c.Verify && w.c.Seconds > 0 || w.c.Pattern == "read" || w.c.Mode == "mixed" || w.c.Mode == "random"
	for j := int64(0); j < w.count; j++ {
		if e := ctx.Err(); e != nil {
			return e
		}
		if j == 0 || small {
			n := fmt.Sprintf("%03d-%d", w.index, j)
			f, e := w.ws.Create(n, w.c.Direct)
			if e != nil {
				return e
			}
			w.file = f
			w.files = append(w.files, n)
		}
		if initData {
			off := j * w.c.Block
			if small {
				off = 0
			}
			if e := write(w.file, w.payload(j), off); e != nil {
				return e
			}
		}
		if small {
			if e := w.file.Close(); e != nil {
				return e
			}
			w.file = nil
		} else if !initData {
			break
		}
	}
	if initData && w.file != nil && (w.c.Durable || w.c.Direct) {
		return w.file.Sync()
	}
	return nil
}
func write(f filesystem.File, b []byte, off int64) error {
	n, e := f.WriteAt(b, off)
	if e == nil && n != len(b) {
		return fmt.Errorf("short write")
	}
	return e
}
func read(f filesystem.File, b []byte, off int64) error {
	n, e := f.ReadAt(b, off)
	if e == nil && n != len(b) {
		return fmt.Errorf("short read")
	}
	return e
}
func (w *worker) op(j int64, reading, verify bool, m *counters) (err error) {
	off := j * w.c.Block
	buf := w.data[:min(w.c.Block, w.c.Size-(j+w.first)*w.c.Block)]
	var expected [32]byte
	if verify {
		expected = sha256.Sum256(w.payload(j))
	}
	if !reading {
		w.payload(j)
	}
	start := time.Now()
	f := w.file
	small := w.c.Mode == "small-files"
	if small {
		f, err = w.ws.Open(w.files[j], w.c.Direct)
		if err != nil {
			return err
		}
		off = 0
	}
	if reading {
		err = read(f, buf, off)
	} else {
		err = write(f, buf, off)
		if err == nil && w.c.Durable {
			err = f.Sync()
		}
	}
	if small {
		err = errors.Join(err, f.Close())
	}
	if err != nil {
		return err
	}
	if verify {
		actual := sha256.Sum256(buf)
		if !bytes.Equal(actual[:], expected[:]) {
			return fmt.Errorf("checksum mismatch at block %d", j+w.first)
		}
	} else {
		m.add(len(buf), reading, time.Since(start))
	}
	return nil
}
func (w *worker) cleanup() error {
	var err error
	if w.file != nil {
		err = w.file.Close()
	}
	for _, n := range w.files {
		err = errors.Join(err, w.ws.Remove(n))
	}
	return err
}
func parallel(ctx context.Context, workers []*worker, fn func(context.Context, *worker) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	var once sync.Once
	var first error
	for _, w := range workers {
		wg.Go(func() {
			if e := fn(ctx, w); e != nil {
				once.Do(func() { first = e; cancel() })
			}
		})
	}
	wg.Wait()
	return first
}
func (r Runner) Run(ctx context.Context, store filesystem.Storage, c Config, emit func(*Sample)) (res Result, err error) {
	res = Result{Config: c, Started: time.Now().UTC(), Scope: "filesystem", Status: "completed", Samples: []Sample{}}
	defer func() {
		if err != nil {
			res.Status = "failed"
			if errors.Is(err, context.Canceled) {
				res.Status = "cancelled"
			}
			res.Error = err.Error()
		}
	}()
	if err = c.Validate(); err != nil {
		return
	}
	if c.Direct && !store.Direct() {
		return res, fmt.Errorf("cache bypass unavailable for this transport")
	}
	avail, e := store.Available()
	if e != nil {
		return res, fmt.Errorf("capacity check: %w", e)
	}
	needed := uint64(c.Size)
	if c.Mode == "small-files" {
		needed += uint64(c.blocks()) * 4096
	}
	if avail < needed {
		return res, fmt.Errorf("insufficient space: need %d bytes, available %d", needed, avail)
	}
	ws, e := store.Workspace()
	if e != nil {
		return res, e
	}
	defer func() { err = errors.Join(err, ws.Close()) }()
	key := make([]byte, 32)
	crand.Read(key)
	workers := make([]*worker, c.Threads)
	for i := range workers {
		workers[i] = newWorker(c, ws, i, key)
		defer func(w *worker) { err = errors.Join(err, w.cleanup()) }(workers[i])
	}
	if err = parallel(ctx, workers, func(ctx context.Context, w *worker) error { return w.prepare(ctx) }); err != nil {
		return
	}
	gate := r.Gate
	if gate == nil {
		gate = &Gate{}
	}
	var totals counters
	directions := []string{c.Pattern}
	if c.Pattern == "write-read" {
		directions = []string{"write", "read"}
	}
	for _, direction := range directions {
		if err = ctx.Err(); err != nil {
			return
		}
		if err = measurePhase(ctx, workers, gate, &totals, &res, direction, emit); err != nil {
			return
		}
	}
	if err == nil && c.Verify {
		err = parallel(ctx, workers, func(ctx context.Context, w *worker) error {
			for j := int64(0); j < w.count; j++ {
				if e := ctx.Err(); e != nil {
					return e
				}
				if e := w.op(j, true, true, nil); e != nil {
					return e
				}
			}
			return nil
		})
		res.Verified = err == nil
	}
	return
}

// measurePhase keeps one wall clock per pass direction and one latency histogram
// across the run. Both phases operate on the same exclusively owned files.
func measurePhase(ctx context.Context, workers []*worker, gate *Gate, m *counters, res *Result, direction string, emit func(*Sample)) error {
	c := res.Config
	var err error
	start := gate.clock()
	before := res.Summary
	paired := c.Pattern == "write-read"
	type completion struct {
		elapsed float64
		err     error
	}
	done := make(chan completion, 1)
	go func() {
		runErr := parallel(ctx, workers, func(ctx context.Context, w *worker) error {
			for iter := 0; iter < c.Iterations; iter++ {
				begin := gate.clock()
				for i := int64(0); ; i++ {
					if e := gate.wait(ctx); e != nil {
						return e
					}
					if c.Seconds > 0 {
						if i > 0 && gate.clock().Sub(begin).Seconds() >= c.Seconds {
							break
						}
					} else if i >= w.count {
						break
					}
					j := i % w.count
					if c.Mode == "random" || c.Mode == "mixed" {
						j = rand.Int64N(w.count)
					}
					reading := direction == "read"
					if c.Mode == "mixed" {
						reading = rand.IntN(100) < c.ReadPercent
					}
					if e := w.op(j, reading, false, m); e != nil {
						return e
					}
				}
			}
			// Count the final flush in write throughput before any worker starts reading.
			if paired && direction == "write" {
				if err := w.file.Sync(); err != nil {
					return fmt.Errorf("flush before read: %w", err)
				}
			}
			return nil
		})
		done <- completion{gate.clock().Sub(start).Seconds(), runErr}
	}()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	last := before
	sample := func(final bool, elapsed float64) {
		s := m.snapshot(before.Seconds + elapsed)
		if paired && elapsed > 0 {
			if direction == "write" {
				s.WriteSeconds = elapsed
				s.Write = float64(s.WriteBytes) / 1048576 / elapsed
			} else {
				s.WriteSeconds = before.WriteSeconds
				s.Write = before.Write
				s.ReadSeconds = elapsed
				s.Read = float64(s.ReadBytes) / 1048576 / elapsed
			}
		}
		res.Summary = s
		dt := s.Seconds - last.Seconds
		if dt <= 0 {
			return
		}
		progress := float64(s.Ops-before.Ops) / (float64(c.blocks()) * float64(c.Iterations))
		if c.Seconds > 0 {
			progress = elapsed / (c.Seconds * float64(c.Iterations))
		}
		if final && err == nil {
			progress = 1
		}
		v := Sample{Seconds: s.Seconds, Read: float64(s.ReadBytes-last.ReadBytes) / 1048576 / dt, Write: float64(s.WriteBytes-last.WriteBytes) / 1048576 / dt, IOPS: float64(s.Ops-last.Ops) / dt, Progress: min(1, progress)}
		if paired {
			v.Phase = direction
			v.Progress *= 0.5
			if direction == "read" {
				v.Progress += 0.5
				v.FinishedWrite = &before.Write
			}
		}
		if ops := s.Ops - last.Ops; ops > 0 {
			v.Latency = (s.Mean*float64(s.Ops) - last.Mean*float64(last.Ops)) / float64(ops)
		}
		if len(res.Samples) >= 4096 {
			copy(res.Samples, res.Samples[1:])
			res.Samples = res.Samples[:4095]
		}
		if emit != nil {
			emit(&v)
		}
		res.Samples = append(res.Samples, v)
		last = s
	}
loop:
	for {
		select {
		case end := <-done:
			err = end.err
			sample(true, end.elapsed)
			break loop
		case <-tick.C:
			sample(false, gate.clock().Sub(start).Seconds())
		}
	}
	return err
}
