package main

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const modalFieldHeight = 38
const modalLabelHeight = 20

var modalHelpIcon = lineIcon(
	gfx.MoveTo(12, 2.5), gfx.QuadTo(21.5, 2.5, 21.5, 12), gfx.QuadTo(21.5, 21.5, 12, 21.5),
	gfx.QuadTo(2.5, 21.5, 2.5, 12), gfx.QuadTo(2.5, 2.5, 12, 2.5),
	gfx.MoveTo(12, 7), gfx.LineTo(12, 12.5), gfx.MoveTo(12, 16.5), gfx.LineTo(12, 17),
)

func modalLabel(c ui.C, label, help string) {
	ui.Row(c).FillWidth().Height(modalLabelHeight).Items(ui.Center).Gap(6).Children(func() {
		ui.Label(c, L(label))
		if help != "" {
			helpIcon(c.Key("modal-help-"+label), help)
		}
	})
}

// helpIcon is shared by dialog and page labels.
func helpIcon(c ui.C, help string) {
	ui.ButtonBase(c, L(help)).Size(20, 20).Radius(5).Center().
		Hover(ui.Look{}.Background(c.Theme().Hover)).
		Tooltip(L(help)).TooltipOn(ui.TooltipRight).
		Children(func() { ui.Icon(c, modalHelpIcon).Size(16, 16).Color(c.Theme().MutedForeground) })
}

func modalInput(c ui.C, label string, value *string, placeholder string, disabled bool, help string) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		modalLabel(c, label, help)
		ui.TextField(c, value, L(label), L(placeholder)).FillWidth().Height(modalFieldHeight).ReadOnly(disabled)
	})
}
func modalSectionDivider(c ui.C) {
	ui.Column(c).FillWidth().PadTop(5).PadBottom(1).Children(func() { ui.Divider(c) })
}

// modalForm keeps the title and footer stationary while longer forms scroll.
func modalForm(c ui.C, body func()) {
	ui.Scroll(c).Fill().Gap(14).Children(func() {
		ui.Divider(c)
		body()
	})
}

// modalSection separates semantic groups without changing form field sizes.
func modalSection(c ui.C, title string) {
	modalSectionDivider(c)
	ui.Text(c, L(title)).Bold()
}

func modalStatus(c ui.C, status string) {
	if status != "" {
		ui.Paragraph(c, L(status), 5)
	}
}
