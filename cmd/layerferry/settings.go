package main

import (
	"errors"
	"fmt"
	"layerferry/internal/brand"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

var version = "1.0.0"

// Changing the image directory is a selection, not a migration.
func validateImageDir(dataDir, input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", nil
	}
	if !filepath.IsAbs(input) {
		return "", errors.New("镜像目录必须是绝对路径")
	}
	p := filepath.Clean(input)
	if strings.EqualFold(p, filepath.VolumeName(p)+string(filepath.Separator)) {
		return "", errors.New("不能使用磁盘根目录")
	}
	if strings.EqualFold(p, filepath.Clean(dataDir)) {
		return "", errors.New("不能将镜像目录设为元数据根目录")
	}
	info, err := os.Stat(p)
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("镜像目录不是文件夹")
	}
	if root, err := os.Stat(dataDir); err == nil && os.SameFile(info, root) {
		return "", errors.New("不能将镜像目录设为元数据根目录")
	}
	entries, err := os.ReadDir(p)
	if err != nil {
		return "", err
	}
	if len(entries) == 0 {
		return p, nil
	}
	for _, f := range []string{"oci-layout", "index.json"} {
		st, err := os.Stat(filepath.Join(p, f))
		if err != nil || !st.Mode().IsRegular() {
			return "", errors.New("请选择空目录或已存在的 OCI 镜像目录")
		}
	}
	return p, nil
}

// Settings use a shared section/row treatment: a heading outside the
// surface, stacked rows within the surface, and a trailing control column.
func settingsSection(c ui.C, title string, body func()) {
	ui.Column(c).FillWidth().MinWidth(0).Gap(7).Children(func() {
		ui.Text(c, L(title)).FontSize(16).Bold().PadX(4)
		ui.Column(c).FillWidth().MinWidth(0).Gap(0).Background(c.Theme().Card).Border(1, c.Theme().Border).Radius(12).Children(body)
	})
}

func settingsRow(c ui.C, title, description string, control func()) {
	ui.Row(c).FillWidth().MinWidth(0).Items(ui.Center).PadX(16).PadY(12).Gap(16).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Paragraph(c, L(title), 2).FontSize(15).Weight(ui.WeightMedium)
			if description != "" {
				ui.Paragraph(c, L(description), 4).Muted().FontSize(12)
			}
		})
		if control != nil {
			control()
		}
	})
}

func settingsNotice(c ui.C, value string) {
	if value == "" {
		return
	}
	ui.Column(c).FillWidth().PadX(16).PadY(8).Children(func() {
		ui.Paragraph(c, L(value), 4).Muted().FontSize(12)
	})
}

func settingsPath(c ui.C, value string) {
	ui.Text(c, value).Width(360).Ellipsis().EllipsisTooltip(true)
}

func (m *model) settingsView(c ui.C) {
	ui.Scroll(c).Grow(1).MinWidth(0).Gap(20).Children(func() {
		settingsSection(c, "语言与外观", func() {
			settingsRow(c, "应用版本", "", func() {
				ui.Text(c, brand.Name+" "+version).Muted()
			})
			ui.Divider(c)
			m.languageView(c)
			ui.Divider(c)
			m.appearanceView(c)
		})
		settingsSection(c, "存储目录", func() {
			settingsRow(c, "元数据目录", "保存仓库配置、同步模板和任务记录。", func() { settingsPath(c, m.dataDir) })
			ui.Divider(c)
			settingsRow(c, "当前镜像目录", "当前使用的本地 OCI 镜像存储位置。", func() { settingsPath(c, m.imageDir) })
			ui.Divider(c)
			settingsRow(c, "下次启动镜像目录", "留空恢复默认。切换目录不会搬迁原有数据；请选择空目录或已有 OCI Layout。", func() {
				ui.TextField(c.Key("settings-image-dir"), &m.imageDirInput, L("下次启动使用的镜像目录（留空恢复默认）"), "D:\\DockerImages").Width(360)
			})
			ui.Row(c).FillWidth().PadX(16).PadBottom(12).Gap(8).Children(func() {
				if ui.Button(c, L("选择目录")).Outline().Disabled(m.dialogs.pending).Clicked() {
					m.dialogs.chooseDirectory(c, app.OpenDirectoryOptions{Title: "选择镜像存储目录"}, &m.imageDirInput, &m.settingsStatus)
				}
				if ui.Button(c, L("恢复默认路径")).Outline().Clicked() {
					m.imageDirInput = ""
				}
				ui.Spacer(c)
				if ui.Button(c, L("保存目录设置")).Clicked() {
					p, err := validateImageDir(m.dataDir, m.imageDirInput)
					if err == nil {
						err = m.store.SetSetting("image_dir", p)
					}
					if err != nil {
						m.settingsStatus = err.Error()
					} else {
						m.settingsStatus = "保存成功，下次启动生效；不会迁移或删除原有镜像"
					}
				}
			})
			settingsNotice(c, "如需迁移，请退出程序后自行复制完整 images 目录。")
			settingsNotice(c, m.settingsStatus)
		})
		m.resourceView(c)
		if m.appLog != nil || m.tasks.HistoryError() != nil {
			settingsSection(c, "运行日志", func() {
				if err := m.tasks.HistoryError(); err != nil {
					settingsNotice(c, "任务历史写入异常，请检查磁盘及数据库。")
				}
				if m.appLog != nil {
					settingsRow(c, "日志文件", "", func() { settingsPath(c, m.appLog.Path) })
					ui.Divider(c)
					settingsRow(c, "当前启动日志（最后 16 KiB）", "", func() {
						if ui.Button(c, L("刷新日志")).Outline().Clicked() {
							data, err := m.appLog.Tail()
							if err != nil {
								m.logText = fmt.Sprint(err)
							} else {
								m.logText = data
							}
						}
					})
					ui.Column(c).FillWidth().PadX(16).PadBottom(14).Children(func() {
						ui.TextArea(c, &m.logText, L("当前启动日志（最后 16 KiB）"), L("点击刷新日志")).ReadOnly(true).Height(200)
					})
				}
			})
		}
	})
}
