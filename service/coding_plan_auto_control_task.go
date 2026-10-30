package service

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

const (
	// codingPlanAutoControlTickInterval 编码套餐自动启停轮询间隔。禁用拦截要赶在
	// 缓冲耗尽前(默认禁用阈值 98%,2% 缓冲按当前用量可能撑不满一个长间隔),恢复要
	// 跟得上 5 小时窗滚动/周重置。套餐余量端点是轻量 GET,一账户一请求,几个套餐账号
	// 每分钟仅数次请求,负担可忽略。
	codingPlanAutoControlTickInterval = 30 * time.Second
)

var (
	codingPlanAutoControlRunning atomic.Bool
)

// runCodingPlanAutoControlOnce 跑一轮自动启停(账户版,凭证与渠道解耦后配置/状态都在
// 账户上):查开了自动管理的账户 → 每账户一次余量查询 → 账户级滞回决策 → 禁用=禁
// 账户+联动禁用全部引用渠道(status_reason=套餐耗尽),恢复=恢复账户+只恢复由本任务
// 禁用的渠道(手动禁用/relay 错误禁用不碰)。查询失败(瞬时或确定性)一律跳过本轮,
// 绝不基于失败结果翻状态。
func RunCodingPlanAutoControlOnce() {
	if !codingPlanAutoControlRunning.CompareAndSwap(false, true) {
		return
	}
	defer codingPlanAutoControlRunning.Store(false)

	ctx := context.Background()

	// 除了开了自动启停的账户，还要查「模型自动禁用规则」点到的账户：那些账户
	// 不一定开了自动启停，但余量规则要看它们的已用百分比。
	guardAccountIds := ModelGuardAccountIds()
	query := model.DB.
		Select("id", "name", "type", "key", "base_url", "status", "other_info",
			"coding_plan_provider", "coding_plan_key",
			"coding_plan_auto_control", "coding_plan_disable_threshold", "coding_plan_enable_threshold")
	if len(guardAccountIds) > 0 {
		query = query.Where("coding_plan_auto_control = ? OR id IN ?", true, guardAccountIds)
	} else {
		query = query.Where("coding_plan_auto_control = ?", true)
	}
	var accounts []*model.Account
	err := query.Find(&accounts).Error
	if err != nil {
		logger.LogWarn(ctx, fmt.Sprintf("coding plan auto-control: query accounts failed: %v", err))
		return
	}
	if len(accounts) == 0 {
		RefreshModelGuardQuotaState(ctx)
		return
	}

	// 引用渠道一次加载(含 other_info/status,供联动过滤),按账户分组。
	var channels []*model.Channel
	err = model.DB.
		Select("id", "name", "account_id", "status", "other_info").
		Where("account_id IN ?", accountIds(accounts)).
		Find(&channels).Error
	if err != nil {
		logger.LogWarn(ctx, fmt.Sprintf("coding plan auto-control: query member channels failed: %v", err))
		return
	}
	channelsByAccount := make(map[int][]*model.Channel)
	for _, ch := range channels {
		channelsByAccount[ch.AccountId] = append(channelsByAccount[ch.AccountId], ch)
	}

	changed := false
	for _, account := range accounts {
		members := channelsByAccount[account.Id]
		provider, err := ResolveAccountCodingPlanProvider(account)
		if err != nil {
			continue // 厂商无法解析(如显式 none 却残留开关),跳过
		}
		key := strings.TrimSpace(account.CodingPlanKey)
		if key == "" {
			// 无套餐专用 key 时用账户自己的 key；多 key 账户取第一把（2026-09-10 定，
			// 取代此前"多 key 直接跳过"的行为）。
			keys := account.GetKeys()
			if len(keys) == 0 {
				continue
			}
			key = strings.TrimSpace(keys[0])
		}
		if key == "" {
			continue
		}
		baseURL := ""
		if account.BaseURL != nil {
			baseURL = strings.TrimSpace(*account.BaseURL)
		}
		quota, err := QueryCodingPlanQuota(ctx, provider, key, baseURL)
		if err != nil {
			// 瞬时传输失败(超时/断连),本轮跳过,等下一轮。
			logger.LogWarn(ctx, fmt.Sprintf("coding plan auto-control: quota query failed: account_id=%d provider=%s err=%v", account.Id, provider, err))
			continue
		}
		if !quota.Success {
			// 确定性失败(鉴权失败/业务错误/解析失败),也跳过,不据失败翻状态。
			logger.LogWarn(ctx, fmt.Sprintf("coding plan auto-control: quota query failed: account_id=%d provider=%s error=%s", account.Id, provider, quota.Error))
			continue
		}
		utilization := CodingPlanEffectiveUtilization(quota)
		if utilization >= 0 {
			// 快照留给「模型自动禁用」的余量规则用（没开自动启停的账户也要有）
			RecordCodingPlanUtilization(account.Id, utilization)
		}
		// 只查不判的账户（只被余量规则点到）：拿完快照就走，不改状态
		if account.CodingPlanAutoControl == nil || !*account.CodingPlanAutoControl {
			continue
		}
		if len(members) == 0 {
			continue // 无引用渠道:无可联动对象,跳过(账户余额卡仍可单独查)
		}
		statusReason := fmt.Sprint(account.GetOtherInfo()["status_reason"])
		disable, enable := CodingPlanAccountAutoControlThresholds(account)
		switch decideCodingPlanAutoControl(account.Status, statusReason, utilization, disable, enable) {
		case CodingPlanAutoControlDisable:
			if DisableAccountWithChannels(ctx, account, members, CodingPlanExhaustedReason) {
				changed = true
			}
		case CodingPlanAutoControlEnable:
			if EnableAccountWithChannels(ctx, account, members, CodingPlanExhaustedReason, CodingPlanRecoveredReason) {
				changed = true
			}
		}
	}
	if changed {
		model.InitChannelCache()
	}
	// 余量快照更新完再算一次规则状态：这一步只读内存，不查库、不打外部接口
	RefreshModelGuardQuotaState(ctx)
}

