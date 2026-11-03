// @muw-owned
//
// 存量数据迁移：把「一个停用原因」的旧写法折成「谁在按着」的新写法。
//
// 只处理 status=3（自动停用）的渠道，一次过、幂等（已带 disable_sources 的直接跳过）：
//   - 账户侧原因（套餐耗尽 / 手动停用规则 / 代理不可达）→ account:<主账户 id>
//   - 模型自动禁用规则 → guard:legacy（对账任务随后会用真实规则 id 重写，规则已不生效则摘掉）
//   - relay 报错 / 多 key 全废 / 其它文本 → 原样保留（那套仍然按 key 级工作，不进集合）
package model

import (
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	// channelDisableSourceLegacyGuard 旧版规则停用留下的来源占位。
	channelDisableSourceLegacyGuard = "guard:legacy"
	// channelDisableSourceLegacyAccount 拿不到主账户时的兜底。
	channelDisableSourceLegacyAccount = "account:0"
)

// migrateChannelDisableSources 把旧的 status_reason 折算成来源集合（一次性）。
func migrateChannelDisableSources(db *gorm.DB) error {
	var channels []*Channel
	if err := db.Where("status = ?", common.ChannelStatusAutoDisabled).Find(&channels).Error; err != nil {
		return err
	}
	changed := 0
	for _, channel := range channels {
		info := channel.GetOtherInfo()
		if _, exists := info[channelDisableSourcesKey]; exists {
			continue
		}
		reason := strings.TrimSpace(fmt.Sprint(info["status_reason"]))
		source := ""
		switch {
		case strings.HasPrefix(reason, "模型自动禁用："):
			// 规则停用：先落成占位，对账任务会把真实规则 id 补上，规则已失效则摘掉。
			source = channelDisableSourceLegacyGuard
		case reason == "coding plan quota exhausted",
			reason == "matched the manual disable rule",
			reason == "proxy unreachable":
			if channel.AccountId > 0 {
				source = ChannelDisableSourceAccount(channel.AccountId)
			} else {
				source = channelDisableSourceLegacyAccount
			}
		}
		if source == "" {
			continue
		}
		info[channelDisableSourcesKey] = map[string]string{source: reason}
		channel.SetOtherInfo(info)
		if err := db.Model(&Channel{}).Where("id = ?", channel.Id).
			Update("other_info", channel.OtherInfo).Error; err != nil {
			return err
		}
		changed++
	}
	if changed > 0 {
		common.SysLog(common.LogText("channel disable sources migrated: %d channels", changed))
	}
	return nil
}
