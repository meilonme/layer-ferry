package syncer

import (
	"context"
	"strings"
	"testing"
)

func TestExecuteEnforcesDigestPinningAndPolicy(t *testing.T) {
	validDigestA := "sha256:" + strings.Repeat("a", 64)
	validDigestB := "sha256:" + strings.Repeat("b", 64)
	baseCfg := Config{
		SourceAddress: "https://src.example.com",
		TargetAddress: "https://dst.example.com",
		Selection:     "team/app:v1",
		Policy:        Report,
		Mode:          Local,
	}

	cases := []struct {
		name string
		plan Plan
		want string
	}{
		{
			name: "local-mode-rejects-mutable-tag-digest",
			plan: Plan{
				Config: baseCfg,
				Entries: []Entry{{
					SourceRepo: "team/app",
					SourceTag:  "v1",
					TargetRepo: "team/app",
					TargetTag:  "v1",
					Digest:     "latest",
					Action:     "copy",
				}},
			},
			want: "SHA256 Digest",
		},
		{
			name: "overwrite-rejected-under-report-policy",
			plan: Plan{
				Config: baseCfg,
				Entries: []Entry{{
					SourceRepo:   "team/app",
					SourceTag:    "v1",
					TargetRepo:   "team/app",
					TargetTag:    "v1",
					Digest:       validDigestA,
					TargetDigest: validDigestB,
					Action:       "overwrite",
				}},
			},
			want: "不允许覆盖",
		},
		{
			name: "overwrite-rejected-under-skip-policy",
			plan: Plan{
				Config: func() Config { c := baseCfg; c.Policy = Skip; return c }(),
				Entries: []Entry{{
					SourceRepo:   "team/app",
					SourceTag:    "v1",
					TargetRepo:   "team/app",
					TargetTag:    "v1",
					Digest:       validDigestA,
					TargetDigest: validDigestB,
					Action:       "overwrite",
				}},
			},
			want: "不允许覆盖",
		},
		{
			name: "overwrite-requires-valid-target-digest",
			plan: Plan{
				Config: func() Config { c := baseCfg; c.Policy = Overwrite; return c }(),
				Entries: []Entry{{
					SourceRepo: "team/app",
					SourceTag:  "v1",
					TargetRepo: "team/app",
					TargetTag:  "v1",
					Digest:     validDigestA,
					Action:     "overwrite",
				}},
			},
			want: "SHA256 Digest",
		},
		{
			name: "copy-rejects-nonempty-target-digest",
			plan: Plan{
				Config: baseCfg,
				Entries: []Entry{{
					SourceRepo:   "team/app",
					SourceTag:    "v1",
					TargetRepo:   "team/app",
					TargetTag:    "v1",
					Digest:       validDigestA,
					TargetDigest: validDigestB,
					Action:       "copy",
				}},
			},
			want: "不允许覆盖",
		},
		{
			name: "duplicate-targets-rejected",
			plan: Plan{
				Config: baseCfg,
				Entries: []Entry{
					{
						SourceRepo: "team/app1",
						SourceTag:  "v1",
						TargetRepo: "team/app",
						TargetTag:  "v1",
						Digest:     validDigestA,
						Action:     "copy",
					},
					{
						SourceRepo: "team/app2",
						SourceTag:  "v1",
						TargetRepo: "team/app",
						TargetTag:  "v1",
						Digest:     validDigestB,
						Action:     "copy",
					},
				},
			},
			want: "重复目标",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Execute(context.Background(), tc.plan, nil, nil, nil, nil, nil); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}
