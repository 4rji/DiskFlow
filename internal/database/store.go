package database

import (
	"database/sql"
	"diskflow/internal/benchmark"
	"diskflow/internal/connections"
	"encoding/json"
	"fmt"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"strings"
)

type Store struct{ *sql.DB }

func Open() (*Store, error) {
	dir := os.Getenv("DISKFLOW_HOME")
	if dir == "" {
		base, e := os.UserConfigDir()
		if e != nil {
			return nil, e
		}
		dir = filepath.Join(base, "Disk Flow")
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	db, e := sql.Open("sqlite", filepath.Join(dir, "sessions.sqlite3"))
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	_, e = db.Exec(`PRAGMA busy_timeout=5000; PRAGMA journal_mode=WAL; CREATE TABLE IF NOT EXISTS sessions(id INTEGER PRIMARY KEY, metadata TEXT NOT NULL, samples TEXT NOT NULL); CREATE TABLE IF NOT EXISTS profiles(name TEXT PRIMARY KEY, doc TEXT NOT NULL);`)
	if e != nil {
		db.Close()
		return nil, e
	}
	return &Store{db}, nil
}
func (s *Store) Save(r *benchmark.Result) error {
	samples, e := json.Marshal(r.Samples)
	if e != nil {
		return e
	}
	head := *r
	head.Samples = nil
	data, e := json.Marshal(head)
	if e != nil {
		return e
	}
	v, e := s.Exec("INSERT INTO sessions(metadata,samples) VALUES(?,?)", string(data), string(samples))
	if e == nil {
		r.ID, e = v.LastInsertId()
	}
	return e
}
func (s *Store) History() ([]benchmark.Result, error) {
	rows, e := s.Query("SELECT id,metadata FROM sessions ORDER BY id DESC")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []benchmark.Result{}
	for rows.Next() {
		var id int64
		var b []byte
		var r benchmark.Result
		if e = rows.Scan(&id, &b); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(b, &r); e != nil {
			return nil, e
		}
		r.ID = id
		out = append(out, r)
	}
	return out, rows.Err()
}
func (s *Store) Get(id int64) (benchmark.Result, error) {
	var r benchmark.Result
	var b, samples []byte
	e := s.QueryRow("SELECT metadata,samples FROM sessions WHERE id=?", id).Scan(&b, &samples)
	if e == nil {
		e = json.Unmarshal(b, &r)
	}
	if e == nil {
		e = json.Unmarshal(samples, &r.Samples)
	}
	r.ID = id
	return r, e
}
func (s *Store) Profiles() ([]connections.Profile, error) {
	rows, e := s.Query("SELECT doc FROM profiles ORDER BY name")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []connections.Profile{}
	for rows.Next() {
		var p connections.Profile
		var b []byte
		if e = rows.Scan(&b); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(b, &p); e != nil {
			return nil, e
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func (s *Store) Add(p connections.Profile, secret string) error {
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("enter a profile name")
	}
	if _, e := connections.Parse(p.Target); e != nil {
		return e
	}
	p.HasSecret = secret != ""
	b, e := json.Marshal(p)
	if e != nil {
		return e
	}
	tx, e := s.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("INSERT INTO profiles VALUES(?,?)", p.Name, string(b)); e != nil {
		return e
	}
	if p.HasSecret {
		if e = p.SetSecret(secret); e != nil {
			return e
		}
	}
	if e = tx.Commit(); e != nil {
		p.Forget()
	}
	return e
}
func (s *Store) DeleteProfile(name string) error {
	tx, e := s.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var b []byte
	if e = tx.QueryRow("SELECT doc FROM profiles WHERE name=?", name).Scan(&b); e != nil {
		return e
	}
	var p connections.Profile
	if e = json.Unmarshal(b, &p); e != nil {
		return e
	}
	if _, e = tx.Exec("DELETE FROM profiles WHERE name=?", name); e != nil {
		return e
	}
	if e = p.Forget(); e != nil {
		return e
	}
	return tx.Commit()
}
