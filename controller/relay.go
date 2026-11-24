package controller

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	taskdto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	pluginruntime "github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relay"
	"github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/bytedance/gopkg/util/gopool"
	"github.com/samber/lo"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

func relayHandler(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	var err *types.NewAPIError
	switch info.RelayMode {
	case relayconstant.RelayModeImagesGenerations, relayconstant.RelayModeImagesEdits:
		err = relay.ImageHelper(c, info)
	case relayconstant.RelayModeAudioSpeech:
		fallthrough
	case relayconstant.RelayModeAudioTranslation:
		fallthrough
	case relayconstant.RelayModeAudioTranscription:
		err = relay.AudioHelper(c, info)
	case relayconstant.RelayModeRerank:
		err = relay.RerankHelper(c, info)
	case relayconstant.RelayModeEmbeddings:
		err = relay.EmbeddingHelper(c, info)
	case relayconstant.RelayModeResponses, relayconstant.RelayModeResponsesCompact:
		err = relay.ResponsesHelper(c, info)
	case relayconstant.RelayModeAlphaSearch:
		err = relay.AlphaSearchHelper(c, info)
	case relayconstant.RelayModeToolsSearch, relayconstant.RelayModeToolsFetch:
		err = relay.DeepSeekToolsHelper(c, info)
	default:
		err = relay.TextHelper(c, info)
	}
	return err
}

func geminiRelayHandler(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	var err *types.NewAPIError
	if strings.Contains(c.Request.URL.Path, "embed") {
		err = relay.GeminiEmbeddingHandler(c, info)
	} else {
		err = relay.GeminiHelper(c, info)
	}
	return err
}

// shouldRecordUserTraffic reports whether a real user call outcome should be
// recorded into the model health history (source "user"). Every single-shot
// request/response relay mode (chat, image, embedding, audio, rerank, responses,
// ...) produces a meaningful health probe (success + latency); realtime
// websocket sessions are excluded because their lifetime is a long-lived stream
// rather than one request. Synthetic channel tests are recorded separately with
// source "test".
func shouldRecordUserTraffic(info *relaycommon.RelayInfo) bool {
	if info == nil || info.IsChannelTest {
		return false
	}
	return info.RelayMode != relayconstant.RelayModeRealtime
}

// recordUserTraffic 把真实用户调用的最终结果写进渠道测试历史（健康页 source=user）。
// 只在请求终局调用一次：重试链路上的中间失败不进健康统计。写库在请求热路径之外执行。
func recordUserTraffic(relayInfo *relaycommon.RelayInfo, channel *model.Channel, success bool,
	responseTime int, errMsg, errorKind string) {
	if channel == nil || !shouldRecordUserTraffic(relayInfo) ||
		!operation_setting.GetMonitorSetting().RecordUserTraffic {
		return
	}
	modelName := relayInfo.OriginModelName
	ttftMs, outputTokens := userTrafficPerfSamples(relayInfo)
	gopool.Go(func() {
		recordChannelTest(model.ChannelTestSourceUser, channel, modelName, success, responseTime, errMsg, errorKind, ttftMs, outputTokens)
	})
}

