package brand

import "os"

const Name = "LayerFerry"
const ChineseName = "镜渡"
const Description = "LayerFerry - OCI Image Manager"
const Executable = "LayerFerry.exe"

// Env preserves legacy deployment and test variables during the rename.
// An explicitly nonempty new variable takes precedence.
func Env(suffix string) string {
	if value := os.Getenv("LAYERFERRY_" + suffix); value != "" {
		return value
	}
	return os.Getenv("DOCKER_UI_" + suffix)
}
