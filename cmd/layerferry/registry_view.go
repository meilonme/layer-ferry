package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"layerferry/internal/credential"
	"layerferry/internal/database"
	"layerferry/internal/registry"
	"strings"
	"time"
)

const (
	authKeep      = "keep"
	authAnonymous = "anonymous"
	authBasic     = "basic"
	authToken     = "token"
)

type registryEditor struct {
	open, busy                   bool
	config                       database.Registry
	auth, user, testRepo, status string
	password                     ui.Field
	saved                        bool
}

func providerLabel(p string) string {
	switch p {
	case registry.ProviderHub:
		return "Docker Hub"
	case registry.ProviderHarbor:
		return "Harbor"
	case registry.ProviderNexus:
		return "Nexus"
	default:
		return "Docker Registry V2"
	}
}
func authLabel(a string) string {
	switch a {
	case authKeep:
		return "保留已保存凭据"
	case authBasic:
		return "用户名 / 密码"
	case authToken:
		return "用户名 / Access Token"
	default:
		return "匿名访问"
	}
}
func field(c ui.C, label string, value *string, placeholder string, disabled bool) {
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Label(c, L(label))
		ui.TextField(c, value, L(label), L(placeholder)).FillWidth().ReadOnly(disabled)
	})
}
func (m *model) openRegistry(r database.Registry) {
	if m.editor.busy || m.localBusy || m.browser.busy || m.tasks.ActiveCount() > 0 {
		return
	}
	if r.Provider == "" {
		r.Provider = registry.ProviderV2
	}
	e := registryEditor{open: true, config: r, auth: authAnonymous}
	e.password.Secure = true
	if r.Address != "" && strings.HasPrefix(r.Address, "https://") {
		cred, err := credential.Load(r.Address)
		if err == nil {
			e.saved = true
			e.auth = authKeep
			e.user = cred.Username
		} else if !errors.Is(err, app.ErrSecretNotFound) {
			e.status = "读取已保存凭据失败：" + err.Error()
			e.auth = authKeep
		}
	}
	if r.Provider == registry.ProviderHub {
		e.testRepo = "library/nginx"
	}
	m.editor = e
}
func (e *registryEditor) normalized() (database.Registry, error) {
	r := e.config
	r.Name = strings.TrimSpace(r.Name)
	if r.Name == "" {
		return r, errors.New("请输入仓库名称")
	}
	u, err := registry.Endpoint(r.Address)
	if err != nil {
		return r, err
	}
	u.Path = ""
	r.Address = u.String()
	r.Namespace = strings.TrimSpace(r.Namespace)
	r.APIAddress = strings.TrimSpace(r.APIAddress)
	r.CAFile = strings.TrimSpace(r.CAFile)
	r.TrustedOrigins, err = registry.NormalizeTrustedOrigins(r.TrustedOrigins)
	if err != nil {
		return r, err
	}
	if u.Scheme != "https" && r.TrustedOrigins != "" {
		return r, errors.New("HTTP 仓库不能配置可信认证服务")
	}
	if r.Provider == registry.ProviderHub {
		r.APIAddress = ""
	}
	if r.Provider == registry.ProviderV2 {
		r.APIAddress = ""
		r.Namespace = ""
	}
	if r.Provider == registry.ProviderHarbor {
		r.Namespace = ""
	}
	if err = (registry.CatalogOptions{Provider: r.Provider, APIAddress: r.APIAddress, Namespace: r.Namespace}).Validate(); err != nil {
		return r, err
	}
	if e.auth != authAnonymous && !strings.HasPrefix(r.Address, "https://") {
		return r, errors.New("HTTP 仓库只能匿名访问")
	}
	return r, nil
}
func (e *registryEditor) credentials(r database.Registry) (registry.Credentials, error) {
	switch e.auth {
	case authAnonymous:
		return registry.Credentials{}, nil
	case authKeep:
		return credential.Load(r.Address)
	case authBasic, authToken:
		cred := registry.Credentials{Username: strings.TrimSpace(e.user), Password: e.password.Text()}
		if cred.Username == "" || cred.Password == "" {
			return cred, errors.New("请输入用户名及密码或 Token")
		}
		return cred, nil
	default:
		return registry.Credentials{}, errors.New("无效的鉴权模式")
	}
}
func (m *model) testRegistry() {
	e := &m.editor
	if e.busy {
		return
	}
	r, err := e.normalized()
	if err != nil {
		e.status = err.Error()
		return
	}
	cred, err := e.credentials(r)
	if err != nil {
		e.status = err.Error()
		return
	}
	repo := registry.NormalizeRepository(r.Address, e.testRepo)
	if e.auth != authAnonymous && repo == "" {
		e.status = "请填写一个有权限读取的镜像名称，用于鉴权测试"
		return
	}
	e.busy = true
	e.status = "正在测试连接..."
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var message string
		if repo == "" {
			result, err := registry.ProbeWithOptions(ctx, r.Address, registry.ClientOptions{CAFile: r.CAFile, TrustedOrigins: r.TrustedOrigins})
			if err != nil {
				message = "连接失败：" + err.Error()
			} else if result.AuthenticationRequired {
				message = "仓库可达，但需要认证；尚未验证读权限。"
			} else {
				message = "Registry V2 连接成功；尚未验证镜像读写权限。"
			}
		} else {
			client, err := registry.NewClientWithOptions(r.Address, cred, registry.ClientOptions{CAFile: r.CAFile, TrustedOrigins: r.TrustedOrigins})
			var tags []string
			if err == nil {
				tags, err = client.Tags(ctx, repo)
			}
			if err != nil {
				message = "镜像读取测试失败：" + err.Error()
			} else {
				message = fmt.Sprintf("镜像读取成功：%s，共 %d 个 Tag。公共镜像可匿名读取，不代表账户或写权限已验证。", repo, len(tags))
			}
		}
		m.invalidator.Post(func() {
			e.busy = false
			if e.open {
				e.status = message
			}
		})
	}()
}
func (m *model) saveRegistry() {
	e := &m.editor
	if e.busy {
		return
	}
	r, err := e.normalized()
	if err != nil {
		e.status = err.Error()
		return
	}
	cred, err := e.credentials(r)
	if err != nil {
		e.status = err.Error()
		return
	}
	// Persist metadata first so duplicate names/addresses cannot replace
	// credentials of an unrelated mounted registry.
	if err = m.store.AddConfig(r); err != nil {
		e.status = err.Error()
		return
	}
	m.refresh()
	for _, saved := range m.registries {
		if saved.Address == r.Address {
			e.config = saved
			break
		}
	}
	if e.auth == authBasic || e.auth == authToken {
		err = credential.Save(r.Address, cred)
	}
	if e.auth == authAnonymous && strings.HasPrefix(r.Address, "https://") {
		err = credential.Delete(r.Address)
		if errors.Is(err, app.ErrSecretNotFound) {
			err = nil
		}
	}
	if err != nil {
		e.status = "仓库配置已保存，但凭据操作失败：" + err.Error()
		return
	}
	e.password.SetText("")
	e.user = ""
	e.open = false
	m.status = "仓库配置已保存"
	if m.browser.mounted && m.browser.address == r.Address {
		page := m.page
		m.browseRegistry(e.config)
		m.page = page
	}
}
func (m *model) browseRegistry(r database.Registry) {
	if m.browser.busy || m.localBusy {
		return
	}
	m.browser = newMountedBrowser(r)
	m.page = "远程镜像"
	if strings.HasPrefix(r.Address, "https://") {
		m.browser.run(m, "auto-load")
	}
}
func (m *model) registryView(c ui.C) {
	busy := m.editor.busy || m.localBusy || m.browser.busy || m.tasks.ActiveCount() > 0
	ui.Row(c).Gap(8).Children(func() {
		ui.Spacer(c)
		if ui.Button(c, L("添加仓库")).Icon(plusIcon).Disabled(busy).Clicked() {
			m.openRegistry(database.Registry{})
		}
	})
	ui.TextField(c, &m.registryFilter, L("搜索仓库"), L("按名称或地址搜索")).Icon(searchIcon).FillWidth()
	ui.Scroll(c).Grow(1).Gap(10).Children(func() {
		count := 0
		for _, r := range m.registries {
			if !strings.Contains(strings.ToLower(r.Name+" "+r.Address), strings.ToLower(m.registryFilter)) {
				continue
			}
			count++
			key := fmt.Sprintf("registry-%d", r.ID)
			ui.Column(c.Key(key)).FillWidth().Pad(16).Gap(10).Background(c.Theme().Card).Border(1, c.Theme().Border).Radius(10).Children(func() {
				ui.Row(c).Items(ui.Center).Gap(12).Children(func() {
					ui.Column(c).Size(42, 42).Radius(8).Background(c.Theme().Accent).Center().Children(func() { ui.Icon(c, navIcons["远程仓库"]).Size(23, 23).Color(c.Theme().Foreground) })
					ui.Column(c).Grow(1).Self(ui.Start).Gap(3).Children(func() {
						ui.Text(c, r.Name).Weight(ui.WeightSemibold).FontSize(17)
						ui.Text(c, r.Address).Muted().FontSize(13)
					})
					ui.Badge(c, L(providerLabel(r.Provider))).Self(ui.Start)
				})
				if r.Namespace != "" {
					ui.Text(c, L("命名空间 / 仓库："+r.Namespace)).Muted().FontSize(12)
				}
				ui.Row(c).Gap(8).Children(func() {
					if ui.Button(c.Key(key+"-browse"), L("浏览镜像")).Disabled(m.browser.busy || m.localBusy).Clicked() {
						m.browseRegistry(r)
					}
					ui.Spacer(c)
					if ui.Button(c.Key(key+"-edit"), L("编辑")).Secondary().Disabled(busy).Clicked() {
						m.openRegistry(r)
					}
					if ui.Button(c.Key(key+"-remove"), L("移除")).DestructiveOutline().Disabled(busy || m.localBusy || m.browser.busy).Clicked() {
						m.removeRegistry = r
						m.removeOpen = true
					}
				})
			})
		}
		if count == 0 {
			ui.Column(c).Pad(24).Gap(8).Children(func() {
				ui.Text(c, L("没有匹配的仓库")).Bold()
				ui.Text(c, L("点击添加仓库，配置 Registry V2 或 Docker Hub。")).Muted()
			})
		}
	})
	ui.Text(c, L(m.status)).Muted()
}

