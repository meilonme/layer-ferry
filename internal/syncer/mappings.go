package syncer

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
)

const MaxPrefixMappings = 32

type PrefixMapping struct{ Source, Target string }

var namespacePart = regexp.MustCompile(`^[a-z0-9]+(([._]|__|-+)[a-z0-9]+)*$`)

func validatePrefix(p string) error {
	if p == "" {
		return nil
	}
	for _, segment := range strings.Split(p, "/") {
		if !namespacePart.MatchString(segment) {
			return fmt.Errorf("无效命名空间前缀: %s", p)
		}
	}
	_, err := name.NewRepository("registry.invalid/"+p+"/sample", name.StrictValidation)
	return err
}
func legacyPrefixes(value string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == '，' || r == '\n' || r == '\r' }) {
		p := strings.TrimSpace(part)
		if p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// EditableMappings migrates independent legacy lists by position, without
// inventing additional cross-product destinations. The UI warns before use.
func (c Config) EditableMappings() ([]PrefixMapping, bool) {
	if len(c.PrefixMappings) > 0 {
		return slices.Clone(c.PrefixMappings), false
	}
	src, dst := legacyPrefixes(c.SourcePrefix), legacyPrefixes(c.TargetPrefix)
	n := max(len(src), len(dst))
	rules := make([]PrefixMapping, n)
	for i := range rules {
		if i < len(src) {
			rules[i].Source = src[i]
		}
		if i < len(dst) {
			rules[i].Target = dst[i]
		}
	}
	return rules, len(src) > 1 || len(dst) > 1
}
func (c Config) Rules() ([]PrefixMapping, error) {
	rules, _ := c.EditableMappings()
	if len(rules) > MaxPrefixMappings {
		return nil, errors.New("最多配置 32 行前缀映射")
	}
	out := make([]PrefixMapping, 0, len(rules))
	seen := map[string]bool{}
	for i, r := range rules {
		r.Source = strings.TrimSpace(r.Source)
		r.Target = strings.TrimSpace(r.Target)
		if r.Source == "" && r.Target == "" {
			continue
		}
		if err := validatePrefix(r.Source); err != nil {
			return nil, fmt.Errorf("第 %d 行源前缀: %w", i+1, err)
		}
		if err := validatePrefix(r.Target); err != nil {
			return nil, fmt.Errorf("第 %d 行目标前缀: %w", i+1, err)
		}
		if seen[r.Source] {
			return nil, fmt.Errorf("第 %d 行源前缀重复: %q", i+1, r.Source)
		}
		seen[r.Source] = true
		out = append(out, r)
	}
	return out, nil
}
func (c Config) Equal(other Config) bool {
	return c.SourceAddress == other.SourceAddress && c.TargetAddress == other.TargetAddress && c.Selection == other.Selection && c.SourcePrefix == other.SourcePrefix && c.TargetPrefix == other.TargetPrefix && c.Policy == other.Policy && c.Mode == other.Mode && slices.Equal(c.PrefixMappings, other.PrefixMappings)
}
func mapRepository(repo string, rules []PrefixMapping) (string, error) {
	if len(rules) == 0 {
		return repo, nil
	}
	best := -1
	for i, r := range rules {
		if r.Source != "" && !strings.HasPrefix(repo, r.Source+"/") {
			continue
		}
		if best < 0 || len(r.Source) > len(rules[best].Source) {
			best = i
		}
	}
	if best < 0 {
		return "", fmt.Errorf("镜像不属于配置的源命名空间: %s", repo)
	}
	rule := rules[best]
	if rule.Source != "" {
		repo = strings.TrimPrefix(repo, rule.Source+"/")
	}
	if rule.Target != "" {
		repo = rule.Target + "/" + repo
	}
	return repo, nil
}
