package tests

import (
	"context"
	"diskflow/internal/benchmark"
	"diskflow/internal/database"
	"diskflow/internal/service"
	"net"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

func TestNetworkOnly(t *testing.T) {
	binary, e := exec.LookPath("iperf3")
	if e != nil {
		t.Skip("iperf3 unavailable")
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	port := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	l.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "-s", "-1", "-B", "127.0.0.1", "-p", port)
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { cancel(); cmd.Wait() }()
	time.Sleep(200 * time.Millisecond)
	t.Setenv("DISKFLOW_HOME", t.TempDir())
	db, e := database.Open()
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	c := benchmark.Default()
	c.Target = "iperf3://127.0.0.1:" + port
	c.Seconds = 1
	r, e := (service.Service{Store: db}).Run(ctx, c, nil, nil)
	if e != nil || r.Scope != "network only" || r.Summary.WriteBytes <= 0 || len(r.Samples) == 0 {
		t.Fatalf("iperf3 result %+v (%v)", r, e)
	}
}