// accountIds 提取账户 id 列表(成员渠道查询用)。
func accountIds(accounts []*model.Account) []int {
	ids := make([]int, 0, len(accounts))
	for _, a := range accounts {
		ids = append(ids, a.Id)
	}
	return ids
}

// disableAccountWithChannels 禁用落点(已定):禁账户 + 联动禁用全部引用渠道。
// 渠道侧 status_reason 用套餐耗尽标记,恢复只认这个标记(手动禁用不误伤)。
// disableAccountWithChannels 禁用账户自身（套餐耗尽）。
//
// 语义（2026-09-10定，随渠道↔账户 N:N 改造）：**不再连带禁用引用它的渠道**——
// 一个渠道可绑多个账户，某个账户烧完只让该渠道在选路时跳过它（见
// model.Channel.getNextKeyAcrossAccounts）。只有当渠道绑定的账户**全部**不可用时，
// 才把渠道自己也置为不可用，保持"渠道不可用"的对外语义（单账户渠道行为与旧版一致）。
func DisableAccountWithChannels(ctx context.Context, account *model.Account, members []*model.Channel, reason string) bool {
	// 自动控制不覆盖手动禁用：账户不是可用状态时，保持原状态与原原因不动。
	// 手动禁用的账户仍可能被渠道测试等路径命中停用规则；若在这里改写，状态会
	// 变成自动禁用，随后被恢复探测当作自己的战果自动启用。
	if account.Status != common.ChannelStatusEnabled {
		return false
	}
	changed := false
	// 账户置禁用 + 状态原因(滞回判据)。
	info := account.GetOtherInfo()
	info["status_reason"] = reason
	info["status_time"] = common.GetTimestamp()
	account.SetOtherInfo(info)
	account.Status = common.ChannelStatusAutoDisabled
	if err := account.SaveStatusState(); err != nil {
		logger.LogWarn(ctx, fmt.Sprintf("coding plan auto-control: failed to disable account: account_id=%d err=%v", account.Id, err))
		return false
	}
	logger.LogInfo(ctx, fmt.Sprintf("coding plan auto-control: disabled account_id=%d name=%s", account.Id, account.Name))
	// 渠道侧：绑定的账户还有能用的就只跳过本账户；全不可用才禁用渠道。
	// 只联动原本可用的渠道：手动禁用的渠道保持手动禁用。
	disabledChannels := 0
	for _, ch := range members {
		if ch.Status != common.ChannelStatusEnabled {
			continue
		}
		usable, err := model.HasUsableBoundAccount(ch.Id)
		if err != nil {
			logger.LogWarn(ctx, fmt.Sprintf("coding plan auto-control: check channel accounts failed: channel_id=%d err=%v", ch.Id, err))
			continue
		}
		if usable {
			logger.LogInfo(ctx, fmt.Sprintf("coding plan auto-control: account skipped by channel (still has usable account): account_id=%d channel_id=%d name=%s", account.Id, ch.Id, ch.Name))
			continue
		}
		if model.UpdateChannelStatus(ch.Id, "", common.ChannelStatusAutoDisabled, reason) {
			changed = true
			disabledChannels++
			logger.LogInfo(ctx, fmt.Sprintf("coding plan auto-control: channel disabled (all bound accounts unusable): account_id=%d channel_id=%d name=%s", account.Id, ch.Id, ch.Name))
		}
	}
	notifyAccountStatusChange(ctx, account, false, reason, disabledChannels)
	return changed
}

