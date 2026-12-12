package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vivaui/viva/ui"
	"layerferry/internal/database"
	"layerferry/internal/syncer"
	"strings"
)

const temporarySyncKey = "sync_temporary_profile_v1"

type profileData struct {
	Config                           syncer.Config
	SourceAnonymous, TargetAnonymous bool
}
type prefixRow struct {
	ID             uint64
	Source, Target string
}

func (s *syncPage) addMapping(rule syncer.PrefixMapping) {
	s.nextMappingID++
	s.mappings = append(s.mappings, &prefixRow{ID: s.nextMappingID, Source: rule.Source, Target: rule.Target})
}
func (s *syncPage) mappingView(c ui.C, busy bool) {
	ui.Row(c).Items(ui.Center).Gap(8).Children(func() {
		ui.Text(c, "前缀映射").Bold()
		ui.Spacer(c)
		if ui.Button(c.Key("prefix-add"), "添加").Icon(plusIcon).Outline().Disabled(busy || len(s.mappings) >= syncer.MaxPrefixMappings).Clicked() {
			s.addMapping(syncer.PrefixMapping{})
		}
	})
	ui.Row(c).Gap(8).Children(func() {
		ui.Text(c, "移除源前缀（可选）").Grow(1).Muted()
		ui.Text(c, "添加目标前缀（可选）").Grow(1).Muted()
		ui.Column(c).Width(36)
	})
	remove := -1
	for i, row := range s.mappings {
		key := fmt.Sprintf("prefix-%d", row.ID)
		ui.Row(c.Key(key)).Items(ui.Center).Gap(8).Children(func() {
			ui.TextField(c.Key(key+"-source"), &row.Source, "移除源前缀", "library").Grow(1).ReadOnly(busy)
			ui.TextField(c.Key(key+"-target"), &row.Target, "添加目标前缀", "mirror").Grow(1).ReadOnly(busy)
			if ui.Button(c.Key(key+"-delete"), "删除前缀映射").Icon(trashIcon).IconOnly().Ghost().Color(c.Theme().Danger).Tooltip("删除本行前缀映射").Disabled(busy).Clicked() {
				remove = i
			}
		})
	}
	if remove >= 0 {
		s.mappings = append(s.mappings[:remove], s.mappings[remove+1:]...)
	}
	if len(s.mappings) == 0 {
		ui.Text(c, "未配置前缀映射，保留原镜像名称。").Muted().FontSize(12)
	}
	ui.Text(c, "最长源前缀优先，仅使用同一行目标前缀；源留空为兜底，目标留空仅移除。").Muted().FontSize(12)
}
func (s *syncPage) reloadProfiles(m *model) error {
	profiles, err := m.store.SyncProfiles()
	if err != nil {
		return err
	}
	s.profiles = profiles
	return nil
}
func (s *syncPage) initializeProfiles(m *model) {
	s.profilesLoaded = true
	if err := s.reloadProfiles(m); err != nil {
		s.status = err.Error()
		return
	}
	s.selectProfile(m, "")
}
func (s *syncPage) clearPlan() {
	s.plan = nil
	s.results = nil
	s.retrying = false
	s.previewOpen = false
	s.resultOpen = false
}
func (s *syncPage) applyProfile(m *model, data profileData) {
	var src, dst database.Registry
	for _, r := range m.registries {
		if r.Address == data.Config.SourceAddress {
			src = r
		}
		if r.Address == data.Config.TargetAddress {
			dst = r
		}
	}
	s.source, s.target = src, dst
	s.selection = data.Config.Selection
	rules, legacy := data.Config.EditableMappings()
	s.mappings = nil
	for _, r := range rules {
		s.addMapping(r)
	}
	s.mode, s.policy = data.Config.Mode, data.Config.Policy
	if s.mode == "" {
		s.mode = syncer.Direct
	}
	if s.policy == "" {
		s.policy = syncer.Report
	}
	s.sourceSaved, s.targetSaved = !data.SourceAnonymous, !data.TargetAnonymous
	s.authInitialized = true
	s.clearPlan()
	s.status = "已加载模板，请重新预览"
	if legacy {
		s.status += "；旧版多前缀已按顺序配对，原多目标展开规则不再使用，请检查每行映射"
	}
	if data.Config.SourceAddress != "" && src.ID == 0 || data.Config.TargetAddress != "" && dst.ID == 0 {
		s.status += "；模板中的仓库已移除，请重新选择"
	}
}
func (s *syncPage) selectProfile(m *model, name string) {
	var raw string
	var err error
	if name == "" {
		raw, err = m.store.Setting(temporarySyncKey)
	} else {
		found := false
		for _, p := range s.profiles {
			if p.Name == name {
				raw = p.Config
				found = true
				break
			}
		}
		if !found {
			err = errors.New("模板不存在")
		}
	}
	if err != nil {
		s.status = err.Error()
		s.profileChoice = s.profileName
		return
	}
	data := profileData{}
	if raw != "" {
		if err = json.Unmarshal([]byte(raw), &data); err != nil {
			s.status = err.Error()
			s.profileChoice = s.profileName
			return
		}
	}
	s.applyProfile(m, data)
	s.profileName, s.profileChoice = name, name
	if raw == "" {
		s.status = ""
	}
}
func (s *syncPage) profileJSON() (string, error) {
	b, err := json.Marshal(profileData{s.config(), !s.sourceSaved, !s.targetSaved})
	if len(b) > 1<<20 {
		return "", errors.New("模板内容过大")
	}
	return string(b), err
}
func (s *syncPage) saveCurrent(m *model) {
	raw, err := s.profileJSON()
	if err == nil {
		if s.profileName == "" {
			err = m.store.SetSetting(temporarySyncKey, raw)
		} else {
			err = m.store.SaveSyncProfile(s.profileName, raw)
		}
	}
	if err != nil {
		s.status = err.Error()
		return
	}
	if err = s.reloadProfiles(m); err != nil {
		s.status = "模板已保存；列表刷新失败：" + err.Error()
		return
	}
	s.status = "模板已保存"
}
func (s *syncPage) saveAs(m *model) {
	name := strings.TrimSpace(s.saveAsName)
	if name == "" || name == "临时模板" {
		s.saveAsStatus = "请输入其他有效模板名称"
		return
	}
	raw, err := s.profileJSON()
	if err == nil {
		err = m.store.CreateSyncProfile(name, raw)
	}
	if err != nil {
		s.saveAsStatus = err.Error()
		return
	}
	s.profileName, s.profileChoice = name, name
	s.saveAsOpen = false
	s.saveAsStatus = ""
	if err = s.reloadProfiles(m); err != nil {
		s.status = "新模板已保存；列表刷新失败：" + err.Error()
		return
	}
	s.status = "已保存为新模板：" + name
}
func (s *syncPage) templateBar(c ui.C, m *model, busy bool) {
	names := []string{""}
	for _, p := range s.profiles {
		names = append(names, p.Name)
	}
	ui.Row(c).Items(ui.Center).Gap(8).Children(func() {
		ui.Label(c, "模板")
		ui.Select(c.Key("sync-profile"), &s.profileChoice, names, func(name string) string {
			if name == "" {
				return "临时模板"
			}
			if name == "临时模板" {
				return name + "（已保存）"
			}
			return name
		}).Grow(1).Disabled(busy)
		if ui.Button(c.Key("sync-save"), "保存").Disabled(busy).Clicked() {
			if s.profileChoice != s.profileName {
				wanted := s.profileChoice
				s.selectProfile(m, wanted)
				if s.profileName != wanted {
					return
				}
			}
			s.saveCurrent(m)
		}
		if ui.Button(c.Key("sync-save-as"), "另存为").Outline().Disabled(busy).Clicked() {
			s.saveAsName = ""
			s.saveAsStatus = ""
			s.saveAsOpen = true
		}
	})
}
func (s *syncPage) modal(c ui.C, m *model) {
	if s.saveAsOpen {
		ui.Modal(c, &s.saveAsOpen, "另存为模板", ui.ModalSpec{Width: 480, Height: 220}, func() {
			field(c, "模板名称", &s.saveAsName, "请输入新模板名称", false)
			if s.saveAsStatus != "" {
				ui.Paragraph(c, s.saveAsStatus, 3)
			}
		}, func() {
			if ui.Button(c.Key("sync-save-as-cancel"), "取消").Outline().Clicked() {
				s.saveAsOpen = false
			}
			if ui.Button(c.Key("sync-save-as-confirm"), "确认").Disabled(strings.TrimSpace(s.saveAsName) == "").Clicked() {
				s.saveAs(m)
			}
		})
	}
	if s.previewOpen {
		busy := s.taskID != 0
		ui.Modal(c, &s.previewOpen, "同步计划", ui.ModalSpec{Width: 860, Height: 570, NoClose: busy}, func() {
			ui.Paragraph(c, s.status, 3)
			if busy {
				ui.Text(c, "正在生成计划，请稍候...").Muted()
			}
			if s.plan != nil && !busy {
				ui.Text(c, fmt.Sprintf("共 %d 项 · %s → %s", len(s.plan.Entries), s.planSource.Name, s.planTarget.Name)).Bold()
				if !s.validPlan(m) {
					ui.Text(c, "配置已变化，请重新预览。").Color(c.Theme().Danger)
				}
				if s.plan.Config.Policy == syncer.Overwrite {
					ui.Paragraph(c, "允许覆盖：确认执行后可能覆盖预览中列出的目标 Tag。", 2)
				}
				ui.Scroll(c.Key("sync-plan-scroll")).Grow(1).Gap(7).Children(func() {
					for i, e := range s.plan.Entries {
						ui.Column(c.Key(fmt.Sprintf("plan-%d", i))).FillWidth().Gap(3).Children(func() {
							ui.Text(c, fmt.Sprintf("%s · %s:%s → %s:%s", actionLabel(e.Action), e.SourceRepo, e.SourceTag, e.TargetRepo, e.TargetTag)).Bold()
							ui.Paragraph(c, "源 "+e.Digest+"\n目标 "+e.TargetDigest, 3)
							ui.Divider(c)
						})
					}
				})
			}
		}, func() {
			if busy {
				if ui.Button(c.Key("sync-preview-cancel"), "取消预览").Outline().Clicked() {
					m.tasks.Cancel(s.taskID)
				}
			} else {
				if ui.Button(c.Key("sync-preview-close"), "关闭").Outline().Clicked() {
					s.previewOpen = false
				}
				label := "确认执行"
				if s.retrying {
					label = "确认重试"
				}
				if s.plan != nil && s.plan.Config.Policy == syncer.Overwrite {
					label += "（允许覆盖）"
				}
				if ui.Button(c.Key("sync-preview-execute"), label).Disabled(!s.validPlan(m) || m.localBusy || m.browser.busy).Clicked() {
					s.run(m, true)
				}
			}
		})
	}
	if s.resultOpen {
		ui.Modal(c, &s.resultOpen, "同步结果", ui.ModalSpec{Width: 860, Height: 570}, func() {
			ui.Paragraph(c, s.status, 3)
			ui.Scroll(c).Grow(1).Gap(7).Children(func() {
				for _, r := range s.results {
					ui.Paragraph(c, fmt.Sprintf("%s · %s:%s %s", r.Status, r.Entry.TargetRepo, r.Entry.TargetTag, r.Message), 4)
				}
			})
		}, func() {
			if ui.Button(c.Key("sync-results-close"), "关闭").Clicked() {
				s.resultOpen = false
			}
		})
	}
}
func actionLabel(action string) string {
	switch action {
	case "copy":
		return "新增"
	case "same":
		return "相同"
	case "overwrite":
		return "覆盖"
	case "skip":
		return "跳过"
	case "conflict":
		return "冲突"
	}
	return action
}
