// @muw-owned
package controller

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

// GetUserChannelBlocks 列出该用户被拿掉的渠道（管理端）。
func GetUserChannelBlocks(c *gin.Context) {
	userId, err := strconv.Atoi(c.Param("id"))
	if err != nil || userId <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	rows, err := model.ListUserChannelBlocks(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, row := range rows {
		name := ""
		if channel, cacheErr := model.CacheGetChannel(row.ChannelId); cacheErr == nil && channel != nil {
			name = channel.Name
		}
		items = append(items, gin.H{
			"channel_id":   row.ChannelId,
			"channel_name": name,
			"remark":       row.Remark,
			"created_at":   row.CreatedAt,
		})
	}
	common.ApiSuccess(c, gin.H{"items": items})
}

type addUserChannelBlockRequest struct {
	ChannelId int `json:"channel_id"`
	// ChannelIds 批量写法：与 channel_id 二选一，重复的规则按"已存在"跳过。
	ChannelIds []int  `json:"channel_ids"`
	Remark     string `json:"remark"`
}

// AddUserChannelBlock 给该用户拿掉一条渠道。永久规则，不带过期时间。
func AddUserChannelBlock(c *gin.Context) {
	userId, err := strconv.Atoi(c.Param("id"))
	if err != nil || userId <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	var req addUserChannelBlockRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	channelIds := req.ChannelIds
	if len(channelIds) == 0 && req.ChannelId > 0 {
		channelIds = []int{req.ChannelId}
	}
	if len(channelIds) == 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	if _, err := model.GetUserById(userId, false); err != nil {
		common.ApiErrorMsg(c, "用户不存在")
		return
	}
	for _, channelId := range channelIds {
		if channelId <= 0 {
			common.ApiErrorMsg(c, "参数错误")
			return
		}
		if _, err := model.CacheGetChannel(channelId); err != nil {
			common.ApiErrorMsg(c, fmt.Sprintf("渠道 #%d 不存在", channelId))
			return
		}
	}
	added := 0
	if len(channelIds) == 1 {
		block := &model.UserChannelBlock{
			UserId:    userId,
			ChannelId: channelIds[0],
			Remark:    req.Remark,
		}
		if err := model.AddUserChannelBlock(block); err != nil {
			if errors.Is(err, model.ErrUserChannelBlockExists) {
				common.ApiErrorMsg(c, "该用户已经禁用过这条渠道")
				return
			}
			common.ApiError(c, err)
			return
		}
		added = 1
	} else {
		// 批量：单事务，要么全写进去，要么一条都不写。
		count, err := model.BatchAddUserChannelBlocks(userId, channelIds, req.Remark)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		added = count
	}
	// 渠道 id 在请求体里，兜底审计只能取到路由参数（:id）⇒ 这里手动埋点，
	// 否则审计内容会渲染成 "Removed channel  from routing for user #25"。
	if len(channelIds) > 1 {
		ids := make([]string, 0, len(channelIds))
		for _, channelId := range channelIds {
			ids = append(ids, strconv.Itoa(channelId))
		}
		recordManageAudit(c, "user.channel_block_batch", map[string]any{
			"id":          userId,
			"channel_ids": strings.Join(ids, ", "),
			"count":       len(ids),
			"added":       added,
		})
		common.ApiSuccess(c, gin.H{"added": added})
		return
	}
	if len(channelIds) == 1 {
		recordManageAudit(c, "user.channel_block", map[string]any{
			"id":         userId,
			"channel_id": channelIds[0],
		})
	}
	common.ApiSuccess(c, nil)
}

// DeleteUserChannelBlock 放回一条渠道。
func DeleteUserChannelBlock(c *gin.Context) {
	userId, err := strconv.Atoi(c.Param("id"))
	if err != nil || userId <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	channelId, err := strconv.Atoi(c.Param("channel_id"))
	if err != nil || channelId <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	if err := model.DeleteUserChannelBlock(userId, channelId); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "user.channel_unblock", map[string]any{
		"id":         userId,
		"channel_id": channelId,
	})
	common.ApiSuccess(c, nil)
}

// GetChannelBlockedUsers 渠道视角：谁被拿掉了这条渠道（管理端）。
func GetChannelBlockedUsers(c *gin.Context) {
	channelId, err := strconv.Atoi(c.Param("id"))
	if err != nil || channelId <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("p", "1"))
	if page <= 0 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "100"))
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 100
	}
	rows, total, err := model.ListChannelBlockUsers(channelId, (page-1)*pageSize, pageSize)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"items": rows, "total": total, "page": page, "page_size": pageSize})
}
