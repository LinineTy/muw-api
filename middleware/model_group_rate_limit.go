// @muw-owned
package middleware

import (
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

// 四层限速（）：渠道 × 模型 / 模型组 / 用户 / 用户 × 模型组，一次请求取最严，超限回 429。
// 计数口径：**渠道侧全站共享一个桶**（保护上游），用户侧按用户各自计数。
// 窗口：QPS = 1 秒固定窗，RPM = 60 秒固定窗 —— 同一秒第 N+1 条就掐。
var memoryLimiterOnce sync.Once

func ModelGroupRateLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 进程内限流器（无 Redis 时的计数兜底）只初始化一次：未初始化就 Request 会在 nil map 上写。
		memoryLimiterOnce.Do(func() { inMemoryRateLimiter.Init(time.Minute) })
		userId := c.GetInt("id")
		group := currentUsingGroup(c)
		if userId > 0 {
			rpm, qps := model.EffectiveUserRateLimit(userId, group)
			if qps > 0 && !takeRateWindow(c, "MGRLQ", strconv.Itoa(userId)+":"+group, qps, 1) {
				abortWithOpenAiMessage(c, http.StatusTooManyRequests, fmt.Sprintf("已达每秒请求上限（%d 次/秒）", qps))
				return
			}
			if rpm > 0 && !takeRateWindow(c, "MGRLR", strconv.Itoa(userId)+":"+group, rpm, 60) {
				abortWithOpenAiMessage(c, http.StatusTooManyRequests, fmt.Sprintf("已达每分钟请求上限（%d 次/分钟）", rpm))
				return
			}
		}
		c.Next()
	}
}

// CheckChannelModelRateLimit 渠道 × 模型：全站共享一个桶。返回 false 表示已超限（并已写入 429）。
func CheckChannelModelRateLimit(c *gin.Context, channelId int, modelName string) bool {
	rpm, qps := model.EffectiveChannelModelRateLimit(channelId, modelName)
	tag := strconv.Itoa(channelId) + ":" + modelName
	if qps > 0 && !takeRateWindow(c, "MGRLCQ", tag, qps, 1) {
		abortWithOpenAiMessage(c, http.StatusTooManyRequests, fmt.Sprintf("渠道 %d 的 %s 已达每秒上限（%d 次/秒）", channelId, modelName, qps))
		return false
	}
	if rpm > 0 && !takeRateWindow(c, "MGRLCR", tag, rpm, 60) {
		abortWithOpenAiMessage(c, http.StatusTooManyRequests, fmt.Sprintf("渠道 %d 的 %s 已达每分钟上限（%d 次/分钟）", channelId, modelName, rpm))
		return false
	}
	return true
}

// takeRateWindow 固定窗计数：有 Redis 走 Lua 固定窗（全站一致），否则退回进程内限流器。
func takeRateWindow(c *gin.Context, mark, suffix string, limit int, windowSeconds int64) bool {
	key := mark + suffix
	if common.RedisEnabled {
		allowed, _, _, err := redisFixedWindowTake(c.Request.Context(), key, limit, windowSeconds)
		if err == nil {
			return allowed
		}
		common.SysLog("固定窗限流不可用，退回内存计数: " + err.Error())
	}
	return inMemoryRateLimiter.Request(key, limit, windowSeconds)
}

func currentUsingGroup(c *gin.Context) string {
	if v := common.GetContextKeyString(c, constant.ContextKeyUsingGroup); v != "" {
		return v
	}
	if v := common.GetContextKeyString(c, constant.ContextKeyTokenGroup); v != "" {
		return v
	}
	return common.GetContextKeyString(c, constant.ContextKeyUserGroup)
}
