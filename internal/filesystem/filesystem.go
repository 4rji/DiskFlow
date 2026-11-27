// Package filesystem defines the directory-scoped I/O contract used by the engine.
package filesystem

import "io"

type File interface {
	io.ReaderAt
	io.WriterAt
	io.Closer
	Sync() error
}
type Workspace interface {
	Create(string, bool) (File, error)
	Open(string, bool) (File, error)
	Remove(string) error
	Close() error
}
type Storage interface {
	Available() (uint64, error)
	Workspace() (Workspace, error)
	Direct() bool
}
