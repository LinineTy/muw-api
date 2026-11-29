package service

import (
	"context"
	"fmt"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/bytedance/gopkg/util/gopool"
	"github.com/gin-gonic/gin"
)

// DecideRelayRetry is the single retry decision for relay attempts. The reason
// is recorded in the request policy decision events of the log details.
func DecideRelayRetry(c *gin.Context, err *types.NewAPIError, retryTimes int) PolicyDecision {
	if err == nil {
		return PolicyDecision{Action: "stop", Reason: "request_completed", Source: "system"}
	}
	if ShouldSkipRetryAfterChannelAffinityFailure(c) {
		source := RequestPolicy(c).SessionModeSource
		if source == "" {
			source = "session_rule"
		}
		return PolicyDecision{Action: "stop", Reason: "strict_session", Source: source}
	}
	if GetChannelConstraints(c).SuppressesRetry() {
		return PolicyDecision{Action: "stop", Reason: "pinned_channel", Source: "channel_constraint"}
	}
	if types.IsChannelError(err) {
		return PolicyDecision{Action: "retry", Reason: "channel_error", Source: "system"}
	}
	if types.IsSkipRetryError(err) {
		return PolicyDecision{Action: "stop", Reason: "non_retryable_error", Source: "system"}
	}
	// 渠道级重试：命中该渠道自己的状态码表、且该渠道自己的重试次数还有余量时，
	// 不受全局重试预算与全局重试码表限制（本地错误与全局禁用码已在上方拦下）。
	code := err.StatusCode
	channelRetry := code >= 100 && code <= 599 &&
		ChannelRetryAllowed(c, c.GetInt("channel_id"), code, common.RetryTimes)
	// 渠道显式消去的状态码：即使全局表里能重试，该渠道也停在这次失败上。
	channelRetryVeto := ChannelRetryExcluded(c, code)
	if retryTimes <= 0 && !channelRetry {
		return PolicyDecision{Action: "stop", Reason: "attempt_budget_exhausted", Source: "global"}
	}
	if code >= 200 && code < 300 {
		return PolicyDecision{Action: "stop", Reason: "system_retry_exclusion", Source: "system"}
	}
	if code < 100 || code > 599 {
		return PolicyDecision{Action: "retry", Reason: "unrecognized_status", Source: "system"}
	}
	if operation_setting.IsAlwaysSkipRetryCode(err.GetErrorCode()) || operation_setting.IsAlwaysSkipRetryStatusCode(code) {
		return PolicyDecision{Action: "stop", Reason: "system_retry_exclusion", Source: "system"}
	}
	if channelRetryVeto {
		return PolicyDecision{Action: "stop", Reason: "channel_retry_excluded", Source: "channel"}
	}
	if channelRetry {
		return PolicyDecision{Action: "retry", Reason: "retry_status_matched", Source: "channel"}
	}
	if operation_setting.ShouldRetryByStatusCode(code) {
		return PolicyDecision{Action: "retry", Reason: "retry_status_matched", Source: "global"}
	}
	return PolicyDecision{Action: "stop", Reason: "status_not_retryable", Source: "global"}
}

func ShouldRetryRelayError(c *gin.Context, openaiErr *types.NewAPIError, retryTimes int) bool {
	return DecideRelayRetry(c, openaiErr, retryTimes).Action == "retry"
}

// ProcessChannelError 处理一次失败的尝试。recordErrorLog 为 false 时只写容器日志、
// 不落使用日志 —— 中间尝试（后面还要重试）按请求聚合，等终局再记一行，否则一次失败
// 请求会在使用日志里留下三条重复记录，把失败率读高近三倍。
// 返回 true 表示这次尝试已经写进了使用日志：重试链的调用方据此判断链尾是否还要兜底补一行。
func ProcessChannelError(c *gin.Context, channelError types.ChannelError, err *types.NewAPIError, relayInfo *relaycommon.RelayInfo, recordErrorLog bool) bool {
	if err == nil {
		return false
	}
	upstreamURLs := common.UpstreamAddresses(c)
	logger.LogError(c, common.LogText("channel error (channel #%d, status code: %d): %s", channelError.ChannelId, err.StatusCode, common.LocalLogPreview(err.MaskSensitiveErrorWithStatusCode(upstreamURLs...))))
	// 账户配了手动停用规则并命中时停【账户】（不是渠道）：额度/凭证是账户属性，
	// 同一账户被多个渠道绑定时停一处即可，选路自会跳过它；只有渠道绑定的账户全部
	// 不可用时才轮到渠道自己（判据在 DisableAccountWithChannels 里）。
	if rule, ok := common.GetContextKeyType[*AccountDisableRule](c, constant.ContextKeyAccountDisableRule); ok && rule != nil &&
		ShouldDisableByRule(rule.StatusCodes, rule.Keywords, err) {
		if accountId := common.GetContextKeyInt(c, constant.ContextKeyChannelAccountId); accountId > 0 {
			// 阈值 > 1 时先攒连续命中（见 account_disable_rule_hits.go）。
			hits, reached, counted := NoteAccountRuleHitForRequest(c, accountId, rule.Threshold, time.Now())
			if counted && !reached {
				logger.LogInfo(c, fmt.Sprintf("account disable rule matched, waiting for consecutive hits (account #%d, status code: %d, hits: %d/%d)",
					accountId, err.StatusCode, hits, rule.Threshold))
			} else if counted {
				gopool.Go(func() {
					acc, aerr := model.GetAccountById(accountId, true)
					if aerr != nil || acc == nil {
						return
					}
					members, merr := model.GetChannelsBoundToAccount(accountId)
					if merr != nil {
						return
					}
					if DisableAccountWithChannels(context.Background(), acc, members, model.ChannelStatusReasonManualRuleMatched) {
						model.InitChannelCache()
					}
				})
			}
		}
	}
	if ShouldDisableChannel(err) && channelError.AutoBan {
		reason := err.MaskSensitiveErrorWithStatusCode(upstreamURLs...)
		gopool.Go(func() {
			DisableChannel(channelError, reason)
		})
	}

	if !recordErrorLog {
		return false
	}
	return RecordChannelErrorLog(c, channelError, err, relayInfo)
}

