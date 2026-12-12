package registry

import (
	"errors"
	"net/url"
	"sort"
	"strings"
)

func ParseTrustedOrigins(value string) ([]*url.URL, error) {
	var result []*url.URL
	seen := map[string]bool{}
	for _, raw := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ';' || r == '\n' || r == '\r' }) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if !strings.HasPrefix(raw, "https://") || strings.Contains(raw, "*") {
			return nil, errors.New("可信认证服务必须为明确 HTTPS origin，不支持通配符")
		}
		u, err := Endpoint(raw)
		if err != nil {
			return nil, err
		}
		u.Path = ""
		u.Host = strings.ToLower(u.Host)
		key := u.String()
		if !seen[key] {
			seen[key] = true
			result = append(result, u)
		}
		if len(result) > 16 {
			return nil, errors.New("最多配置 16 个可信认证服务")
		}
	}
	return result, nil
}
func NormalizeTrustedOrigins(value string) (string, error) {
	origins, err := ParseTrustedOrigins(value)
	if err != nil {
		return "", err
	}
	values := []string{}
	for _, u := range origins {
		values = append(values, u.String())
	}
	sort.Strings(values)
	return strings.Join(values, ", "), nil
}
