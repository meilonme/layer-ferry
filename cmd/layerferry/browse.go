package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"layerferry/internal/credential"
	"layerferry/internal/database"
	"layerferry/internal/registry"
	"strings"
	"time"
)

type browser struct {
	address, username, repo, tag, keyword         string
	lastAddress, caFile, trustedOrigins           string
	provider, apiAddress, namespace, registryName string
	mounted, showConnection                       bool
	password                                      ui.Field
	repos, tags                                   []string
	query                                         imageQuery
	result, selectedPath                          string
	detail                                        registry.ManifestInfo
	busy                                          bool
	cancel                                        context.CancelFunc
}
type browseResult struct {
	search        searchResult
	message, path string
	info          registry.ManifestInfo
	cred          registry.Credentials
}

func newMountedBrowser(r database.Registry) browser {
	b := browser{address: r.Address, lastAddress: r.Address, caFile: r.CAFile, trustedOrigins: r.TrustedOrigins, provider: r.Provider, apiAddress: r.APIAddress, namespace: r.Namespace, registryName: r.Name, mounted: true}
	if registry.IsDockerHub(r.Address) {
		b.provider = registry.ProviderHub
		if b.namespace == "" {
			b.namespace = "library"
		}
	}
	b.password.Secure = true
	return b
}
func (b *browser) displayName() string {
	name := b.registryName
	if name == "" {
		name = L("临时仓库")
	}
	provider := b.provider
	if registry.IsDockerHub(b.address) {
		provider = registry.ProviderHub
	}
	address := b.address
	if address == "" {
		address = L("未配置地址")
	}
	return name + " · " + providerLabel(provider) + " · " + address
}
func (b *browser) clearDetail()    { b.detail = registry.ManifestInfo{}; b.selectedPath = "" }
func (b *browser) clearSelection() { b.repo = ""; b.tag = ""; b.tags = nil; b.clearDetail() }
func (b *browser) canPull() bool {
	return !b.busy && b.repo != "" && b.tag != "" && b.selectedPath != "" && b.detail.Digest != ""
}
func (b *browser) search(m *model) {
	if b.busy || m.editor.busy {
		return
	}
	q, err := parseImageQuery(b.keyword, m.registries)
	b.clearSelection()
	b.repos = nil
	if err != nil {
		b.result = err.Error()
		return
	}
	r, matched, err := matchSearchMount(q, b.address, m.registries)
	if err != nil {
		b.result = err.Error()
		return
	}
	if matched && (!b.mounted || b.address != r.Address) {
		keyword := b.keyword
		*b = newMountedBrowser(r)
		b.keyword = keyword
	}
	b.query = q
	b.run(m, "search")
}
func (b *browser) run(m *model, op string) {
	if b.busy {
		return
	}
	addr, user, pass, repo, tag, ca := b.address, b.username, b.password.Text(), b.repo, b.tag, b.caFile
	trusted := b.trustedOrigins
	mounted := b.mounted
	q := b.query
	options := registry.CatalogOptions{Provider: b.provider, APIAddress: b.apiAddress, Namespace: b.namespace}
	if op == "tags" {
		b.tags = nil
		b.tag = ""
		tag = ""
		b.clearDetail()
	}
	if op == "manifest" {
		b.clearDetail()
	}
	if op == "load-secret" || op == "delete-secret" || op == "save-secret" {
		b.clearSelection()
		b.repos = nil
	}
	b.busy = true
	b.result = "查询中..."
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	b.cancel = cancel
	go func() {
		defer cancel()
		var out browseResult
		var err error
		cred := registry.Credentials{Username: user, Password: pass}
		switch op {
		case "save-secret":
			err = credential.Save(addr, cred)
			out.message = "凭据已保存至系统凭据管理器"
		case "load-secret", "auto-load":
			out.cred, err = credential.Load(addr)
			out.message = "已加载保存的凭据"
			if op == "auto-load" && errors.Is(err, app.ErrSecretNotFound) {
				err = nil
				out.message = "未保存凭据，可匿名浏览"
			}
		case "delete-secret":
			err = credential.Delete(addr)
			out.message = "已删除保存的凭据"
		default:
			// A mount owns its own saved credentials. Never inherit a previous mount's secret.
			if mounted {
				cred = registry.Credentials{}
				if strings.HasPrefix(addr, "https://") {
					cred, err = credential.Load(addr)
					if errors.Is(err, app.ErrSecretNotFound) {
						err = nil
					}
				}
			}
			out.cred = cred
			var client *registry.Client
			if err == nil {
				client, err = registry.NewClientWithOptions(addr, cred, registry.ClientOptions{CAFile: ca, TrustedOrigins: trusted})
			}
			if err == nil {
				switch op {
				case "search":
					out.search, err = searchImages(ctx, client, addr, options, cred, q)
					out.message = out.search.Status
					repo, tag = out.search.Repo, out.search.Tag
				case "tags":
					var tags []string
					tags, err = client.Tags(ctx, repo)
					if err == nil {
						out.search.Tags, tag = selectTags(tags, q.Tag)
						out.search.Tag = tag
					}
				}
				if err == nil && repo != "" && tag != "" {
					var src *registry.ImageSource
					src, err = client.ImageSource(repo)
					if err == nil {
						out.path = src.Reference(tag)
						out.info, err = client.Manifest(ctx, repo, tag)
					}
				}
			}
		}
		if err == nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		if err != nil {
			out.message = err.Error()
		}
		m.invalidator.Post(func() {
			b.busy = false
			b.cancel = nil
			b.result = out.message
			switch op {
			case "search":
				b.repos, b.tags = out.search.Repos, out.search.Tags
				b.repo, b.tag = out.search.Repo, out.search.Tag
				b.username = out.cred.Username
				b.password.SetText(out.cred.Password)
			case "tags":
				b.tags, b.tag = out.search.Tags, out.search.Tag
			case "load-secret", "auto-load":
				if err == nil {
					b.username = out.cred.Username
					b.password.SetText(out.cred.Password)
				}
			case "delete-secret":
				if err == nil {
					b.username = ""
					b.password.SetText("")
				}
			}
			if op == "search" || op == "tags" || op == "manifest" {
				b.selectedPath = out.path
				if err == nil {
					b.detail = out.info
				}
			}
		})
	}()
}
func (b *browser) selectedReference() string {
	if b.selectedPath != "" {
		return b.selectedPath
	}
	if b.repo == "" {
		return ""
	}
	u, err := registry.Endpoint(b.address)
	if err != nil {
		return ""
	}
	host := u.Host
	if registry.IsDockerHub(b.address) {
		host = "registry-1.docker.io"
	}
	ref := host + "/" + registry.NormalizeRepository(b.address, b.repo)
	if b.tag != "" {
		ref += ":" + b.tag
	}
	return ref
}
func detailLines(info registry.ManifestInfo) []string {
	if info.Digest == "" {
		return nil
	}
	lines := []string{"Digest: " + info.Digest, "MediaType: " + info.MediaType, fmt.Sprintf("Manifest: %d bytes", info.Size)}
	var raw v1.IndexManifest
	if json.Unmarshal([]byte(info.Raw), &raw) == nil && len(raw.Manifests) > 0 {
		platforms := []string{}
		for _, d := range raw.Manifests {
			if d.Platform == nil || d.Platform.OS == "" || d.Platform.Architecture == "" {
				continue
			}
			p := d.Platform.OS + "/" + d.Platform.Architecture
			if d.Platform.Variant != "" {
				p += "/" + d.Platform.Variant
			}
			if !containsString(platforms, p) {
				platforms = append(platforms, p)
			}
		}
		if len(platforms) > 0 {
			lines = append(lines, "平台: "+strings.Join(platforms, ", "))
		}
		lines = append(lines, fmt.Sprintf("子 Manifest: %d", len(raw.Manifests)))
	} else {
		var im v1.Manifest
		if json.Unmarshal([]byte(info.Raw), &im) == nil && im.Config.Digest.Hex != "" {
			lines = append(lines, fmt.Sprintf("Layer: %d", len(im.Layers)))
			total := im.Config.Size
			for _, l := range im.Layers {
				total += l.Size
			}
			lines = append(lines, fmt.Sprintf("压缩数据大小: %.2f MiB", float64(total)/(1<<20)))
		}
	}
	return lines
}

