package main

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	syncSelectionDefaultHeight float32 = 92
	syncSelectionMinHeight     float32 = 72
	syncSelectionMaxHeight     float32 = 480
)

// This state is presentation-only: it never enters a synchronization plan or template.
type syncSelectionResize struct {
	size, startSize, startY float32
	dragging                bool
	handlers                ui.Handlers
}

func (r *syncSelectionResize) height() float32 {
	if r.size == 0 {
		return syncSelectionDefaultHeight
	}
	return r.size
}
func (r *syncSelectionResize) setHeight(size float32) {
	r.size = max(syncSelectionMinHeight, min(syncSelectionMaxHeight, size))
}
func (r *syncSelectionResize) pointer(event gfx.PointerEvent) gfx.EventResult {
	switch event.Kind {
	case gfx.PointerDown:
		if event.Button != gfx.PointerButtonPrimary {
			return gfx.EventResult{}
		}
		r.dragging = true
		r.startY, r.startSize = event.Y, r.height()
	case gfx.PointerMove:
		if !r.dragging {
			return gfx.EventResult{}
		}
		if !event.Captured {
			r.dragging = false
			return gfx.EventResult{Repaint: true}
		}
		r.setHeight(r.startSize + event.Y - r.startY)
	case gfx.PointerUp:
		if !r.dragging {
			return gfx.EventResult{}
		}
		r.setHeight(r.startSize + event.Y - r.startY)
		r.dragging = false
	case gfx.PointerExit:
		if event.Captured {
			return gfx.EventResult{}
		}
		r.dragging = false
	default:
		return gfx.EventResult{}
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}
func (r *syncSelectionResize) key(event gfx.KeyEvent) gfx.EventResult {
	if event.Release {
		return gfx.EventResult{}
	}
	switch event.Key {
	case gfx.KeyUp:
		r.setHeight(r.height() - 16)
	case gfx.KeyDown:
		r.setHeight(r.height() + 16)
	case gfx.KeyHome:
		r.setHeight(syncSelectionMinHeight)
	case gfx.KeyEnd:
		r.setHeight(syncSelectionMaxHeight)
	default:
		return gfx.EventResult{}
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}
func (r *syncSelectionResize) draw(d *ui.DrawContext) {
	color := d.Theme.MutedForeground
	if r.dragging || d.State.Hovered || d.State.FocusVisible {
		color = d.Theme.Ring
	}
	// A small centered grab bar, with a wider hit target for easy dragging.
	b := d.Rect
	d.Canvas.Rounded(gfx.Rect{X: b.X + (b.Width-36)/2, Y: b.Y + (b.Height-3)/2, Width: 36, Height: 3}, 1.5, color)
}
func (r *syncSelectionResize) view(c ui.C) {
	if r.handlers.Pointer == nil {
		r.handlers = ui.Handlers{Cursor: gfx.PointerCursorResizeVertical, Pointer: r.pointer, Key: r.key}
	}
	ui.Control(c.Key("sync-selection-resize"), L("拖动调整镜像列表高度"), &r.handlers).FillWidth().Height(12).
		Draw(r.draw).Tooltip(L("拖动调整镜像列表高度"))
}
