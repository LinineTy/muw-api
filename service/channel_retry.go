// @muw-owned
package service

import (
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
)

// ChannelRetryPolicy 渠道级重试策略：开关 + 在全局重试码表上追加/消去的状态码 + 次数上限。
// 与全局重合的那部分共用（全局表里有、渠道没消去 → 同样重试）；开关关闭时没有策略（nil）。
type ChannelRetryPolicy struct {
	Enabled bool
	Add     []operation_setting.StatusCodeRange
	Remove  []operation_setting.StatusCodeRange
	Times   *int
}

// ParseChannelRetryRanges 解析 "429,500-599" 形式的状态码表；无法解析的片段忽略。
func ParseChannelRetryRanges(spec string) []operation_setting.StatusCodeRange {
	var ranges []operation_setting.StatusCodeRange
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		start, end, ok := parseChannelRetryRange(part)
		if !ok {
			continue
		}
		ranges = append(ranges, operation_setting.StatusCodeRange{Start: start, End: end})
	}
	return ranges
}

func parseChannelRetryRange(part string) (int, int, bool) {
	if idx := strings.Index(part, "-"); idx > 0 {
		start, errStart := strconv.Atoi(strings.TrimSpace(part[:idx]))
		end, errEnd := strconv.Atoi(strings.TrimSpace(part[idx+1:]))
		if errStart != nil || errEnd != nil || start > end {
			return 0, 0, false
		}
		return start, end, true
	}
	code, err := strconv.Atoi(part)
	if err != nil {
		return 0, 0, false
	}
	return code, code, true
}

// AccountDisableRule 账户手动配置的停用规则（状态码 + 错误信息，两项都命中才停用）。
// 规则挂在账户上而不是渠道上：额度/凭证是账户属性，同一账户被多个渠道绑定时只需
// 停一处，选路自会跳过它（与套餐自动控停账户的语义一致）。
type AccountDisableRule struct {
	StatusCodes string
	Keywords    string
	// Threshold 连续命中次数阈值：同一账户连续命中 N 次（期间无成功、10 分钟窗口内）
	// 才停用。<=1 视为首次命中即停。
	Threshold int
}

// AccountDisableRuleFromAccount 从账户自己的列读停用规则；没配返回 nil。
func AccountDisableRuleFromAccount(account *model.Account) *AccountDisableRule {
	if account == nil {
		return nil
	}
	if strings.TrimSpace(account.DisableStatusCodes) == "" || strings.TrimSpace(account.DisableKeywords) == "" {
		return nil
	}
	return &AccountDisableRule{
		StatusCodes: account.DisableStatusCodes,
		Keywords:    account.DisableKeywords,
		Threshold:   account.DisableRuleThreshold,
	}
}

// ChannelRetryPolicyFromChannel 从渠道自己的重试列构造策略；开关没开返回 nil。
// 这是渠道级重试的唯一权威来源（挂账户与否都不受影响）。
func ChannelRetryPolicyFromChannel(channel *model.Channel) *ChannelRetryPolicy {
	if channel == nil || !channel.RetryEnabled {
		return nil
	}
	return &ChannelRetryPolicy{
		Enabled: true,
		Add:     ParseChannelRetryRanges(channel.RetryAddStatusCodes),
		Remove:  ParseChannelRetryRanges(channel.RetryRemoveStatusCodes),
		Times:   channel.RetryTimes,
	}
}

// ChannelRetryPolicyFromSetting 从渠道设置读出渠道级重试策略；开关没开返回 nil。
func ChannelRetryPolicyFromSetting(setting dto.ChannelSettings) *ChannelRetryPolicy {
	if !setting.RetryEnabled {
		return nil
	}
	return &ChannelRetryPolicy{
		Enabled: true,
		Add:     ParseChannelRetryRanges(setting.RetryAddStatusCodes),
		Remove:  ParseChannelRetryRanges(setting.RetryRemoveStatusCodes),
		Times:   setting.RetryTimes,
	}
}

func matchesRanges(ranges []operation_setting.StatusCodeRange, code int) bool {
	for _, r := range ranges {
		if code >= r.Start && code <= r.End {
			return true
		}
	}
	return false
}

// ExcludesCode 该状态码被渠道显式消去（消去优先于共用与追加）。
func (p *ChannelRetryPolicy) ExcludesCode(code int) bool {
	return p != nil && p.Enabled && matchesRanges(p.Remove, code)
}

// MatchesCode 该状态码是否属于这个渠道的可重试码表：
// 追加表命中 → 是；被消去 → 否；否则与全局表共用。
func (p *ChannelRetryPolicy) MatchesCode(code int) bool {
	if p == nil || !p.Enabled {
		return false
	}
	if p.ExcludesCode(code) {
		return false
	}
	if matchesRanges(p.Add, code) {
		return true
	}
	return operation_setting.ShouldRetryByStatusCode(code)
}

// Budget 返回该渠道允许的重试次数（未配 RetryTimes 时跟随全局值）。
func (p *ChannelRetryPolicy) Budget(globalTimes int) int {
	if p == nil || p.Times == nil {
		return globalTimes
	}
	return *p.Times
}

// SelectedChannelRetryPolicy 返回本次请求当前渠道的渠道级重试策略；没开返回 nil。
func SelectedChannelRetryPolicy(c *gin.Context) *ChannelRetryPolicy {
	if c == nil {
		return nil
	}
	if policy, ok := common.GetContextKeyType[*ChannelRetryPolicy](c, constant.ContextKeyChannelRetry); ok {
		return policy
	}
	setting, ok := common.GetContextKeyType[dto.ChannelSettings](c, constant.ContextKeyChannelSetting)
	if !ok {
		return nil
	}
	return ChannelRetryPolicyFromSetting(setting)
}

// ChannelAttemptCount 返回本次请求在该渠道上已经尝试过的次数（含刚失败的这次）。
func ChannelAttemptCount(c *gin.Context, channelID int) int {
	if c == nil || channelID <= 0 {
		return 0
	}
	target := strconv.Itoa(channelID)
	count := 0
	for _, used := range c.GetStringSlice("use_channel") {
		if used == target {
			count++
		}
	}
	return count
}

// ChannelRetryAllowed 判断这次失败能否按渠道级策略再试一次：
// 命中该渠道的可重试码表（追加或与全局共用），且该渠道自己的重试次数还没花完。
func ChannelRetryAllowed(c *gin.Context, channelID, code, globalTimes int) bool {
	policy := SelectedChannelRetryPolicy(c)
	if policy == nil || !policy.MatchesCode(code) {
		return false
	}
	return ChannelAttemptCount(c, channelID) <= policy.Budget(globalTimes)
}

// ChannelRetryExcluded 判断该状态码是否被当前渠道显式消去重试。
func ChannelRetryExcluded(c *gin.Context, code int) bool {
	return SelectedChannelRetryPolicy(c).ExcludesCode(code)
}

// ChannelRetryCeiling 返回本次请求允许的重试次数上界：全局预算与该渠道自己的预算取大。
func ChannelRetryCeiling(c *gin.Context, globalTimes int) int {
	policy := SelectedChannelRetryPolicy(c)
	if policy == nil {
		return globalTimes
	}
	if budget := policy.Budget(globalTimes); budget > globalTimes {
		return budget
	}
	return globalTimes
}
