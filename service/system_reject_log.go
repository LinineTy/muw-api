// @muw-owned
package service

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"

	"github.com/gin-gonic/gin"
)

// RecordSystemRejectLog 给"本站闸门拒绝"写一条 type=5 使用日志。
//
// 这类拒绝的请求没有到达上游（限速 / 模型自动禁用 / 无可用账户），既不是渠道的病
// 也不是用户写错了请求：不进模型健康度（见 model.IsSystemRejectionError），但使用
// 日志里必须留痕，否则只能从容器日志里猜。
//
// relayInfo 为 nil 表示第一跳就被拦下（Distribute 里，Relay 还没有进入）。
// channelID 传被拒的那条渠道，而不是上一次尝试的渠道。
func RecordSystemRejectLog(c *gin.Context, relayInfo *relaycommon.RelayInfo,
	apiErr *types.NewAPIError, modelName string, channelID int) {
	if c == nil || apiErr == nil {
		return
	}
	// 日志落库要先读用户设置（会走缓存与数据库）。初始化不完整的进程（单测、
	// 还没连上存储）里这一步会直接解引用空客户端，所以先确认存储可用。
	if model.DB == nil || model.LOG_DB == nil || (common.RedisEnabled && common.RDB == nil) {
		return
	}
	// 选不到渠道与上下文超限各自已有日志入口，不重复写。
	switch apiErr.GetErrorCode() {
	case types.ErrorCodeGetChannelFailed, types.ErrorCodeContextWindowExceeded:
		return
	}
	other := model.NewLogOther()
	if relayInfo != nil {
		AppendRelayLogAdminInfo(c, relayInfo, other)
		if relayInfo.OriginModelName != "" {
			modelName = relayInfo.OriginModelName
		}
	}
	if c.Request != nil && c.Request.URL != nil {
		other.SetPublic("request_path", c.Request.URL.Path)
	}
	other.SetPublic("error_code", apiErr.GetErrorCode())
	other.SetPublic("status_code", apiErr.StatusCode)
	other.SetPublic("system_reject", true)
	other.SetPublic("blocked_channel_id", channelID)
	// 本站闸门（限速 / 自动禁用 / 无可用账户）与内容无关，不进标记词分析。
	other.SetPublic(MarkerAnalysisExemptKey, true)

	model.RecordErrorLog(c, c.GetInt("id"), channelID, modelName,
		c.GetString("token_name"), apiErr.MaskSensitiveErrorWithStatusCode(),
		c.GetInt("token_id"), 0,
		common.GetContextKeyBool(c, constant.ContextKeyIsStream),
		common.GetContextKeyString(c, constant.ContextKeyUsingGroup), other)
}
