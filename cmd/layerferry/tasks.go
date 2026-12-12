package main

import (
	"fmt"
	"github.com/vivaui/viva/ui"
	"layerferry/internal/task"
)

func taskStateLabel(s task.State) string {
	switch s {
	case task.Queued:
		return "排队中"
	case task.Running:
		return "执行中"
	case task.Cancelling:
		return "取消中"
	case task.Completed:
		return "已完成"
	case task.Failed:
		return "失败"
	case task.Cancelled:
		return "已取消"
	case task.Interrupted:
		return "已中断"
	default:
		return string(s)
	}
}
func (m *model) taskView(c ui.C) {
	records := m.tasks.Snapshot()
	valid := map[uint64]bool{}
	for _, r := range records {
		valid[r.ID] = true
	}
	for id := range m.pullRetries {
		if !valid[id] {
			delete(m.pullRetries, id)
		}
	}
	ui.Text(c, L(fmt.Sprintf("任务历史：%d", len(records)))).Bold()
	ui.Scroll(c).Grow(1).Gap(8).Children(func() {
		for i := len(records) - 1; i >= 0; i-- {
			r := records[i]
			ui.Column(c).FillWidth().Pad(12).Gap(6).Background(c.Theme().Card).Border(1, c.Theme().Border).Radius(8).Children(func() {
				ui.Row(c).Gap(8).Items(ui.Center).Children(func() {
					ui.Text(c, L(fmt.Sprintf("#%d %s · %s", r.ID, r.Kind, r.Label))).Bold().Grow(1).Ellipsis().EllipsisTooltip(true)
					color := c.Theme().MutedForeground
					switch r.State {
					case task.Completed:
						color = c.Theme().Success
					case task.Failed:
						color = c.Theme().Danger
					case task.Running, task.Cancelling:
						color = c.Theme().Primary
					}
					ui.Text(c, L(taskStateLabel(r.State))).Color(color)
					if r.Cancellable && (r.State == task.Running || r.State == task.Queued) {
						if ui.Button(c, L(fmt.Sprintf("取消 #%d", r.ID))).Outline().Clicked() {
							m.tasks.Cancel(r.ID)
						}
					}
					if _, ok := m.pullRetries[r.ID]; ok && (r.State == task.Failed || r.State == task.Cancelled) {
						if ui.Button(c, L(fmt.Sprintf("重试 #%d", r.ID))).Outline().Clicked() {
							m.retryPull(r.ID)
						}
					}
				})
				stamp := L("等待调度")
				if !r.Started.IsZero() {
					stamp = L("开始：") + r.Started.Local().Format("2006-01-02 15:04:05")
				}
				if !r.Ended.IsZero() {
					stamp += L(" · 结束：") + r.Ended.Local().Format("2006-01-02 15:04:05")
				}
				ui.Text(c, stamp).Muted()
				if r.Kind == "pull" {
					ui.Text(c, L(fmt.Sprintf("下载 %.2f MiB · 复用 %.2f MiB · %.2f MiB/s", float64(r.Downloaded)/(1<<20), float64(r.Reused)/(1<<20), r.Speed)))
				}
				if r.Kind == "import" || r.Kind == "export" || r.Kind == "push" || r.Kind == "sync" {
					status := fmt.Sprintf("已处理 %.2f MiB · %.2f MiB/s", float64(r.Processed)/(1<<20), r.Speed)
					if r.Total > 0 {
						status += fmt.Sprintf(" / %.2f MiB", float64(r.Total)/(1<<20))
					}
					ui.Text(c, L(status))
					if r.Total > 0 {
						ui.Progress(c, float32(min(1, max(0, float64(r.Processed)/float64(r.Total))))).FillWidth()
					}
				}
				if r.Message != "" {
					ui.Paragraph(c, L(r.Message), 3)
				}
			})
		}
	})
	if m.tasks.HistoryError() != nil {
		ui.Text(c, L("任务历史写入失败；本次任务记录可能未保存。"))
	}
	ui.Text(c, L("保留最近 100 条任务；队列最多 32 个等待项。拉取失败可在本次会话按固定 Digest 重试，重启不自动重放。")).Muted()
	ui.Text(c, L(m.status)).Muted()
}
