package applog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLogRetentionAndTail(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"docker-ui-2026-10-01.jsonl", "layerferry-2026-10-01.jsonl", "layerferry-2026-12-01.jsonl", "docker-ui-2026-12-01.jsonl", "other.jsonl", "docker-ui-not-a-date.jsonl"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("old"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	l, err := Open(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if filepath.Base(l.Path) != "layerferry-2026-12-10.jsonl" {
		t.Fatal(l.Path)
	}
	if _, err = os.Stat(filepath.Join(dir, "layerferry-2026-10-01.jsonl")); !os.IsNotExist(err) {
		t.Fatal("new-prefix old log retained")
	}
	if _, err = os.Stat(filepath.Join(dir, "docker-ui-2026-10-01.jsonl")); !os.IsNotExist(err) {
		t.Fatal("old log retained")
	}
	for _, n := range []string{"docker-ui-2026-12-01.jsonl", "other.jsonl", "docker-ui-not-a-date.jsonl"} {
		if _, err = os.Stat(filepath.Join(dir, n)); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 500; i++ {
		l.Logger.Info("task", "id", i, "state", "completed")
	}
	tail, err := l.Tail()
	if err != nil || len(tail) > 16384 || !strings.Contains(tail, `"id":499`) {
		t.Fatalf("bad log tail %d %v", len(tail), err)
	}
}
