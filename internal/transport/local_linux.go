package transport

import (
	"diskflow/internal/filesystem"
	"golang.org/x/sys/unix"
	"os"
)

func readOnly(s unix.Statfs_t) bool { return s.Flags&unix.ST_RDONLY != 0 }
func openLocal(root *os.Root, n string, d bool, extra int) (filesystem.File, error) {
	flags := os.O_RDWR | extra
	if d {
		flags |= unix.O_DIRECT
	}
	return root.OpenFile(n, flags, 0600)
}
