package main

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"layerferry/internal/brand"
)

// The desktop palette takes inspiration from Motty's restrained neutral
// surfaces, while retaining LayerFerry's own blue focus and brand colors.
// Control heights, font metrics and page geometry remain unchanged.
func darkAppearance() ui.Theme {
	t := ui.DarkTheme()
	t.Background = gfx.RGB(22, 25, 30)
	t.Foreground = gfx.RGB(232, 235, 240)
	t.Card = gfx.RGB(30, 34, 40)
	t.CardForeground = t.Foreground
	t.CardElevated = gfx.RGB(36, 40, 47)
	t.Popover = t.CardElevated
	t.PopoverForeground = t.Foreground
	t.Muted = gfx.RGB(39, 44, 51)
	t.MutedForeground = gfx.RGB(165, 174, 186)
	t.Border = gfx.RGB(49, 55, 64)
	t.Input = gfx.RGB(56, 63, 73)
	t.Hover = gfx.RGB(43, 49, 58)
	t.Primary = gfx.RGB(219, 229, 242)
	t.PrimaryForeground = gfx.RGB(23, 32, 44)
	t.Selection = gfx.RGB(51, 82, 124)
	t.SelectionForeground = gfx.RGB(255, 255, 255)
	t.Secondary = gfx.RGB(43, 49, 57)
	t.SecondaryForeground = t.Foreground
	t.Accent = gfx.RGB(43, 55, 71)
	t.AccentForeground = gfx.RGB(221, 234, 250)
	t.Ring = gfx.RGB(115, 164, 221)
	t.Success = gfx.RGB(112, 208, 152)
	t.Warning = gfx.RGB(232, 193, 105)
	t.Danger = gfx.RGB(240, 124, 130)
	t.DangerForeground = gfx.RGB(40, 17, 21)
	t.Metrics.RadiusSurface = 10
	return t.WithControlHeight(36).WithRadius(8).WithFontSize(14)
}

// Workbench chrome is deliberately distinct from the content cards.
func chromeColor(t *ui.Theme) gfx.Color {
	if t.Background == lightAppearance().Background {
		return gfx.RGB(239, 241, 244)
	}
	return gfx.RGB(27, 30, 36)
}

func brandColors(t *ui.Theme) (gfx.Color, gfx.Color) {
	if t.Background == lightAppearance().Background {
		return gfx.RGB(220, 235, 245), gfx.RGB(30, 93, 128)
	}
	return gfx.RGB(38, 62, 78), gfx.RGB(133, 207, 232)
}

func lineIcon(paths ...gfx.PathCommand) gfx.Icon {
	return gfx.Icon{ViewBox: 24, Stroke: 1.65, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: paths}
}

var navIcons = map[string]gfx.Icon{
	"远程仓库": lineIcon(gfx.MoveTo(4, 4), gfx.LineTo(20, 4), gfx.LineTo(20, 10), gfx.LineTo(4, 10), gfx.LineTo(4, 4), gfx.MoveTo(4, 14), gfx.LineTo(20, 14), gfx.LineTo(20, 20), gfx.LineTo(4, 20), gfx.LineTo(4, 14), gfx.MoveTo(7, 7), gfx.LineTo(9, 7), gfx.MoveTo(7, 17), gfx.LineTo(9, 17)),
	"远程镜像": lineIcon(gfx.MoveTo(4, 11), gfx.LineTo(12, 6), gfx.LineTo(20, 11), gfx.LineTo(12, 16), gfx.LineTo(4, 11), gfx.MoveTo(4, 15), gfx.LineTo(12, 20), gfx.LineTo(20, 15), gfx.MoveTo(12, 2), gfx.LineTo(12, 9), gfx.MoveTo(9, 6), gfx.LineTo(12, 9), gfx.LineTo(15, 6)),
	"本地镜像": lineIcon(gfx.MoveTo(3, 5), gfx.LineTo(21, 5), gfx.LineTo(21, 19), gfx.LineTo(3, 19), gfx.LineTo(3, 5), gfx.MoveTo(3, 12), gfx.LineTo(21, 12), gfx.MoveTo(7, 8.5), gfx.LineTo(10, 8.5), gfx.MoveTo(7, 15.5), gfx.LineTo(10, 15.5)),
	"镜像传输": lineIcon(gfx.MoveTo(3, 7), gfx.LineTo(20, 7), gfx.MoveTo(16, 3), gfx.LineTo(20, 7), gfx.LineTo(16, 11), gfx.MoveTo(21, 17), gfx.LineTo(4, 17), gfx.MoveTo(8, 13), gfx.LineTo(4, 17), gfx.LineTo(8, 21)),
	"镜像同步": lineIcon(gfx.MoveTo(20, 9), gfx.QuadTo(18, 3, 12, 3), gfx.QuadTo(5, 3, 4, 10), gfx.MoveTo(16, 9), gfx.LineTo(20, 9), gfx.LineTo(20, 5), gfx.MoveTo(4, 15), gfx.QuadTo(6, 21, 12, 21), gfx.QuadTo(19, 21, 20, 14), gfx.MoveTo(8, 15), gfx.LineTo(4, 15), gfx.LineTo(4, 19)),
	"任务中心": lineIcon(gfx.MoveTo(9, 6), gfx.LineTo(21, 6), gfx.MoveTo(9, 12), gfx.LineTo(21, 12), gfx.MoveTo(9, 18), gfx.LineTo(21, 18), gfx.MoveTo(3, 5), gfx.LineTo(4.5, 6.5), gfx.LineTo(7, 4), gfx.MoveTo(3, 11), gfx.LineTo(4.5, 12.5), gfx.LineTo(7, 10), gfx.MoveTo(3, 17), gfx.LineTo(4.5, 18.5), gfx.LineTo(7, 16)),
	"设置":   lineIcon(gfx.MoveTo(4, 6), gfx.LineTo(20, 6), gfx.MoveTo(4, 12), gfx.LineTo(20, 12), gfx.MoveTo(4, 18), gfx.LineTo(20, 18), gfx.MoveTo(8, 3), gfx.LineTo(8, 9), gfx.MoveTo(16, 9), gfx.LineTo(16, 15), gfx.MoveTo(10, 15), gfx.LineTo(10, 21)),
}
var brandIcon = func() gfx.Icon {
	var paths []gfx.PathCommand
	for _, s := range brand.Segments() {
		paths = append(paths, gfx.MoveTo(float32(s[0]), float32(s[1])), gfx.LineTo(float32(s[2]), float32(s[3])))
	}
	return lineIcon(paths...)
}()
var searchIcon = lineIcon(gfx.MoveTo(16, 10), gfx.QuadTo(16, 4, 10, 4), gfx.QuadTo(4, 4, 4, 10), gfx.QuadTo(4, 16, 10, 16), gfx.QuadTo(16, 16, 16, 10), gfx.MoveTo(15, 15), gfx.LineTo(21, 21))
var plusIcon = lineIcon(gfx.MoveTo(12, 5), gfx.LineTo(12, 19), gfx.MoveTo(5, 12), gfx.LineTo(19, 12))

