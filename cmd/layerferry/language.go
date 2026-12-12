package main

import (
	"errors"
	"regexp"
	"sort"
	"strings"

	"github.com/vivaui/viva/ui"
	"layerferry/internal/database"
)

type languageMode string

const (
	languageEnglish languageMode = "en"
	languageChinese languageMode = "zh-CN"
	languageKey                  = "appearance_language"
)

func (l languageMode) valid() bool { return l == languageEnglish || l == languageChinese }
func languageLabel(l languageMode) string {
	if l == languageChinese {
		return "简体中文"
	}
	return "English"
}
func loadLanguage(db *database.Store) (languageMode, error) {
	raw, err := db.Setting(languageKey)
	if err != nil {
		return languageEnglish, err
	}
	if raw == "" {
		return languageEnglish, nil
	}
	l := languageMode(raw)
	if !l.valid() {
		return languageEnglish, errors.New("invalid language setting")
	}
	return l, nil
}

// Rendering and native dialog scheduling take place on the UI thread.
// Background tasks retain source messages, so switching languages also
// relocalizes already completed operations and persisted task history.
var renderLanguage = languageChinese

func (m *model) setLanguage(l languageMode) error {
	if !l.valid() {
		return errors.New("invalid language")
	}
	if err := m.store.SetSetting(languageKey, string(l)); err != nil {
		return err
	}
	m.language = l
	if m.invalidator != nil {
		m.invalidator.Invalidate()
	}
	return nil
}
func (m *model) languageView(c ui.C) {
	ui.Column(c).FillWidth().Pad(12).Gap(8).Background(c.Theme().Card).Border(1, c.Theme().Border).Radius(8).Children(func() {
		ui.Row(c).Items(ui.Center).Gap(8).Children(func() {
			ui.Text(c, L("界面语言")).Bold().FontSize(16)
			ui.Spacer(c)
			mode := m.language
			if !mode.valid() {
				mode = languageChinese
			}
			ui.Select(c.Key("appearance-language"), &mode, []languageMode{languageEnglish, languageChinese}, languageLabel).Width(180)
			current := m.language
			if !current.valid() {
				current = languageChinese
			}
			if mode != current {
				if err := m.setLanguage(mode); err != nil {
					m.languageStatus = err.Error()
				} else {
					m.languageStatus = "已保存，立即生效"
				}
			}
		})
		if m.languageStatus != "" {
			ui.Text(c, L(m.languageStatus)).Muted()
		}
	})
}

type translationPattern struct {
	re            *regexp.Regexp
	out           []string
	types         []string
	weight        int
	localizeFirst bool
}
type translationPair struct{ from, to string }

var formatToken = regexp.MustCompile(`%[0-9.]*[dsfwqv]`)
var han = regexp.MustCompile(`[\p{Han}]`)
var translations = map[string]string{}
var translationPatterns []translationPattern
var prefixTranslations []translationPair
var suffixTranslations []translationPair

