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
		// 探测必须打在被停的那个账户自己身上：账户一停，选路就会跳过它
		//（getNextKeyAcrossAccounts 只认启用账户），拿渠道原样探只会拿到「没有可用账户」。
		// 这里给账户/渠道做一份内存副本（不落库）：副本置为可用、且只挂它这一条，
		// 探测用的便是它自己的凭证与出口。
		// 记下本次探测时间（失败也算探过），避免同账户被节拍反复打。
		markAccountProbed(ctx, account, now)
		probeAccount := *account
		probeAccount.Status = common.ChannelStatusEnabled
		probeChannel := *members[0]
		probeChannel.Account = &probeAccount
		probeChannel.BoundAccounts = []*model.Account{&probeAccount}
		res := testChannel(ctx, &probeChannel, probeUserID, resolveChannelTestModel(&probeChannel, ""), "",
			shouldUseStreamForAutomaticChannelTest(&probeChannel))
		if res.newAPIError != nil || res.localErr != nil {
			// 留痕：以前这里静默 continue，线上只看到 probe_at 在动却永远不恢复，
			// 无法判断是探不通还是恢复写库失败（2026-10-17 排查账户 43 时踩到）。
			reason := ""
			if res.localErr != nil {
				reason = res.localErr.Error()
			} else if res.newAPIError != nil {
				reason = res.newAPIError.Error()
			}
			logger.LogWarn(ctx, common.LogText("account rule recover: probe failed: account_id=%d channel_id=%d err=%s", account.Id, probeChannel.Id, reason))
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
