package benchmark

import (
	"context"
	"diskflow/internal/transport"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFileWorkloadsAndCleanup(t *testing.T) {
	for _, mode := range []string{"sequential", "random", "mixed", "concurrent", "sustained", "small-files"} {
		for _, direction := range []string{"read", "write"} {
			t.Run(mode+"/"+direction, func(t *testing.T) {
				dir := t.TempDir()
				keep := filepath.Join(dir, "user-data")
				if e := os.WriteFile(keep, []byte("preserve"), 0600); e != nil {
					t.Fatal(e)
				}
				c := Default()
				c.Size = 4096*12 + 13
				c.Block = 4096
				c.Mode = mode
				c.Pattern = direction
				c.Threads = 3
				c.Iterations = 2
				c.Verify = true
				c.Durable = true
				r, e := (Runner{}).Run(t.Context(), transport.Local(dir), c, nil)
				if e != nil {
					t.Fatal(e)
				}
				if !r.Verified || r.Status != "completed" || r.Summary.Ops != 26 || r.Summary.P50 > r.Summary.P95 || r.Summary.P99 > r.Summary.Max {
					t.Fatalf("bad summary %+v", r)
				}
				if mode != "mixed" && mode != "random" && r.Summary.ReadBytes+r.Summary.WriteBytes != c.Size*2 {
					t.Fatal("byte accounting")
				}
				files, e := os.ReadDir(dir)
				data, _ := os.ReadFile(keep)
				if e != nil || len(files) != 1 || string(data) != "preserve" {
					t.Fatal("unexpected cleanup", files, e)
				}
			})
		}
	}
}
func TestPauseAndCancel(t *testing.T) {
	g := &Gate{}
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	c := Default()
	c.Seconds = 30
	c.Size = 1 << 20
	c.Block = 4096
	g.Pause(true)
	go func() { _, e := (Runner{Gate: g}).Run(ctx, transport.Local(dir), c, nil); done <- e }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("cancel stalled during pause")
	}
	if a, _ := os.ReadDir(dir); len(a) != 0 {
		t.Fatal("scratch directory remains")
	}
}

type limited struct{ transport.Local }

func (l limited) Direct() bool               { return false }
func (l limited) Available() (uint64, error) { return 1, nil }
func TestPreflight(t *testing.T) {
	d := t.TempDir()
	c := Default()
	for _, direct := range []bool{true, false} {
		c.Direct = direct
		if _, e := (Runner{}).Run(t.Context(), limited{transport.Local(d)}, c, nil); e == nil {
			t.Fatal("unsupported I/O or insufficient capacity accepted")
		}
	}
	path := filepath.Join(d, "existing")
	os.WriteFile(path, []byte("keep"), 0600)
	if _, e := (Runner{}).Run(t.Context(), transport.Local(path), c, nil); e == nil {
		t.Fatal("regular file accepted")
	}
	b, _ := os.ReadFile(path)
	if string(b) != "keep" {
		t.Fatal("overwrote existing file")
	}
}
func TestDirectAligned(t *testing.T) {
	c := Default()
	c.Block = 4096
	c.Size = 4096 * 32
	c.Threads = 2
	c.Verify = true
	c.Direct = true
	r, e := (Runner{}).Run(t.Context(), transport.Local(t.TempDir()), c, nil)
	if e != nil {
		t.Fatal(e)
	}
	if !r.Verified {
		t.Fatal("verification skipped")
	}
	c.Block++
	if c.Validate() == nil {
		t.Fatal("unaligned direct accepted")
	}
}

func TestWriteThenReadUsesSeparatePhaseTimes(t *testing.T) {
	dir := t.TempDir()
	c := Default()
	c.Pattern = "write-read"
	c.Size = 4 << 20
	c.Block = 64 << 10
	c.Threads = 2
	c.Iterations = 2
	c.Verify = true
	c.Direct = true
	r, err := (Runner{}).Run(t.Context(), transport.Local(dir), c, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := r.Summary
	if !r.Verified || s.WriteBytes != c.Size*2 || s.ReadBytes != s.WriteBytes || s.Ops != int64(4)*c.blocks() {
		t.Fatalf("unexpected totals %+v", s)
	}
	if s.WriteSeconds <= 0 || s.ReadSeconds <= 0 || s.Seconds != s.ReadSeconds+s.WriteSeconds || s.Write != float64(s.WriteBytes)/1048576/s.WriteSeconds || s.Read != float64(s.ReadBytes)/1048576/s.ReadSeconds {
		t.Fatalf("wrong phase denominator %+v", s)
	}
	var reading bool
	var progress float64
	for _, v := range r.Samples {
		if v.Progress < progress {
			t.Fatal("progress went backwards")
		}
		progress = v.Progress
		switch v.Phase {
		case "write":
			if reading || v.Read != 0 || v.Progress > .5 {
				t.Fatal(v)
			}
		case "read":
			reading = true
			if v.Write != 0 || v.Progress < .5 || v.FinishedWrite == nil || *v.FinishedWrite != s.Write {
				t.Fatal(v)
			}
		default:
			t.Fatal("missing phase")
		}
	}
	if !reading || progress != 1 {
		t.Fatal("missing final reading")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Fatal("cleanup", err)
	}
}

func TestCancelBetweenWriteAndRead(t *testing.T) {
	c := Default()
	c.Pattern = "write-read"
	c.Size = 1 << 20
	c.Block = 4096
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	dir := t.TempDir()
	r, err := (Runner{}).Run(ctx, transport.Local(dir), c, func(v *Sample) {
		if v.Phase == "write" && v.Progress == .5 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || r.Summary.ReadBytes != 0 || r.Status != "cancelled" {
		t.Fatal(r.Status, err, r.Summary)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Fatal("cancel cleanup", err)
	}
}