func init() {
	for _, line := range strings.Split(translationCatalog, "\n") {
		if line == "" {
			continue
		}
		a, b, ok := strings.Cut(line, "|")
		if !ok {
			panic("invalid translation row")
		}
		a = strings.ReplaceAll(a, `\n`, "\n")
		b = strings.ReplaceAll(b, `\n`, "\n")
		b = strings.ReplaceAll(b, `\x20`, " ")
		if _, exists := translations[a]; exists {
			panic("duplicate translation: " + a)
		}
		translations[a] = b
		tokens := formatToken.FindAllStringIndex(a, -1)
		if len(tokens) == 0 {
			if strings.HasSuffix(a, "：") || strings.HasSuffix(a, ": ") || strings.HasSuffix(a, " ") || strings.HasPrefix(a, "；") || strings.HasPrefix(a, " · ") {
				prefixTranslations = append(prefixTranslations, translationPair{a, b})
			}
			if strings.HasPrefix(a, "（") || strings.HasPrefix(a, " ") {
				suffixTranslations = append(suffixTranslations, translationPair{a, b})
			}
			continue
		}
		if len(formatToken.FindAllStringIndex(b, -1)) != len(tokens) {
			panic("translation argument mismatch: " + a)
		}
		var pattern strings.Builder
		pattern.WriteString("(?s)^")
		last, weight := 0, 0
		types := []string{}
		for _, idx := range tokens {
			literal := a[last:idx[0]]
			weight += len(literal)
			pattern.WriteString(regexp.QuoteMeta(literal))
			token := a[idx[0]:idx[1]]
			kind := token[len(token)-1:]
			types = append(types, kind)
			switch kind {
			case "d":
				pattern.WriteString("(-?[0-9]+)")
			case "f":
				pattern.WriteString("(-?[0-9]+(?:\\.[0-9]+)?)")
			default:
				pattern.WriteString("(.*?)")
			}
			last = idx[1]
		}
		pattern.WriteString(regexp.QuoteMeta(a[last:]))
		weight += len(a[last:])
		pattern.WriteString("$")
		translationPatterns = append(translationPatterns, translationPattern{regexp.MustCompile(pattern.String()), formatToken.Split(b, -1), types, weight, strings.HasPrefix(a, "%s%d个Blob") || strings.HasPrefix(a, "%s 必须为有效整数")})
	}
	sort.Slice(translationPatterns, func(i, j int) bool { return translationPatterns[i].weight > translationPatterns[j].weight })
	sort.Slice(prefixTranslations, func(i, j int) bool { return len(prefixTranslations[i].from) > len(prefixTranslations[j].from) })
	sort.Slice(suffixTranslations, func(i, j int) bool { return len(suffixTranslations[i].from) > len(suffixTranslations[j].from) })
}
func L(s string) string {
	if renderLanguage != languageEnglish {
		return s
	}
	return englishText(s, 0)
}
func englishText(s string, depth int) string {
	if depth > 8 {
		return s
	}
	if value, ok := translations[s]; ok {
		return value
	}
	if !han.MatchString(s) && !strings.ContainsAny(s, "（）") {
		return s
	}
	for _, p := range translationPatterns {
		match := p.re.FindStringSubmatch(s)
		if match == nil {
			continue
		}
		var out strings.Builder
		for i, v := range match[1:] {
			out.WriteString(p.out[i])
			if p.types[i] == "w" || (i == 0 && p.localizeFirst) {
				v = englishText(v, depth+1)
			}
			out.WriteString(v)
		}
		out.WriteString(p.out[len(p.out)-1])
		return out.String()
	}
	// Composite status messages append stable clauses. Translate the parts
	// independently; unknown external diagnostics remain verbatim.
	if i := strings.Index(s, "；"); i > 0 {
		a, b := englishText(s[:i], depth+1), englishText(s[i:], depth+1)
		if a != s[:i] || b != s[i:] {
			return a + b
		}
	}
	for _, p := range prefixTranslations {
		if strings.HasPrefix(s, p.from) {
			tail := strings.TrimPrefix(s, p.from)
			// Preserve user-entered names and paths rather than treating them as message keys.
			switch p.from {
			case "元数据目录：", "当前镜像目录：", "日志：", "已保存为新模板：", "已删除引用：", "已添加本地 Tag：", "命名空间 / 仓库：", "平台: ":
				return p.to + tail
			}
			return p.to + englishText(tail, depth+1)
		}
	}
	for _, p := range suffixTranslations {
		if strings.HasSuffix(s, p.from) {
			return englishText(strings.TrimSuffix(s, p.from), depth+1) + p.to
		}
	}
	// A wrapped external error may begin with an image path or operation name.
	if i := strings.Index(s, ": "); i >= 0 && i+2 < len(s) {
		rest := englishText(s[i+2:], depth+1)
		if rest != s[i+2:] {
			return s[:i+2] + rest
		}
	}
	return s
}
func localizedLabel[T any](f func(T) string) func(T) string {
	return func(v T) string { return L(f(v)) }
}
