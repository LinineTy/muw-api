package controller

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// ChannelCodingPlanQuota 查询渠道的编码套餐余量。
// 余量挂在账户上：渠道必须有绑定账户，且该账户显式配置了监控厂商；key 用账户的套餐
// 专用 key，留空则用账户自身 key（多 key 取第一把）。
func ChannelCodingPlanQuota(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiErrorMsg(c, "Invalid channel id")
		return
	}
	channel, err := model.GetChannelById(id, true)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	provider, apiKey, baseURL, err := codingPlanTargetOfChannel(channel)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	quota, err := service.QueryCodingPlanQuota(c.Request.Context(), provider, apiKey, baseURL)
	if err != nil {
		common.ApiErrorMsg(c, fmt.Sprintf("Failed to query coding plan quota: %s", err.Error()))
		return
	}
	common.ApiSuccess(c, quota)
}

// codingPlanTargetOfChannel 渠道视角的余量查询目标：凭证真相源是渠道绑定的账户。
func codingPlanTargetOfChannel(channel *model.Channel) (service.CodingPlanProvider, string, string, error) {
	if channel.Account == nil {
		return "", "", "", errors.New("channel has no bound account to query coding plan quota")
	}
	provider, err := service.ResolveAccountCodingPlanProvider(channel.Account)
	if err != nil {
		return "", "", "", err
	}
	key, err := CodingPlanQueryKeyOfAccount(channel.Account)
	if err != nil {
		return "", "", "", err
	}
	return provider, key, accountBaseURL(channel.Account), nil
}

// CodingPlanQueryKeyOfAccount 账户的余量查询 key：套餐专用 key 优先；留空用账户自身 key
// （多 key 账户取第一把——2026-09-10 定，取代此前"多 key 拒绝查询"）。
func CodingPlanQueryKeyOfAccount(account *model.Account) (string, error) {
	if key := strings.TrimSpace(account.CodingPlanKey); key != "" {
		return key, nil
	}
	keys := account.GetKeys()
	if len(keys) == 0 {
		return "", errors.New("account has no key to query coding plan quota")
	}
	key := strings.TrimSpace(keys[0])
	if key == "" {
		return "", errors.New("account has no key to query coding plan quota")
	}
	return key, nil
}
