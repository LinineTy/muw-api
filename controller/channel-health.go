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
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

// healthTrendBucketSeconds 按查询窗口挑心跳条的桶宽：一天 10 分钟、一周 1 小时、
// 一个月 6 小时——桶数都在 120~170 之间，条带既能铺满又不会被压糊；再细的桶在
// 一周/一月窗口下只会画成一条线，看不出「哪段没人用」。
func healthTrendBucketSeconds(days int) int64 {
	switch {
	case days <= 1:
		return 600
	case days <= 7:
		return 3600
	default:
		return 21600
	}
}

// GetModelHealth aggregates channel test history per (channel, model) over a
// configurable window. Filters: days (default 7), channel_id, q (search on
// channel/model name), unhealthy (only rows with a failure in the window).
func GetModelHealth(c *gin.Context) {
	days, _ := strconv.Atoi(c.DefaultQuery("days", "7"))
	if days <= 0 || days > 90 {
		days = 7
	}
	now := time.Now().Unix()
	cutoff := now - int64(days)*24*3600
	// 心跳条按桶聚合：桶宽随窗口选，起点对齐到桶边界，前端才能按 Start 无缝拼接
	bucketSeconds := healthTrendBucketSeconds(days)
	windowStart := cutoff - cutoff%bucketSeconds
	channelID, _ := strconv.Atoi(c.Query("channel_id"))
	q := strings.TrimSpace(c.Query("q"))
	unhealthyOnly := c.Query("unhealthy") == "true" || c.Query("unhealthy") == "1"

	query := model.DB.Model(&model.ChannelTestRecord{}).Where("created_at >= ?", cutoff)
	if channelID > 0 {
		query = query.Where("channel_id = ?", channelID)
	}
	if q != "" {
		like := "%" + q + "%"
		if c.GetInt("role") < common.RoleAdminUser {
			// Channel names are masked for non-admin viewers, so searching by one
			// would only leak whether it exists: match model names for them.
			query = query.Where("model_name LIKE ?", like)
		} else {
			query = query.Where("(channel_name LIKE ? OR model_name LIKE ?)", like, like)
		}
	}

	var records []model.ChannelTestRecord
	if err := query.Find(&records).Error; err != nil {
		common.ApiError(c, err)
		return
	}

	rows := model.AggregateChannelTestRecords(records, windowStart, now, bucketSeconds)
	// 渠道名用 channels 表的实时名称（探活记录里只是写入时的快照，改名后会过期）
	if len(rows) > 0 {
		ids := make([]int, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.ChannelId)
		}
		var channels []model.Channel
		if err := model.DB.Model(&model.Channel{}).Select("id", "name").Where("id IN ?", ids).Find(&channels).Error; err == nil {
			idToName := make(map[int]string, len(channels))
			for _, ch := range channels {
				idToName[ch.Id] = ch.Name
			}
			rows = model.ApplyChannelNames(rows, idToName)
		}
	}
	if c.GetInt("role") < common.RoleAdminUser {
		// Non-admin viewers get the same per-channel rows (the page renders one
		// card per channel with that channel's success rate), but channel
		// identity, per-channel latency and error reasons must not leak — the
		// channel id is the only identifier they receive.
		rows = model.MaskChannelIdentityForViewer(rows)
	}
	if unhealthyOnly {
		filtered := rows[:0]
		for _, row := range rows {
			if row.SuccessRate < 100 {
				filtered = append(filtered, row)
			}
		}
		rows = filtered
	}
	common.ApiSuccess(c, rows)
}

// GetModelHealthOverview 返回单个模型的性能概览（弹窗顶部）：模型级成功率、
// 成功请求的延迟分位数、流式首字中位数、生成速度，以及按 days 选桶宽的走势。
//
// 数据源与健康页其余部分同一张表（channel_test_records，含探测与真实流量），
// 不引入第二套统计——同一页上不会出现两个互相矛盾的成功率。
func GetModelHealthOverview(c *gin.Context) {
	modelName := strings.TrimSpace(c.Query("model"))
	if modelName == "" {
		common.ApiErrorMsg(c, "model is required")
		return
	}
	days, _ := strconv.Atoi(c.DefaultQuery("days", "1"))
	if days <= 0 {
		days = 1
	}
	if days > 90 {
		days = 90
	}
	now := time.Now().Unix()
	cutoff := now - int64(days)*24*3600
	bucketSeconds := healthTrendBucketSeconds(days)
	windowStart := cutoff - cutoff%bucketSeconds

	var records []model.ChannelTestRecord
	err := model.DB.Model(&model.ChannelTestRecord{}).
		Where("model_name = ? AND created_at >= ?", modelName, cutoff).
		Find(&records).Error
	if err != nil {
		common.ApiError(c, err)
		return
	}
	overview := model.BuildModelHealthOverview(modelName, records, windowStart, now, bucketSeconds)
	if c.GetInt("role") < common.RoleAdminUser {
		overview = model.MaskOverviewLatency(overview)
	}
	common.ApiSuccess(c, overview)
}

// GetChannelTestRecords returns the raw paginated test history for a channel
// (and optional model), newest first, for the detail drawer.
func GetChannelTestRecords(c *gin.Context) {
	channelID, _ := strconv.Atoi(c.Query("channel_id"))
	modelName := strings.TrimSpace(c.Query("model"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	query := model.DB.Model(&model.ChannelTestRecord{})
	if channelID > 0 {
		query = query.Where("channel_id = ?", channelID)
	}
	if modelName != "" {
		query = query.Where("model_name = ?", modelName)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		common.ApiError(c, err)
		return
	}

	var records []model.ChannelTestRecord
	if err := query.Order("created_at desc, id desc").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&records).Error; err != nil {
		common.ApiError(c, err)
		return
	}

	common.ApiSuccess(c, gin.H{
		"records": records,
		"total":   total,
	})
}