func Relay(c *gin.Context, relayFormat types.RelayFormat) {

	requestId := c.GetString(common.RequestIdKey)
	//group := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
	//originalModel := common.GetContextKeyString(c, constant.ContextKeyOriginalModel)

	var (
		newAPIError *types.NewAPIError
		ws          *websocket.Conn
	)

	if relayFormat == types.RelayFormatOpenAIRealtime {
		var err error
		ws, err = upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			helper.WssError(c, ws, types.NewError(err, types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry()).ToOpenAIError())
			return
		}
		defer ws.Close()
	}

	defer func() {
		if newAPIError != nil {
			service.RecordRequestPolicyTermination(c, newAPIError)
			logger.LogError(c, fmt.Sprintf("relay error: %s", common.LocalLogPreview(newAPIError.Error())))
			// 出口按调用方语言渲染（用户设置 > Accept-Language > 站点默认）。只改写认得
			// 的错误码，未知错误保持原文；日志上面已经写过完整原文，不丢排查信息。
			if message, ok := service.LocalizeRelayError(i18n.StatedLang(c), newAPIError); ok {
				newAPIError.SetMessage(message)
			}
			newAPIError.SetMessage(common.MessageWithRequestId(newAPIError.Error(), requestId))
			// If the vision fallback already opened an SSE response for a
			// streaming request, the 200/event-stream headers are committed and a
			// JSON error body would corrupt the stream. Report the failure as an
			// SSE error event instead.
			if common.GetContextKeyBool(c, constant.ContextKeyVisionFallbackSSEStarted) {
				writeVisionFallbackSSEError(c, newAPIError)
				return
			}
			upstreamURLs := common.UpstreamAddresses(c)
			if relayFormat != types.RelayFormatOpenAIRealtime && c.Writer.Written() &&
				strings.HasPrefix(c.Writer.Header().Get("Content-Type"), "text/event-stream") {
				writeRelayStreamError(c, relayFormat, newAPIError)
				return
			}
			if relayFormat != types.RelayFormatOpenAIRealtime {
				c.Header("Content-Type", "application/json; charset=utf-8")
			}
			// 上游限流也要告诉客户端"隔一会儿再来"：本站自身的限流在中间件里已带过
			// Retry-After，这里只补上游 429 那种没有该头的情况，取值保守一些。
			if newAPIError.StatusCode == http.StatusTooManyRequests && c.Writer.Header().Get("Retry-After") == "" {
				c.Header("Retry-After", "5")
			}
			switch relayFormat {
			case types.RelayFormatOpenAIRealtime:
				helper.WssError(c, ws, newAPIError.ToOpenAIError(upstreamURLs...))
			case types.RelayFormatClaude:
				c.JSON(newAPIError.StatusCode, gin.H{
					"type":  "error",
					"error": newAPIError.ToClaudeError(upstreamURLs...),
				})
			default:
				c.JSON(newAPIError.StatusCode, gin.H{
					"error": newAPIError.ToOpenAIError(upstreamURLs...),
				})
			}
		}
	}()

	request, err := helper.GetAndValidateRequest(c, relayFormat)
	if err != nil {
		// Map "request body too large" to 413 so clients can handle it correctly
		if common.IsRequestBodyTooLargeError(err) || errors.Is(err, common.ErrRequestBodyTooLarge) {
			newAPIError = types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusRequestEntityTooLarge, types.ErrOptionWithSkipRetry())
		} else {
			newAPIError = types.NewError(err, types.ErrorCodeInvalidRequest, types.ErrOptionWithStatusCode(http.StatusBadRequest), types.ErrOptionWithSkipRetry())
		}
		return
	}

	relayInfo, err := relaycommon.GenRelayInfo(c, relayFormat, request, ws)
	if err != nil {
		newAPIError = types.NewError(err, types.ErrorCodeGenRelayInfoFailed)
		return
	}

	// 套娃内部请求：token_key 匹配内部分析 token 才标记为内部子请求——对话留存/敏感词检测/
	// 扣分/计费全部跳过（分析内容本身含违规特征，不能被自己的风控拦截，也不能消耗管理员额度）。
	// 该 token 由 RegenerateAnalysisToken 生成，仅允许 127.0.0.1/::1 回环地址访问（auth 中间件
	// 按 allow_ips 校验来源 IP，外部无法伪造），挂 root 且额度不限。
	if internalToken := operation_setting.GetCreditScoreSetting().MarkerAnalysisInternalToken; internalToken != "" &&
		c.GetString(string(constant.ContextKeyTokenKey)) == internalToken {
		c.Set(string(constant.ContextKeyInternalSubRequest), true)
		relayInfo.FreeBilling = true
	}

	// 图片端点只接受声明了 image-generation 能力的模型：对话模型打进来只会被上游 404，
	// 既污染使用日志，也可能让便宜的对话模型顶替绘图模型计费。能力判定早于预扣费，
	// 带 SkipRetry —— 模型能力与渠道无关。
	if newAPIError = service.CheckImageGenerationModel(c, relayInfo); newAPIError != nil {
		return
	}

	// 对话记录留存：仅对可留存的 chat 类请求安装响应捕获 writer（流式/非流式都能拿到
	// 响应体）。embeddings/图片等不落库的请求不装，避免为每条请求白分配大 buffer。
	var conversationCapture *captureResponseWriter
	if ShouldRecordConversation(c, relayInfo) {
		conversationCapture = InstallConversationCapture(c, operation_setting.GetConversationRetentionSetting().EffectiveResponseMaxBytes())
	}
	defer func() {
		if conversationCapture != nil {
			persistConversationRecord(c, relayInfo, newAPIError, conversationCapture)
		}
	}()

	generalSettings := operation_setting.GetGeneralSetting()
	if relayFormat == types.RelayFormatClaude && relayInfo.IsStream && generalSettings.PingIntervalEnabled {
		stopKeepAlive := helper.StartStreamKeepAlive(c, time.Duration(generalSettings.PingIntervalSeconds)*time.Second)
		defer stopKeepAlive()
	}

	// Replace image parts with text descriptions for non-vision models before
	// pricing/billing so both the vision sub-call and the main text request are
	// billed correctly.
	if relayFormat == types.RelayFormatOpenAI {
		if apiErr := applyVisionFallback(c, relayInfo); apiErr != nil {
			newAPIError = apiErr
			return
		}
	}

	needSensitiveCheck := setting.ShouldCheckPromptSensitive()
	needCountToken := constant.CountToken
	// 上下文窗口校验：模型级配置或存在渠道级覆盖时，需要完整 TokenCountMeta
	//（CombineText 用于估算输入 token；fast 版 CombineText 为空算不出）。
	needContextCheck := false
	if cw, ok := model.GetModelContextWindow(relayInfo.OriginModelName); ok && cw > 0 {
		needContextCheck = true
	} else if model.ModelHasChannelContextOverride(relayInfo.OriginModelName) {
		needContextCheck = true
	}
	// Avoid building huge CombineText (strings.Join) when token counting and sensitive check are both disabled.
	var meta *types.TokenCountMeta
	if needSensitiveCheck || needCountToken || needContextCheck {
		meta = request.GetTokenCountMeta()
	} else {
		meta = fastTokenCountMetaForPricing(request)
	}
	// 这份 meta 与后面的 token 估算会被计费入口（relay.PrepareRequestBilling）复用，
	// 同一请求不重复拼 CombineText、不重复跑估算。
	relayInfo.SetPricedTokenMeta(meta)

	// 测活检测：同一句极短话术在滑动窗口内跨多个模型（拿站当模型可用性测试器）。
	// 复用上面已算好的 CombineText，不重复拼文本；判定只在内存里做，命中后异步落表。
	// 默认只打标（是否自动处置由设置项 probe_guard_setting.action 决定）。
	if service.ProbeGuardWanted(c, relayInfo) {
		service.ProbeGuardInspect(c, relayInfo, probeGuardText(c, request, meta))
	}

	tokens, err := service.EstimateRequestToken(c, meta, relayInfo)
	if err != nil {
		newAPIError = types.NewError(err, types.ErrorCodeCountTokenFailed)
		return
	}

	relayInfo.SetEstimatePromptTokens(tokens)

	// 模型级上下文窗口校验：估算输入超限则 400 拒绝（请求声明的输出预算不参与判定）。
	// 早于预扣费（零计费），且带 SkipRetry——同一模型的 context_window 对所有渠道一致。
	if newAPIError = service.CheckModelContextWindow(c, meta, relayInfo); newAPIError != nil {
		// 模型级校验在选渠道之前 return，走不到循环后的终局日志；这里单独补一条
		// （没有渠道可记，channelID 传 0）。
		recordContextWindowErrorLog(c, relayInfo, newAPIError, 0)
		return
	}

	// 定价 + 预扣费只走一个入口：重复建计费会话会让预扣费泄漏（2026-09-21 实测，上游
	// Responses WebSocket 计费测试暴露 token 被多扣一份预扣）。敏感词校验同样在该入口内
	// 按我方口径执行（内部子请求跳过 / 命中扣信誉分 / StopOnSensitiveEnabled 才拦截）。
	if newAPIError = relay.PrepareRequestBilling(c, relayInfo); newAPIError != nil {
		// 预扣费失败(余额/订阅/配额不足)：写一条 type=5 错误日志，让使用日志可见被拒原因。
		// 该失败发生在选渠道之前，不经过 processChannelError，且错误带 NoRecordErrorLog 标记，
		// 默认完全不落使用日志——补记后风控/运维才能审计"谁在持续额度不足"。
		switch newAPIError.GetErrorCode() {
		case types.ErrorCodeInsufficientUserQuota, types.ErrorCodePreConsumeTokenQuotaFailed:
			recordPreConsumeErrorLog(c, relayInfo, newAPIError)
		}
		return
	}

	defer func() {
		// Only return quota if downstream failed and quota was actually pre-consumed
		if newAPIError != nil {
			newAPIError = service.NormalizeViolationFeeError(newAPIError)
			if relayInfo.Billing != nil {
				relayInfo.Billing.Refund(c)
			}
			service.ChargeViolationFeeIfNeeded(c, relayInfo, newAPIError)
			// 信誉分：上游返回违规标记（可配标记词命中）时扣分。与违规扣费并列，
			// 判定独立于 Grok 扣费开关。
			service.ApplyViolationCreditDeduction(c, relayInfo, newAPIError)
		}
	}()

	retryParam := &service.RetryParam{
		Ctx:         c,
		TokenGroup:  relayInfo.TokenGroup,
		ModelName:   relayInfo.OriginModelName,
		RequestPath: c.Request.URL.Path,
		Retry:       common.GetPointer(0),
		Ceiling:     common.RetryTimes,
	}
	relayInfo.RetryIndex = 0
	relayInfo.LastError = nil

	// 健康记录只记最终态：这里记下最后一次尝试，重试中途的失败不再各自入账。
	var lastAttemptChannel *model.Channel
	lastAttemptDurationMS := 0
	// 最后一次真正打到上游的尝试。与 lastAttemptChannel 的区别：选路失败会清空
	// lastAttemptChannel（那条失败不该归给别的渠道），但上游那次失败的事实不能丢——
	// 终局被判成本站闸门拒绝时，健康度仍要记这次真实的上游失败。
	var lastUpstreamChannel *model.Channel
	var lastUpstreamError *types.NewAPIError
	lastUpstreamDurationMS := 0
	// 渠道级上下文校验是 continue 走的，不会给 lastAttemptChannel 赋值；
	// 终局日志单独记住最后一个被拒渠道（模型级校验发生在选渠道前，留 0）。
	contextRejectChannelID := 0
	// 渠道级重试（渠道设置里配了才生效）可能要更多次尝试：上界按
	// “全局预算与该渠道自己的预算取大”逐轮抬高。
	retryCeiling := common.RetryTimes
	// 整条重试链只落一行错误日志；链尾若一次都没落过就兜底补一行（见循环之后）。
	errorLogged := false
	for ; retryParam.GetRetry() <= retryCeiling; retryParam.IncreaseRetry() {
		relayInfo.StreamStatus = nil
		relayInfo.PerformanceBusinessRejection = false
		relayInfo.PerformanceOutputTokens = 0
		relayInfo.RetryIndex = retryParam.GetRetry()
		attemptStart := time.Now()
		channel, channelErr := getChannel(c, relayInfo, retryParam)
		if channelErr != nil {
			// 渠道桶限速只影响这一条渠道：换下一条（下一个优先级档）再试，不把整次
			// 请求否掉；用户侧桶对所有渠道一致，仍然当轮终止。
			if channelErr.GetErrorCode() == types.ErrorCodeRateLimitExceeded &&
				!types.IsSkipRetryError(channelErr) && retryParam.GetRetry() < retryCeiling {
				if blocked := common.GetContextKeyInt(c, constant.ContextKeyBlockedChannelId); blocked > 0 {
					service.AppendUsedChannel(c, blocked)
				}
				logger.LogInfo(c, fmt.Sprintf("换渠道重试（限速）：%s", channelErr.Error()))
				continue
			}
			// 选中的渠道给不出凭证（账户全停用 / 无可用 key）：这是一次渠道级
			// 选路失败，换下一条渠道继续，别让整条请求停在半路。
			if channelErr.GetErrorCode() == types.ErrorCodeChannelNoAvailableKey &&
				retryParam.GetRetry() < retryCeiling {
				channelID := common.GetContextKeyInt(c, constant.ContextKeyChannelId)
				if channelID > 0 {
					service.AppendUsedChannel(c, channelID)
					service.RecordChannelRoutingSkip(c, channelID, common.GetContextKeyString(c, constant.ContextKeyChannelName), "no_available_key")
				}
				logger.LogInfo(c, fmt.Sprintf("换渠道重试（无可用凭证）：%s", channelErr.Error()))
				newAPIError = channelErr
				lastAttemptChannel = nil
				continue
			}
			logger.LogError(c, channelErr.Error())
			newAPIError = channelErr
			// 这次没打到任何渠道：别让上一轮留下的渠道被当成本次失败的归属。
			lastAttemptChannel = nil
			break
		}
		service.AppendUsedChannel(c, channel.Id)
		if ceiling := service.ChannelRetryCeiling(c, common.RetryTimes); ceiling > retryCeiling {
			retryCeiling = ceiling
			retryParam.Ceiling = retryCeiling
		}
		// 渠道级上下文覆盖校验：超限记入 LastError 并继续尝试下一渠道（其他渠道可能
		// 有更大的 context_window 覆盖）。不调 processChannelError——这是配置性拒绝，
		// 不是渠道故障，不应禁用渠道或记录渠道错误日志。但要留痕：策略决策里补一条
		// 事件、容器日志补一行，否则"渠道被反复选中又静默换走"在两边都看不见。
		if apiErr := service.CheckChannelContextWindow(c, meta, relayInfo, channel); apiErr != nil {
			relayInfo.LastError = apiErr
			newAPIError = apiErr
			contextRejectChannelID = channel.Id
			service.RecordPolicyFailure(c, channel.Id, apiErr, service.PolicyDecision{
				Action: "retry",
				Reason: "channel_context_window",
				Source: "channel",
			})
			logger.LogInfo(c, fmt.Sprintf("跳过渠道 #%d（上下文超限）：%s", channel.Id, apiErr.Error()))
			continue
		}
		if billingErr := service.PrepareTieredBillingForSelectedGroup(c, relayInfo); billingErr != nil {
			newAPIError = billingErr
			break
		}

		bodyStorage, bodyErr := common.GetBodyStorage(c)
		if bodyErr != nil {
			// Ensure consistent 413 for oversized bodies even when error occurs later (e.g., retry path)
			if common.IsRequestBodyTooLargeError(bodyErr) || errors.Is(bodyErr, common.ErrRequestBodyTooLarge) {
				newAPIError = types.NewErrorWithStatusCode(bodyErr, types.ErrorCodeReadRequestBodyFailed, http.StatusRequestEntityTooLarge, types.ErrOptionWithSkipRetry())
			} else {
				newAPIError = types.NewErrorWithStatusCode(bodyErr, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
			}
			break
		}
		c.Request.Body = io.NopCloser(bodyStorage)

		switch relayFormat {
		case types.RelayFormatOpenAIRealtime:
			newAPIError = relay.WssHelper(c, relayInfo)
		case types.RelayFormatClaude:
			newAPIError = relay.ClaudeHelper(c, relayInfo)
		case types.RelayFormatGemini:
			newAPIError = geminiRelayHandler(c, relayInfo)
		default:
			newAPIError = relayHandler(c, relayInfo)
		}

		// 真正打到上游的一次（选路阶段被本地规则跳过的轮次不算）。
		relayInfo.UpstreamAttempts++
		// 健康记录只记最终态（见下方终局写入），这里只留下这次尝试的渠道与耗时。
		lastAttemptChannel = channel
		lastAttemptDurationMS = int(time.Since(attemptStart).Milliseconds())

		if newAPIError == nil {
			service.MarkRequestPolicySuccess(c, relayInfo.StreamStatus)
			model.NoteChannelSuccess(channel.Id)
			// 这次尝试占下的在飞位按成功收尾：成功位入账、并发位归还。
			middleware.ReleaseGatewayRateLimitReservations(c, true)
			relayInfo.LastError = nil
			// 成功的这次就是终局：耗时取最后一次尝试。
			recordUserTraffic(relayInfo, channel, true, lastAttemptDurationMS, "", "")
			return
		}

		// 这次尝试真的打到了上游并失败：留一份不会被后续选路失败清掉的记录。
		lastUpstreamChannel = channel
		lastUpstreamError = newAPIError
		lastUpstreamDurationMS = lastAttemptDurationMS
		// 这次尝试到此结束：把它的在飞位当场还回去。重试会重新选渠道/账户并重新占位，
		// 不归还的话，一个重试三次的请求会在同一个桶里同时占三格。
		middleware.ReleaseGatewayRateLimitReservations(c, false)

		newAPIError = service.NormalizeViolationFeeError(newAPIError)
		relayInfo.LastError = newAPIError

		decision := service.DecideRelayRetry(c, newAPIError, common.RetryTimes-retryParam.GetRetry())
		budgetLeft := max(common.RetryTimes-retryParam.GetRetry(), 0)
		service.RecordPolicyFailure(c, channel.Id, newAPIError, decision, budgetLeft)
		// 中间尝试不落使用日志：终局那次才记一行（带 attempts），否则同一次请求会在
		// 使用日志里留下多行，把失败率读成尝试率。
		errorLogged = processChannelError(c, *types.NewChannelError(channel.Id, channel.Type, channel.Name, channel.ChannelInfo.IsMultiKey, common.GetContextKeyString(c, constant.ContextKeyChannelKey), channel.GetAutoBan()), newAPIError, relayInfo, decision.Action != "retry")
		if service.IsRateLimitRetryError(newAPIError) {
			// 连续被限流的渠道打个短冷却，别让后面的请求继续往同一堵墙上撞。
			model.NoteChannelRateLimited(channel.Id)
		}

		if decision.Action != "retry" {
			break
		}
		// 限流类失败先退避（指数 + 抖动）再试：上游刚让我们慢下来，立刻重试只会
		// 继续 429，单渠道模型更是三次连续撞同一堵墙。等不到就说明客户端已断开。
		if service.IsRateLimitRetryError(newAPIError) {
			wait, waited := service.SleepBeforeRateLimitRetryWithWait(c.Request.Context(), retryParam.GetRetry()+1)
			if !waited {
				logger.LogInfo(c, "客户端在限流退避期间断开，停止重试")
				break
			}
			service.RequestPolicy(c).NoteBackoff(wait)
		}
	}

	// 健康记录只记最终态：重试链路上的中间失败不再各自入账，避免污染模型健康页。
	// 终局失败带上重试次数，面板里仍能看出这条是重试过的。
	//
	// 本站闸门拒绝（限速 / 模型自动禁用 / 无可用渠道或账户）除外：请求根本没到上游，
	// 既不是渠道的病，也不是用户写错了请求 ⇒ 只写一条使用日志，健康度不动。
	if newAPIError != nil {
		if model.IsSystemRejectionError(newAPIError) {
			service.RecordSystemRejectLog(c, relayInfo, newAPIError, relayInfo.OriginModelName,
				common.GetContextKeyInt(c, constant.ContextKeyBlockedChannelId))
			// 闸门拒绝只是终局的最后一环：如果此前真的打到过上游且失败（502 → 重试 →
			// 期间渠道被自动禁用/进冷却 → 重试选不到渠道），那次上游失败仍要进健康度，
			// 否则渠道可用率会把这条失败漏掉。
			recordLastUpstreamFailure(relayInfo, lastUpstreamChannel, lastUpstreamError,
				lastUpstreamDurationMS, relayInfo.UpstreamAttempts)
		} else if lastAttemptChannel != nil {
			errMsg := newAPIError.Error()
			if retryParam.GetRetry() > 0 {
				errMsg = fmt.Sprintf("%s（重试 %d 次后仍失败）", errMsg, retryParam.GetRetry())
			}
			recordUserTraffic(relayInfo, lastAttemptChannel, false, lastAttemptDurationMS,
				errMsg, model.ClassifyRelayError(newAPIError))
		}
	}
	// 链尾兜底：判定为 retry 但重试预算已经用完（channel: 类错误不看预算），或者客户端在
	// 退避期间断开，都会让循环条件退出而最后一次尝试没落库 —— 那样这条失败请求在错误日志里
	// 一行都不剩。系统闸门拒绝与上下文超限各有自己的出口，不在这里重复写。
	if newAPIError != nil && !errorLogged && lastAttemptChannel != nil &&
		!model.IsSystemRejectionError(newAPIError) &&
		newAPIError.GetErrorCode() != types.ErrorCodeContextWindowExceeded {
		service.RecordChannelErrorLog(c, *types.NewChannelError(lastAttemptChannel.Id, lastAttemptChannel.Type,
			lastAttemptChannel.Name, lastAttemptChannel.ChannelInfo.IsMultiKey,
			common.GetContextKeyString(c, constant.ContextKeyChannelKey), lastAttemptChannel.GetAutoBan()),
			newAPIError, relayInfo)
	}
	// 上下文超限走的是配置性拒绝（不经过 processChannelError），使用日志里原本查不到。
	// 每次尝试都倒在选路阶段时 lastAttemptChannel 为 nil，所以不并进上面那个分支。
	if newAPIError != nil && newAPIError.GetErrorCode() == types.ErrorCodeContextWindowExceeded {
		recordContextWindowErrorLog(c, relayInfo, newAPIError, contextRejectChannelID)
	}

	useChannel := c.GetStringSlice("use_channel")
	if len(useChannel) > 1 {
		retryLogStr := fmt.Sprintf("重试：%s", strings.Trim(strings.Join(strings.Fields(fmt.Sprint(useChannel)), "->"), "[]"))
		logger.LogInfo(c, retryLogStr)
	}
}

