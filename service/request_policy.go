package service

import (
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

const requestPolicyContextKey = "request_policy_state"

type PolicyDecision struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
	Source string `json:"source"`
}

type PolicyEvent struct {
	Attempt     int    `json:"attempt"`
	ChannelID   int    `json:"channel_id,omitempty"`
	ChannelName string `json:"channel_name,omitempty"` // 渠道名：日志详情不必再回头查名称表
	AccountID   int    `json:"account_id,omitempty"`   // 本次尝试实际使用的账户（渠道自身 key 列留空）
	AccountName string `json:"account_name,omitempty"` // 账户名
	Group       string `json:"group,omitempty"`
	Rule        string `json:"rule,omitempty"`
	Status      int    `json:"status,omitempty"`
	ErrorCode   string `json:"error_code,omitempty"`
	ErrorSource string `json:"error_source,omitempty"`
	// KeyIndex 多 key（渠道自带的多 key 或绑定的多 key 账户）本次实际用到第几把，**从 1 起**；
	// 单 key 时为 0。它与 key_hint 一起解决"多秘钥账户到底打到了哪一把"。
	KeyIndex int `json:"key_index,omitempty"`
	// KeyHint 密钥尾号（形如 `…a1b2`）：够区分是哪一把，又不落完整密钥。
	KeyHint    string         `json:"key_hint,omitempty"`
	BackoffMS  int64          `json:"backoff_ms,omitempty"`  // 这次失败之后为限流退避等的毫秒数
	BudgetLeft int            `json:"budget_left,omitempty"` // 这次失败之后剩余的全局重试额度
	ElapsedMS  int64          `json:"elapsed_ms"`
	Decision   PolicyDecision `json:"decision"`
	Health     string         `json:"health,omitempty"`
}

// RequestPolicyState records how one request was routed so administrators can
// read the decision flow in the log details. Channel selection and the retry
// decision stay in the relay flows; this state only records them.
type RequestPolicyState struct {
	FinalLogged       bool
	StartedAt         time.Time
	Attempts          int
	SelectedGroup     string
	SessionMode       string
	SessionModeSource string
	RuleName          string
	Successful        bool
	OutcomeRecorded   bool
	mu                sync.Mutex
	events            []PolicyEvent
}

func RequestPolicy(c *gin.Context) *RequestPolicyState {
	if c != nil {
		if value, ok := c.Get(requestPolicyContextKey); ok {
			return value.(*RequestPolicyState)
		}
	}
	state := &RequestPolicyState{StartedAt: time.Now()}
	if c != nil {
		c.Set(requestPolicyContextKey, state)
	}
	return state
}

func (s *RequestPolicyState) AddEvent(event PolicyEvent) {
	event.Attempt, event.ElapsedMS = s.Attempts, time.Since(s.StartedAt).Milliseconds()
	if event.Group == "" {
		event.Group = s.SelectedGroup
	}
	if event.Rule == "" {
		event.Rule = s.RuleName
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.events) < 512 {
		s.events = append(s.events, event)
	}
}

func (s *RequestPolicyState) Events() []PolicyEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.events)
}

// SetPolicyEventAccount 把请求上下文里记录的账户与密钥补到事件上。账户 / 密钥由选路写入
// 上下文（见 SetupContextForSelectedChannel），日志详情据此显示这次请求打到了哪个账户、
// 哪一把 key —— 多 key 时只记下标与尾号，完整密钥绝不进日志。
func SetPolicyEventAccount(c *gin.Context, event *PolicyEvent) {
	if c == nil || event == nil {
		return
	}
	event.AccountID = common.GetContextKeyInt(c, constant.ContextKeyChannelAccountId)
	event.AccountName = common.GetContextKeyString(c, constant.ContextKeyChannelAccountName)
	if event.ChannelName == "" {
		event.ChannelName = common.GetContextKeyString(c, constant.ContextKeyChannelName)
	}
	// 选路已经把"第几把"归一化过（渠道自身多 key 与账户多 key 都算），这里只负责展示。
	if slot := common.GetContextKeyInt(c, constant.ContextKeyChannelKeySlot); slot > 0 {
		event.KeyIndex = slot
		event.KeyHint = keyTailHint(common.GetContextKeyString(c, constant.ContextKeyChannelKey))
	}
}