// RecordChannelErrorLog 把一次失败尝试写成一条使用日志（错误类型）。
// 与 ProcessChannelError 分开：本函数只判断是否落库，落库方式由 ProcessChannelError 处理。
// 重试链的中间尝试不落库，链尾若一次都没落过则兜底补一条，否则一次失败请求可能一行都不剩
// （判定为 retry 但重试预算已用完、退避期间客户端断开，都会走到这种结局）。
func RecordChannelErrorLog(c *gin.Context, channelError types.ChannelError, err *types.NewAPIError, relayInfo *relaycommon.RelayInfo) bool {
	if err == nil || !constant.ErrorLogEnabled || !types.IsRecordErrorLog(err) {
		return false
	}
	upstreamURLs := common.UpstreamAddresses(c)
	userId := c.GetInt("id")
	tokenName := c.GetString("token_name")
	modelName := c.GetString("original_model")
	tokenId := c.GetInt("token_id")
	userGroup := c.GetString("group")
	other := model.NewLogOther()
	if c.Request != nil && c.Request.URL != nil {
		other.SetPublic("request_path", c.Request.URL.Path)
	}
	other.SetPublic("error_type", err.GetErrorType())
	other.SetPublic("error_code", err.GetErrorCode())
	other.SetPublic("status_code", err.StatusCode)
	// 系统限制类（限流/鉴权/超时/5xx/本地敏感词拦截）不进标记词分析。
	MarkErrorLogAnalysisScope(other, err)
	// 终局行带上"这条请求真正打到上游几次"：中间尝试不再单独成行，重试过程仍可从这一行读出来。
	// 用 UpstreamAttempts 而不是 RetryIndex+1 —— 选路阶段的本地换渠道与上下文跳过也占一轮重试，
	// 那些轮次没有打到上游，算进来会把"试了几次"读大。
	if relayInfo != nil && relayInfo.UpstreamAttempts > 1 {
		other.SetPublic("attempts", relayInfo.UpstreamAttempts)
	}
	// 上游把上下文超限写在 400 报文里：把它的上限带进日志，并在容器日志里提示一次，
	// 方便回头给模型/渠道补 context_window（预检有配置才拦得住）。
	if limit, overflow := DetectUpstreamContextOverflow(err); overflow {
		other.SetPublic("context_overflow", true)
		other.SetPublic("suggested_context_window", limit)
		if modelName := c.GetString("original_model"); ShouldWarnContextOverflow(modelName) {
			logger.LogWarn(c, fmt.Sprintf("上游判定上下文超限：模型 %s 上游上限约 %d，建议在模型或渠道上配置 context_window（本次请求未在预检阶段被拦下）", modelName, limit))
		}
	}
	AppendRelayLogAdminInfo(c, relayInfo, other)
	AppendResponseModelLogInfo(relayInfo, other)
	AppendTaskPluginContextAuditInfo(c, other)
	startTime := common.GetContextKeyTime(c, constant.ContextKeyRequestStartTime)
	if startTime.IsZero() {
		startTime = time.Now()
	}
	useTimeSeconds := int(time.Since(startTime).Seconds())
	model.RecordErrorLog(c, userId, channelError.ChannelId, modelName, tokenName, err.MaskSensitiveErrorWithStatusCode(upstreamURLs...), tokenId, useTimeSeconds, common.GetContextKeyBool(c, constant.ContextKeyIsStream), userGroup, other)
	// 【muw 】定量触发：错误日志落库后检查未分析积压（水位线之后）是否达到阈值，
	// 够则入队标记词分析任务（带节流）。这是"量到了就分析"的惰性触发点——无定时调度、
	// 无轮询。用 Background ctx，避免客户端断开导致计数中止漏触发。
	// （上游把本函数从 controller/relay.go 搬进 service 时保持移植，勿删）
	MaybeTriggerMarkerAnalysis(context.Background())
	return true
}
