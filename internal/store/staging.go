package store

import (
	"context"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
)

func tempNumber(name, prefix, suffix string) bool {
	if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, suffix) {
		return false
	}
	number := strings.TrimSuffix(strings.TrimPrefix(name, prefix), suffix)
	if number == "" || len(number) > 20 {
		return false
	}
	for _, c := range number {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// Only exact internal temporary naming patterns in the two known directories.
// GC holds the store mutex and process lock, so no active operation owns them.
func (s *Store) gcStaging(ctx context.Context, dryRun bool, result *GCResult) error {
	for _, loc := range []struct{ dir, prefix, suffix string }{
		{s.dir, ".import-", ".tar"},
		{s.dir, ".tmp-", ""},
		{filepath.Join(s.dir, "blobs", "sha256"), ".partial-", ""},
	} {
		entries, err := os.ReadDir(loc.dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err = ctx.Err(); err != nil {
				return err
			}
			resume := false
			if loc.prefix == ".partial-" && strings.HasPrefix(entry.Name(), ".resume-") {
				h := strings.TrimPrefix(entry.Name(), ".resume-")
				_, e := hex.DecodeString(h)
				resume = len(h) == 64 && h == strings.ToLower(h) && e == nil
			}
			if !resume && !tempNumber(entry.Name(), loc.prefix, loc.suffix) {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				continue
			}
			if !dryRun {
				if err = os.Remove(filepath.Join(loc.dir, entry.Name())); err != nil {
					return err
				}
			}
			result.StagingFiles++
			result.Bytes += info.Size()
		}
	}
	return nil
}