// recordLastUpstreamFailure 终局是本站闸门拒绝时，把本次请求此前真实打到上游的那一次
// 失败补记进健康度。请求根本没打到过上游（选路阶段就被拒）时什么也不做。
func recordLastUpstreamFailure(relayInfo *relaycommon.RelayInfo, channel *model.Channel,
	upstreamErr *types.NewAPIError, durationMS, attempts int) {
	if !shouldBackfillUpstreamFailure(channel, upstreamErr, attempts) {
		return
	}
	errMsg := upstreamErr.Error()
	if attempts > 1 {
		errMsg = fmt.Sprintf("%s（第 %d 次尝试失败，随后请求被本站拦截）", errMsg, attempts)
	}
	recordUserTraffic(relayInfo, channel, false, durationMS, errMsg, model.ClassifyRelayError(upstreamErr))
}

// shouldBackfillUpstreamFailure 判断要不要补记上游失败：必须真的落到过一条渠道、
// 拿到过一条上游错误，且本次请求的上游尝试次数为正。
func shouldBackfillUpstreamFailure(channel *model.Channel, upstreamErr *types.NewAPIError, attempts int) bool {
	return channel != nil && upstreamErr != nil && attempts > 0
}

func writeRelayStreamError(c *gin.Context, format types.RelayFormat, apiError *types.NewAPIError) {
	// 心跳提交响应头后，最终错误继续通过同一个流返回。
	status, _ := common.GetContextKeyType[*relaycommon.StreamStatus](c, constant.ContextKeyResponseStreamStatus)
	if status == nil {
		status = relaycommon.NewStreamStatus()
		common.SetContextKey(c, constant.ContextKeyResponseStreamStatus, status)
	}
	status.MarkFailed(string(apiError.GetErrorCode()), string(apiError.GetErrorType()), apiError.StatusCode)
	upstreamURLs := common.UpstreamAddresses(c)
	if format == types.RelayFormatClaude {
		_ = helper.ClaudeData(c, dto.ClaudeResponse{Type: "error", Error: apiError.ToClaudeError(upstreamURLs...)})
		return
	}
	_ = helper.ObjectData(c, gin.H{"error": apiError.ToOpenAIError(upstreamURLs...)})
	helper.Done(c)
}

