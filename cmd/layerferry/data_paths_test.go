package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFallbackDataCompatibility(t *testing.T) {
	root := t.TempDir()
	got, err := fallbackDataDir(root)
	if err != nil || got != filepath.Join(root, "LayerFerry") {
		t.Fatal(got, err)
	}
	legacy := filepath.Join(root, "DockerUI")
	if err = os.Mkdir(legacy, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(legacy, "metadata.db")
	if err = os.WriteFile(marker, []byte("legacy"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = fallbackDataDir(root)
	if err != nil || got != legacy {
		t.Fatal(got, err)
	}
	data, err := os.ReadFile(marker)
	if err != nil || string(data) != "legacy" {
		t.Fatal("legacy data changed", err)
	}
}
