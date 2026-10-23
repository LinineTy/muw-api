package controller

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

// quotaToDisplayAmount 把内部 quota 换算成站点展示口径。
// OpenAI 兼容接口中的 *_USD 字段含义保持“额度单位”对应值，
// 以站点“额度展示类型”为准：
// - USD: 直接除以 QuotaPerUnit
// - CNY: 先转 USD 再乘汇率
// - TOKENS: 直接使用 tokens 数量
func quotaToDisplayAmount(quota int) float64 {
	amount := float64(quota)
	switch operation_setting.GetQuotaDisplayType() {
	case operation_setting.QuotaDisplayTypeCNY:
		amount = amount / common.QuotaPerUnit * operation_setting.USDExchangeRate
	case operation_setting.QuotaDisplayTypeTokens:
		// amount 保持 tokens 数值
	default:
		amount = amount / common.QuotaPerUnit
	}
	return amount
}

func GetSubscription(c *gin.Context) {
	var remainQuota int
	var usedQuota int
	var err error
	var token *model.Token
	var expiredTime int64
	if common.DisplayTokenStatEnabled {
		tokenId := c.GetInt("token_id")
		token, err = model.GetTokenById(tokenId)
		expiredTime = token.ExpiredTime
		remainQuota = token.RemainQuota
		usedQuota = token.UsedQuota
	} else {
		userId := c.GetInt("id")
		remainQuota, err = model.GetUserQuota(userId, false)
		usedQuota, err = model.GetUserUsedQuota(userId)
	}
	if expiredTime <= 0 {
		expiredTime = 0
	}
	if err != nil {
		openAIError := types.OpenAIError{
			Message: err.Error(),
			Type:    "upstream_error",
		}
		c.JSON(200, gin.H{
			"error": openAIError,
		})
		return
	}
	amount := quotaToDisplayAmount(remainQuota + usedQuota)
	if token != nil && token.UnlimitedQuota {
		amount = 100000000
	}
	subscription := OpenAISubscriptionResponse{
		Object:             "billing_subscription",
		HasPaymentMethod:   true,
		SoftLimitUSD:       amount,
		HardLimitUSD:       amount,
		SystemHardLimitUSD: amount,
		AccessUntil:        expiredTime,
	}
	c.JSON(200, subscription)
	return
}

func GetUsage(c *gin.Context) {
	var quota int
	var err error
	var token *model.Token
	if common.DisplayTokenStatEnabled {
		tokenId := c.GetInt("token_id")
		token, err = model.GetTokenById(tokenId)
		quota = token.UsedQuota
	} else {
		userId := c.GetInt("id")
		quota, err = model.GetUserUsedQuota(userId)
	}
	if err != nil {
		openAIError := types.OpenAIError{
			Message: err.Error(),
			Type:    "new_api_error",
		}
		c.JSON(200, gin.H{
			"error": openAIError,
		})
		return
	}
	amount := quotaToDisplayAmount(quota)
	usage := OpenAIUsageResponse{
		Object:     "list",
		TotalUsage: amount * 100,
	}
	c.JSON(200, usage)
	return
}

// OpenAICreditGrantsResponse 对应 OpenAI /dashboard/billing/credit_grants 的响应体。
// 与 subscription/usage 需要两次请求不同，这里一次给出“总额度 / 已用 / 剩余”，
// 供只发起单次余额查询的客户端直接取剩余额度。
type OpenAICreditGrantsResponse struct {
	Object         string  `json:"object"`
	TotalGranted   float64 `json:"total_granted"`
	TotalUsed      float64 `json:"total_used"`
	TotalAvailable float64 `json:"total_available"`
}

func GetCreditGrants(c *gin.Context) {
	var remainQuota int
	var usedQuota int
	var err error
	var unlimited bool
	if common.DisplayTokenStatEnabled {
		tokenId := c.GetInt("token_id")
		var token *model.Token
		token, err = model.GetTokenById(tokenId)
		if err == nil && token != nil {
			remainQuota = token.RemainQuota
			usedQuota = token.UsedQuota
			unlimited = token.UnlimitedQuota
		}
	} else {
		userId := c.GetInt("id")
		remainQuota, err = model.GetUserQuota(userId, false)
		if err == nil {
			usedQuota, err = model.GetUserUsedQuota(userId)
		}
	}
	if err != nil {
		openAIError := types.OpenAIError{
			Message: err.Error(),
			Type:    "new_api_error",
		}
		c.JSON(200, gin.H{
			"error": openAIError,
		})
		return
	}
	grants := OpenAICreditGrantsResponse{
		Object:       "credit_summary",
		TotalGranted: quotaToDisplayAmount(remainQuota + usedQuota),
		TotalUsed:    quotaToDisplayAmount(usedQuota),
	}
	if unlimited {
		// 无限额度令牌没有真实余量，口径与 GetSubscription 的 hard_limit_usd 保持一致
		grants.TotalGranted = 100000000
		grants.TotalAvailable = 100000000
	} else {
		grants.TotalAvailable = quotaToDisplayAmount(remainQuota)
	}
	c.JSON(200, grants)
}
