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
	t.Background = gfx.RGB(246, 247, 249)
	t.Foreground = gfx.RGB(35, 40, 49)
	t.Card = gfx.RGB(255, 255, 255)
	t.CardForeground = t.Foreground
	t.CardElevated = t.Card
	t.Popover = t.Card
	t.PopoverForeground = t.Foreground
	t.Muted = gfx.RGB(235, 238, 242)
	t.MutedForeground = gfx.RGB(91, 100, 114)
	t.Border = gfx.RGB(219, 223, 229)
	t.Input = gfx.RGB(202, 208, 217)
	t.Hover = gfx.RGB(232, 236, 242)
	t.Primary = gfx.RGB(45, 58, 75)
	t.PrimaryForeground = gfx.RGB(255, 255, 255)
	t.Selection = gfx.RGB(200, 219, 247)
	t.SelectionForeground = gfx.RGB(22, 43, 74)
	t.Secondary = gfx.RGB(232, 235, 240)
	t.SecondaryForeground = t.Foreground
	t.Accent = gfx.RGB(221, 231, 243)
	t.AccentForeground = gfx.RGB(34, 68, 110)
	t.Ring = gfx.RGB(65, 114, 175)
	t.Success = gfx.RGB(24, 119, 71)
	t.Warning = gfx.RGB(145, 86, 10)
	t.Danger = gfx.RGB(187, 43, 58)
	t.DangerForeground = gfx.RGB(255, 255, 255)
	t.Metrics.RadiusSurface = 10
	return t.WithControlHeight(36).WithRadius(8).WithFontSize(14)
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
	settingsRow(c, "应用主题", "跟随系统使用 Windows 的默认应用模式；未知系统偏好时使用深色。", func() {
		mode := m.themeMode
		if !mode.valid() {
			mode = themeDark
		}
		ui.Select(c.Key("appearance-theme"), &mode, []themeMode{themeDark, themeLight, themeSystem}, localizedLabel(themeLabel)).Width(220)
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
	})
	settingsNotice(c, m.themeStatus)
}
