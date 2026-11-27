// Package transport provides directory-scoped storage for benchmark workloads.
package transport

import (
	"crypto/rand"
	"diskflow/internal/filesystem"
	"encoding/hex"
	"fmt"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
)

type Local string

func (l Local) Direct() bool { return true }
func (l Local) Available() (uint64, error) {
	info, e := os.Stat(string(l))
	if e != nil {
		return 0, e
	}
	if !info.IsDir() {
		return 0, fmt.Errorf("target must be a mounted directory")
	}
	var s unix.Statfs_t
	if e = unix.Statfs(string(l), &s); e != nil {
		return 0, e
	}
	if readOnly(s) {
		return 0, fmt.Errorf("read-only filesystem")
	}
	return uint64(s.Bavail) * uint64(s.Bsize), nil
}
func ID() string { var b [16]byte; rand.Read(b[:]); return ".diskflow-" + hex.EncodeToString(b[:]) }

type localWork struct {
	root   *os.Root
	parent *os.Root
	name   string
}

func (l Local) Workspace() (filesystem.Workspace, error) {
	p, e := os.OpenRoot(string(l))
	if e != nil {
		return nil, e
	}
	n := ID()
	if e = p.Mkdir(n, 0700); e != nil {
		p.Close()
		return nil, e
	}
	r, e := p.OpenRoot(n)
	if e != nil {
		p.Remove(n)
		p.Close()
		return nil, e
	}
	return &localWork{r, p, n}, nil
}
func (w *localWork) Create(n string, d bool) (filesystem.File, error) {
	if filepath.Base(n) != n {
		return nil, fmt.Errorf("invalid filename")
	}
	return openLocal(w.root, n, d, os.O_CREATE|os.O_EXCL)
}
func (w *localWork) Remove(n string) error { return w.root.Remove(n) }
func (w *localWork) Close() error {
	defer w.parent.Close()
	w.root.Close()
	return w.parent.Remove(w.name)
}

func (w *localWork) Open(n string, d bool) (filesystem.File, error) {
	return openLocal(w.root, n, d, 0)
}
