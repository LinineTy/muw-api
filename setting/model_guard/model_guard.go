// @muw-owned
// 模型自动禁用规则：按「时段」或「编码套餐余量」自动停掉指定模型，到点自动放回。
//
// 这一层只做「配置 + 纯计算」：规则怎么存、一条规则是否命中某个时刻，都在这
// 里；运行时状态（余量判定结果、账户到模型的映射）在 service 包里。
// 配置落在 options 的 model_guard.rules，是个 JSON 数组。
package model_guard

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/setting/config"
)

const (
	// TypeTime 时段规则：星期 + 起止时刻 + 时区。
	TypeTime = "time"
	// TypeQuota 余量规则：编码套餐已用百分比达到阈值即禁用，回落到释放值以下解除。
	TypeQuota = "quota"

	// ConfigName 注册名（options 里的键前缀）。
	ConfigName = "model_guard"
	// OptionKey 保存整份规则表的 options 键。
	OptionKey = "model_guard.rules"

	// DefaultTimezone 未填时区时使用的时区：站点观众与套餐窗口都在北京时间。
	DefaultTimezone = "Asia/Shanghai"

	// TargetModel 规则作用于模型：命中时在选路前拦掉该模型的请求（不动渠道状态）。
	TargetModel = "model"
	// TargetChannel 规则作用于渠道：命中时真的把渠道置为自动停用，退出窗口再恢复。
	TargetChannel = "channel"

	maxRules    = 64
	maxModels   = 64
	maxChannels = 64
	maxRuleNote = 200
)

// When 是规则的触发条件。Type 决定其余字段哪些有效。
type When struct {
	Type string `json:"type"`

	// 时段规则
	Days     []int  `json:"days,omitempty"`     // 0=周日 … 6=周六
	From     string `json:"from,omitempty"`     // "HH:MM"，含
	To       string `json:"to,omitempty"`       // "HH:MM"，不含；小于 From 表示跨零点
	Timezone string `json:"timezone,omitempty"` // IANA 名称，默认 Asia/Shanghai

	// 余量规则
	Accounts     []int   `json:"accounts,omitempty"`      // 空 = 自动取该模型在服务的账户
	UsedGte      float64 `json:"used_gte,omitempty"`      // 已用百分比 ≥ 该值即禁用
	ReleaseBelow float64 `json:"release_below,omitempty"` // 回落到该值以下才解除
}

// Rule 一条自动禁用规则。
//
// Target 决定规则作用在谁身上：模型（默认，请求时拦）或渠道（真停用）。
// 老数据没有 target 字段，一律按模型处理。
type Rule struct {
	Id       string   `json:"id"`
	Enabled  bool     `json:"enabled"`
	Target   string   `json:"target,omitempty"`
	Models   []string `json:"models,omitempty"`
	Channels []int    `json:"channels,omitempty"`
	Note     string   `json:"note,omitempty"`
	When     When     `json:"when"`
}

// IsChannelRule 报告这条规则作用在渠道上。
func (r Rule) IsChannelRule() bool {
	return strings.ToLower(strings.TrimSpace(r.Target)) == TargetChannel
}

// CoversChannel 渠道规则是否作用于该渠道。
func (r Rule) CoversChannel(channelId int) bool {
	for _, id := range r.Channels {
		if id == channelId {
			return true
		}
	}
	return false
}

// Setting 是整个配置模块（options.model_guard.rules 的 JSON 形态）。
type Setting struct {
	Rules []Rule `json:"rules"`
}

var setting = Setting{Rules: []Rule{}}

func init() {
	config.GlobalConfig.Register(ConfigName, &setting)
}

// Rules 返回当前规则表的副本。
func Rules() []Rule {
	out := make([]Rule, len(setting.Rules))
	copy(out, setting.Rules)
	return out
}

// RulesFor 返回覆盖该模型的启用中规则。
func RulesFor(model string) []Rule {
	model = strings.TrimSpace(model)
	if model == "" {
		return nil
	}
	out := make([]Rule, 0, 2)
	for _, rule := range setting.Rules {
		if !rule.Enabled || rule.IsChannelRule() || !rule.CoversModel(model) {
			continue
		}
		out = append(out, rule)
	}
	return out
}

// ChannelRules 返回启用中的渠道规则。
func ChannelRules() []Rule {
	out := make([]Rule, 0)
	for _, rule := range setting.Rules {
		if rule.Enabled && rule.IsChannelRule() {
			out = append(out, rule)
		}
	}
	return out
}

// HasChannelRules 是否存在启用中的渠道规则（决定要不要开渠道对账任务）。
func HasChannelRules() bool {
	return len(ChannelRules()) > 0
}

// HasQuotaRules 是否存在启用中的余量规则（决定要不要每轮算一次余量状态）。
func HasQuotaRules() bool {
	for _, rule := range setting.Rules {
		if rule.Enabled && rule.When.Type == TypeQuota {
			return true
		}
	}
	return false
}

