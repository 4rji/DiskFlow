package database

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"diskflow/internal/benchmark"
	"diskflow/internal/connections"
)

func TestDeleteHistorySnapshot(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DISKFLOW_HOME", dir)
	// Exercise the sessions schema and IDs from installations predating deletion.
	legacy, err := sql.Open("sqlite", filepath.Join(dir, "sessions.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = legacy.Exec("CREATE TABLE sessions(id INTEGER PRIMARY KEY, metadata TEXT NOT NULL, samples TEXT NOT NULL); INSERT INTO sessions VALUES(9,'{}','[]')")
	legacy.Close()
	if err != nil {
		t.Fatal(err)
	}
	db, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Add(connections.Profile{Name: "local", Target: dir}, ""); err != nil {
		t.Fatal(err)
	}
	save := func() int64 {
		t.Helper()
		r := benchmark.Result{Started: time.Now(), Status: "completed", Samples: []benchmark.Sample{{Seconds: 1, Read: 1}}}
		if err := db.Save(&r); err != nil {
			t.Fatal(err)
		}
		return r.ID
	}
	first, second := save(), save()
	if first != 10 || second != 11 {
		t.Fatal(first, second)
	}
	if err := db.DeleteSessions([]int64{9, -1}); err == nil {
		t.Fatal("accepted an invalid snapshot")
	}
	if _, err := db.Get(9); err != nil {
		t.Fatal("partial deletion", err)
	}

	// A new run can commit while the clear-history confirmation is open.
	newer := save()
	snapshot := []int64{9, first, second}
	for range 2 {
		if err := db.DeleteSessions(snapshot); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range snapshot {
		if _, err := db.Get(id); !errors.Is(err, sql.ErrNoRows) {
			t.Fatal(id, err)
		}
	}
	history, err := db.History()
	if err != nil || len(history) != 1 || history[0].ID != newer {
		t.Fatal(history, err)
	}
	if err := db.DeleteSessions([]int64{newer}); err != nil {
		t.Fatal(err)
	}
	if id := save(); id <= newer {
		t.Fatal("reused deleted ID", id)
	}
	p, err := db.Profiles()
	if err != nil || len(p) != 1 || p[0].Name != "local" {
		t.Fatal(p, err)
	}
}
