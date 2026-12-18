package main

import (
	"fmt"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"layerferry/internal/applog"
	"layerferry/internal/brand"
	"layerferry/internal/database"
	"layerferry/internal/registry"
	imagestore "layerferry/internal/store"
	"layerferry/internal/task"
	"log"
	"os"
	"path/filepath"
	"time"
)

type model struct {
	page, name, address, status                               string
	provider, apiAddress, namespace, caFile                   string
	registryID                                                int64
	busy                                                      bool
	store                                                     *database.Store
	registries                                                []database.Registry
	invalidator                                               *app.Invalidator
	browser                                                   browser
	images                                                    *imagestore.Store
	localItems                                                []v1.Descriptor
	localStatus                                               string
	localSelected, localDetail                                string
	localDialog                                               localDialog
	localBusy                                                 bool
	tasks                                                     task.Manager
	transfer                                                  transferPage
	syncPage                                                  syncPage
	dataDir, imageDir, imageDirInput, settingsStatus, logText string
	queryTimeout                                              time.Duration
	appLog                                                    *applog.Log
	editor                                                    registryEditor
	registryFilter                                            string
	removeRegistry                                            database.Registry
	removeOpen                                                bool
	resourceEditor                                            resourceEditor
	pullRetries                                               map[uint64]pullRequest
	themeMode                                                 themeMode
	themePalette                                              *ui.Theme
	themeStatus                                               string
	dialogs                                                   nativeDialogs
	language                                                  languageMode
	languageStatus                                            string
}

