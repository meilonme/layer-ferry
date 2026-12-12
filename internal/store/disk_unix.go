//go:build linux || darwin || freebsd || openbsd || netbsd || dragonfly

package store

import (
	"golang.org/x/sys/unix"
	"math"
)

func diskFreeBytes(dir string) (int64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, err
	}
	free, size := uint64(st.Bavail), uint64(st.Bsize)
	if size == 0 || free > uint64(math.MaxInt64)/size {
		return math.MaxInt64, nil
	}
	return int64(free * size), nil
}