// enableAccountWithChannels 恢复:恢复账户 + 只恢复由本任务禁用的渠道
// (status_reason == 套餐恢复/耗尽标记);手动禁用与 relay 错误禁用的渠道不动。
func EnableAccountWithChannels(ctx context.Context, account *model.Account, members []*model.Channel, disableReason string, recoverReason string) bool {
	// 只恢复由自动控制停用的账户；手动禁用即便原因串残留也不动。
	if account.Status != common.ChannelStatusAutoDisabled {
		return false
	}
	changed := false
	info := account.GetOtherInfo()
	info["status_reason"] = recoverReason
	info["status_time"] = common.GetTimestamp()
	account.SetOtherInfo(info)
	account.Status = common.ChannelStatusEnabled
	if err := account.SaveStatusState(); err != nil {
		logger.LogWarn(ctx, fmt.Sprintf("coding plan auto-control: failed to enable account: account_id=%d err=%v", account.Id, err))
		return false
	}
	logger.LogInfo(ctx, fmt.Sprintf("coding plan auto-control: re-enabled account_id=%d name=%s", account.Id, account.Name))
	recoveredChannels := 0
	for _, ch := range members {
		// 只恢复自己禁的:渠道状态是自动禁用且原因匹配套餐标记。
		if ch.Status != common.ChannelStatusAutoDisabled {
			continue
		}
		if fmt.Sprint(ch.GetOtherInfo()["status_reason"]) != disableReason {
			continue
		}
		if model.UpdateChannelStatus(ch.Id, "", common.ChannelStatusEnabled, recoverReason) {
			changed = true
			recoveredChannels++
			logger.LogInfo(ctx, fmt.Sprintf("coding plan auto-control: linked channel re-enabled: account_id=%d channel_id=%d name=%s", account.Id, ch.Id, ch.Name))
		}
	}
	notifyAccountStatusChange(ctx, account, true, recoverReason, recoveredChannels)
	return changed
}

// notifyAccountStatusChange 账户被自动停用/启用时通知管理员。
// 只在状态真的发生改变时调用（调用点都在写入成功之后），不会随轮询重复推送。
func notifyAccountStatusChange(ctx context.Context, account *model.Account, enabled bool, reason string, channels int) {
	var subject, body string
	statusText := "已停用"
	if enabled {
		statusText = "已启用"
	}
	if enabled {
		subject = fmt.Sprintf("账户已自动启用：#%d %s", account.Id, account.Name)
		body = fmt.Sprintf("账户 %s（#%d）已恢复可用。\n恢复原因：%s\n同步恢复的渠道：%d 个（仅限由自动控制停用的渠道；手动禁用的渠道不受影响）。",
			account.Name, account.Id, reason, channels)
	} else {
		subject = fmt.Sprintf("账户已自动停用：#%d %s", account.Id, account.Name)
		body = fmt.Sprintf("账户 %s（#%d）已被自动控制停用。\n停用原因：%s\n同步停用的渠道：%d 个（仅限原本可用的渠道；手动禁用的渠道不受影响）。\n条件恢复后会自动启用。",
			account.Name, account.Id, reason, channels)
	}
	vars := map[string]string{
		"account":  account.Name,
		"id":       fmt.Sprintf("%d", account.Id),
		"status":   statusText,
		"reason":   reason,
		"channels": fmt.Sprintf("%d", channels),
	}
	if sent := NotifyAdminsVars(dto.NotifyTypeAccountStatus, vars, subject, body); sent == 0 {
		logger.LogWarn(ctx, fmt.Sprintf("coding plan auto-control: account status notify sent to no admin: account_id=%d enabled=%v", account.Id, enabled))
	}
}

// CodingPlanAutoControlInterval 暴露给系统任务框架的调度节拍（沿用原自起循环的 tick 值）。
func CodingPlanAutoControlInterval() time.Duration { return codingPlanAutoControlTickInterval }
