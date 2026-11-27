package reports

import (
	"diskflow/internal/benchmark"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"strconv"
)

var csvHeader = []string{"session", "target", "scope", "status", "elapsed_s", "read_MiB_s", "write_MiB_s", "IOPS", "mean_ms", "progress", "cpu_pct", "memory_pct", "network_MiB_s", "disk_C"}

func Write(w io.Writer, format string, r benchmark.Result) error {
	switch format {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(r)
	case "csv":
		c := csv.NewWriter(w)
		rows := [][]string{csvHeader}
		f := func(v float64) string { return strconv.FormatFloat(v, 'f', 6, 64) }
		optional := func(v *float64) string {
			if v == nil {
				return ""
			}
			return f(*v)
		}
		for _, s := range r.Samples {
			iops, latency := f(s.IOPS), f(s.Latency)
			if r.Scope == "network only" {
				iops, latency = "", ""
			}
			rows = append(rows, []string{strconv.FormatInt(r.ID, 10), r.Config.Target, r.Scope, r.Status, f(s.Seconds), f(s.Read), f(s.Write), iops, latency, f(s.Progress), optional(s.CPU), optional(s.Memory), optional(s.Network), optional(s.Temperature)})
		}
		return c.WriteAll(rows)
	case "html":
		return html.Execute(w, r)
	default:
		return fmt.Errorf("choose json, csv or html")
	}
}

const htmlPrefix = `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Disk Flow · Session `

var html = template.Must(template.New("report").Parse(htmlPrefix + `{{.ID}}</title><style>body{font:16px system-ui;background:#10131b;color:#e5e8f3;max-width:960px;margin:6vh auto;padding:24px}h1{color:#b9a5ff}td,th{text-align:left;padding:.6em;border-bottom:1px solid #383c48}table{border-collapse:collapse;width:100%}</style><h1>Disk Flow</h1><h2>Session {{.ID}} · {{.Status}}</h2><p>{{.Started}} · {{.Scope}} · {{.Config.Target}}</p><p>{{.Config.Mode}} / {{.Config.Pattern}} · {{.Config.Size}} bytes · {{.Config.Block}} byte blocks · {{.Config.Threads}} workers · Direct {{.Config.Direct}} · Sync {{.Config.Durable}} · Verified {{.Verified}}</p>{{if .Error}}<p>{{.Error}}</p>{{end}}<p>Read {{printf "%.2f" .Summary.Read}} MiB/s · Write {{printf "%.2f" .Summary.Write}} MiB/s{{if ne .Scope "network only"}} · {{printf "%.1f" .Summary.IOPS}} IOPS</p><p>Latency (ms) · Min {{printf "%.3f" .Summary.Min}} · Mean {{printf "%.3f" .Summary.Mean}} · P50 {{printf "%.3f" .Summary.P50}} · P95 {{printf "%.3f" .Summary.P95}} · P99 {{printf "%.3f" .Summary.P99}} · Max {{printf "%.3f" .Summary.Max}}{{end}}</p><table><tr><th>Time (s)</th><th>Read (MiB/s)</th><th>Write (MiB/s)</th><th>IOPS</th><th>Latency (ms)</th></tr>{{range .Samples}}<tr><td>{{printf "%.2f" .Seconds}}</td><td>{{printf "%.2f" .Read}}</td><td>{{printf "%.2f" .Write}}</td>{{if eq $.Scope "network only"}}<td>n/a</td><td>n/a</td>{{else}}<td>{{printf "%.0f" .IOPS}}</td><td>{{printf "%.3f" .Latency}}</td>{{end}}</tr>{{end}}</table></html>`))
