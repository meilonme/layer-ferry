package main

import (
	"errors"
	"layerferry/internal/registry"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
)

type referenceParts struct{ Base, Repo, Tag string }

func splitLocalReference(ref string) (referenceParts, error) {
	t, err := name.NewTag(ref)
	if err != nil {
		return referenceParts{}, err
	}
	return referenceParts{Base: t.RegistryStr(), Repo: t.RepositoryStr(), Tag: t.TagStr()}, nil
}

func (p referenceParts) reference() (string, error) {
	u, err := registry.Endpoint(strings.TrimSpace(p.Base))
	if err != nil {
		return "", err
	}
	repo, tag := strings.TrimSpace(p.Repo), strings.TrimSpace(p.Tag)
	if repo == "" || tag == "" || strings.ContainsAny(repo, ":@") || strings.HasPrefix(repo, "/") || strings.ContainsAny(tag, ":/@") {
		return "", errors.New("请输入有效的镜像名称和 Tag")
	}
	host := strings.ToLower(u.Host)
	if registry.IsDockerHub(u.Scheme + "://" + host) {
		repo = registry.NormalizeRepository(u.Scheme+"://"+host, repo)
	}
	ref := host + "/" + repo + ":" + tag
	parsed, err := name.NewTag(ref, name.StrictValidation)
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(parsed.RegistryStr(), host) && !(host == "docker.io" && parsed.RegistryStr() == "index.docker.io") {
		return "", errors.New("仓库地址必须为明确的主机地址（可包含端口）")
	}
	return ref, nil
}
