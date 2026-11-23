/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
package controller

import (
	"errors"
	"sort"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

// GetQuotaPoolStatus 获取单池配置 + 当前用户周期领取状态 + 生命周期累计
func GetQuotaPoolStatus(c *gin.Context) {
	if !operation_setting.IsQuotaPoolEnabled() {
		common.ApiErrorMsg(c, "额度池功能未启用")
		return
	}
	userId := c.GetInt("id")
	s := operation_setting.GetQuotaPoolSetting()
	status, err := model.GetQuotaClaimStatus(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"enabled":                 s.Enabled,
		"pool_period":             s.PoolPeriod,
		"user_period":             s.UserPeriod,
		"amount_type":             s.AmountType,
		"amount":                  s.Amount,
		"min_amount":              s.MinAmount,
		"max_amount":              s.MaxAmount,
		"pool_period_cap":         s.PoolPeriodCap,
		"user_period_cap":         s.UserPeriodCap,
		"user_period_count_limit": s.UserPeriodCountLimit,
		"time_rule":               s.TimeRule,
		"balance_mode":            s.BalanceMode,
		"balance_limit":           s.BalanceLimit,
		"status":                  status,
	})
}

// GetQuotaPoolRecords 获取用户某月按天聚合的领取/签到记录（日历视图用）
func GetQuotaPoolRecords(c *gin.Context) {
	if !operation_setting.IsQuotaPoolEnabled() {
		common.ApiErrorMsg(c, "额度池功能未启用")
		return
	}
	userId := c.GetInt("id")
	month := c.DefaultQuery("month", time.Now().Format("2006-01"))
	start, err := time.ParseInLocation("2006-01", month, time.Local)
	if err != nil {
		common.ApiErrorMsg(c, "无效的月份")
		return
	}
	startTs := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.Local).Unix()
	endTs := time.Date(start.Year(), start.Month()+1, 1, 0, 0, 0, 0, time.Local).Unix()

	records, err := model.GetUserQuotaClaimRecords(userId, startTs, endTs)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	result := aggregateQuotaDays(records, startTs, endTs)
	common.ApiSuccess(c, gin.H{
		"month":   month,
		"records": result,
	})
}

// quotaDayAgg 一天的聚合：领取（count / quota）、签到、补签各自计数。
type quotaDayAgg struct {
	Count        int
	Quota        int
	CheckinCount int
	MakeupCount  int
}

// aggregateQuotaDays 按天聚合领取/签到/补签。补签记在它补的那一天（for_date）且不算领取：
// 否则补签当天会被前端当成"今天已领取"，当天还没领的额度领不到（按钮置灰）。
// 补的是本窗口之外（如上个月）时归到操作日，日历里仍能看到那天有记录。
func aggregateQuotaDays(records []model.QuotaClaimRecord, startTs, endTs int64) []gin.H {
	byDate := make(map[string]*quotaDayAgg)
	for _, r := range records {
		date := time.Unix(r.ClaimedAt, 0).Format("2006-01-02")
		if r.Kind == model.QuotaRecordKindMakeup && r.ForDate != "" {
			if forDay, parseErr := time.ParseInLocation("2006-01-02", r.ForDate, time.Local); parseErr == nil &&
				forDay.Unix() >= startTs && forDay.Unix() < endTs {
				date = r.ForDate
			}
		}
		agg := byDate[date]
		if agg == nil {
			agg = &quotaDayAgg{}
			byDate[date] = agg
		}
		switch r.Kind {
		case model.QuotaRecordKindClaim:
			agg.Count++
			agg.Quota += r.Quota
		case model.QuotaRecordKindCheckin:
			agg.CheckinCount++
		case model.QuotaRecordKindMakeup:
			agg.MakeupCount++
		default:
			// 以后新增的记录类型不许靠 default 变成"已领取"（补签就是这么踩的）：
			// 这一天仍会作为"有记录"返回，但金额与次数都不加。
		}
	}

	result := make([]gin.H, 0, len(byDate))
	for date, agg := range byDate {
		result = append(result, gin.H{
			"date":          date,
			"count":         agg.Count,
			"quota":         agg.Quota,
			"checkin_count": agg.CheckinCount,
			"makeup_count":  agg.MakeupCount,
		})
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i]["date"].(string) < result[j]["date"].(string)
	})
	return result
}

