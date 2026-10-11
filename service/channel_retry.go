// @muw-owned
package service

import (
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
)

// ChannelRetryPolicy 渠道级重试策略：该渠道自己的可重试状态码表 + 重试次数上限。
// 没配的渠道没有策略（nil），完全走全局重试规则。
type ChannelRetryPolicy struct {
	Ranges []operation_setting.StatusCodeRange
	Times  *int
}

// ParseChannelRetryRanges 解析 "429,500-599" 形式的渠道级重试状态码表。
// 空串返回 nil（= 不启用渠道级重试）；无法解析的片段忽略。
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

// ChannelRetryPolicyFromSetting 从渠道设置读出渠道级重试策略；没配返回 nil。
func ChannelRetryPolicyFromSetting(setting dto.ChannelSettings) *ChannelRetryPolicy {
	ranges := ParseChannelRetryRanges(setting.RetryStatusCodes)
	if len(ranges) == 0 && setting.RetryTimes == nil {
		return nil
	}
	return &ChannelRetryPolicy{Ranges: ranges, Times: setting.RetryTimes}
}

// MatchesCode 判断状态码是否落在该渠道自己的重试表里。
func (p *ChannelRetryPolicy) MatchesCode(code int) bool {
	if p == nil {
		return false
	}
	for _, r := range p.Ranges {
		if code >= r.Start && code <= r.End {
			return true
		}
	}
	return false
}

// Budget 返回该渠道允许的重试次数（未配 RetryTimes 时跟随全局值）。
func (p *ChannelRetryPolicy) Budget(globalTimes int) int {
	if p == nil || p.Times == nil {
		return globalTimes
	}
	return *p.Times
}

// SelectedChannelRetryPolicy 返回本次请求当前渠道的渠道级重试策略；没配返回 nil。
func SelectedChannelRetryPolicy(c *gin.Context) *ChannelRetryPolicy {
	if c == nil {
		return nil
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
// 命中该渠道自己的状态码表，且该渠道自己的重试次数还没花完。
func ChannelRetryAllowed(c *gin.Context, channelID, code, globalTimes int) bool {
	policy := SelectedChannelRetryPolicy(c)
	if policy == nil || !policy.MatchesCode(code) {
		return false
	}
	return ChannelAttemptCount(c, channelID) <= policy.Budget(globalTimes)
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
