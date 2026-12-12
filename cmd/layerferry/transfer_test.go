package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBatchTransferPlanning(t *testing.T) {
	dir := t.TempDir()
	refs := []string{"registry-1.docker.io/library/nginx:latest", "harbor.example/team/redis:7.4"}
	items, err := planTransfer(refs, "export", dir, ".tar.gz")
	if err != nil || len(items) != 2 {
		t.Fatalf("%+v %v", items, err)
	}
	if filepath.Base(items[0].Filename) != "library_nginx_latest.tar.gz" || filepath.Base(items[1].Filename) != "team_redis_7.4.tar.gz" {
		t.Fatalf("%+v", items)
	}
	items, err = planTransfer(refs, "push", "", "")
	if err != nil || items[0].Repo != "library/nginx" || items[1].Tag != "7.4" {
		t.Fatalf("%+v %v", items, err)
	}
	for _, op := range []string{"export", "push"} {
		if _, err = planTransfer([]string{"a.example/team/image:v1", "b.example/team/image:v1"}, op, dir, ".tar"); err == nil {
			t.Fatal("duplicate target accepted")
		}
	}
	if _, err = planTransfer([]string{"a.example/team/image:v1", "b.example/team_image:v1"}, "export", dir, ".tar"); err == nil {
		t.Fatal("flattened path collision accepted")
	}
	if err = os.WriteFile(filepath.Join(dir, "library_nginx_latest.tar.gz"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = planTransfer(refs, "export", dir, ".tar.gz"); err == nil || !strings.Contains(err.Error(), "不覆盖") {
		t.Fatal("existing output accepted", err)
	}
	if _, err = planTransfer(refs, "export", dir, ".zip"); err == nil {
		t.Fatal("invalid extension")
	}
	if _, err = planTransfer(refs, "export", "relative", ".tar"); err == nil {
		t.Fatal("relative directory")
	}
}
