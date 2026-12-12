package syncer

import "testing"

func TestRetryPlan(t *testing.T) {
	p := Plan{Config: Config{Policy: Overwrite}, Entries: []Entry{
		{SourceRepo: "a", Digest: "sha256:a", Action: "copy"},
		{SourceRepo: "b", Digest: "sha256:b", TargetDigest: "sha256:old", Action: "overwrite"},
		{SourceRepo: "c", Digest: "sha256:c", Action: "conflict"},
		{SourceRepo: "d", Digest: "sha256:d", Action: "skip"},
		{SourceRepo: "e", Digest: "sha256:e", Action: "copy"},
	}}
	r := RetryPlan(p, []Result{{Entry: p.Entries[0], Status: "copied"}, {Entry: p.Entries[1], Status: "failed"}, {Entry: p.Entries[2], Status: "conflict"}, {Entry: p.Entries[3], Status: "skip"}})
	if len(r.Entries) != 2 || r.Entries[0] != p.Entries[1] || r.Entries[1] != p.Entries[4] || !r.Config.Equal(p.Config) {
		t.Fatalf("%+v", r)
	}
}