// QuotaRules 返回启用中的余量规则。
func QuotaRules() []Rule {
	out := make([]Rule, 0)
	for _, rule := range setting.Rules {
		if rule.Enabled && rule.When.Type == TypeQuota {
			out = append(out, rule)
		}
	}
	return out
}

// CoversModel 规则是否作用于该模型（模型名区分大小写，前后空格容错）。
func (r Rule) CoversModel(model string) bool {
	model = strings.TrimSpace(model)
	for _, name := range r.Models {
		if strings.EqualFold(strings.TrimSpace(name), model) {
			return true
		}
	}
	return false
}

// CoversNow 时段规则此刻是否命中；命中时同时给出窗口结束时刻（用于 Retry-After
// 与「几点恢复」的提示）。余量规则返回 false——它由 service 层的状态决定。
func (r Rule) CoversNow(now time.Time) (bool, time.Time) {
	if r.When.Type != TypeTime {
		return false, time.Time{}
	}
	return r.When.matches(now)
}

func (w When) matches(now time.Time) (bool, time.Time) {
	matched, _, end := w.window(now)
	return matched, end
}

// WindowStart 当前生效窗口的起点；不在窗口内返回零值。
// 给「人工启用后本轮不再按回」判断用：规则的重置点是窗口起点，不是固定的冷却时间。
func (r Rule) WindowStart(now time.Time) time.Time {
	matched, start, _ := r.When.window(now)
	if !matched {
		return time.Time{}
	}
	return start
}

// window 返回是否命中，以及窗口的起止时刻。
func (w When) window(now time.Time) (bool, time.Time, time.Time) {
	loc := w.location()
	local := now.In(loc)
	from, okFrom := parseClock(w.From)
	to, okTo := parseClock(w.To)
	if !okFrom || !okTo || from == to {
		return false, time.Time{}, time.Time{}
	}
	cur := local.Hour()*60 + local.Minute()
	today := local.Weekday()

	startOfDay := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	at := func(dayOffset, minutes int) time.Time {
		return startOfDay.AddDate(0, 0, dayOffset).Add(time.Duration(minutes) * time.Minute)
	}

	if from < to {
		// 同一天内：只在星期匹配的当天生效
		if w.dayAllowed(int(today)) && cur >= from && cur < to {
			return true, at(0, from), at(0, to)
		}
		return false, time.Time{}, time.Time{}
	}
	// 跨零点：窗口从前一天的 From 延续到今天 To；星期按**开始那天**算
	if w.dayAllowed(int(today)) && cur >= from {
		return true, at(0, from), at(1, to)
	}
	yesterday := (int(today) + 6) % 7
	if w.dayAllowed(yesterday) && cur < to {
		return true, at(-1, from), at(0, to)
	}
	return false, time.Time{}, time.Time{}
}

// ResumeAt 给出时段规则下一次开始生效的时刻（用于界面展示）。
func (r Rule) ResumeAt(now time.Time) time.Time {
	ok, end := r.CoversNow(now)
	if ok {
		return end
	}
	return time.Time{}
}

func (w When) dayAllowed(day int) bool {
	if len(w.Days) == 0 {
		return false
	}
	for _, d := range w.Days {
		if d == day {
			return true
		}
	}
	return false
}

