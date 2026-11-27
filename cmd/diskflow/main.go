package main

import (
	"bufio"
	"context"
	"diskflow/internal/benchmark"
	"diskflow/internal/connections"
	"diskflow/internal/database"
	"diskflow/internal/discovery"
	"diskflow/internal/reports"
	"diskflow/internal/service"
	"diskflow/internal/telemetry"
	"diskflow/internal/transport"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
)

const help = `Disk Flow — Measure everything. Bottleneck nothing.

diskflow devices list [--json]
diskflow connections list [--json]
diskflow connections add --name NAME --target PATH_OR_URL [--key FILE] [--known-hosts FILE] [--password-stdin]
diskflow connections remove NAME
diskflow bench --target PATH_OR_URL_OR_@PROFILE [--help]
diskflow history [--json]
diskflow compare --sessions 1,2,3 [--json]
diskflow report --session ID --format json|csv|html`

func size(s string) (int64, error) {
	s = strings.ToUpper(strings.TrimSpace(s))
	for _, u := range []struct {
		name  string
		scale int64
	}{{"GIB", 1 << 30}, {"GB", 1 << 30}, {"MIB", 1 << 20}, {"MB", 1 << 20}, {"KIB", 1 << 10}, {"KB", 1 << 10}, {"B", 1}, {"", 1}} {
		if strings.HasSuffix(s, u.name) {
			v, e := strconv.ParseInt(strings.TrimSpace(strings.TrimSuffix(s, u.name)), 10, 64)
			if e != nil || v <= 0 || v > (1<<50)/u.scale {
				return 0, fmt.Errorf("invalid size %q", s)
			}
			return v * u.scale, nil
		}
	}
	panic("unreachable")
}
func printJSON(v any) error    { return json.NewEncoder(os.Stdout).Encode(v) }
func table() *tabwriter.Writer { return tabwriter.NewWriter(os.Stdout, 0, 4, 3, ' ', 0) }
func show(rs []benchmark.Result) error {
	t := table()
	fmt.Fprintln(t, "ID\tTARGET\tSCOPE\tWORKLOAD\tSIZE (B)\tREAD MiB/s\tWRITE MiB/s\tIOPS\tP95 ms\tSTATUS")
	for _, r := range rs {
		fmt.Fprintf(t, "%d\t%s\t%s\t%s/%s\t%d\t%.2f\t%.2f\t%.1f\t%.3f\t%s\n", r.ID, r.Config.Target, r.Scope, r.Config.Mode, r.Config.Pattern, r.Config.Size, r.Summary.Read, r.Summary.Write, r.Summary.IOPS, r.Summary.P95, r.Status)
	}
	return t.Flush()
}
func worker(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var c benchmark.Config
	dec := json.NewDecoder(os.Stdin)
	if e := dec.Decode(&c); e != nil {
		return e
	}
	go func() { io.Copy(io.Discard, os.Stdin); cancel() }()
	host := &telemetry.Host{}
	host.Sample(ctx, &benchmark.Sample{})
	r, e := (benchmark.Runner{}).Run(ctx, transport.Local(c.Target), c, func(v *benchmark.Sample) {
		host.Sample(ctx, v)
		if printJSON(service.Event{Sample: v}) != nil {
			cancel()
		}
	})
	if x := printJSON(service.Event{Result: &r}); x != nil {
		return x
	}
	return e
}
func run(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		fmt.Println(help)
		return nil
	}
	cmd, args := args[0], args[1:]
	if cmd == "worker" {
		return worker(ctx)
	}
	f := flag.NewFlagSet(cmd, flag.ContinueOnError)
	machine := f.Bool("json", false, "machine-readable JSON")
	if cmd == "devices" || cmd == "connections" {
		if len(args) == 0 {
			return errors.New(help)
		}
		cmd += " " + args[0]
		args = args[1:]
	}
	if cmd == "devices list" {
		if e := f.Parse(args); e != nil {
			return e
		}
		ds, e := discovery.List(ctx)
		if e != nil {
			return e
		}
		if *machine {
			return printJSON(ds)
		}
		t := table()
		fmt.Fprintln(t, "DEVICE\tMOUNT\tFILESYSTEM\tLINK\tAVAILABLE GiB\tREAD ONLY")
		for _, d := range ds {
			fmt.Fprintf(t, "%s\t%s\t%s\t%s\t%.2f\t%t\n", d.Name, d.Mount, d.FS, d.Interface, float64(d.Free)/(1<<30), d.ReadOnly)
		}
		return t.Flush()
	}
	db, e := database.Open()
	if e != nil {
		return e
	}
	defer db.Close()
	switch cmd {
	case "bench":
		c := benchmark.Default()
		f.StringVar(&c.Target, "target", "", "directory, URL or @profile")
		f.StringVar(&c.Mode, "mode", c.Mode, "sequential, random, mixed, sustained, concurrent, small-files")
		f.StringVar(&c.Pattern, "direction", c.Pattern, "read or write")
		sz := f.String("size", "100MB", "total working set")
		bl := f.String("block-size", "1MB", "I/O request size")
		dur := f.Duration("duration", 0, "active time per iteration")
		f.IntVar(&c.Threads, "threads", 1, "concurrent workers")
		f.IntVar(&c.Queue, "queue-depth", 1, "queue depth per worker")
		f.IntVar(&c.Iterations, "iterations", 1, "passes")
		f.IntVar(&c.ReadPercent, "read-percent", 50, "mixed read percentage")
		f.BoolVar(&c.Direct, "direct", false, "request cache bypass")
		f.BoolVar(&c.Durable, "sync", false, "sync each write")
		f.BoolVar(&c.Verify, "verify", false, "verify full working set")
		f.BoolVar(&c.Compressible, "compressible", false, "write zero-filled blocks")
		if e = f.Parse(args); e != nil {
			return e
		}
		if c.Size, e = size(*sz); e != nil {
			return e
		}
		if c.Block, e = size(*bl); e != nil {
			return e
		}
		c.Seconds = dur.Seconds()
		explicit := map[string]bool{}
		f.Visit(func(v *flag.Flag) { explicit[v.Name] = true })
		if c.Mode == "sustained" && !explicit["duration"] {
			c.Seconds = 60
		}
		if c.Mode == "concurrent" && !explicit["threads"] {
			c.Threads = 4
		}
		if c.Mode == "small-files" {
			if !explicit["size"] {
				c.Size = 1 << 20
			}
			if !explicit["block-size"] {
				c.Block = 4096
			}
		}
		r, err := (service.Service{Store: db}).Run(ctx, c, nil, func(v *benchmark.Sample) {
			if !*machine {
				fmt.Fprintf(os.Stderr, "\r%5.1f%%  read %.1f MiB/s  write %.1f MiB/s", 100*v.Progress, v.Read, v.Write)
			}
		})
		if !*machine {
			fmt.Fprintln(os.Stderr)
		}
		if r.ID != 0 {
			if *machine {
				e = printJSON(r)
			} else {
				e = show([]benchmark.Result{r})
			}
		}
		return errors.Join(err, e)
	case "connections list":
		if e = f.Parse(args); e != nil {
			return e
		}
		ps, e := db.Profiles()
		if e != nil {
			return e
		}
		if *machine {
			return printJSON(ps)
		}
		t := table()
		fmt.Fprintln(t, "PROFILE\tTARGET")
		for _, p := range ps {
			fmt.Fprintf(t, "%s\t%s\n", p.Name, p.Target)
		}
		return t.Flush()
	case "connections add":
		var p connections.Profile
		f.StringVar(&p.Name, "name", "", "profile name")
		f.StringVar(&p.Target, "target", "", "path or URL")
		f.StringVar(&p.KeyFile, "key", "", "SSH private key path")
		f.StringVar(&p.KnownHosts, "known-hosts", "", "trusted host keys")
		input := f.Bool("password-stdin", false, "read password or key passphrase from stdin")
		if e = f.Parse(args); e != nil {
			return e
		}
		var secret string
		if *input {
			secret, e = bufio.NewReader(os.Stdin).ReadString('\n')
			if e != nil && e != io.EOF {
				return e
			}
			secret = strings.TrimRight(secret, "\r\n")
		}
		return db.Add(p, secret)
	case "connections remove":
		if len(args) != 1 {
			return fmt.Errorf("provide a profile name")
		}
		return db.DeleteProfile(args[0])
	case "history", "compare":
		ids := f.String("sessions", "", "comma-separated session IDs")
		if e = f.Parse(args); e != nil {
			return e
		}
		var rs []benchmark.Result
		if cmd == "history" {
			rs, e = db.History()
		} else {
			for _, s := range strings.Split(*ids, ",") {
				id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
				if err != nil {
					return fmt.Errorf("invalid session ID %q", s)
				}
				r, err := db.Get(id)
				if err != nil {
					return err
				}
				rs = append(rs, r)
			}
		}
		if e != nil {
			return e
		}
		if *machine {
			return printJSON(rs)
		}
		return show(rs)
	case "report":
		id := f.Int64("session", 0, "session ID")
		format := f.String("format", "json", "json, csv or html")
		if e = f.Parse(args); e != nil {
			return e
		}
		r, e := db.Get(*id)
		if e != nil {
			return e
		}
		return reports.Write(os.Stdout, *format, r)
	default:
		return errors.New(help)
	}
}
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if e := run(ctx, os.Args[1:]); e != nil && !errors.Is(e, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, e)
		if errors.Is(e, context.Canceled) {
			os.Exit(130)
		}
		os.Exit(1)
	}
}