// CountClaudeTokens implements Anthropic's token-counting utility endpoint.
// It deliberately skips upstream generation and billing; callers use this
// endpoint to size prompts before creating a Message.
func CountClaudeTokens(c *gin.Context) {
	request, err := helper.GetAndValidateClaudeRequest(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"type": "error",
			"error": gin.H{
				"type":    "invalid_request_error",
				"message": common.MessageWithRequestId(err.Error(), c.GetString(common.RequestIdKey)),
			},
		})
		return
	}

	info := relaycommon.GenRelayInfoClaude(c, request)
	inputTokens, err := service.CountRequestToken(c, request.GetTokenCountMeta(), info)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"type": "error",
			"error": gin.H{
				"type":    "api_error",
				"message": common.MessageWithRequestId(err.Error(), c.GetString(common.RequestIdKey)),
			},
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{"input_tokens": inputTokens})
}

var upgrader = websocket.Upgrader{
	Subprotocols: []string{"realtime", "responses"}, // WS 握手支持的协议，如果有使用 Sec-WebSocket-Protocol，则必须在此声明对应的 Protocol
	CheckOrigin: func(r *http.Request) bool {
		return true // 允许跨域
	},
}

// probeGuardSmallRequestBodyBytes 给"补拼测活文本"留的请求体上限。
// 测活检测只判极短话术（归一化后 ≤ probe_guard_setting.max_prompt_chars，默认 32 字），
// 请求体超过这个量级的，文本必然超上限、判不出东西 —— 不值得为它再拼一次 CombineText。
const probeGuardSmallRequestBodyBytes = 2048

// probeGuardText 取本次请求交给测活检测的对话文本。
// 优先复用已算好的 CombineText；fast 路径（CountToken / 提示词敏感词 / 上下文窗校验都关）
// 下它是空的，此处按"请求体很小"补拼一次 —— 否则关掉 CountToken 后测活检测会静默不跑。
func probeGuardText(c *gin.Context, request dto.Request, meta *types.TokenCountMeta) string {
	if meta != nil && meta.CombineText != "" {
		return meta.CombineText
	}
	if request == nil || !common.RequestBodySizeWithin(c, probeGuardSmallRequestBodyBytes) {
		return ""
	}
	full := request.GetTokenCountMeta()
	if full == nil {
		return ""
	}
	return full.CombineText
}

func fastTokenCountMetaForPricing(request dto.Request) *types.TokenCountMeta {
	if request == nil {
		return &types.TokenCountMeta{}
	}
	meta := &types.TokenCountMeta{
		TokenType: types.TokenTypeTokenizer,
	}
	switch r := request.(type) {
	case *dto.GeneralOpenAIRequest:
		maxCompletionTokens := lo.FromPtrOr(r.MaxCompletionTokens, uint(0))
		maxTokens := lo.FromPtrOr(r.MaxTokens, uint(0))
		if maxCompletionTokens > maxTokens {
			meta.MaxTokens = int(maxCompletionTokens)
		} else {
			meta.MaxTokens = int(maxTokens)
		}
	case *dto.OpenAIResponsesRequest:
		meta.MaxTokens = int(lo.FromPtrOr(r.MaxOutputTokens, uint(0)))
	case *dto.ClaudeRequest:
		meta.MaxTokens = int(lo.FromPtr(r.MaxTokens))
	case *dto.ImageRequest:
		// Pricing for image requests depends on ImagePriceRatio; safe to compute even when CountToken is disabled.
		return r.GetTokenCountMeta()
	default:
		// Best-effort: leave CombineText empty to avoid large allocations.
	}
	return meta
}

// recordNoChannelErrorLog 选不到渠道时写一条 type=5 错误日志（受 RECORD_NO_CHANNEL_ERROR_LOG
// 控制，默认开）。这类失败原先只存在于模型健康记录与客户端响应里，使用日志里查不到；
// 一次请求至多一条 —— 返回的错误带 SkipRetry，当轮重试即终止。
func recordNoChannelErrorLog(c *gin.Context, apiErr *types.NewAPIError, relayInfo *relaycommon.RelayInfo) {
	if !constant.RecordNoChannelErrorLog || c == nil || apiErr == nil || relayInfo == nil {
		return
	}
	// 上下文超限的终局日志由 recordContextWindowErrorLog 统一写（且带被拒渠道），
	// 这里跳过，避免同一请求落两条一模一样的 type=5。
	if apiErr.GetErrorCode() == types.ErrorCodeContextWindowExceeded {
		return
	}
	other := model.NewLogOther()
	// 走统一入口：带上 request_path 与整条请求策略（含"哪几次渠道被上下文拒掉"）。
	service.AppendRelayLogAdminInfo(c, relayInfo, other)
	other.SetPublic("error_type", apiErr.GetErrorType())
	other.SetPublic("error_code", apiErr.GetErrorCode())
	other.SetPublic("status_code", apiErr.StatusCode)
	other.SetPublic("no_channel_selected", true)
	// 选不到渠道是选路结论，与内容无关；但错误本身若是上游内容拒绝，仍要进分析。
	service.MarkErrorLogAnalysisScope(other, apiErr)
	model.RecordErrorLog(c, relayInfo.UserId, 0, relayInfo.OriginModelName,
		c.GetString("token_name"), apiErr.MaskSensitiveErrorWithStatusCode(),
		relayInfo.TokenId, 0, relayInfo.IsStream, c.GetString("group"), other)
}

