// @muw-owned
package controller

import (
	"net"
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

// GetApiDomainStats 返回专属域使用情况：已分配前缀的账号数、账号总数、当前母域与强制开关。
func GetApiDomainStats(c *gin.Context) {
	assigned, total, err := model.CountApiLabelAssignments()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"assigned": assigned,
			"total":    total,
			"domains":  common.ApiDomains,
			"enforced": common.ApiDomainEnforce,
		},
	})
}

// CheckApiDomains 从服务端逐个探测母域：请求 https://<domain>/api/status。
// 解析失败、证书错误、CDN 拦截都会体现在 error 或 status 上，用于设置页的连通性检测。
func CheckApiDomains(c *gin.Context) {
	type probeResult struct {
		Domain    string `json:"domain"`
		OK        bool   `json:"ok"`
		Status    int    `json:"status"`
		LatencyMs int64  `json:"latency_ms"`
		DNSMs     int64  `json:"dns_ms"`
		Error     string `json:"error,omitempty"`
	}
	client := &http.Client{Timeout: 6 * time.Second}
	results := make([]probeResult, 0, len(common.ApiDomains))
	for _, domain := range common.ApiDomains {
		item := probeResult{Domain: domain}
		start := time.Now()
		// 先单独解析一次：DNS 失败与 HTTP 失败的原因完全不同，混在一起会误导排查方向。
		if _, lookupErr := net.LookupHost(domain); lookupErr != nil {
			item.LatencyMs = time.Since(start).Milliseconds()
			item.Error = "DNS 解析失败：" + lookupErr.Error()
			results = append(results, item)
			continue
		}
		item.DNSMs = time.Since(start).Milliseconds()
		resp, err := client.Get("https://" + domain + "/api/status")
		item.LatencyMs = time.Since(start).Milliseconds()
		if err != nil {
			item.Error = err.Error()
			results = append(results, item)
			continue
		}
		item.Status = resp.StatusCode
		item.OK = resp.StatusCode == http.StatusOK
		resp.Body.Close()
		results = append(results, item)
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": results})
}
