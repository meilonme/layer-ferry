package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestImageDirSettings(t *testing.T) {
	data := t.TempDir()
	if _, err := validateImageDir(data, data); err == nil {
		t.Fatal("metadata directory accepted")
	}
	if _, err := validateImageDir(data, "relative"); err == nil {
		t.Fatal("relative directory accepted")
	}
	if _, err := validateImageDir(data, ""); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if got, err := validateImageDir(data, dir); err != nil || got != dir {
		t.Fatalf("%s %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "unrelated.txt"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := validateImageDir(data, dir); err == nil {
		t.Fatal("nonempty unrelated directory accepted")
	}
}
