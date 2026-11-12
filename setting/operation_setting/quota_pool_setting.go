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
package operation_setting

import "github.com/QuantumNous/new-api/setting/config"

// ActivityTier 连续签到档位：连签天数达到 MinDays 时，本次发放按 Rate 计。
// 档位按 MinDays 降序取第一个命中；倍率可大于 1（长期签到的激励）。
type ActivityTier struct {
	MinDays int     `json:"min_days"`
	Rate    float64 `json:"rate"`
}

// QuotaPoolSetting 额度池功能全局配置（单池：全站一个发放活动）
type QuotaPoolSetting struct {
	Enabled bool `json:"enabled"` // 额度池功能总开关

	// 全站周期：daily | weekly | monthly（全站总发放上限按此滚动重置）
	PoolPeriod string `json:"pool_period"`
	// 单用户周期：daily | weekly | monthly（单用户额度/次数上限按此滚动重置）
	UserPeriod string `json:"user_period"`
	// 发放模式：fixed 固定 / random 随机区间
	AmountType string `json:"amount_type"`
	// fixed 档发放额度（quota 单位）
	Amount int `json:"amount"`
	// random 档下限（quota 单位）
	MinAmount int `json:"min_amount"`
	// random 档上限（quota 单位）
	MaxAmount int `json:"max_amount"`

	// 全站周期总发放上限（quota 单位；0 = 不限）：全站周期内所有用户合计最多发这么多
	PoolPeriodCap int `json:"pool_period_cap"`
	// 单用户周期额度上限（quota 单位；0 = 不限）：用户周期内单用户累计最多拿这么多
	UserPeriodCap int `json:"user_period_cap"`
	// 单用户周期领取次数上限（0 = 不限）
	UserPeriodCountLimit int `json:"user_period_count_limit"`
	// 时间窗口：JSON 文本 [{dates:[], weekdays:[], periods:[{start,end}]}]
	TimeRule string `json:"time_rule"`
	// 余额门槛：mode = off | below | above；limit 为 quota 阈值
	BalanceMode  string `json:"balance_mode"`
	BalanceLimit int    `json:"balance_limit"`

	// 连续签到倍率：实发 = 四舍五入(理论额度 × 本次倍率)。
	// 档位都未命中时用 DefaultRate（默认 1，保持不配置时的原有行为）。
	ActivityTiers []ActivityTier `json:"activity_tiers"`
	DefaultRate   float64        `json:"default_rate"`

	// 补签：连签每满 MakeupMilestoneDays 天发 1 张补签卡（永久有效），
	// 同时最多持有 MakeupMaxCards 张；只能补最近 MakeupWindowDays 天内的断点，
	// 且必须从最近的那个断点开始顺序补。
	MakeupEnabled       bool `json:"makeup_enabled"`
	MakeupMilestoneDays int  `json:"makeup_milestone_days"`
	MakeupMaxCards      int  `json:"makeup_max_cards"`
	MakeupWindowDays    int  `json:"makeup_window_days"`
}

// 默认配置：默认关闭，全站按天、单用户按周，随机档每周 1000~10000
var quotaPoolSetting = QuotaPoolSetting{
	Enabled:    false,
	PoolPeriod: "daily",
	UserPeriod: "weekly",
	AmountType: "random",
	MinAmount:  1000,
	MaxAmount:  10000,

	DefaultRate:         1,
	MakeupMilestoneDays: 30,
	MakeupMaxCards:      3,
	MakeupWindowDays:    30,
}

func init() {
	config.GlobalConfig.Register("quota_pool_setting", &quotaPoolSetting)
}

func GetQuotaPoolSetting() *QuotaPoolSetting {
	return &quotaPoolSetting
}

func IsQuotaPoolEnabled() bool {
	return quotaPoolSetting.Enabled
}
