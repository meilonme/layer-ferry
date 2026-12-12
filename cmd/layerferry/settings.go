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

var version = "0.9.0-dev"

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

func (m *model) settingsView(c ui.C) {
	ui.Scroll(c).Grow(1).Gap(10).Children(func() {
		ui.Text(c, L(brand.Name+" "+version)).Bold()
		m.languageView(c)
		m.appearanceView(c)
		ui.Text(c, L("元数据目录："+m.dataDir))
		ui.Text(c, L("当前镜像目录："+m.imageDir))
		field(c, "下次启动使用的镜像目录（留空恢复默认）", &m.imageDirInput, "D:\\DockerImages", false)
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, L("选择目录")).Disabled(m.dialogs.pending).Clicked() {
				m.dialogs.chooseDirectory(c, app.OpenDirectoryOptions{Title: "选择镜像存储目录"}, &m.imageDirInput, &m.settingsStatus)
			}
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
			if ui.Button(c, L("恢复默认路径")).Outline().Clicked() {
				m.imageDirInput = ""
			}
		})
		ui.Paragraph(c, L("切换目录不会搬迁原有数据。请选择空目录或已有 OCI Layout；如需迁移，请退出程序后自行复制完整 images 目录。"), 3)
		ui.Paragraph(c, L(m.settingsStatus), 3)
		m.resourceView(c)
		if err := m.tasks.HistoryError(); err != nil {
			ui.Text(c, L("任务历史写入异常，请检查磁盘及数据库。"))
		}
		if m.appLog != nil {
			ui.Text(c, L("日志："+m.appLog.Path))
			if ui.Button(c, L("刷新日志")).Clicked() {
				data, err := m.appLog.Tail()
				if err != nil {
					m.logText = fmt.Sprint(err)
				} else {
					m.logText = data
				}
			}
			ui.TextArea(c, &m.logText, L("当前启动日志（最后 16 KiB）"), L("点击刷新日志")).ReadOnly(true).Height(200)
		}
	})
}