// recordContextWindowErrorLog 上下文超限（配置性拒绝）时写一条 type=5 错误日志，受
// RECORD_CONTEXT_WINDOW_ERROR_LOG 控制、默认开。这类失败不调 processChannelError，
// 原先只在模型健康记录里留痕，使用日志里查不到"谁在持续发超长请求"。
// channelID 为最后一个被渠道级校验拒绝的渠道；模型级校验发生在选渠道前，传 0。
func recordContextWindowErrorLog(c *gin.Context, relayInfo *relaycommon.RelayInfo, apiErr *types.NewAPIError, channelID int) {
	if !constant.RecordContextWindowErrorLog || c == nil || apiErr == nil || relayInfo == nil {
		return
	}
	other := model.NewLogOther()
	// 走统一入口：带上 request_path 与整条请求策略（含"哪几次渠道被上下文拒掉"）。
	service.AppendRelayLogAdminInfo(c, relayInfo, other)
	other.SetPublic("error_code", apiErr.GetErrorCode())
	other.SetPublic("status_code", apiErr.StatusCode)
	other.SetPublic("context_window_exceeded", true)
	other.SetPublic(service.MarkerAnalysisExemptKey, true)
	model.RecordErrorLog(c, relayInfo.UserId, channelID, relayInfo.OriginModelName,
		c.GetString("token_name"), apiErr.MaskSensitiveErrorWithStatusCode(),
		relayInfo.TokenId, 0, relayInfo.IsStream, c.GetString("group"), other)
}

// noChannelSelectedError 选不到渠道时的终局错误。手上有真实的上游错误
// （info.LastError）时让它当主句：模型健康页与客户端读的都是这条消息，只报
// "可用渠道不存在"会把上游的限流/报错盖住，让整个模型看起来全挂。错误码与
// 状态码沿用真错（上游 429 就回 429），"选不到渠道"降为后缀说明并保留跳过重试。
func noChannelSelectedError(c *gin.Context, apiErr *types.NewAPIError, info *relaycommon.RelayInfo) *types.NewAPIError {
	relayErr := buildNoChannelSelectedError(apiErr, info)
	recordNoChannelErrorLog(c, relayErr, info)
	return relayErr
}

// buildNoChannelSelectedError 只组错误本身；日志副作用在 noChannelSelectedError 里。
func buildNoChannelSelectedError(apiErr *types.NewAPIError, info *relaycommon.RelayInfo) *types.NewAPIError {
	if apiErr == nil || info == nil || info.LastError == nil {
		return apiErr
	}
	prev := info.LastError
	prevMsg := strings.TrimSpace(prev.Error())
	if prevMsg == "" {
		return apiErr
	}
	code, status := prev.GetErrorCode(), prev.StatusCode
	if code == "" || status == 0 {
		code, status = apiErr.GetErrorCode(), apiErr.StatusCode
	}
	return types.NewErrorWithStatusCode(fmt.Errorf("%s（已无可用渠道）", prevMsg), code, status, types.ErrOptionWithSkipRetry())
}

func getChannel(c *gin.Context, info *relaycommon.RelayInfo, retryParam *service.RetryParam) (*model.Channel, *types.NewAPIError) {
	if info.ChannelMeta == nil {
		autoBan := c.GetBool("auto_ban")
		autoBanInt := 1
		if !autoBan {
			autoBanInt = 0
		}
		channel := &model.Channel{
			Id:      c.GetInt("channel_id"),
			Type:    c.GetInt("channel_type"),
			Name:    c.GetString("channel_name"),
			AutoBan: &autoBanInt,
		}
		// 该分支从 gin context 重建渠道（distributor 已提前选路），缺少渠道级
		// 模型设置（禁用/上下文覆盖）。加载后渠道级 context_window 校验才能生效。
		_ = channel.LoadModelSettings()
		service.RequestPolicy(c).BeginAttempt(c, channel, info.UsingGroup)
		return channel, nil
	}
	channel, selectGroup, err := service.CacheGetRandomSatisfiedChannel(retryParam)
	if err != nil {
		return nil, noChannelSelectedError(c, types.NewError(fmt.Errorf("获取分组 %s 下模型 %s 的可用渠道失败（retry）: %s", selectGroup, info.OriginModelName, err.Error()), types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry()), info)
	}
	if channel == nil {
		return nil, noChannelSelectedError(c, types.NewError(fmt.Errorf("分组 %s 下模型 %s 的可用渠道不存在（retry）", selectGroup, info.OriginModelName), types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry()), info)
	}

	info.PriceData.GroupRatioInfo = helper.HandleGroupRatio(c, info)

	newAPIError := middleware.SetupContextForSelectedChannel(c, channel, info.OriginModelName)
	// 先选路再记 attempt：事件要带上这次实际用到的账户（context 由 SetupContext 写入）。
	service.RequestPolicy(c).BeginAttempt(c, channel, selectGroup)
	if newAPIError != nil {
		return nil, newAPIError
	}
	return channel, nil
}

// recordPreConsumeErrorLog 预扣费失败(余额/订阅/配额不足)时写一条 type=5 错误日志。
// 预扣费失败发生在选渠道之前，不经过 processChannelError 的错误日志路径，且错误带
// NoRecordErrorLog 标记（billing_session.go），使用日志里原本完全看不到"余额不足"这类
// 被拒原因。受独立开关 RECORD_PRE_CONSUME_ERROR_LOG 控制（默认关）：这类高频预期错误
// 会刷日志，仅需要审计"谁在持续额度不足"的部署才开启。与对话记录的 403 留存互补——
// 对话记录证明"请求发过"，错误日志在"使用日志"页可见被拒原因。不触发标记词分析
// （"余额不足"不含违规特征，喂分析模型只会产出噪音建议）。
func recordPreConsumeErrorLog(c *gin.Context, relayInfo *relaycommon.RelayInfo, apiErr *types.NewAPIError) {
	if !constant.RecordPreConsumeErrorLog || relayInfo == nil || apiErr == nil {
		return
	}
	other := model.NewLogOther()
	if c.Request != nil && c.Request.URL != nil {
		other.SetPublic("request_path", c.Request.URL.Path)
	}
	other.SetPublic("error_type", apiErr.GetErrorType())
	other.SetPublic("error_code", apiErr.GetErrorCode())
	other.SetPublic("status_code", apiErr.StatusCode)
	other.SetPublic("pre_consume_failed", true)
	other.SetPublic(service.MarkerAnalysisExemptKey, true)
	model.RecordErrorLog(c, relayInfo.UserId, 0, relayInfo.OriginModelName,
		c.GetString("token_name"), apiErr.MaskSensitiveErrorWithStatusCode(),
		relayInfo.TokenId, 0, relayInfo.IsStream, c.GetString("group"), other)
}

func processChannelError(c *gin.Context, channelError types.ChannelError, err *types.NewAPIError, relayInfo *relaycommon.RelayInfo, recordErrorLog bool) bool {
	return service.ProcessChannelError(c, channelError, err, relayInfo, recordErrorLog)
}

func RelayMidjourney(c *gin.Context) {
	policy := service.RequestPolicy(c)
	defer func() {
		if policy.Attempts > 0 && !policy.Successful {
			service.RecordRequestPolicyTermination(c, types.NewErrorWithStatusCode(errors.New("Midjourney submission failed"), types.ErrorCodeBadResponseStatusCode, http.StatusBadGateway, types.ErrOptionWithSkipRetry()))
		}
	}()
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatMjProxy, nil, nil)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"description": fmt.Sprintf("failed to generate relay info: %s", err.Error()),
			"type":        "upstream_error",
			"code":        4,
		})
		return
	}

	var mjErr *taskdto.MidjourneyResponse
	switch relayInfo.RelayMode {
	case relayconstant.RelayModeMidjourneyNotify:
		mjErr = relay.RelayMidjourneyNotify(c)
	case relayconstant.RelayModeMidjourneyTaskFetch, relayconstant.RelayModeMidjourneyTaskFetchByCondition:
		mjErr = relay.RelayMidjourneyTask(c, relayInfo.RelayMode)
	case relayconstant.RelayModeMidjourneyTaskImageSeed:
		mjErr = relay.RelayMidjourneyTaskImageSeed(c)
	case relayconstant.RelayModeSwapFace:
		mjErr = relay.RelaySwapFace(c, relayInfo)
	default:
		mjErr = relay.RelayMidjourneySubmit(c, relayInfo)
	}
	//err = relayMidjourneySubmit(c, relayMode)
	log.Println(mjErr)
	if mjErr != nil {
		policy.Successful = false
		statusCode := http.StatusBadRequest
		if mjErr.Code == 30 {
			mjErr.Result = "当前分组负载已饱和，请稍后再试，或升级账户以提升服务质量。"
			statusCode = http.StatusTooManyRequests
		}
		c.JSON(statusCode, gin.H{
			"description": fmt.Sprintf("%s %s", mjErr.Description, mjErr.Result),
			"type":        "upstream_error",
			"code":        mjErr.Code,
		})
		channelId := c.GetInt("channel_id")
		logger.LogError(c, fmt.Sprintf("relay error (channel #%d, status code %d): %s", channelId, statusCode, fmt.Sprintf("%s %s", mjErr.Description, mjErr.Result)))
	}
}

