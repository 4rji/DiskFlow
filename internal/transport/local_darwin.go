package transport

import (
	"diskflow/internal/filesystem"
	"fmt"
	"golang.org/x/sys/unix"
	"os"
)

func readOnly(s unix.Statfs_t) bool { return s.Flags&unix.MNT_RDONLY != 0 }
func openLocal(root *os.Root, n string, d bool, extra int) (filesystem.File, error) {
	f, e := root.OpenFile(n, os.O_RDWR|extra, 0600)
	if e != nil {
		return nil, e
	}
	if d {
		if _, e = unix.FcntlInt(f.Fd(), unix.F_NOCACHE, 1); e != nil {
			f.Close()
			if extra != 0 {
				root.Remove(n)
			}
			return nil, fmt.Errorf("F_NOCACHE: %w", e)
		}
	}
	return f, nil
}
