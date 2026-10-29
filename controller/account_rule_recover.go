// @muw-owned
package controller

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
)

// 手动规则停用的账户：定期探测，通了就恢复。
//
// 为什么需要主动探测：规则命中停的是【账户】（额度/凭证是账户属性），而账户一旦
// 不可用就不会再被选路选中 —— 不会再有请求去打它，"等下一次请求自然恢复"这条路
// 是不通的。所以只能反过来探：借它的一条绑定渠道发一次最小请求，通了就放回去。
//
// 探测本身复用渠道测活的那套（testChannel），不另造轮子。
const (
	// accountRuleRecoverTick 任务轮询节拍：只判断"到点没到点"，真正间隔按账户算。
	accountRuleRecoverTick = time.Minute
	// accountRuleRecoverBatch 单轮扫描账户上限（SQL 已按规则原因过滤，不会饿死后排）。
	accountRuleRecoverBatch = 200
	// accountRuleRecoverDefaultMin 账户没配 probe_interval_min 时的默认间隔（分钟），
	// 可用 MUW_ACCOUNT_PROBE_DEFAULT_MIN 覆盖。
	accountRuleRecoverDefaultMin = 10
	// accountRuleRecoverMaxIntervalMin 硬上限（7 天），防止配成"等于不探"。
	accountRuleRecoverMaxIntervalMin = 7 * 24 * 60
)

// accountProbeHandler 停用账户的恢复探测，跑在系统任务框架里：调度器每分钟建一行，
// 真正的间隔按账户 setting.probe_interval_min 判到点（见 runAccountRuleRecoverOnce）。
// 每任务超时 + 失锁清理保证它卡住时不会永久占住这个类型 —— 这正是它当初被从框架里
// 摘出去的原因，问题（无超时）修好后搬回来。
type accountProbeHandler struct{}

func (accountProbeHandler) Type() string { return model.SystemTaskTypeAccountProbe }

func (accountProbeHandler) Enabled() bool { return common.IsMasterNode }

func (accountProbeHandler) Interval() time.Duration { return time.Minute }

func (accountProbeHandler) NewPayload() any { return nil }

// HistoryRetention 每分钟一行历史只会把历史页刷满；要看探测结果用它的日志。
func (accountProbeHandler) HistoryRetention() int { return 0 }

func (accountProbeHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	stats, err := runAccountRuleRecoverOnce(ctx)
	if err != nil {
		common.SysLog(common.LogText("account rule recover task failed: %v", err))
	}
	var result any
	if stats != nil {
		result = stats
	}
	if err == nil {
		finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusSucceeded, result, nil)
		return
	}
	finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusFailed, result, err)
}

// runAccountRuleRecoverOnce 跑一轮恢复探测并返回统计。
// 由系统任务框架（account_probe）按分钟节拍调用；真正间隔按账户 setting.probe_interval_min 算。
func runAccountRuleRecoverOnce(ctx context.Context) (map[string]int, error) {
	stats := map[string]int{"due": 0, "recovered": 0}
	accounts, err := model.GetAccountsDisabledByManualRule(accountRuleRecoverBatch)
	if err != nil {
		logger.LogWarn(ctx, "account rule recover: list disabled accounts failed: "+err.Error())
		return stats, err
	}
	if len(accounts) == 0 {
		return stats, nil
	}
	// 探测需要一个真实用户身份：testChannel 靠它装载用户缓存与计费上下文。
	// 之前传 0，GetUserCache 直接回 "ID is empty!"，探测在第一步就失败 —— 被停的
	// 账户因此永远回不来（这层坑与流式无关，比下面那条更外层）。
	probeUserID, userErr := resolveChannelTestUserID(nil)
	if userErr != nil {
		logger.LogWarn(ctx, "account rule recover: resolve probe user failed: "+userErr.Error())
		return stats, userErr
	}
	changed := false
	now := time.Now()
	defaultIntervalMin := accountProbeDefaultIntervalMin()
	for _, account := range accounts {
		// 按账户间隔节流：没到点就不探，别拿探测去烧免费额度。
		if !accountProbeDue(account, now, defaultIntervalMin) {
			continue
		}
		stats["due"]++
		members, merr := model.GetChannelsBoundToAccount(account.Id)
		if merr != nil || len(members) == 0 {
			continue
		}
		// 探测要用账户自己的凭证：先把账户挂到渠道上（与请求路径同一套装载）。
		if err := model.LoadChannelsAccounts(members); err != nil {
			logger.LogWarn(ctx, "account rule recover: load bound accounts failed: "+err.Error())
			continue
		}
		// 记下本次探测时间（失败也算探过），避免同账户被节拍反复打。
		markAccountProbed(ctx, account, now)
		ok, failures := probeBoundChannels(ctx, account, members, probeUserID, accountRecoverProbe)
		if !ok {
			// 留痕：以前这里静默 continue，线上只看到 probe_at 在动却永远不恢复，
			// 无法判断是探不通还是恢复写库失败（2026-10-17 排查账户 43 时踩到）。
			// 现在逐条列出失败原因，能一眼看出是某条渠道的模型被上游下架了。
			logger.LogWarn(ctx, common.LogText("account rule recover: probe failed on all bound channels: account_id=%d attempts=%d %s",
				account.Id, len(failures), strings.Join(failures, " | ")))
			// 只写日志等于没人看得见（2026-10-21 账户 38 卡了 18 小时）：再推一条站内消息给管理员。
			notifyAccountProbeFailure(ctx, account, failures)
			continue
		}
		if service.EnableAccountWithChannels(ctx, account, members,
			model.ChannelStatusReasonManualRuleMatched, model.ChannelStatusReasonManualRuleRecovered) {
			changed = true
			stats["recovered"]++
			logger.LogInfo(ctx, "account rule recover: account re-enabled: account_id="+
				common.Interface2String(account.Id))
		}
	}
	if changed {
		model.InitChannelCache()
	}
	return stats, nil
}

