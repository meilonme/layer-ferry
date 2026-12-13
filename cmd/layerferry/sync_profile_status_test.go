package main

import (
	"layerferry/internal/syncer"
	"strings"
	"testing"
)

func TestProfileLoadStatus(t *testing.T) {
	m := &model{}
	s := &m.syncPage
	s.status = "previous message"
	s.plan = &syncer.Plan{}
	s.applyProfile(m, profileData{})
	if s.status != "" || s.plan != nil {
		t.Fatalf("normal load must be silent and clear old plan: %q", s.status)
	}
	s.applyProfile(m, profileData{Config: syncer.Config{SourceAddress: "https://missing.example.invalid"}})
	if s.status != "模板中的仓库已移除，请重新选择" {
		t.Fatalf("missing registry warning lost: %q", s.status)
	}
	s.applyProfile(m, profileData{Config: syncer.Config{SourceAddress: "https://missing.example.invalid", SourcePrefix: "library,project", TargetPrefix: "mirror,backup"}})
	if !strings.Contains(s.status, "旧版多前缀") || !strings.Contains(s.status, "模板中的仓库已移除") || strings.HasPrefix(s.status, "；") {
		t.Fatalf("combined warnings: %q", s.status)
	}
}
