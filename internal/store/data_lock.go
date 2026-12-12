package store

import (
	"os"
	"path/filepath"
)

// LockDataDirectory serializes app instances that share metadata, even if
// their configured image directories differ.
func LockDataDirectory(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	// Keep the legacy filename so both old and renamed executables share the lock.
	return lockFile(filepath.Join(dir, ".docker-ui.lock"))
}
