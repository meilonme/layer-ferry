package main

import (
	"github.com/vivaui/viva/app"
	"layerferry/internal/brand"
)

func windowBrandIcon() app.WindowIcon {
	im := brand.Image(512)
	return app.WindowIcon{Size: 512, RGBA: im.Pix}
}
