package syncer

import "testing"

func TestBlankPrefixRowsDoNotMap(t *testing.T) {
	cfg := Config{PrefixMappings: []PrefixMapping{{}, {"  ", "\t"}}}
	rules, err := cfg.Rules()
	if err != nil || len(rules) != 0 {
		t.Fatalf("blank mappings: %v %v", rules, err)
	}
	if got, err := mapRepository("library/nginx", rules); err != nil || got != "library/nginx" {
		t.Fatalf("blank mapping changed repository: %q %v", got, err)
	}
}

func TestMultiplePrefixes(t *testing.T) {
	cfg := Config{PrefixMappings: []PrefixMapping{{"library", "mirror"}, {"project", "backup"}, {"project/team", "internal"}}}
	rules, err := cfg.Rules()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ repo, want string }{{"library/nginx", "mirror/nginx"}, {"project/api", "backup/api"}, {"project/team/nginx", "internal/nginx"}} {
		got, err := mapRepository(tc.repo, rules)
		if err != nil || got != tc.want {
			t.Fatalf("%s: %s %v", tc.repo, got, err)
		}
	}
	if _, err = mapRepository("library2/redis", rules); err == nil {
		t.Fatal("partial namespace matched")
	}
	cfg.PrefixMappings = append(cfg.PrefixMappings, PrefixMapping{"", "fallback"})
	rules, err = cfg.Rules()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := mapRepository("other/app", rules); err != nil || got != "fallback/other/app" {
		t.Fatal(got, err)
	}
	cfg.PrefixMappings = []PrefixMapping{{"library", ""}, {"", ""}}
	rules, err = cfg.Rules()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := mapRepository("library/redis", rules); err != nil || got != "redis" {
		t.Fatal(got, err)
	}
	for _, bad := range []string{"/library", "library/", "a//b", "a:5000", "https://host", "UPPER", "foo,bar"} {
		if _, err = (Config{PrefixMappings: []PrefixMapping{{bad, ""}}}).Rules(); err == nil {
			t.Fatalf("accepted invalid prefix %q", bad)
		}
	}
	if _, err = (Config{PrefixMappings: []PrefixMapping{{"library", "a"}, {"library", "b"}}}).Rules(); err == nil {
		t.Fatal("duplicate source accepted")
	}
	legacy := Config{SourcePrefix: "library,project", TargetPrefix: "mirror,backup"}
	rows, warning := legacy.EditableMappings()
	if !warning || len(rows) != 2 || rows[0] != (PrefixMapping{"library", "mirror"}) || rows[1] != (PrefixMapping{"project", "backup"}) {
		t.Fatalf("legacy migration %+v %v", rows, warning)
	}
}