func (w When) location() *time.Location {
	name := strings.TrimSpace(w.Timezone)
	if name == "" {
		name = DefaultTimezone
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		// 时区写错不能让闸门失效：退回北京时间，与站点观众一致
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}

// Timezone 返回生效时区名（界面展示用）。
func (w When) TimezoneName() string {
	name := strings.TrimSpace(w.Timezone)
	if name == "" {
		return DefaultTimezone
	}
	return name
}

func parseClock(value string) (int, bool) {
	value = strings.TrimSpace(value)
	parts := strings.Split(value, ":")
	if len(parts) != 2 {
		return 0, false
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 || hour > 23 {
		return 0, false
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil || minute < 0 || minute > 59 {
		return 0, false
	}
	return hour*60 + minute, true
}

// Normalize 清洗规则表：去空白、补默认值、生成缺失的 id，返回规范化后的副本。
// 校验交给 Validate，两者分开是为了「先修好能修的部分，再报真正说不通的部分」。
func Normalize(rules []Rule) []Rule {
	out := make([]Rule, 0, len(rules))
	for index, rule := range rules {
		item := Rule{
			Id:      strings.TrimSpace(rule.Id),
			Enabled: rule.Enabled,
			Target:  strings.ToLower(strings.TrimSpace(rule.Target)),
			Note:    strings.TrimSpace(rule.Note),
			When:    rule.When,
		}
		if item.Target == "" {
			item.Target = TargetModel
		}
		if item.Id == "" {
			item.Id = fmt.Sprintf("rule-%d-%d", time.Now().UnixNano(), index)
		}
		for _, model := range rule.Models {
			model = strings.TrimSpace(model)
			if model != "" {
				item.Models = append(item.Models, model)
			}
		}
		seenChannel := map[int]bool{}
		for _, id := range rule.Channels {
			if id <= 0 || seenChannel[id] {
				continue
			}
			seenChannel[id] = true
			item.Channels = append(item.Channels, id)
		}
		sort.Ints(item.Channels)
		// 两个对象互斥：留着不适用的那一半只会让人看错
		if item.Target == TargetChannel {
			item.Models = nil
		} else {
			item.Channels = nil
		}
		item.When.Type = strings.ToLower(strings.TrimSpace(rule.When.Type))
		item.When.From = strings.TrimSpace(rule.When.From)
		item.When.To = strings.TrimSpace(rule.When.To)
		item.When.Timezone = strings.TrimSpace(rule.When.Timezone)
		if item.When.Timezone == "" {
			item.When.Timezone = DefaultTimezone
		}
		if item.When.Type == TypeTime && len(item.When.Days) > 0 {
			days := make([]int, 0, len(item.When.Days))
			seen := map[int]bool{}
			for _, day := range item.When.Days {
				if day < 0 || day > 6 || seen[day] {
					continue
				}
				seen[day] = true
				days = append(days, day)
			}
			item.When.Days = days
		}
		if item.When.Type == TypeQuota && item.When.ReleaseBelow == 0 && item.When.UsedGte > 0 {
			// 没填释放值时给一条 10 个点的滞回带，避免在阈值上反复横跳
			item.When.ReleaseBelow = item.When.UsedGte - 10
			if item.When.ReleaseBelow < 0 {
				item.When.ReleaseBelow = 0
			}
		}
		out = append(out, item)
	}
	return out
}

// Validate 校验整张规则表。返回的错误直接展示给管理员，所以要说清是哪条规则哪里不对。
func Validate(rules []Rule) error {
	if len(rules) > maxRules {
		return fmt.Errorf("规则最多 %d 条", maxRules)
	}
	seen := map[string]bool{}
	for index, rule := range rules {
		label := fmt.Sprintf("第 %d 条规则", index+1)
		if strings.TrimSpace(rule.Id) == "" {
			return fmt.Errorf("%s缺少 id", label)
		}
		if len(rule.Id) > 64 {
			return fmt.Errorf("%s的 id 过长", label)
		}
		if seen[rule.Id] {
			return fmt.Errorf("%s的 id「%s」重复", label, rule.Id)
		}
		seen[rule.Id] = true
		if strings.TrimSpace(rule.Note) != "" {
			label = fmt.Sprintf("%s（%s）", label, strings.TrimSpace(rule.Note))
		}
		switch rule.Target {
		case "", TargetModel:
			if len(rule.Models) == 0 {
				return fmt.Errorf("%s没有选择模型", label)
			}
			if len(rule.Models) > maxModels {
				return fmt.Errorf("%s的模型超过 %d 个", label, maxModels)
			}
		case TargetChannel:
			if len(rule.Channels) == 0 {
				return fmt.Errorf("%s没有选择渠道", label)
			}
			if len(rule.Channels) > maxChannels {
				return fmt.Errorf("%s的渠道超过 %d 个", label, maxChannels)
			}
		default:
			return fmt.Errorf("%s的作用对象未知：%s（只支持 model / channel）", label, rule.Target)
		}
		if len([]rune(rule.Note)) > maxRuleNote {
			return fmt.Errorf("%s的备注过长", label)
		}
		switch rule.When.Type {
		case TypeTime:
			if len(rule.When.Days) == 0 {
				return fmt.Errorf("%s没有选择星期", label)
			}
			from, okFrom := parseClock(rule.When.From)
			to, okTo := parseClock(rule.When.To)
			if !okFrom || !okTo {
				return fmt.Errorf("%s的起止时间格式应为 HH:MM", label)
			}
			if from == to {
				return fmt.Errorf("%s的起止时间不能相同", label)
			}
			if rule.When.Timezone != "" {
				if _, err := time.LoadLocation(rule.When.Timezone); err != nil {
					return fmt.Errorf("%s的时区「%s」无效", label, rule.When.Timezone)
				}
			}
		case TypeQuota:
			if len(rule.When.Accounts) == 0 {
				// 余量取自编码套餐，必须点名是哪几个账户的套餐 —— 否则「用的哪个余量」
				// 无从判断，自动猜出来的结果和运营心里想的往往不是一回事。
				return fmt.Errorf("%s没有选择编码套餐账户", label)
			}
			if rule.When.UsedGte <= 0 || rule.When.UsedGte > 100 {
				return fmt.Errorf("%s的触发百分比必须在 1~100 之间", label)
			}
			if rule.When.ReleaseBelow < 0 || rule.When.ReleaseBelow >= rule.When.UsedGte {
				return fmt.Errorf("%s的释放百分比必须小于触发百分比", label)
			}
		default:
			return fmt.Errorf("%s的触发条件未知：%s（只支持 time / quota）", label, rule.When.Type)
		}
	}
	return nil
}

// SetRulesForTest 直接替换内存里的规则表（单测用，不走 options 持久化）。
func SetRulesForTest(rules []Rule) {
	setting.Rules = rules
}