// accountRuleRecoverMaxProbeChannels 单轮恢复探测最多试几条绑定渠道。
// 只探第一条会出事：渠道自己绑的模型被上游下架时，探测每次都拿 400 回来，账户就永远
// 等不到那次成功（2026-10-21 账户 38 卡死：渠道 10 的 deepseek-ai/DeepSeek-V4-Flash-0731
// 已下线，探测每 30 分钟打它一次 400）。改成依次试，任意一条通过即恢复；带上限是为了
// 账户挂几十条渠道时不要把上游打满。
const accountRuleRecoverMaxProbeChannels = 8

// accountRecoverProbe 探测单条渠道，返回 (失败原因, 是否通过)。抽成变量便于单测替换。
var accountRecoverProbe = func(ctx context.Context, probeChannel *model.Channel, userID int) (string, bool) {
	res := testChannel(ctx, probeChannel, userID, resolveChannelTestModel(probeChannel, ""), "",
		shouldUseStreamForAutomaticChannelTest(probeChannel))
	if res.localErr != nil {
		return res.localErr.Error(), false
	}
	if res.newAPIError != nil {
		return res.newAPIError.Error(), false
	}
	return "", true
}

// probeBoundChannels 依次探测账户绑定的渠道，任意一条通过即视为账户健康。
// 返回失败原因列表（按尝试顺序、含渠道号），供日志定位是哪几条渠道挂了。
func probeBoundChannels(
	ctx context.Context,
	account *model.Account,
	members []*model.Channel,
	userID int,
	probe func(context.Context, *model.Channel, int) (string, bool),
) (bool, []string) {
	// 账户一停，选路就会跳过它（getNextKeyAcrossAccounts 只认启用账户），所以给渠道挂
	// 一份「已启用」的账户内存副本（不落库），探的是这个账户自己的凭证与出口。
	probeAccount := *account
	probeAccount.Status = common.ChannelStatusEnabled
	failures := make([]string, 0, len(members))
	attempts := 0
	for _, member := range members {
		if attempts >= accountRuleRecoverMaxProbeChannels {
			break
		}
		attempts++
		probeChannel := *member
		probeChannel.Account = &probeAccount
		probeChannel.BoundAccounts = []*model.Account{&probeAccount}
		reason, ok := probe(ctx, &probeChannel, userID)
		if ok {
			return true, failures
		}
		failures = append(failures, common.LogText("channel_id=%d err=%s", member.Id, reason))
	}
	return false, failures
}

// accountProbeNotifyInterval 同一账户的"探测恢复失败"最多多久提醒一次。
// 探测每 30 分钟一轮，不去重会把消息窗刷爆。
const accountProbeNotifyInterval = 24 * time.Hour

