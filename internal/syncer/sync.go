// Package syncer plans and executes explicit, digest-pinned registry copies.
package syncer

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	"layerferry/internal/registry"
	"layerferry/internal/store"
)

const MaxItems = 2000

type Policy string

const (
	Report    Policy = "report"
	Skip      Policy = "skip"
	Overwrite Policy = "overwrite"
)

type Mode string

const (
	Direct Mode = "direct"
	Local  Mode = "local"
)

type Config struct {
	SourceAddress, TargetAddress          string
	Selection, SourcePrefix, TargetPrefix string
	PrefixMappings                        []PrefixMapping `json:",omitempty"`
	Policy                                Policy
	Mode                                  Mode
}
type Entry struct {
	SourceRepo, SourceTag, TargetRepo, TargetTag string
	Digest, TargetDigest                         string
	Action                                       string
}
type Plan struct {
	Config  Config
	Entries []Entry
}
type Result struct {
	Entry           Entry
	Status, Message string
}

func (c Config) Validate() error {
	if _, err := registry.Endpoint(c.SourceAddress); err != nil {
		return err
	}
	if _, err := registry.Endpoint(c.TargetAddress); err != nil {
		return err
	}
	if c.Policy != Report && c.Policy != Skip && c.Policy != Overwrite {
		return errors.New("无效冲突策略")
	}
	if c.Mode != Direct && c.Mode != Local {
		return errors.New("无效同步模式")
	}
	if strings.TrimSpace(c.Selection) == "" {
		return errors.New("请输入镜像列表")
	}
	_, err := c.Rules()
	if err != nil {
		return err
	}
	return nil
}
func split(s string) (string, string, error) {
	i := strings.LastIndex(s, ":")
	if i <= 0 || i == len(s)-1 {
		return "", "", fmt.Errorf("需要 repo:tag 格式: %s", s)
	}
	repo, tag := s[:i], s[i+1:]
	if strings.ContainsAny(repo, "*:@") || strings.HasPrefix(repo, "/") {
		return "", "", fmt.Errorf("无效镜像名称: %s", repo)
	}
	if _, err := name.NewRepository("registry.invalid/"+repo, name.StrictValidation); err != nil {
		return "", "", err
	}
	if tag != "*" {
		if _, err := name.NewTag("registry.invalid/"+repo+":"+tag, name.StrictValidation); err != nil {
			return "", "", err
		}
	}
	return repo, tag, nil
}