// keyTailHint 只留密钥尾号：审计要的是"打到了哪一把"，不是密钥本身。
func keyTailHint(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	if len(key) <= 4 {
		return "…"
	}
	return "…" + key[len(key)-4:]
}

// RecordRoutingSkip 记录一次"没打到上游就被跳过"的选路结果：限流冷却中的渠道、
// 分组里已经没有可用渠道。此前这些轮次在决策链路上完全空白，读日志只能看到
// "试了两次"，看不出"为什么没选它"。
func RecordRoutingSkip(c *gin.Context, channelID int, channelName, reason string) {
	if c == nil {
		return
	}
	event := PolicyEvent{ChannelID: channelID, ChannelName: channelName,
		Decision: PolicyDecision{Action: "skip", Reason: reason, Source: "routing"}}
	SetPolicyEventAccount(c, &event)
	RequestPolicy(c).AddEvent(event)
}

// RecordAccountRoutingSkip 与 RecordRoutingSkip 同义，但账户取"被跳过的那一个"——
// 上下文里记的仍是上一次尝试的账户，不能拿来用。
func RecordAccountRoutingSkip(c *gin.Context, channelID int, channelName string, accountID int, accountName, reason string) {
	if c == nil {
		return
	}
	event := PolicyEvent{ChannelID: channelID, ChannelName: channelName,
		AccountID: accountID, AccountName: accountName,
		Decision: PolicyDecision{Action: "skip", Reason: reason, Source: "routing"}}
	RequestPolicy(c).AddEvent(event)
}

// RecordChannelRoutingSkip records a channel-level selection skip that is not
// attributed to an upstream response (for example a channel with no usable
// credential). The event keeps the reason visible in the request log.
func RecordChannelRoutingSkip(c *gin.Context, channelID int, channelName, reason string) {
	if c == nil || channelID <= 0 {
		return
	}
	event := PolicyEvent{
		ChannelID:   channelID,
		ChannelName: channelName,
		Decision:    PolicyDecision{Action: "skip", Reason: reason, Source: "routing"},
	}
	RequestPolicy(c).AddEvent(event)
}

// NoteBackoff 给最近一条决策事件补上"随后的退避等待"：这次重试等了多久，日志里直接可读。
func (s *RequestPolicyState) NoteBackoff(wait time.Duration) {
	if s == nil || wait <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.events) == 0 {
		return
	}
	s.events[len(s.events)-1].BackoffMS = wait.Milliseconds()
}

// BeginAttempt 记录一次真实的上游尝试。调用点排在选路之后，事件才带得上这次实际
// 用到的账户（context 里的账户由 SetupContextForSelectedChannel 写入）。
func (s *RequestPolicyState) BeginAttempt(c *gin.Context, channel *model.Channel, group string) {
	s.Attempts++
	s.Successful = false
	s.OutcomeRecorded = false
	s.SelectedGroup = group
	event := PolicyEvent{ChannelID: channel.Id, Decision: PolicyDecision{Action: "attempt", Reason: "channel_selected", Source: "routing"}}
	SetPolicyEventAccount(c, &event)
	s.AddEvent(event)
}

