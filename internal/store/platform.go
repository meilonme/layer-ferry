package store

import (
	"fmt"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"strings"
)

func parsePlatforms(value string) ([]string, error) {
	value = strings.TrimSpace(value)
	if value == "" || value == "all" {
		return nil, nil
	}
	out := []string{}
	seen := map[string]bool{}
	for _, p := range strings.Split(value, ",") {
		p = strings.TrimSpace(p)
		parts := strings.Split(p, "/")
		if len(parts) < 2 || len(parts) > 3 {
			return nil, fmt.Errorf("invalid platform %q", p)
		}
		for _, part := range parts {
			if part == "" || strings.ContainsAny(part, " \t\r\n") {
				return nil, fmt.Errorf("invalid platform %q", p)
			}
		}
		if !seen[p] {
			out = append(out, p)
			seen[p] = true
		}
	}
	return out, nil
}
func selectPlatforms(descriptors []v1.Descriptor, platforms []string) ([]v1.Descriptor, error) {
	selected := map[int]bool{}
	for _, p := range platforms {
		matchesCount := 0
		for i, d := range descriptors {
			if isImage(d.MediaType) && matches(d.Platform, p) {
				selected[i] = true
				matchesCount++
			}
		}
		if matchesCount != 1 {
			return nil, fmt.Errorf("platform %s: expected one matching image, found %d", p, matchesCount)
		}
	}
	out := []v1.Descriptor{}
	for i, d := range descriptors {
		if selected[i] {
			out = append(out, d)
		}
	}
	return out, nil
}
