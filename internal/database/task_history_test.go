package database

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"layerferry/internal/task"
)

func TestV4TrustedOriginsMigration(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Add("legacy", "https://old.example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("ALTER TABLE registries DROP COLUMN trusted_origins; PRAGMA user_version=4"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	list, err := s.List()
	if err != nil || len(list) != 1 || list[0].TrustedOrigins != "" {
		t.Fatalf("%+v %v", list, err)
	}
	r := list[0]
	r.TrustedOrigins = "https://auth.example.com:8443"
	if err = s.AddConfig(r); err != nil {
		t.Fatal(err)
	}
	list, err = s.List()
	if err != nil || list[0] != r {
		t.Fatalf("%+v %v", list, err)
	}
}
func TestTaskHistoryMigrationAndRecovery(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("CREATE TABLE registries (id INTEGER PRIMARY KEY,name TEXT NOT NULL,address TEXT NOT NULL UNIQUE,provider TEXT NOT NULL DEFAULT '',api_address TEXT NOT NULL DEFAULT '',namespace TEXT NOT NULL DEFAULT '',ca_file TEXT NOT NULL DEFAULT ''); CREATE TABLE sync_profiles (name TEXT PRIMARY KEY,config TEXT NOT NULL); INSERT INTO registries(name,address) VALUES('legacy','https://old.example.com'); INSERT INTO sync_profiles VALUES('legacy','{}'); PRAGMA user_version=3")
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	var m task.Manager
	if err = m.Restore(s, nil); err != nil {
		t.Fatal(err)
	}
	first, _ := m.Begin(context.Background(), "pull", "SECRET_LABEL", true)
	m.Progress(first, 123, 456, 2)
	m.Finish(first, errors.New("SECRET_ERROR"), "SECRET_ERROR")
	pending, _ := m.Begin(context.Background(), "sync", "SECRET_PENDING", true)
	m.TransferProgress(pending, 100, 200, 2)
	m.Cancel(pending)
	if err = m.HistoryError(); err != nil {
		t.Fatal(err)
	}
	raw, err := s.LoadTasks()
	if err != nil || len(raw) != 2 {
		t.Fatalf("%+v %v", raw, err)
	}
	for _, r := range raw {
		if strings.Contains(r.Label+r.Message, "SECRET") || r.Cancellable {
			t.Fatal("sensitive or active history metadata persisted")
		}
	}
	if err = s.SetSetting("image_dir", filepath.Join(dir, "custom")); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	// A new process sees an interrupted task, not a job to replay.
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var next task.Manager
	if err = next.Restore(s, nil); err != nil {
		t.Fatal(err)
	}
	records := next.Snapshot()
	if len(records) != 2 || records[0].State != task.Failed || records[0].Downloaded != 123 || records[1].State != task.Interrupted || records[1].Processed != 100 || records[1].Ended.IsZero() {
		t.Fatalf("%+v", records)
	}
	if next.Cancel(pending) {
		t.Fatal("interrupted task is cancellable")
	}
	id, _ := next.Begin(context.Background(), "gc", "new", false)
	if id <= pending {
		t.Fatal("reused task ID")
	}
	next.Finish(id, nil, "done")
	next.Wait()
	stored, err := s.LoadTasks()
	if err != nil || len(stored) != 3 || stored[2].State != task.Completed {
		t.Fatalf("%+v %v", stored, err)
	}
	value, err := s.Setting("image_dir")
	if err != nil || value != filepath.Join(dir, "custom") {
		t.Fatalf("%s %v", value, err)
	}
	registries, err := s.List()
	if err != nil || len(registries) != 1 || registries[0].Name != "legacy" {
		t.Fatalf("%+v %v", registries, err)
	}
	profiles, err := s.SyncProfiles()
	if err != nil || len(profiles) != 1 {
		t.Fatalf("%+v %v", profiles, err)
	}
}