func pageDescription(page string) string {
	switch page {
	case "远程仓库":
		return "管理镜像仓库连接、访问凭据与证书"
	case "远程镜像":
		return "搜索镜像与标签，查看详情并拉取完整镜像到本地"
	case "本地镜像":
		return "查看、标记与管理本地 OCI 镜像"
	case "镜像传输":
		return "导入、导出镜像归档，或上传至远程仓库"
	case "镜像同步":
		return "在仓库之间预览并执行镜像同步"
	case "任务中心":
		return "查看传输进度、历史任务与执行结果"
	case "设置":
		return "管理存储目录与运行日志"
	}
	return ""
}

func (m *model) sidebar(c ui.C) {
	theme := c.Theme()
	brandBG, brandFG := brandColors(theme)
	ui.Column(c).Width(210).MinWidth(210).MaxWidth(210).FillHeight().Background(chromeColor(theme)).Pad(12).Gap(4).Children(func() {
		ui.Row(c).Height(66).PadX(8).Gap(10).Items(ui.Center).Children(func() {
			ui.Column(c).Size(38, 38).Radius(10).Background(brandBG).Center().Children(func() { ui.Icon(c, brandIcon).Size(25, 25).Color(brandFG) })
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, brand.Name).FontSize(20).Bold()
				ui.Text(c, L("镜像管理工具")).FontSize(11).Muted()
			})
		})
		ui.Text(c, L("镜像管理")).FontSize(11).Muted().PadX(10).PadTop(12).PadBottom(4)
		for i, name := range []string{"远程仓库", "远程镜像", "本地镜像", "镜像传输", "镜像同步", "任务中心", "设置"} {
			if i == 5 {
				ui.Spacer(c)
				ui.Divider(c)
				ui.Text(c, L("系统管理")).FontSize(11).Muted().PadX(10).PadTop(8).PadBottom(4)
			}
			active := m.page == name
			b := ui.ButtonBase(c.Key(name), L(name)).FillWidth().Height(42).Radius(7).PadX(12).
				Hover(ui.Look{}.Background(theme.Hover)).Pressed(ui.Look{}.Background(theme.Accent)).Focus(ui.Look{}.Ring(1, theme.Ring))
			if active {
				b.Background(theme.Accent)
			}
			b.Children(func() {
				ui.Row(c).Fill().Items(ui.Center).Gap(12).Children(func() {
					fg := theme.MutedForeground
					if active {
						fg = theme.AccentForeground
					}
					ui.Icon(c, navIcons[name]).Size(20, 20).Color(fg)
					ui.Text(c, L(name)).FontSize(15).Color(fg)
				})
			})
			if b.Clicked() {
				m.page = name
			}
		}
		ui.Text(c, L("v"+version)).FontSize(11).Muted().PadX(10).PadTop(8)
	})
}