func RelayNotImplemented(c *gin.Context) {
	err := types.OpenAIError{
		Message: "API not implemented",
		Type:    "new_api_error",
		Param:   "",
		Code:    "api_not_implemented",
	}
	c.JSON(http.StatusNotImplemented, gin.H{
		"error": err,
	})
}

func RelayNotFound(c *gin.Context) {
	// The web fallback may already have applied static-asset cache headers.
	// A missing API or asset can appear after an upgrade; never cache its 404.
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate, private, max-age=0")
	c.Header("Pragma", "no-cache")
	c.Header("Expires", "0")
	err := types.OpenAIError{
		Message: fmt.Sprintf("Invalid URL (%s %s)", c.Request.Method, c.Request.URL.Path),
		Type:    "invalid_request_error",
		Param:   "",
		Code:    "",
	}
	c.JSON(http.StatusNotFound, gin.H{
		"error": err,
	})
}

// RelayTaskPluginEndpoint keeps unclaimed shared-endpoint traffic on its
// existing handler while claimed requests enter the generation-pinned
// host-owned protocol bridge.
func RelayTaskPluginEndpoint(c *gin.Context, fallback gin.HandlerFunc) {
	pinnedValue, exists := c.Get(pluginruntime.ContextKeyPinnedEndpoint)
	if !exists {
		fallback(c)
		return
	}
	pinned, ok := pinnedValue.(pluginruntime.PinnedEndpoint)
	if !ok || pinned.Plugin == nil || pinned.Generation == nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": gin.H{
				"message": "Task protocol request failed",
				"type":    "new_api_error",
				"code":    "task_protocol_error",
			},
		})
		return
	}
	switch pinned.Protocol {
	case "openai_responses":
		serveTaskPluginProtocol(c, pinned, defaultPluginProtocolBridgeDeps())
	case pluginruntime.ProtocolOpenAIImage:
		serveTaskPluginImageProtocol(c, pinned, defaultPluginProtocolBridgeDeps())
	default:
		fallback(c)
	}
}

func RelayTaskFetch(c *gin.Context) {
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatTask, nil, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, &taskdto.TaskError{
			Code:       "gen_relay_info_failed",
			Message:    err.Error(),
			StatusCode: http.StatusInternalServerError,
		})
		return
	}
	if taskErr := relay.RelayTaskFetch(c, relayInfo.RelayMode); taskErr != nil {
		respondTaskError(c, taskErr)
	}
}

type taskSubmissionOutcome struct {
	Result    *relay.TaskSubmitResult
	Task      *model.Task
	RelayInfo *relaycommon.RelayInfo
}

func RelayTask(c *gin.Context) {
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatTask, nil, nil)
	if err != nil {
		respondTaskSubmissionError(c, &taskdto.TaskError{
			Code:       "gen_relay_info_failed",
			Message:    err.Error(),
			StatusCode: http.StatusInternalServerError,
		})
		return
	}
	if action := c.GetString("task_action"); action != "" {
		relayInfo.Action = action
	}

	if taskErr := relay.ResolveOriginTask(c, relayInfo); taskErr != nil {
		respondTaskSubmissionError(c, taskErr)
		return
	}
	if taskErr := relay.ApplyOriginTaskAffinity(c, relayInfo); taskErr != nil {
		respondTaskSubmissionError(c, taskErr)
		return
	}

	outcome, taskErr := executeTaskSubmission(c, relayInfo)
	if taskErr != nil {
		respondTaskSubmissionError(c, taskErr)
		return
	}
	presentTaskSubmission(c, outcome)
}

// executeTaskSubmission owns the retry, billing, and persistence lifecycle.
// It deliberately performs no client response writes so JSON and protocol
// presenters share the same durable task barrier. Its cancellation semantics
// come from c.Request.Context: native task endpoints use the client context,
// while the Responses bridge supplies an independently bounded context.
func executeTaskSubmission(c *gin.Context, relayInfo *relaycommon.RelayInfo) (*taskSubmissionOutcome, *taskdto.TaskError) {
	return executeTaskSubmissionWith(c, relayInfo, relay.RelayTaskSubmit)
}

type taskSubmitAttempt func(*gin.Context, *relaycommon.RelayInfo) (*relay.TaskSubmitResult, *taskdto.TaskError)

