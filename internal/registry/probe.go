package registry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type ProbeResult struct {
	StatusCode             int
	AuthenticationRequired bool
	APIHeader              string
	Challenge              string
}

func Endpoint(address string) (*url.URL, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		return nil, errors.New("请输入仓库地址")
	}
	if !strings.Contains(address, "://") {
		address = "https://" + address
	}
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("仓库地址必须是 HTTP(S) origin，不包含路径、凭据、查询或片段")
	}
	u.Host = strings.ToLower(u.Host)
	u.Path = "/v2/"
	u.RawPath = ""
	return u, nil
}
func Probe(ctx context.Context, address string) (ProbeResult, error) {
	return ProbeWithOptions(ctx, address, ClientOptions{})
}
func ProbeWithOptions(ctx context.Context, address string, opts ClientOptions) (ProbeResult, error) {
	endpoint, err := Endpoint(address)
	if err != nil {
		return ProbeResult{}, err
	}
	c, err := NewClientWithOptions(address, Credentials{}, opts)
	if err != nil {
		return ProbeResult{}, err
	}
	client := &http.Client{Transport: c.base, Timeout: 15 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return ProbeResult{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return ProbeResult{}, fmt.Errorf("连接仓库失败: %w", err)
	}
	defer resp.Body.Close()
	result := ProbeResult{StatusCode: resp.StatusCode, APIHeader: resp.Header.Get("Docker-Distribution-API-Version"), Challenge: resp.Header.Get("WWW-Authenticate")}
	switch resp.StatusCode {
	case 200:
		return result, nil
	case 401:
		if result.Challenge == "" {
			return result, errors.New("HTTP 401 未返回认证挑战")
		}
		result.AuthenticationRequired = true
		return result, nil
	default:
		return result, fmt.Errorf("Registry V2 探测失败: HTTP %d", resp.StatusCode)
	}
}