func (m *model) registryModal(c ui.C) {
	e := &m.editor
	if e.open {
		title := "添加远程仓库"
		if e.config.ID != 0 {
			title = "编辑远程仓库"
		}
		dismissed := ui.Modal(c, &e.open, L(title), ui.ModalSpec{Width: 640, Height: 740, NoClose: e.busy}, func() {
			modalForm(c, func() {
				ui.Text(c, L("基本信息")).Bold()
				old := e.config.Provider
				ui.Row(c).Gap(12).Children(func() {
					ui.Column(c).Grow(1).Children(func() { modalInput(c, "仓库名称", &e.config.Name, "例如：公网仓库", e.busy, "") })
					ui.Column(c).Grow(1).Gap(6).Children(func() {
						modalLabel(c, "仓库类型", "")
						ui.Select(c, &e.config.Provider, []string{registry.ProviderV2, registry.ProviderHub, registry.ProviderHarbor, registry.ProviderNexus}, providerLabel).FillWidth().Height(modalFieldHeight).Disabled(e.busy)
					})
				})
				if old != e.config.Provider && e.config.Provider == registry.ProviderHub {
					if e.config.ID == 0 && strings.TrimSpace(e.config.Address) == "" {
						e.config.Address = "https://registry-1.docker.io"
					}
					if e.config.Namespace == "" {
						e.config.Namespace = "library"
					}
					if e.testRepo == "" {
						e.testRepo = "library/nginx"
					}
				}
				modalInput(c, "仓库地址", &e.config.Address, "https://registry.example.com:5000", e.busy || e.config.ID != 0, "")
				if e.config.Provider == registry.ProviderHub {
					modalInput(c, "Docker Hub 命名空间", &e.config.Namespace, "library", e.busy, "")
				}
				if e.config.Provider == registry.ProviderNexus {
					modalInput(c, "Nexus Docker 仓库名称", &e.config.Namespace, "docker-hosted", e.busy, "")
				}
				modalSectionDivider(c)
				ui.Text(c, L("身份认证与测试链接")).Bold()
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					help := "保存匿名配置时将删除该地址原有的凭据。"
					switch e.auth {
					case authKeep:
						help = "使用 Windows Credential Manager 中的现有凭据。"
					case authBasic, authToken:
						help = "凭据仅保存至 Windows Credential Manager，不写入 SQLite。"
					}
					modalLabel(c, "鉴权方式", help)
					choices := []string{authAnonymous, authBasic, authToken}
					if e.saved || e.auth == authKeep {
						choices = append([]string{authKeep}, choices...)
					}
					ui.Select(c, &e.auth, choices, localizedLabel(authLabel)).FillWidth().Height(modalFieldHeight).Disabled(e.busy)
				})
				if e.auth == authBasic || e.auth == authToken {
					label := "密码"
					if e.auth == authToken {
						label = "Access Token"
					}
					ui.Row(c).Gap(12).Children(func() {
						ui.Column(c).Grow(1).Children(func() { modalInput(c, "用户名", &e.user, "仓库用户名", e.busy, "") })
						ui.Column(c).Grow(1).Gap(6).Children(func() {
							modalLabel(c, label, "")
							ui.TextField(c, &e.password, L(label), L("输入凭据")).FillWidth().Height(modalFieldHeight).ReadOnly(e.busy)
						})
					})
				}
				modalInput(c, "测试镜像名称", &e.testRepo, "library/nginx", e.busy, "测试镜像名称（鉴权测试必填）")
				if e.status != "" {
					ui.Paragraph(c, L(e.status), 5)
				}
				modalSectionDivider(c)
				ui.Text(c, L("高级设置")).Bold()
				if e.config.Provider == registry.ProviderHarbor || e.config.Provider == registry.ProviderNexus {
					modalInput(c, "管理 API 地址（可选）", &e.config.APIAddress, "https://nexus.example.com:8081", e.busy, "")
				}
				modalInput(c, "可信认证服务（可选）", &e.config.TrustedOrigins, "https://auth.example.com:8443", e.busy, "使用逗号分隔 HTTPS origin。仅填写确认可信的认证服务器；允许向这些地址发送本仓库凭据。不要填写不可信地址。")
				ui.Row(c).Gap(12).Items(ui.End).Children(func() {
					ui.Column(c).Grow(1).Children(func() {
						modalInput(c, "CA PEM 证书路径（可选）", &e.config.CAFile, "", e.busy, "")
					})
					if ui.Button(c, L("选择 CA 文件")).Height(modalFieldHeight).Outline().Disabled(e.busy || m.dialogs.pending).Clicked() {
						m.dialogs.chooseFiles(c, app.OpenFileOptions{Title: "选择 CA 证书", Filters: []app.FileFilter{{Name: "PEM 证书", Pattern: "*.pem;*.crt;*.cer"}}}, func(paths []string) { e.config.CAFile = paths[0] }, &e.status)
					}
				})
			})
		}, func() {
			if ui.Button(c, L("测试连接及鉴权")).Secondary().Disabled(e.busy).Clicked() {
				m.testRegistry()
			}
			ui.Spacer(c)
			if ui.Button(c, L("取消")).Outline().Disabled(e.busy).Clicked() {
				e.open = false
				e.password.SetText("")
			}
			if ui.Button(c, L("保存仓库")).Disabled(e.busy).Clicked() {
				m.saveRegistry()
			}
		})
		if dismissed {
			e.password.SetText("")
		}
	}
	ui.Modal(c, &m.removeOpen, L("确认移除仓库"), ui.ModalSpec{Width: 480}, func() {
		ui.Column(c).FillWidth().Gap(14).Children(func() {
			ui.Divider(c)
			ui.Text(c, L("操作确认")).Bold()
			ui.Paragraph(c, L("移除 "+m.removeRegistry.Name+" 的本地挂载配置？不会删除远程镜像或已保存的系统凭据。"), 4)
		})
	}, func() {
		if ui.Button(c, L("取消移除")).Outline().Clicked() {
			m.removeOpen = false
		}
		if ui.Button(c, L("确认移除")).Destructive().Clicked() {
			if err := m.store.Remove(m.removeRegistry.ID); err != nil {
				m.status = err.Error()
			} else {
				m.refresh()
				m.status = "已移除本地仓库配置"
				if m.browser.mounted && m.browser.address == m.removeRegistry.Address {
					m.browser = browser{}
					m.browser.password.Secure = true
					m.browser.showConnection = true
				}
			}
			m.removeOpen = false
		}
	})
}