// Browser rows retain the full reference as their accessible label, but
// draw a left-aligned, ellipsized label within the available column width.
func browserListButton(c ui.C, label string, selected, busy bool) bool {
	theme := c.Theme()
	fg := theme.Foreground
	btn := ui.Button(c, label).FillWidth().MinWidth(0).Justify(ui.Start).PadX(12).Disabled(busy)
	if selected {
		btn.Secondary().Background(theme.Accent).Color(theme.AccentForeground)
		fg = theme.AccentForeground
	} else {
		btn.Ghost()
	}
	btn.Children(func() {
		ui.Text(c, label).Grow(1).MinWidth(0).Weight(ui.WeightMedium).Color(fg).Ellipsis().EllipsisTooltip(true)
	})
	return btn.Clicked()
}

func (b *browser) view(c ui.C, m *model) {
	busy := b.busy || m.editor.busy
	ui.Column(c).FillWidth().Pad(12).Gap(6).Background(c.Theme().Card).Border(1, c.Theme().Border).Radius(8).Children(func() {
		ui.Row(c).Items(ui.Center).Gap(8).Children(func() {
			ui.Text(c, b.displayName()).Bold().Grow(1).Ellipsis().EllipsisTooltip(true)
			if b.mounted {
				if ui.Button(c, L("编辑仓库与鉴权")).Outline().Disabled(busy || m.localBusy || m.tasks.ActiveCount() > 0).Clicked() {
					for _, r := range m.registries {
						if r.Address == b.address {
							m.openRegistry(r)
							break
						}
					}
				}
			} else {
				label := "连接设置"
				if b.showConnection {
					label = "收起连接设置"
				}
				if ui.Button(c, L(label)).Outline().Clicked() {
					b.showConnection = !b.showConnection
				}
			}
			if ui.Button(c, L("切换仓库")).Ghost().Clicked() {
				m.page = "远程仓库"
			}
		})
		if !b.mounted && b.showConnection {
			before := []string{b.address, b.provider, b.apiAddress, b.namespace, b.caFile, b.trustedOrigins, b.username, b.password.Text()}
			field(c, "仓库地址", &b.address, "https://registry.example.com", busy)
			if b.address != b.lastAddress {
				b.lastAddress = b.address
				b.username = ""
				b.caFile = ""
				b.trustedOrigins = ""
				b.provider, b.apiAddress, b.namespace = "", "", ""
				b.password.SetText("")
				b.repos, b.tags = nil, nil
				b.clearSelection()
				b.result = ""
			}
			if registry.IsDockerHub(b.address) {
				b.provider = registry.ProviderHub
				if b.namespace == "" {
					b.namespace = "library"
				}
			}
			ui.Label(c, L("仓库类型"))
			if b.provider == "" {
				b.provider = registry.ProviderV2
			}
			ui.Select(c, &b.provider, []string{registry.ProviderV2, registry.ProviderHub, registry.ProviderHarbor, registry.ProviderNexus}, providerLabel).Disabled(busy)
			if b.provider == registry.ProviderNexus || b.provider == registry.ProviderHub {
				field(c, "命名空间 / 仓库名称", &b.namespace, "library", busy)
			}
			if b.provider == registry.ProviderNexus || b.provider == registry.ProviderHarbor {
				field(c, "管理 API 地址", &b.apiAddress, "", busy)
			}
			field(c, "CA 证书路径", &b.caFile, "", busy)
			field(c, "可信认证服务（HTTPS origin）", &b.trustedOrigins, "https://auth.example.com:8443", busy)
			field(c, "用户名", &b.username, "匿名时留空", busy)
			ui.Label(c, L("密码 / Token"))
			ui.TextField(c, &b.password, L("密码 / Token"), L("")).ReadOnly(busy)
			after := []string{b.address, b.provider, b.apiAddress, b.namespace, b.caFile, b.trustedOrigins, b.username, b.password.Text()}
			for i, v := range before {
				if v != after[i] {
					b.clearSelection()
					b.repos = nil
					b.result = "连接配置已变更，请重新查询镜像"
					break
				}
			}
			ui.Row(c).Gap(8).Children(func() {
				if ui.Button(c, L("加载凭据")).Outline().Disabled(busy).Clicked() {
					b.run(m, "load-secret")
				}
				if ui.Button(c, L("保存凭据")).Outline().Disabled(busy).Clicked() {
					b.run(m, "save-secret")
				}
				if ui.Button(c, L("删除凭据")).DestructiveOutline().Disabled(busy).Clicked() {
					b.run(m, "delete-secret")
				}
			})
		}
	})
	ui.Row(c).Gap(8).Children(func() {
		input := ui.TextField(c, &b.keyword, L("镜像搜索"), L("nginx:latest 或 registry-1.docker.io/nginx:latest")).Grow(1).ReadOnly(busy)
		if ui.Button(c, L("查询镜像")).Width(100).Disabled(busy).Clicked() || input.Submitted() && !busy {
			b.search(m)
		}
		if ui.Button(c, L("取消操作")).Width(116).Outline().Disabled(b.cancel == nil).Clicked() && b.cancel != nil {
			b.cancel()
		}
	})
	ui.Row(c).Gap(8).Children(func() {
		ref := b.selectedReference()
		ui.TextField(c.Key("selected-image-path"), &ref, L("当前选择镜像"), L("尚未选择镜像及 Tag")).Grow(1).ReadOnly(true)
		if ui.Button(c, L("复制")).Width(100).Outline().Disabled(b.repo == "" || b.tag == "").Clicked() {
			if err := app.SetClipboardText(b.selectedReference()); err != nil {
				b.result = err.Error()
			} else {
				b.result = "已复制完整镜像路径"
			}
		}
		if ui.Button(c, L("拉取到本地")).Width(116).Disabled(!b.canPull() || m.editor.busy).Clicked() {
			m.submitBrowserPull(b)
		}
	})
	if b.result != "" {
		ui.Paragraph(c, L(b.result), 2)
	}
	ui.Row(c).Grow(1).MinWidth(0).Gap(12).Children(func() {
		// Divide available width in a fixed 60:40 ratio, independent of text length.
		ui.Column(c).Basis(0).MinWidth(0).Grow(6).Gap(6).Children(func() {
			ui.Text(c, L(fmt.Sprintf("镜像仓库（%d）", len(b.repos)))).Bold()
			ui.Scroll(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				for i, r := range b.repos {
					if i >= 500 {
						ui.Text(c, L("仅展示前 500 项，请缩小搜索范围。")).Muted()
						break
					}
					if browserListButton(c.Key("repo-"+r), r, b.repo == r, b.busy || m.editor.busy) {
						b.repo = r
						b.run(m, "tags")
					}
				}
				if len(b.repos) == 0 {
					ui.Text(c, L("输入镜像路径并查询。")).Muted()
				}
			})
		})
		ui.Column(c).Basis(0).MinWidth(0).Grow(4).Gap(6).Children(func() {
			ui.Text(c, L(fmt.Sprintf("Tags（%d）", len(b.tags)))).Bold()
			ui.Scroll(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				for i, t := range b.tags {
					if i >= 500 {
						ui.Text(c, L("仅展示前 500 项，请在搜索中追加 :Tag 关键字。")).Muted()
						break
					}
					if browserListButton(c.Key("tag-"+t), t, b.tag == t, b.busy || m.editor.busy) {
						b.tag = t
						b.run(m, "manifest")
					}
				}
				if len(b.tags) == 0 {
					ui.Text(c, L("选择镜像后显示匹配的 Tag。")).Muted()
				}
			})
		})
	})
	ui.Divider(c)
	ui.Column(c).FillWidth().Pad(10).Gap(4).Background(c.Theme().Card).Border(1, c.Theme().Border).Radius(8).Children(func() {
		lines := detailLines(b.detail)
		if len(lines) == 0 {
			ui.Text(c, L("选择镜像及 Tag 后自动加载详情。")).Muted()
		} else {
			for _, line := range lines {
				ui.Paragraph(c, L(line), 3)
			}
		}
	})
}