func (m *model) refresh() {
	var err error
	m.registries, err = m.store.List()
	if err != nil {
		m.status = err.Error()
	}
}
func (m *model) view(c ui.C) {
	renderLanguage = m.language
	if !renderLanguage.valid() {
		renderLanguage = languageChinese
	}
	ui.Column(c).Fill().Gap(0).Children(func() {
		ui.Row(c).Grow(1).Gap(0).Children(func() {
			m.sidebar(c)
			ui.Column(c).Width(1).FillHeight().Background(c.Theme().Border)
			ui.Column(c).Grow(1).MinWidth(0).FillHeight().Pad(24).Gap(12).Children(func() {
				ui.Column(c).Gap(5).Children(func() {
					ui.Text(c, L(m.page)).FontSize(26).Weight(ui.WeightSemibold)
					ui.Text(c, L(pageDescription(m.page))).Muted().FontSize(13)
				})
				ui.Divider(c)
				switch m.page {
				case "远程仓库":
					m.registryView(c)
				case "远程镜像":
					m.browser.view(c, m)
				case "本地镜像":
					m.localView(c)
				case "镜像传输":
					m.transfer.view(c, m)
				case "镜像同步":
					m.syncPage.view(c, m)
				case "任务中心":
					m.taskView(c)
				case "设置":
					m.settingsView(c)
				}
			})
		})
		ui.Divider(c)
		ui.Row(c).Background(chromeColor(c.Theme())).PadX(16).PadY(8).Gap(12).Children(func() {
			status := "就绪"
			if m.localBusy || m.browser.busy || m.editor.busy || m.tasks.ActiveCount() > 0 {
				status = "正在处理任务"
			}
			ui.Text(c, L(status)).Muted().FontSize(12)
			if m.tasks.ActiveCount() > 0 {
				ui.Text(c, L(fmt.Sprintf("活动任务 %d", m.tasks.ActiveCount()))).Muted().FontSize(12)
			}
			ui.Spacer(c)
			ui.Text(c, L(fmt.Sprintf("远程仓库 %d  ·  本地镜像 %d", len(m.registries), len(m.localItems)))).Muted().FontSize(12)
		})
	})
	m.registryModal(c)
	m.localModal(c)
	m.transfer.modal(c, m)
	m.syncPage.modal(c, m)
}
func startupError(err error) {
	log.Print(err)
	app.ShowFatalError(brand.Name+L(" 启动失败"), L(err.Error()))
	os.Exit(1)
}
func main() {
	renderLanguage = languageEnglish
	exe, err := os.Executable()
	if err != nil {
		startupError(err)
	}
	dir := filepath.Join(filepath.Dir(exe), "data")
	explicit := brand.Env("DATA_DIR")
	if explicit != "" {
		dir = explicit
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		startupError(err)
	}
	// Only fall back for an unwritable default directory; never for a
	// locked or corrupt database, or an explicit user-selected directory.
	dataLock, err := imagestore.LockDataDirectory(dir)
	if err != nil && explicit == "" && os.IsPermission(err) {
		fallback, e := os.UserConfigDir()
		if e != nil {
			startupError(e)
		}
		dir, e = fallbackDataDir(fallback)
		if e != nil {
			startupError(e)
		}
		dataLock, err = imagestore.LockDataDirectory(dir)
	}
	if err != nil {
		startupError(err)
	}
	defer dataLock.Close()
	s, err := database.Open(dir)
	if err != nil {
		startupError(err)
	}
	defer s.Close()
	lang, langErr := loadLanguage(s)
	if langErr != nil {
		lang = languageEnglish
	}
	renderLanguage = lang
	imageDir, err := s.Setting("image_dir")
	if err != nil {
		startupError(err)
	}
	if imageDir == "" {
		imageDir = filepath.Join(dir, "images")
	}
	resources, err := loadResourceSettings(s)
	if err != nil {
		startupError(err)
	}
	if err = registry.SetBodyIdleTimeout(time.Duration(resources.IdleSeconds) * time.Second); err != nil {
		startupError(err)
	}
	images, err := imagestore.OpenWithLimits(imageDir, resources.Storage)
	if err != nil {
		startupError(err)
	}
	defer images.Close()
	appLog, err := applog.Open(filepath.Join(dir, "logs"), time.Now())
	if err != nil {
		startupError(err)
	}
	defer appLog.Close()
	appLog.Logger.Info("app_start", "version", version)
	var inv app.Invalidator
	m := &model{page: "远程仓库", name: "Docker Hub", address: "https://registry-1.docker.io", provider: registry.ProviderHub, namespace: "library", status: "就绪", store: s, invalidator: &inv, queryTimeout: time.Duration(resources.QuerySeconds) * time.Second}
	m.language = lang
	m.images = images
	m.resourceEditor.load(resources)
	m.dataDir, m.imageDir, m.imageDirInput, m.appLog = dir, imageDir, imageDir, appLog
	if err = m.tasks.Restore(s, appLog.Logger); err != nil {
		startupError(err)
	}
	m.localItems, err = images.List()
	if err != nil {
		startupError(err)
	}
	m.refresh()
	m.browser.address, m.browser.lastAddress = m.address, m.address
	m.browser.provider, m.browser.namespace = m.provider, m.namespace
	m.browser.password.Secure = true
	mode, err := loadTheme(s)
	if err != nil {
		mode = themeDark
		appLog.Logger.Warn("theme_setting_invalid")
	}
	m.themeMode = mode
	theme := resolveTheme(mode, app.SystemAppearance())
	m.themePalette = &theme
	var stopAppearance func()
	defer func() {
		if stopAppearance != nil {
			stopAppearance()
		}
	}()
	runErr := ui.Run(app.Config{Title: brand.Name + " " + version, Icon: windowBrandIcon(), OnShow: func() {
		if stopAppearance == nil {
			stopAppearance = app.WatchSystemAppearance(func() {
				if m.themeMode == themeSystem {
					m.applyAppearance()
				}
			})
		}
		m.applyAppearance()
	}, Width: 1280, Height: 900, MinWidth: 1080, MinHeight: 720, Invalidator: &inv, OnClosed: func() {
		if stopAppearance != nil {
			stopAppearance()
			stopAppearance = nil
		}
		m.tasks.CancelAll()
		if m.browser.cancel != nil {
			m.browser.cancel()
		}
	}}, ui.PageConfig{View: m.view, Theme: &theme, EllipsisTooltips: true})
	m.tasks.CancelAll()
	if m.browser.cancel != nil {
		m.browser.cancel()
	}
	m.tasks.Wait()
	appLog.Logger.Info("app_stop", "gui_error", runErr != nil)
	if runErr != nil {
		log.Print(runErr)
	}
}