// RecordPolicyFailure appends the failed attempt and the retry decision made
// for it. The health entry mirrors the check in ProcessChannelError, which
// performs the actual disable.
// budgetLeft 可选：剩余全局重试额度，由调用方按当前重试序号现算。
func RecordPolicyFailure(c *gin.Context, channelID int, err *types.NewAPIError, decision PolicyDecision, budgetLeft ...int) {
	if c == nil || err == nil {
		return
	}
	source := "upstream"
	switch {
	case types.IsChannelError(err):
		source = "channel"
	case err.GetErrorCode() == types.ErrorCodeDoRequestFailed:
		source = "transport"
	case err.GetErrorType() == types.ErrorTypeNewAPIError:
		source = "local"
	}
	state := RequestPolicy(c)
	event := PolicyEvent{ChannelID: channelID, Status: err.StatusCode, ErrorCode: string(err.GetErrorCode()), ErrorSource: source, Decision: PolicyDecision{Action: "failure", Reason: "upstream_failure", Source: source}}
	SetPolicyEventAccount(c, &event)
	if source == "local" {
		event.Decision.Reason = "local_rejection"
	}
	if len(budgetLeft) > 0 && budgetLeft[0] >= 0 {
		event.BudgetLeft = budgetLeft[0]
	}
	state.AddEvent(event)
	event.Decision, event.Health = decision, "unchanged"
	if source != "local" && c.GetBool("auto_ban") && ShouldDisableChannel(err) {
		event.Health = "channel_disable_requested"
		if common.GetContextKeyBool(c, constant.ContextKeyChannelIsMultiKey) {
			event.Health = "key_disable_requested"
		}
	}
	state.AddEvent(event)
}

func MarkRequestPolicySuccess(c *gin.Context, stream *relaycommon.StreamStatus) {
	state := RequestPolicy(c)
	if state.OutcomeRecorded {
		return
	}
	state.OutcomeRecorded = true
	state.Successful = stream == nil || stream.IsNormalEnd() && !stream.HasErrors() && (stream.ResponseOutcome() == "" || stream.ResponseOutcome() == "completed")
	if state.Successful && c != nil {
		// 成功一次即清零手动停用规则的连续命中计数（连续 ≠ 累计）。
		if accountId := common.GetContextKeyInt(c, constant.ContextKeyChannelAccountId); accountId > 0 {
			ResetAccountRuleHits(accountId)
		}
	}
	decision := PolicyDecision{Action: "success", Reason: "request_completed", Source: "upstream"}
	if !state.Successful {
		decision = PolicyDecision{Action: "stop", Reason: "stream_not_successful", Source: "system"}
	}
	channelID := 0
	if c != nil {
		channelID = c.GetInt("channel_id")
	}
	event := PolicyEvent{ChannelID: channelID, Decision: decision}
	SetPolicyEventAccount(c, &event)
	state.AddEvent(event)
}

// Rules explicitly inherit the global default or override it. Rules without a
// mode retain their legacy retry behavior until an administrator changes them.
func EffectiveSessionMode(setting *operation_setting.ChannelAffinitySetting, rule operation_setting.ChannelAffinityRule) (mode, source string) {
	if rule.SessionMode == "inherit" {
		if setting.SessionMode != "" {
			return setting.SessionMode, "global"
		}
		return "prefer", "global"
	}
	if rule.SessionMode != "" {
		return rule.SessionMode, "session_rule"
	}
	if rule.SkipRetryOnFailure {
		return "strict", "session_rule"
	}
	return "prefer", "session_rule"
}

// RecordRequestPolicyTermination appends the final decision after routing has
// stopped. It never writes a log row itself: the per-channel error log written
// by ProcessChannelError already carries the decision record, so a second row
// here would duplicate it.
func RecordRequestPolicyTermination(c *gin.Context, apiErr *types.NewAPIError) {
	if c == nil || apiErr == nil {
		return
	}
	state := RequestPolicy(c)
	if state.FinalLogged {
		return
	}
	state.FinalLogged = true
	events := state.Events()
	if len(events) == 0 || events[len(events)-1].Decision.Action != "stop" {
		event := PolicyEvent{ChannelID: c.GetInt("channel_id"), Status: apiErr.StatusCode, ErrorCode: string(apiErr.GetErrorCode()), Decision: PolicyDecision{Action: "stop", Reason: "request_failed", Source: "system"}, Health: "unchanged"}
		SetPolicyEventAccount(c, &event)
		state.AddEvent(event)
	}
}
