package database

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestMigrationAndConfig(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("CREATE TABLE registries (id INTEGER PRIMARY KEY,name TEXT NOT NULL,address TEXT NOT NULL UNIQUE); INSERT INTO registries VALUES(1,'legacy','https://old.example.com'); PRAGMA user_version=1;")
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.List()
	if err != nil || len(list) != 1 || list[0].Name != "legacy" {
		t.Fatalf("%+v %v", list, err)
	}
	r := list[0]
	r.Provider = "nexus"
	r.Namespace = "docker-hosted"
	r.APIAddress = "https://old.example.com:8081"
	r.CAFile = "ca.pem"
	r.TrustedOrigins = "https://auth.example.com:8443"
	if err = s.AddConfig(r); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	list, err = s.List()
	if err != nil || len(list) != 1 || list[0] != r {
		t.Fatalf("%+v %v", list, err)
	}
	r.Address = "https://changed.example.com"
	if err = s.AddConfig(r); err == nil {
		t.Fatal("address change accepted")
	}
}
func TestRegistryPersistence(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Add("test", "localhost:5000"); err != nil {
		t.Fatal(err)
	}
	if err = s.Add("duplicate", "https://localhost:5000/"); err == nil {
		t.Fatal("duplicate accepted")
	}
	if err = s.Add("duplicate-case", "https://LOCALHOST:5000"); err == nil {
		t.Fatal("case-variant duplicate accepted")
	}
	s.Close()
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	list, err := s.List()
	if err != nil || len(list) != 1 || list[0].Address != "https://localhost:5000" {
		t.Fatalf("%+v %v", list, err)
	}
	if err = s.Remove(list[0].ID); err != nil {
		t.Fatal(err)
	}
	list, err = s.List()
	if err != nil || len(list) != 0 {
		t.Fatalf("%+v %v", list, err)
	}
}
