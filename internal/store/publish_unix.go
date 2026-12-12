//go:build !windows

package store

import "os"

func publishArchive(src, dst string) error { return os.Link(src, dst) }
