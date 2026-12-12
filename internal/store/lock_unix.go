//go:build linux || darwin || freebsd || openbsd || netbsd || dragonfly

package store

import (
	"fmt"
	"golang.org/x/sys/unix"
	"os"
)

func lockFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("镜像数据目录正在使用或无法加锁: %w", err)
	}
	return f, nil
}
