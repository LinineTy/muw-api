// @muw-owned
package controller

import (
	"errors"
	"strconv"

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
	ChannelId int    `json:"channel_id"`
	Remark    string `json:"remark"`
}

// AddUserChannelBlock 给该用户拿掉一条渠道。永久规则，不带过期时间。
func AddUserChannelBlock(c *gin.Context) {
	userId, err := strconv.Atoi(c.Param("id"))
	if err != nil || userId <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	var req addUserChannelBlockRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.ChannelId <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	if _, err := model.GetUserById(userId, false); err != nil {
		common.ApiErrorMsg(c, "用户不存在")
		return
	}
	if _, err := model.CacheGetChannel(req.ChannelId); err != nil {
		common.ApiErrorMsg(c, "渠道不存在")
		return
	}
	block := &model.UserChannelBlock{
		UserId:    userId,
		ChannelId: req.ChannelId,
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
	common.ApiSuccess(c, nil)
}

// GetChannelBlockedUsers 渠道视角：谁被拿掉了这条渠道（管理端）。
func GetChannelBlockedUsers(c *gin.Context) {
	channelId, err := strconv.Atoi(c.Param("id"))
	if err != nil || channelId <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	rows, err := model.ListChannelBlockUsers(channelId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"items": rows})
}
