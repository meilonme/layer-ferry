package registry

import "testing"

func TestDockerHubRepositoryNames(t *testing.T) {
	for _, address := range []string{"https://registry-1.docker.io", "docker.io", "https://index.docker.io:443"} {
		c, err := NewClient(address, Credentials{})
		if err != nil {
			t.Fatal(err)
		}
		src, err := c.ImageSource("nginx")
		if err != nil || src.Reference("latest") != "registry-1.docker.io/library/nginx:latest" {
			t.Fatalf("%s %v %v", address, src, err)
		}
		src, err = c.ImageSource("myteam/nginx")
		if err != nil || src.Reference("latest") != "registry-1.docker.io/myteam/nginx:latest" {
			t.Fatal("namespace changed", err)
		}
	}
	for _, addr := range []string{"https://registry-1.docker.io.evil.invalid", "http://registry-1.docker.io", "https://registry-1.docker.io:8443", "https://harbor.example"} {
		if NormalizeRepository(addr, "nginx") != "nginx" {
			t.Fatalf("rewrote %s", addr)
		}
	}
}