// notifyAccountProbeFailure 把"全部绑定渠道都探不通"推给管理员（站内消息必达）。
// 去重键写在 account.other_info.probe_notified_at：同一个账户 24 小时内只提醒一次，
// 期间日志照常每轮记录，细节不丢。
func notifyAccountProbeFailure(ctx context.Context, account *model.Account, failures []string) {
	info := account.GetOtherInfo()
	if raw, ok := info["probe_notified_at"]; ok {
		if at, ok := toUnixSeconds(raw); ok && time.Since(time.Unix(at, 0)) < accountProbeNotifyInterval {
			return
		}
	}
	subject := common.LogText("账户恢复探测失败：%s (#%d)", account.Name, account.Id)
	body := common.LogText("账户 %s (#%d) 已停用，恢复探测把所有绑定渠道都试过了，没有一条通过：\n%s\n\n账户会按各自间隔继续重试；请检查第一条渠道的模型是否已被上游下架，或账户凭证/额度是否需要更新。",
		account.Name, account.Id, strings.Join(failures, "\n"))
	if sent := service.NotifyAdminsVars(dto.NotifyTypeAccountProbe, map[string]string{
		"account":  account.Name,
		"id":       strconv.Itoa(account.Id),
		"failures": strings.Join(failures, "\n"),
	}, subject, body); sent > 0 {
		info["probe_notified_at"] = time.Now().Unix()
		account.SetOtherInfo(info)
		if err := model.DB.Model(account).Select("other_info").
			Update("other_info", account.OtherInfo).Error; err != nil {
			logger.LogWarn(ctx, "account rule recover: mark probe_notified_at failed: "+err.Error())
		}
	}
}

// toUnixSeconds 把 other_info 里可能为 float64 / int64 / int / string 的时间戳统一成秒。
func toUnixSeconds(raw interface{}) (int64, bool) {
	switch v := raw.(type) {
	case float64:
		return int64(v), true
	case int64:
		return v, true
	case int:
		return int64(v), true
	case string:
		if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
			return n, true
		}
	}
	return 0, false
}

// accountProbeDefaultIntervalMin 全局默认探测间隔（分钟）。
func accountProbeDefaultIntervalMin() int {
	if raw := strings.TrimSpace(os.Getenv("MUW_ACCOUNT_PROBE_DEFAULT_MIN")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 1 {
			return normalizeProbeIntervalMin(n)
		}
	}
	return accountRuleRecoverDefaultMin
}

// accountProbeIntervalMin 该账户的探测间隔（分钟）：账户自己的设置优先。
func accountProbeIntervalMin(account *model.Account, defaultMin int) int {
	if account == nil {
		return defaultMin
	}
	if n := account.GetSetting().ProbeIntervalMin; n > 0 {
		return normalizeProbeIntervalMin(n)
	}
	return defaultMin
}

func normalizeProbeIntervalMin(n int) int {
	if n < 1 {
		return 1
	}
	if n > accountRuleRecoverMaxIntervalMin {
		return accountRuleRecoverMaxIntervalMin
	}
	return n
}

// accountProbeDue 是否到点该探；没记过 probe_at（老数据）一律算到点。
func accountProbeDue(account *model.Account, now time.Time, defaultMin int) bool {
	if account == nil {
		return false
	}
	last := probeAtUnix(account)
	if last <= 0 {
		return true
	}
	interval := time.Duration(accountProbeIntervalMin(account, defaultMin)) * time.Minute
	return now.Sub(time.Unix(last, 0)) >= interval
}

// probeAtUnix 读 other_info.probe_at（JSON 反序列化后可能是 float64 / int / string）。
func probeAtUnix(account *model.Account) int64 {
	v, ok := account.GetOtherInfo()["probe_at"]
	if !ok {
		return 0
	}
	switch t := v.(type) {
	case float64:
		return int64(t)
	case int64:
		return t
	case int:
		return int64(t)
	case string:
		if n, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64); err == nil {
			return n
		}
	}
	return 0
}

// markAccountProbed 记录最后一次探测时间（探测失败也记，避免同账户被轮询反复打）。
func markAccountProbed(ctx context.Context, account *model.Account, at time.Time) {
	info := account.GetOtherInfo()
	info["probe_at"] = at.Unix()
	account.SetOtherInfo(info)
	if err := model.DB.Model(account).Select("other_info").
		Update("other_info", account.OtherInfo).Error; err != nil {
		logger.LogWarn(ctx, "account rule recover: mark probe_at failed: "+err.Error())
	}
}
