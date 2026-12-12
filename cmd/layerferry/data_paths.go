package main

import (
	"errors"
	"layerferry/internal/brand"
	"os"
	"path/filepath"
)

// Keep using the old fallback directory when present. Never move or merge
// databases, CAS, certificate paths, or other user files implicitly.
func fallbackDataDir(root string) (string, error) {
	legacy := filepath.Join(root, "DockerUI")
	if _, err := os.Lstat(legacy); err == nil {
		return legacy, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return filepath.Join(root, brand.Name), nil
}