func executeTaskSubmissionWith(
	c *gin.Context,
	relayInfo *relaycommon.RelayInfo,
	submit taskSubmitAttempt,
) (*taskSubmissionOutcome, *taskdto.TaskError) {
	policy := service.RequestPolicy(c)
	diagnostics := newTaskPluginSubmitDiagnostics(c)
	diagnostics.start(relayInfo)
	var result *relay.TaskSubmitResult
	var taskErr *taskdto.TaskError
	durable := false
	stage := "start"
	defer func() {
		if !durable && relayInfo.Billing != nil {
			diagnostics.refund(stage)
			relayInfo.Billing.Refund(c)
		}
	}()
	stage = "before_attempt"
	if requestErr := c.Request.Context().Err(); requestErr != nil {
		diagnostics.cancelled("before_attempt", 0)
		return nil, service.TaskErrorWrapperLocal(requestErr, "request_cancelled", http.StatusRequestTimeout)
	}

	retryParam := &service.RetryParam{
		Ctx:         c,
		TokenGroup:  relayInfo.TokenGroup,
		ModelName:   relayInfo.OriginModelName,
		RequestPath: c.Request.URL.Path,
		Retry:       common.GetPointer(0),
	}

	for ; retryParam.GetRetry() <= common.RetryTimes; retryParam.IncreaseRetry() {
		stage = "select_channel"
		if requestErr := c.Request.Context().Err(); requestErr != nil {
			diagnostics.cancelled("before_attempt", retryParam.GetRetry()+1)
			taskErr = service.TaskErrorWrapperLocal(requestErr, "request_cancelled", http.StatusRequestTimeout)
			break
		}
		var channel *model.Channel

		if lockedCh, ok := relayInfo.LockedChannel.(*model.Channel); ok && lockedCh != nil {
			channel = lockedCh
			if retryParam.GetRetry() > 0 {
				if setupErr := middleware.SetupContextForSelectedChannel(c, channel, relayInfo.OriginModelName); setupErr != nil {
					taskErr = service.TaskErrorWrapperLocal(setupErr.Err, "setup_locked_channel_failed", http.StatusInternalServerError)
					break
				}
			}
			// 选路（含账户）之后才记 attempt：事件要带上这次实际打到的账户。
			policy.BeginAttempt(c, channel, relayInfo.UsingGroup)
		} else {
			var channelErr *types.NewAPIError
			channel, channelErr = getChannel(c, relayInfo, retryParam)
			if channelErr != nil {
				// 同主循环：渠道桶限速换个渠道再来，用户侧桶当轮终止。
				if channelErr.GetErrorCode() == types.ErrorCodeRateLimitExceeded &&
					!types.IsSkipRetryError(channelErr) && retryParam.GetRetry() < common.RetryTimes {
					if blocked := common.GetContextKeyInt(c, constant.ContextKeyBlockedChannelId); blocked > 0 {
						service.AppendUsedChannel(c, blocked)
					}
					logger.LogInfo(c, fmt.Sprintf("换渠道重试（限速）：%s", channelErr.Error()))
					continue
				}
				logger.LogError(c, channelErr.Error())
				taskErr = service.TaskErrorWrapperLocal(channelErr.Err, "get_channel_failed", channelErr.StatusCode)
				break
			}
		}
		relayInfo.RetryIndex = retryParam.GetRetry()
		diagnostics.attempt(retryParam.GetRetry()+1, channel, relayInfo.LockedChannel != nil)

		service.AppendUsedChannel(c, channel.Id)
		bodyStorage, bodyErr := common.GetBodyStorage(c)
		if bodyErr != nil {
			stage = "read_body"
			if common.IsRequestBodyTooLargeError(bodyErr) || errors.Is(bodyErr, common.ErrRequestBodyTooLarge) {
				taskErr = service.TaskErrorWrapperLocal(bodyErr, "read_request_body_failed", http.StatusRequestEntityTooLarge)
			} else {
				taskErr = service.TaskErrorWrapperLocal(bodyErr, "read_request_body_failed", http.StatusBadRequest)
			}
			break
		}
		c.Request.Body = io.NopCloser(bodyStorage)

		stage = "submit"
		result, taskErr = submit(c, relayInfo)
		// 本地失败（参数/配额/取消）没有打到上游，不算一次尝试。
		if taskErr == nil || !taskErr.LocalError {
			relayInfo.UpstreamAttempts++
		}
		if requestErr := c.Request.Context().Err(); requestErr != nil {
			diagnostics.cancelled("after_submit", retryParam.GetRetry()+1)
			taskErr = service.TaskErrorWrapperLocal(requestErr, "request_cancelled", http.StatusRequestTimeout)
			break
		}
		if taskErr == nil {
			model.NoteChannelSuccess(channel.Id)
			middleware.ReleaseGatewayRateLimitReservations(c, true)
			diagnostics.attemptSucceeded(retryParam.GetRetry()+1, result)
			break
		}

		taskAPIError := taskSubmissionAPIError(taskErr)
		relayInfo.LastError = taskAPIError
		// 这次尝试的占位当场归还，重试时重新占（与主链路同口径）。
		middleware.ReleaseGatewayRateLimitReservations(c, false)
		decision := decideTaskRetry(c, taskErr, common.RetryTimes-retryParam.GetRetry())
		service.RecordPolicyFailure(c, channel.Id, taskAPIError, decision)
		if !taskErr.LocalError {
			processChannelError(c,
				*types.NewChannelError(channel.Id, channel.Type, channel.Name, channel.ChannelInfo.IsMultiKey,
					common.GetContextKeyString(c, constant.ContextKeyChannelKey), channel.GetAutoBan()),
				taskAPIError,
				relayInfo,
				decision.Action != "retry")
		}

		if service.IsRateLimitRetryError(taskAPIError) {
			model.NoteChannelRateLimited(channel.Id)
		}
		willRetry := decision.Action == "retry"
		diagnostics.attemptFailed(retryParam.GetRetry()+1, channel, taskErr, willRetry)
		if !willRetry {
			break
		}
	}

	useChannel := c.GetStringSlice("use_channel")
	if len(useChannel) > 1 {
		retryLogStr := fmt.Sprintf("重试：%s", strings.Trim(strings.Join(strings.Fields(fmt.Sprint(useChannel)), "->"), "[]"))
		logger.LogInfo(c, retryLogStr)
	}

	if taskErr != nil {
		diagnostics.failed(stage, "task_error", taskErr, false)
		return nil, taskErr
	}
	if result == nil {
		taskErr = service.TaskErrorWrapperLocal(errors.New("task submission returned no result"), "task_submit_failed", http.StatusInternalServerError)
		diagnostics.failed("submit", "missing_result", taskErr, false)
		return nil, taskErr
	}
	if requestErr := c.Request.Context().Err(); requestErr != nil {
		diagnostics.cancelled("before_reserve", retryParam.GetRetry()+1)
		return nil, service.TaskErrorWrapperLocal(requestErr, "request_cancelled", http.StatusRequestTimeout)
	}

	// Reserve any submit-time upward billing adjustment before persistence.
	// This keeps insertion failures fully refundable while ensuring settlement
	// after the barrier normally has a zero positive delta.
	if relayInfo.Billing != nil {
		stage = "reserve"
		diagnostics.reserve("reserve_start", result.Quota)
		if reserveErr := relayInfo.Billing.Reserve(result.Quota); reserveErr != nil {
			common.SysError("reserve adjusted task billing error: " + reserveErr.Error())
			taskErr = service.TaskErrorWrapperLocal(errors.New("insufficient quota for adjusted task cost"), string(types.ErrorCodeInsufficientUserQuota), http.StatusForbidden)
			diagnostics.failed("reserve", "insufficient_quota", taskErr, false)
			return nil, taskErr
		}
		diagnostics.reserve("reserve_complete", result.Quota)
	}
	if requestErr := c.Request.Context().Err(); requestErr != nil {
		diagnostics.cancelled("before_insert", retryParam.GetRetry()+1)
		return nil, service.TaskErrorWrapperLocal(requestErr, "request_cancelled", http.StatusRequestTimeout)
	}

	stage = "insert"
	task := model.InitTask(result.Platform, relayInfo)
	task.PrivateData.Execution = service.TaskExecutionSnapshotFromContext(c)
	task.PrivateData.UpstreamTaskID = result.UpstreamTaskID
	task.PrivateData.BillingSource = relayInfo.BillingSource
	task.PrivateData.SubscriptionId = relayInfo.SubscriptionId
	task.PrivateData.TokenId = relayInfo.TokenId
	task.PrivateData.NodeName = common.NodeName
	task.PrivateData.BillingContext = &model.TaskBillingContext{
		ModelPrice:      relayInfo.PriceData.ModelPrice,
		GroupRatio:      relayInfo.PriceData.GroupRatioInfo.GroupRatio,
		ModelRatio:      relayInfo.PriceData.ModelRatio,
		OtherRatios:     relayInfo.PriceData.OtherRatios(),
		OriginModelName: relayInfo.OriginModelName,
		PerCallBilling:  common.StringsContains(constant.TaskPricePatches, relayInfo.OriginModelName) || relayInfo.PriceData.UsePrice,
		TieredSnapshot:  relayInfo.TieredBillingSnapshot,
	}
	task.Quota = result.Quota
	task.Data = result.TaskData
	if len(result.PluginState) > 0 {
		task.PrivateData.PluginState = result.PluginState
	}
	task.Action = relayInfo.Action
	if immediate := result.Immediate; immediate != nil {
		task.Status = model.TaskStatus(immediate.Status)
		task.Progress = immediate.Progress
		if immediate.Status == model.TaskStatusSuccess || immediate.Status == model.TaskStatusFailure {
			task.FinishTime = time.Now().Unix()
		}
		if immediate.Status == model.TaskStatusFailure {
			task.FailReason = immediate.Reason
		}
		if immediate.Url != "" {
			task.PrivateData.ResultURL = immediate.Url
		} else if immediate.Status == model.TaskStatusSuccess {
			task.PrivateData.ResultURL = taskcommon.BuildProxyURL(task.TaskID)
		}
	}
	// A native submit route may declare retainResult: false. It applies only
	// to immediate terminal results: the client receives the complete response
	// once, the upstream snapshot is never persisted, and the task is not
	// retrievable afterwards. An asynchronous result on such a route keeps its
	// snapshot because polling and retrieval need it. The OpenAI Images
	// protocol delivers its images inline in the same HTTP response, so its
	// immediate results follow the same rule; an asynchronous image task is
	// expected there and is polled inside the request.
	var insertOmits []string
	immediateTerminal := result.Immediate != nil && (result.Immediate.Status == model.TaskStatusSuccess || result.Immediate.Status == model.TaskStatusFailure)
	if pinnedValue, exists := c.Get(pluginruntime.ContextKeyPinnedRoute); exists {
		pinned, ok := pinnedValue.(pluginruntime.PinnedRoute)
		if ok && pinned.Route.RetainResult != nil && !*pinned.Route.RetainResult {
			if immediateTerminal {
				task.PrivateData.ResultDiscarded = true
				insertOmits = append(insertOmits, "data")
			} else {
				logger.LogWarn(c, fmt.Sprintf("task plugin route %s %s declares retainResult: false but returned an asynchronous result; retaining task %s", pinned.Route.Method, pinned.Route.Path, task.TaskID))
			}
		}
	}
	if pinnedValue, exists := c.Get(pluginruntime.ContextKeyPinnedEndpoint); exists && immediateTerminal {
		if pinned, ok := pinnedValue.(pluginruntime.PinnedEndpoint); ok && pinned.Protocol == pluginruntime.ProtocolOpenAIImage {
			task.PrivateData.ResultDiscarded = true
			insertOmits = append(insertOmits, "data")
		}
	}
	diagnostics.insertStart(task)
	if insertErr := task.InsertWithContext(c.Request.Context(), insertOmits...); insertErr != nil {
		common.SysError("insert task error: " + insertErr.Error())
		taskErr = service.TaskErrorWrapperLocal(errors.New("failed to persist task"), "task_insert_failed", http.StatusInternalServerError)
		diagnostics.failed("insert", "database_error", taskErr, false)
		return nil, taskErr
	}
	durable = true
	stage = "settle"
	diagnostics.durable(task)
	diagnostics.settleStart(task, result.Quota)

	if settleErr := service.SettleBilling(c, relayInfo, result.Quota); settleErr != nil {
		common.SysError("settle task billing error: " + settleErr.Error())
		taskErr = service.TaskErrorWrapperLocal(errors.New("failed to settle task billing"), "task_billing_settlement_failed", http.StatusInternalServerError)
		diagnostics.failed("settle", "billing_error", taskErr, true)
		return nil, taskErr
	}
	if task.Status != model.TaskStatusFailure {
		service.MarkRequestPolicySuccess(c, nil)
	} else {
		policy.AddEvent(service.PolicyEvent{Decision: service.PolicyDecision{Action: "stop", Reason: "task_failed", Source: "upstream"}})
	}
	service.LogTaskConsumption(c, relayInfo, task)
	diagnostics.complete(task, result.Quota)

	return &taskSubmissionOutcome{Result: result, Task: task, RelayInfo: relayInfo}, nil
}

