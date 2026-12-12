package credential

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vivaui/viva/app"
	"layerferry/internal/registry"
	"strings"
)

// Stable storage identity: do not rename, otherwise existing secrets disappear.
const service = "DockerUI.Registry.v1"

// Account is bound to the canonical HTTPS origin, never a reused database ID.
func account(address string) (string, error) {
	u, err := registry.Endpoint(address)
	if err != nil {
		return "", err
	}
	if u.Scheme != "https" {
		return "", errors.New("仅允许为 HTTPS 仓库保存凭据")
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.ToLower(u.Scheme+"://"+u.Host)))), nil
}
func Save(address string, cred registry.Credentials) error {
	key, err := account(address)
	if err != nil {
		return err
	}
	if strings.TrimSpace(cred.Username) == "" || cred.Password == "" {
		return errors.New("请输入用户名及密码/访问令牌")
	}
	data, err := json.Marshal(cred)
	if err != nil {
		return err
	}
	return app.StoreSecret(service, key, data)
}
func Load(address string) (registry.Credentials, error) {
	key, err := account(address)
	if err != nil {
		return registry.Credentials{}, err
	}
	data, err := app.LoadSecret(service, key)
	if err != nil {
		return registry.Credentials{}, err
	}
	var cred registry.Credentials
	if err = json.Unmarshal(data, &cred); err != nil {
		return registry.Credentials{}, errors.New("保存的凭据格式无效")
	}
	return cred, nil
}
func Delete(address string) error {
	key, err := account(address)
	if err != nil {
		return err
	}
	return app.DeleteSecret(service, key)
}
