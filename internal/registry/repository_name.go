package registry

import "strings"

// Recognize only official HTTPS Docker Hub endpoints on the default port.
func IsDockerHub(address string) bool {
	u, err := Endpoint(address)
	if err != nil || u.Scheme != "https" || effectivePort(u) != "443" {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "registry-1.docker.io", "docker.io", "index.docker.io":
		return true
	}
	return false
}
func NormalizeRepository(address, repo string) string {
	repo = strings.TrimSpace(repo)
	if IsDockerHub(address) && repo != "" && !strings.Contains(repo, "/") {
		return "library/" + repo
	}
	return repo
}
