package main

import (
	"errors"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"layerferry/internal/database"
)

const themeKey = "appearance_theme"

type themeMode string

const (
	themeDark   themeMode = "dark"
	themeLight  themeMode = "light"
	themeSystem themeMode = "system"
)

func (m themeMode) valid() bool { return m == themeDark || m == themeLight || m == themeSystem }
func themeLabel(m themeMode) string {
	switch m {
	case themeLight:
		return "浅色"
	case themeSystem:
		return "跟随系统"
	default:
		return "深色"
	}
}
func loadTheme(db *database.Store) (themeMode, error) {
	raw, err := db.Setting(themeKey)
	if err != nil {
		return themeDark, err
	}
	if raw == "" {
		return themeDark, nil
	}
	mode := themeMode(raw)
	if !mode.valid() {
		return themeDark, errors.New("未知的主题配置")
	}
	return mode, nil
}
func lightAppearance() ui.Theme {
	t := ui.LightTheme()
	t.Background = gfx.RGB(247, 249, 252)
	t.Foreground = gfx.RGB(30, 41, 57)
	t.Card = gfx.RGB(255, 255, 255)
	t.CardForeground = t.Foreground
	t.CardElevated = t.Card
	t.Popover = t.Card
	t.PopoverForeground = t.Foreground
	t.Muted = gfx.RGB(235, 240, 246)
	t.MutedForeground = gfx.RGB(82, 96, 116)
	t.Border = gfx.RGB(206, 215, 227)
	t.Input = gfx.RGB(206, 215, 227)
	t.Hover = gfx.RGB(229, 236, 245)
	t.Primary = gfx.RGB(35, 95, 180)
	t.PrimaryForeground = gfx.RGB(255, 255, 255)
	t.Secondary = gfx.RGB(233, 239, 247)
	t.SecondaryForeground = t.Foreground
	t.Accent = gfx.RGB(214, 229, 249)
	t.AccentForeground = t.Foreground
	t.Ring = gfx.RGB(35, 95, 180)
	t.Success = gfx.RGB(19, 116, 76)
	return t.WithControlHeight(36).WithRadius(7).WithFontSize(14)
}
func resolveTheme(mode themeMode, system app.Appearance) ui.Theme {
	if mode == themeLight || (mode == themeSystem && system == app.AppearanceLight) {
		return lightAppearance()
	}
	return darkAppearance()
}

// The page holds a pointer to this palette. Change it only on the window thread.
func (m *model) applyAppearance() {
	if m.themePalette == nil {
		return
	}
	*m.themePalette = resolveTheme(m.themeMode, app.SystemAppearance())
	if m.invalidator != nil {
		m.invalidator.Invalidate()
	}
}
func (m *model) setAppearance(mode themeMode) error {
	if !mode.valid() {
		return errors.New("无效的主题")
	}
	if err := m.store.SetSetting(themeKey, string(mode)); err != nil {
		return err
	}
	m.themeMode = mode
	m.applyAppearance()
	return nil
}
func (m *model) appearanceView(c ui.C) {
	ui.Column(c).FillWidth().Pad(12).Gap(8).Background(c.Theme().Card).Border(1, c.Theme().Border).Radius(8).Children(func() {
		ui.Text(c, L("外观")).Bold().FontSize(16)
		mode := m.themeMode
		if !mode.valid() {
			mode = themeDark
		}
		ui.Row(c).Items(ui.Center).Gap(8).Children(func() {
			ui.Text(c, L("应用主题"))
			ui.Spacer(c)
			ui.Select(c, &mode, []themeMode{themeDark, themeLight, themeSystem}, localizedLabel(themeLabel)).Width(180)
		})
		current := m.themeMode
		if !current.valid() {
			current = themeDark
		}
		if mode != current {
			if err := m.setAppearance(mode); err != nil {
				m.themeStatus = err.Error()
			} else {
				m.themeStatus = "已保存，立即生效"
			}
		}
		ui.Text(c, L("跟随系统使用 Windows 的默认应用模式；未知系统偏好时使用深色。")).Muted().FontSize(12)
		if m.themeStatus != "" {
			ui.Text(c, L(m.themeStatus)).Muted()
		}
	})
}