func presentTaskSubmission(c *gin.Context, outcome *taskSubmissionOutcome) {
	diagnostics := newTaskPluginSubmitDiagnostics(c)
	otherRatios := outcome.RelayInfo.PriceData.OtherRatios()
	if otherRatios == nil {
		otherRatios = map[string]float64{}
	}
	if ratiosJSON, err := common.Marshal(otherRatios); err == nil {
		c.Header("X-New-Api-Other-Ratios", string(ratiosJSON))
	}
	if pinnedValue, exists := c.Get(pluginruntime.ContextKeyPinnedRoute); exists {
		if pinned, ok := pinnedValue.(pluginruntime.PinnedRoute); ok && pinned.Plugin != nil && pinned.Route.Render != "" {
			view, err := service.BuildTaskPluginView(outcome.Task)
			requestValue, _ := c.Get(pluginruntime.ContextKeyRouteRequest)
			requestContext, _ := requestValue.(pluginruntime.RouteRequestContext)
			if err == nil {
				viewValue, valueErr := taskPluginProtocolJSONValue(view)
				if valueErr == nil {
					if body, callErr := pinned.Plugin.Engine.CallPath(c.Request.Context(), "native", []string{pinned.Route.Render}, requestContext.JSValue(), viewValue); callErr == nil {
						diagnostics.present(outcome.Task, "native_presenter")
						c.JSON(http.StatusOK, body)
						return
					} else {
						logger.LogError(c, "task plugin native submit presenter failed: "+callErr.Error())
					}
				} else {
					logger.LogError(c, "encode task plugin native submit view failed: "+valueErr.Error())
				}
			} else {
				logger.LogError(c, "build task plugin native submit view failed: "+err.Error())
			}
		}
	}
	if pinnedValue, exists := c.Get(pluginruntime.ContextKeyPinnedEndpoint); exists {
		if pinned, ok := pinnedValue.(pluginruntime.PinnedEndpoint); ok && pinned.Protocol == "openai_video" && pinned.Operation.Name == "create" {
			diagnostics.present(outcome.Task, "openai_video_create")
			c.JSON(http.StatusOK, outcome.Task.ToOpenAIVideo())
			return
		}
	}
	createdAt := outcome.Task.CreatedAt
	if createdAt == 0 {
		createdAt = outcome.Task.SubmitTime
	}
	diagnostics.present(outcome.Task, "host_fallback")
	c.JSON(http.StatusOK, map[string]any{
		"id":         outcome.Task.TaskID,
		"task_id":    outcome.Task.TaskID,
		"status":     "queued",
		"model":      outcome.RelayInfo.OriginModelName,
		"created_at": createdAt,
	})
}

func respondTaskSubmissionError(c *gin.Context, taskErr *taskdto.TaskError) {
	service.RecordRequestPolicyTermination(c, taskSubmissionAPIError(taskErr))
	newTaskPluginSubmitDiagnostics(c).presentError(taskErr)
	if middleware.RespondTaskPluginError(c, taskErr) {
		return
	}
	respondTaskError(c, taskErr)
}

// respondTaskError 统一输出 Task 错误响应（含 429 限流提示改写）
func respondTaskError(c *gin.Context, taskErr *taskdto.TaskError) {
	if taskErr.StatusCode == http.StatusTooManyRequests {
		taskErr.Message = "当前分组上游负载已饱和，请稍后再试"
	}
	c.JSON(taskErr.StatusCode, taskErr)
}

// taskSubmissionAPIError adapts a task error for the shared relay error paths.
// TaskError.Error is nil for many local rejections, so fall back to the message.
func taskSubmissionAPIError(taskErr *taskdto.TaskError) *types.NewAPIError {
	err := taskErr.Error
	if err == nil {
		err = errors.New(taskErr.Message)
	}
	return types.NewOpenAIError(err, types.ErrorCodeBadResponseStatusCode, taskErr.StatusCode)
}

// decideTaskRetry is the single retry decision for task submissions. The
// reason is recorded in the request policy decision events of the log details.
func decideTaskRetry(c *gin.Context, taskErr *taskdto.TaskError, retryTimes int) service.PolicyDecision {
	stop := service.PolicyDecision{Action: "stop", Source: "system"}
	retry := service.PolicyDecision{Action: "retry", Reason: "retry_status_matched", Source: "system"}
	switch {
	case taskErr == nil:
		stop.Reason = "request_completed"
	case taskErr.NoRetry:
		stop.Reason = "task_accepted"
	case service.ShouldSkipRetryAfterChannelAffinityFailure(c):
		stop.Reason, stop.Source = "strict_session", "session_rule"
		if source := service.RequestPolicy(c).SessionModeSource; source != "" {
			stop.Source = source
		}
	case retryTimes <= 0:
		stop.Reason, stop.Source = "attempt_budget_exhausted", "global"
	case service.GetChannelConstraints(c).SuppressesRetry():
		stop.Reason, stop.Source = "pinned_channel", "channel_constraint"
	case service.ChannelRetryExcluded(c, taskErr.StatusCode):
		// 渠道级重试里被消去的状态码：该渠道上永不重试（任务链路同样遵守消去）。
		stop.Reason, stop.Source = "channel_retry_excluded", "channel"
	case taskErr.StatusCode == http.StatusTooManyRequests, taskErr.StatusCode == 307:
		return retry
	case taskErr.StatusCode/100 == 5:
		// 超时不重试
		if operation_setting.IsAlwaysSkipRetryStatusCode(taskErr.StatusCode) {
			stop.Reason = "system_retry_exclusion"
			break
		}
		return retry
	case taskErr.StatusCode == http.StatusBadRequest, taskErr.StatusCode == 408:
		// azure处理超时不重试
		stop.Reason = "status_not_retryable"
	case taskErr.LocalError:
		stop.Reason = "local_rejection"
	case taskErr.StatusCode/100 == 2:
		stop.Reason = "system_retry_exclusion"
	default:
		return retry
	}
	return stop
}

// userTrafficPerfSamples 从请求终态的 relayInfo 里取健康页要的两个性能样本：
// 流式首字耗时（只对真的发过流式响应的请求有意义）与输出 token 数（结算时回填）。
// 拿不到就返回 nil——聚合侧把 NULL 当"没有样本"，不能用 0 冒充。
func userTrafficPerfSamples(info *relaycommon.RelayInfo) (*int, *int) {
	if info == nil {
		return nil, nil
	}
	var ttftMs *int
	if info.IsStream && info.HasSendResponse() {
		value := int(info.FirstResponseTime.Sub(info.StartTime).Milliseconds())
		if value > 0 {
			ttftMs = &value
		}
	}
	var outputTokens *int
	if tokens := int(info.PerformanceOutputTokens); tokens > 0 {
		outputTokens = &tokens
	}
	return ttftMs, outputTokens
}
