package controller

import (
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
)

// GetEmailProviderUsage 返回发信通道在服务商侧的额度与域名状态。
// 密钥只在服务端使用，响应里只有数字与状态。
func GetEmailProviderUsage(c *gin.Context) {
	id := strings.TrimSpace(c.Query("id"))
	entries := common.EffectiveEmailProviders()
	var target *common.EmailProviderEntry
	for i := range entries {
		if entries[i].ID == id {
			target = &entries[i]
			break
		}
	}
	if target == nil {
		common.ApiErrorMsg(c, "邮件通道不存在")
		return
	}
	if target.Type != common.EmailProviderTypeResend {
		common.ApiErrorMsg(c, "只有 Resend 通道能查询额度")
		return
	}

	usage, err := common.FetchResendUsage(target.APIKey)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	domains, err := common.FetchResendDomains(target.APIKey)
	if err != nil {
		// 域名读不到不影响额度展示
		common.SysError(common.LogText("read Resend domains failed: %s", err.Error()))
		domains = nil
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"usage":   usage,
			"domains": domains,
		},
	})
}
