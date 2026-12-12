package brand

import "testing"

func TestEnvCompatibility(t *testing.T) {
	t.Setenv("DOCKER_UI_DATA_DIR", "legacy")
	t.Setenv("LAYERFERRY_DATA_DIR", "")
	if Env("DATA_DIR") != "legacy" {
		t.Fatal("legacy environment ignored")
	}
	t.Setenv("LAYERFERRY_DATA_DIR", "new")
	if Env("DATA_DIR") != "new" {
		t.Fatal("new environment not preferred")
	}
}