func Build(ctx context.Context, c Config, src, dst *registry.Client, opts registry.CatalogOptions, creds registry.Credentials) (Plan, error) {
	plan := Plan{Config: c}
	if err := c.Validate(); err != nil {
		return plan, err
	}
	rules, _ := c.Rules()
	var catalog []string
	loaded := false
	seen := map[string]bool{}
	targets := map[string]string{}
	sourceDigests := map[string]string{}
	add := func(repo, tag, targetRepo, targetTag string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		repo = registry.NormalizeRepository(c.SourceAddress, repo)
		targetRepo = registry.NormalizeRepository(c.TargetAddress, targetRepo)
		key := repo + ":" + tag + "=>" + targetRepo + ":" + targetTag
		if seen[key] {
			return nil
		}
		if len(plan.Entries) >= MaxItems {
			return errors.New("同步计划超过 2000 个镜像 Tag，请缩小范围")
		}
		targetKey := targetRepo + ":" + targetTag
		if old, ok := targets[targetKey]; ok && old != repo+":"+tag {
			return fmt.Errorf("多个源镜像映射到同一个目标: %s", targetKey)
		}
		targets[targetKey] = repo + ":" + tag
		seen[key] = true
		sourceKey := repo + ":" + tag
		sourceDigest, ok := sourceDigests[sourceKey]
		if !ok {
			source, err := src.ImageSource(repo)
			if err != nil {
				return err
			}
			d, _, err := source.Manifest(ctx, tag)
			if err != nil {
				return fmt.Errorf("读取源 %s:%s: %w", repo, tag, err)
			}
			if !d.MediaType.IsIndex() && !d.MediaType.IsImage() {
				return fmt.Errorf("不支持的源镜像类型 %s", d.MediaType)
			}
			sourceDigest = d.Digest.String()
			sourceDigests[sourceKey] = sourceDigest
		}
		digest, exists, err := dst.Inspect(ctx, targetRepo, targetTag)
		if err != nil {
			return fmt.Errorf("检查目标 %s: %w", targetKey, err)
		}
		action := "copy"
		if exists {
			if digest == sourceDigest {
				action = "same"
			} else {
				switch c.Policy {
				case Report:
					action = "conflict"
				case Skip:
					action = "skip"
				case Overwrite:
					action = "overwrite"
				}
			}
		}
		plan.Entries = append(plan.Entries, Entry{repo, tag, targetRepo, targetTag, sourceDigest, digest, action})
		return nil
	}
	expand := func(repo, tag string) error {
		repo = registry.NormalizeRepository(c.SourceAddress, repo)
		mapped, err := mapRepository(repo, rules)
		if err != nil {
			return err
		}
		tags := []string{tag}
		if tag == "*" {
			tags, err = src.Tags(ctx, repo)
			if err != nil {
				return err
			}
			sort.Strings(tags)
		}
		for _, t := range tags {
			if err = add(repo, t, mapped, t); err != nil {
				return err
			}
		}
		return nil
	}
	for _, line := range strings.Split(strings.ReplaceAll(c.Selection, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.Contains(line, "=>") {
			parts := strings.Split(line, "=>")
			if len(parts) != 2 {
				return plan, errors.New("映射格式为 repo:tag => repo:tag")
			}
			r, t, err := split(strings.TrimSpace(parts[0]))
			if err != nil {
				return plan, err
			}
			dr, dt, err := split(strings.TrimSpace(parts[1]))
			if err != nil {
				return plan, err
			}
			if t == "*" || dt == "*" {
				return plan, errors.New("显式映射不支持通配符")
			}
			if err = add(r, t, dr, dt); err != nil {
				return plan, err
			}
			continue
		}
		if line == "*" || strings.HasSuffix(line, "/*") {
			prefix := strings.TrimSuffix(line, "*")
			if line != "*" {
				if _, err := name.NewRepository("registry.invalid/"+strings.TrimSuffix(prefix, "/")+"/sample", name.StrictValidation); err != nil {
					return plan, err
				}
			}
			if !loaded {
				var err error
				catalog, err = src.BrowseCatalog(ctx, opts, creds)
				if err != nil {
					return plan, err
				}
				loaded = true
				sort.Strings(catalog)
			}
			for _, repo := range catalog {
				if strings.HasPrefix(repo, prefix) {
					if err := expand(repo, "*"); err != nil {
						return plan, err
					}
				}
			}
			continue
		}
		repo, tag, err := split(line)
		if err != nil {
			return plan, err
		}
		if err = expand(repo, tag); err != nil {
			return plan, err
		}
	}
	if len(plan.Entries) == 0 {
		return plan, errors.New("没有可同步的镜像")
	}
	return plan, nil
}

func validSHA256Digest(s string) bool {
	hex, ok := strings.CutPrefix(s, "sha256:")
	if !ok || len(hex) != 64 {
		return false
	}
	for i := 0; i < len(hex); i++ {
		c := hex[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// Execute only uses the previewed source digest. A changed target is rejected,
// even with overwrite, unless it already equals the desired digest.
func Execute(ctx context.Context, plan Plan, src, dst *registry.Client, local *store.Store, progress func(int, int, Entry, int64, int64), completed func(Result)) ([]Result, error) {
	if err := plan.Config.Validate(); err != nil {
		return nil, err
	}
	if len(plan.Entries) == 0 || len(plan.Entries) > MaxItems {
		return nil, errors.New("无效同步计划")
	}
	seenTargets := map[string]bool{}
	for _, e := range plan.Entries {
		targetKey := registry.NormalizeRepository(plan.Config.TargetAddress, e.TargetRepo) + ":" + strings.TrimSpace(e.TargetTag)
		if seenTargets[targetKey] {
			return nil, fmt.Errorf("同步计划包含重复目标: %s", targetKey)
		}
		seenTargets[targetKey] = true
		switch e.Action {
		case "conflict", "skip":
		case "same":
			if !validSHA256Digest(e.Digest) {
				return nil, errors.New("同步计划缺少有效的 SHA256 Digest")
			}
		case "copy":
			if !validSHA256Digest(e.Digest) {
				return nil, errors.New("同步计划缺少有效的 SHA256 Digest")
			}
			if e.TargetDigest != "" {
				return nil, errors.New("复制动作不允许覆盖已有目标")
			}
		case "overwrite":
			if plan.Config.Policy != Overwrite {
				return nil, errors.New("当前冲突策略不允许覆盖目标 Tag")
			}
			if !validSHA256Digest(e.Digest) || !validSHA256Digest(e.TargetDigest) {
				return nil, errors.New("覆盖动作缺少有效的 SHA256 Digest")
			}
		default:
			return nil, errors.New("无效同步动作")
		}
	}
	results := []Result{}
	failures := 0
	for i, e := range plan.Entries {
		if err := ctx.Err(); err != nil {
			return results, err
		}
		r := Result{Entry: e}
		emit := func() {
			results = append(results, r)
			if completed != nil {
				completed(r)
			}
		}
		if progress != nil {
			progress(i+1, len(plan.Entries), e, 0, 0)
		}
		if e.Action == "conflict" || e.Action == "skip" {
			r.Status = e.Action
			r.Message = "目标 Tag 冲突，未写入"
			if e.Action == "conflict" {
				failures++
			}
			emit()
			continue
		}
		current, exists, err := dst.Inspect(ctx, e.TargetRepo, e.TargetTag)
		if err == nil && exists && current == e.Digest {
			r.Status = "same"
			emit()
			continue
		}
		if err == nil && current != e.TargetDigest {
			err = errors.New("目标在预览后发生变化，请重新生成计划")
		}
		if err == nil && e.Action == "same" {
			err = errors.New("目标在预览后发生变化，请重新生成计划")
		}
		if err == nil && e.Action != "copy" && e.Action != "overwrite" {
			err = errors.New("无效同步动作")
		}
		if err == nil {
			target, err2 := dst.PushTarget(e.TargetRepo, e.TargetTag, e.Action == "overwrite")
			err = err2
			if err == nil {
				target.RequirePrevious(e.TargetDigest)
				source, err2 := src.ImageSource(e.SourceRepo)
				err = err2
				update := func(done, total int64) {
					if progress != nil {
						progress(i+1, len(plan.Entries), e, done, total)
					}
				}
				if err == nil {
					if plan.Config.Mode == Local {
						if local == nil {
							err = errors.New("本地存储不可用")
						} else {
							// Stable digest-specific cache tag prevents mutable source tags
							// from overwriting a previously downloaded image.
							ref := source.Reference("sync-" + strings.TrimPrefix(e.Digest, "sha256:"))
							var downloaded int64
							_, err = local.Pull(ctx, source, e.Digest, ref, "all", func(p store.Progress) {
								if !p.Cached && !p.Manifest {
									downloaded += p.Bytes
									update(downloaded, 0)
								}
							})
							if err == nil {
								err = local.Push(ctx, ref, target, func(done, total int64) { update(downloaded+done, downloaded+total) })
							}
						}
					} else {
						err = source.CopyTo(ctx, e.Digest, target, update)
					}
				}
			}
		}
		if err != nil {
			if ctx.Err() != nil {
				r.Status = "cancelled"
				r.Message = ctx.Err().Error()
				emit()
				return results, ctx.Err()
			}
			r.Status = "failed"
			r.Message = err.Error()
			failures++
		} else {
			r.Status = "copied"
		}
		emit()
	}
	if failures > 0 {
		return results, fmt.Errorf("%d 项失败或冲突", failures)
	}
	return results, nil
}