// ClaimQuotaPool 用户从额度池领取
func ClaimQuotaPool(c *gin.Context) {
	if !operation_setting.IsQuotaPoolEnabled() {
		common.ApiErrorMsg(c, "额度池功能未启用")
		return
	}
	userId := c.GetInt("id")
	record, err := model.ClaimQuota(userId)
	if err != nil {
		common.ApiErrorMsg(c, quotaPoolErrMessage(err))
		return
	}
	model.RecordLog(userId, model.LogTypeSystem, common.NewMessage("Claimed {{quota}} from the quota pool",
		map[string]any{"quota": logger.FormatUserQuota(record.Quota)}))
	common.ApiSuccess(c, gin.H{
		"quota":      record.Quota,
		"base_quota": record.BaseQuota,
		"rate":       record.Rate,
	})
}

// QuotaCheckIn 用户签到（不发额度，只记录）
func QuotaCheckIn(c *gin.Context) {
	if !operation_setting.IsQuotaPoolEnabled() {
		common.ApiErrorMsg(c, "额度池功能未启用")
		return
	}
	userId := c.GetInt("id")
	record, err := model.CheckInQuota(userId)
	if err != nil {
		common.ApiErrorMsg(c, quotaPoolErrMessage(err))
		return
	}
	model.RecordLog(userId, model.LogTypeSystem, common.NewMessage("Quota pool check-in succeeded"))
	common.ApiSuccess(c, gin.H{
		"checked_in_at": record.ClaimedAt,
	})
}

// ClaimQuotaMakeup 用一张补签卡把"连签起点前一天"补成有效签到日。
func ClaimQuotaMakeup(c *gin.Context) {
	userId := c.GetInt("id")
	record, err := model.ClaimMakeup(userId)
	if err != nil {
		common.ApiErrorMsg(c, quotaPoolErrMessage(err))
		return
	}
	model.RecordLog(userId, model.LogTypeSystem, common.NewMessage("Made up the check-in for {{date}}",
		map[string]any{"date": record.ForDate}))
	common.ApiSuccess(c, gin.H{"for_date": record.ForDate})
}

func quotaPoolErrMessage(err error) string {
	switch {
	case errors.Is(err, model.ErrQuotaPoolDisabled):
		return "额度池未启用"
	case errors.Is(err, model.ErrQuotaPoolTimeRestricted):
		return "当前不在可领取时间段"
	case errors.Is(err, model.ErrQuotaPoolPoolCapReached):
		return "本周期全站额度已发放完"
	case errors.Is(err, model.ErrQuotaPoolUserCapReached):
		return "已达本周期个人领取上限"
	case errors.Is(err, model.ErrQuotaPoolBalanceNotAllowed):
		return "当前余额不满足领取条件"
	case errors.Is(err, model.ErrQuotaPoolCountLimitReached):
		return "已达本周期领取次数上限"
	case errors.Is(err, model.ErrQuotaCheckinAlreadyToday):
		return "今天已签到"
	case errors.Is(err, model.ErrMakeupDisabled):
		return "补签功能未启用"
	case errors.Is(err, model.ErrMakeupNoStreak):
		return "当前没有可补的断签"
	case errors.Is(err, model.ErrMakeupOutOfWindow):
		return "超出补签窗口"
	case errors.Is(err, model.ErrMakeupNoCard):
		return "没有可用的补签卡"
	case errors.Is(err, model.ErrMakeupTargetChanged):
		return "补签目标已变化，请刷新后重试"
	default:
		return "操作失败"
	}
}
