package reports

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"diskflow/internal/benchmark"
)

func TestDeleteExport(t *testing.T) {
	r := benchmark.Result{ID: 42, Started: time.Now().UTC(), Status: "completed", Config: benchmark.Default(), Samples: []benchmark.Sample{{Seconds: 1, Read: 7}}}
	for _, format := range []string{"json", "csv", "html"} {
		t.Run(format, func(t *testing.T) {
			var data bytes.Buffer
			if err := Write(&data, format, r); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "report."+format)
			if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			deleted, err := DeleteExport(path, func(string) (bool, error) { return false, nil })
			if err != nil || deleted {
				t.Fatal(deleted, err)
			}
			got, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(got, data.Bytes()) {
				t.Fatal("cancel changed the file", err)
			}
			deleted, err = DeleteExport(path, func(chosen string) (bool, error) { return chosen == path, nil })
			if !deleted || err != nil {
				t.Fatal(deleted, err)
			}
			if _, err = os.Stat(path); !os.IsNotExist(err) {
				t.Fatal(err)
			}
		})
	}
	for _, unrelated := range []string{"", "session,read\n42,120", `{"ID":42,"note":"other document"}`, "<html><title>Disk Flow</title></html>"} {
		p := filepath.Join(t.TempDir(), "unrelated")
		if err := os.WriteFile(p, []byte(unrelated), 0600); err != nil {
			t.Fatal(err)
		}
		if deleted, err := DeleteExport(p, func(string) (bool, error) { t.Fatal("prompted for unrelated file"); return true, nil }); deleted || err == nil {
			t.Fatal(deleted, err)
		}
	}
	// A header-only CSV is a legitimate export for a failed session.
	var empty bytes.Buffer
	if err := Write(&empty, "csv", benchmark.Result{}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "empty.csv")
	if err := os.WriteFile(p, empty.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.csv")
	if err := os.Symlink(p, link); err != nil {
		t.Fatal(err)
	}
	yes := func(string) (bool, error) { return true, nil }
	if deleted, err := DeleteExport(link, yes); deleted || err == nil {
		t.Fatal("followed symlink")
	}
	deleted, err := DeleteExport(p, func(string) (bool, error) {
		replacement := filepath.Join(dir, "replacement")
		if err := os.WriteFile(replacement, []byte("keep"), 0600); err != nil {
			t.Fatal(err)
		}
		return true, os.Rename(replacement, p)
	})
	if deleted || err == nil {
		t.Fatal("deleted a replaced file")
	}
	got, err := os.ReadFile(p)
	if err != nil || string(got) != "keep" {
		t.Fatal(string(got), err)
	}
}
