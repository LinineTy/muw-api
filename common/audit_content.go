package common

import (
	"fmt"
	"os"
	"regexp"
)

// auditContentTemplates 将稳定的操作标识 action 映射为英文兜底模板，渲染后写入
// Log.Content（供导出等非本地化消费者使用）。占位符为 ${name}，由该
// action 的 params 填充。本地化展示文案在前端 i18n 模板中维护，本表是语言中立的
// 英文基线——调用方因此无需在每个埋点处手写句子（避免与 params 重复书写同一份值）。
// 放在 common 包：controller（手动埋点）与 middleware（兜底审计）都要用它渲染
// content，避免两处各自维护一份。
var auditContentTemplates = map[string]string{
	"user.create":           "Created user ${username} (role ${role})",
	"user.update":           "Updated user ${username} (ID: ${id})",
	"user.delete":           "Deleted user ${username} (ID: ${id})",
	"user.manage":           "Performed ${action} on user ${username} (ID: ${id})",
	"user.quota_add":        "Increased user quota by ${quota}",
	"user.quota_subtract":   "Decreased user quota by ${quota}",
	"user.quota_override":   "Overrode user quota from ${from} to ${to}",
	"user.binding_clear":    "Cleared ${bindingType} binding for user ${username}",
	"user.2fa_disable":      "Force-disabled two-factor authentication for the user",
	"user.passkey_register": "Registered a passkey",
	"user.passkey_delete":   "Deleted a passkey",
	"user.reset_passkey":    "Reset the user passkey",
	"user.topup_complete":   "Completed top-up order for the user",
	"user.oauth_unbind":     "Removed an OAuth binding for the user",
	// 用户 × 渠道 的永久禁用：路由参数是 :id（用户）与 :channel_id（渠道）。
	"user.channel_block":       "Removed channel ${channel_id} from routing for user #${id}",
	"user.channel_block_batch": "Removed ${added} of ${count} channels from routing for user #${id}: ${channel_ids}",
	"user.channel_unblock":     "Restored channel ${channel_id} to routing for user #${id}",
	"option.update":            "Updated system setting ${key}",
	"option.update_bulk":       "Updated system settings ${keys}",
	// 通知页的「发送测试通知」：不写配置，只验证通道是否通畅。
	"option.notifications_test":   "Sent a test notification",
	"option.notification_deliver": "Sent a custom notice to ${count} of ${requested} user(s) via ${channels}: ${title} (skipped ${skipped})",

	"option.passkey_domains":           "Updated Passkey domains: removed ${domains}; affected ${known}; unknown ${unknown}",
	"option.passkey_domains_confirmed": "Confirmed removal of Passkey domains: ${domains}; affected ${known}; unknown ${unknown}",
	"option.passkey_domains_blocked":   "Passkey domain change blocked: ${domains}; affected ${known}; unknown ${unknown}",
	"option.passkey_domains_failed":    "Passkey domain update failed",
	"option.reset_ratio":               "Reset model ratios",
	"option.clear_affinity_cache":      "Cleared channel affinity cache",

	"channel.create":              "Created channel ${name} (type ${type}, count ${count})",
	"channel.update":              "Updated channel ${name} (ID: ${id})",
	"channel.delete":              "Deleted channel ${name} (ID: ${id})",
	"channel.delete_batch":        "Batch deleted ${count} channels",
	"channel.delete_disabled":     "Deleted all disabled channels (${count})",
	"channel.key_view":            "Viewed channel key ${name} (ID: ${id})",
	"channel.tag_disable":         "Disabled channels with tag ${tag}",
	"channel.tag_enable":          "Enabled channels with tag ${tag}",
	"channel.tag_edit":            "Edited channels with tag ${tag}",
	"channel.tag_batch_set":       "Batch set tag for ${count} channels",
	"channel.copy":                "Copied channel (source ID: ${sourceId}) to ${name} (new ID: ${id})",
	"channel.multi_key_manage":    "Multi-key management ${action} on channel (ID: ${id})",
	"channel.upstream_apply":      "Applied upstream model changes to channel (ID: ${id})",
	"channel.upstream_apply_all":  "Applied upstream model changes to ${count} channels",
	"channel.status_update":       "Updated channel status (ID: ${id})",
	"channel.status_update_batch": "Updated status of ${count} of ${total} channels",
	"channel.upstream_detect_all": "Started upstream model update detection (task ${task_id})",
	"channel.fix_abilities":       "Fixed channel abilities",
	"channel.fetch_models":        "Fetched upstream models",
	"channel.codex_refresh":       "Refreshed Codex credential (channel ID: ${id})",
	"channel.codex_reset_usage":   "Reset Codex usage (channel ID: ${id})",
	"channel.ollama_pull":         "Pulled Ollama model",
	"channel.ollama_pull_stream":  "Pulled Ollama model (streaming)",
	"channel.ollama_delete":       "Deleted Ollama model",
	"channel.upstream_detect":     "Detected upstream model updates",

	"redemption.create":         "Created ${count} redemption codes named ${name} (${quota} each)",
	"redemption.update":         "Updated a redemption code",
	"redemption.delete":         "Deleted a redemption code",
	"redemption.delete_invalid": "Deleted invalid redemption codes",

	"subscription.plan_reset":                   "Reset active subscriptions for plan ${plan_id}",
	"subscription.user_plan_reset":              "Reset active plan ${plan_id} subscriptions for user ${target_user_id}",
	"subscription.window_reset":                 "Reset window ${window_index} (${window_unit} ${window_value}, limit ${window_limit}) of subscription ${subscription_id} for user ${target_user_id}, freed ${freed_quota}",
	"subscription.plan_auto_renew_disabled":     "Turned off auto-renew for ${affected_count} of ${active_count} active subscriptions of plan ${plan_id}",
	"subscription.plan_status_update":           "Updated subscription plan status (ID: ${id})",
	"subscription.plan_delete":                  "Deleted subscription plan (ID: ${id})",
	"subscription.user_subscription_create":     "Created a subscription for user (ID: ${id})",
	"subscription.user_subscription_invalidate": "Invalidated user subscription (ID: ${id})",
	"subscription.user_subscription_delete":     "Deleted user subscription (ID: ${id})",
	"subscription.user_subscription_purge":      "Purged user subscription (ID: ${id})",
	"subscription.plan_create":                  "Created a subscription plan",
	"subscription.plan_update":                  "Updated a subscription plan",
	"subscription.bind":                         "Bound a subscription",
	"subscription.order_complete":               "Completed subscription order (trade no: ${trade_no})",
	"subscription.order_reject":                 "Rejected subscription order (trade no: ${trade_no})",

	"performance.reset_stats":            "Reset performance statistics",
	"performance.clear_disk_cache":       "Cleared disk cache",
	"performance.gc":                     "Triggered garbage collection",
	"performance.clear_logs":             "Cleared log files",
	"ratio_sync.fetch":                   "Fetched upstream ratios",
	"system_info.delete_stale_instances": "Deleted stale system instances",
	"system_info.delete_instance":        "Deleted system instance ${node_name}",
	"custom_oauth.discovery":             "Fetched custom OAuth discovery",
	"custom_oauth.create":                "Created a custom OAuth provider",
	"custom_oauth.update":                "Updated a custom OAuth provider",
	"custom_oauth.delete":                "Deleted a custom OAuth provider",

	// 预填组 / 供应商 / 模型元数据
	"prefill_group.create": "Created a prefill group",
	"prefill_group.update": "Updated a prefill group",
	"prefill_group.delete": "Deleted a prefill group",

	"vendor.create": "Created a vendor",
	"vendor.update": "Updated a vendor",
	"vendor.delete": "Deleted a vendor",

	"model.create":        "Created a model",
	"model.update":        "Updated a model",
	"model.delete":        "Deleted a model",
	"model.sync_upstream": "Synced upstream models",

	// 日志 / 图床
	"log.cleanup_start": "Log cleanup task started.",
	"image.upload":      "Uploaded an image to the image library",
	"image.delete":      "Deleted image (ID: ${id})",

	// 图床（用户云空间）
	"playground.image_cleanup":  "Cleaned up playground images (deleted ${deleted})",
	"playground.order_complete": "Completed a playground space order (trade no: ${trade_no})",
	"playground.order_reject":   "Rejected a playground space order (trade no: ${trade_no})",

	"home_page_theme.import":        "Imported landing page theme ${theme_name} (ID: ${theme_id})",
	"home_page_theme.select":        "Selected landing page theme (ID: ${theme_id})",
	"home_page_theme.manual_update": "Updated the manual landing page preset",
	"home_page_theme.delete":        "Deleted landing page theme ${theme_name} (ID: ${theme_id})",

	// 风控（信誉分/敏感词/标记词分析）
	"risk_control.adjust":                       "Adjusted credit score by ${points} points for user ${target_user_id}",
	"risk_control.revert_keyword_deduction":     "Reverted a sensitive-word deduction of ${points} points (log #${log_id}) for user ${target_user_id}",
	"risk_control.revert_keyword_deductions":    "Batch reverted ${count} sensitive-word deductions (${users} users, ${points} points restored)",
	"risk_control.revert_keyword_hits":          "Reverted all deductions hitting keyword ${keyword} (${count} logs, ${points} points restored)",
	"risk_control.markers_update":               "Updated violation markers",
	"risk_control.markers_reset":                "Reset violation markers to defaults",
	"risk_control.analyze_markers":              "Ran marker analysis on recent error logs",
	"risk_control.regenerate_analysis_token":    "Regenerated the internal marker analysis token",
	"risk_control.fetch_upstream_models":        "Fetched upstream models for marker analysis",
	"risk_control.marker_accept":                "Accepted marker suggestion ${id}",
	"risk_control.marker_reject":                "Rejected marker suggestion ${id}",
	"risk_control.pledge":                       "Completed the content-safety pledge (+${points} points)",
	"risk_control.marker_analysis_prompt_reset": "Restored the marker analysis prompt to default",
	"risk_control.reset_credit_scores":          "Reset all user credit scores to the full score (${full_score})",

	"operation.vision_fallback_prompt_reset": "Restored the vision fallback description prompt to default",
	"user.account_delete":                    "Account deletion",
	"access_token.generate":                  "Generated an access token",
	"access_token.revoke":                    "Revoked an access token",
	"access_token.rename":                    "Renamed an access token",
	"access_token.update":                    "Changed access token permissions",
	"user.2fa_setup":                         "Started two-factor authentication setup",
	"user.2fa_enable":                        "Enabled two-factor authentication",
	"user.2fa_disable_self":                  "Disabled two-factor authentication",
	"user.2fa_backup_codes":                  "Regenerated two-factor backup codes",
	"user.security_verify":                   "Completed security verification",
	"user.password_change":                   "Account password change",
	"user.binding_start":                     "Account binding request",
	"user.binding_bind":                      "Account binding",
	"user.binding_unbind":                    "Account unlinking",
	"user.email_binding_resend":              "Email confirmation code resend",
	"redemption.delete_batch":                "Batch deleted ${count} redemption codes",
	// 账户（凭证载体）：与渠道同构，但停/启的是账户。
	"account.create":            "Created account ${name} (type ${type}, ID: ${id})",
	"account.update":            "Updated account ${name} (ID: ${id})",
	"account.delete":            "Deleted account ${name} (ID: ${id})",
	"account.key_view":          "Viewed the key of account ${name} (ID: ${id})",
	"account.multi_key_manage":  "Managed account keys in multi-key mode",
	"account.coding_plan_reset": "Reset the coding plan usage of account ${id}",
	"subscription.reset_window": "Reset the usage window of subscription ${id}",
	"channel.priority_reorder":  "Reordered the channel priority",
	"file.upload":               "Uploaded a file",
	"file.delete":               "Deleted file ${id}",

	// 模型元数据 / 定价
	"model.delete_batch":   "Batch deleted ${count} models",
	"model.metadata.sync":  "Synced model metadata (${created} created, ${updated} updated)",
	"model.pricing.update": "Updated pricing for ${count} models",

	// 厂商
	"vendor.metadata.save":   "Saved vendor ${name}",
	"vendor.metadata.delete": "Deleted vendor (ID: ${vendor_id})",
	"vendor.assign":          "Assigned models to vendor (target ID: ${target_vendor_id})",
	"vendor.merge":           "Merged vendors into vendor ${target_vendor_id}",

	// 代理 / 任务 / 模型组 / 限速 / 插件 / 分组置顶 / 归属地库
	"proxy.test":                    "Tested proxy ${id}",
	"proxy.update":                  "Updated proxy ${id}",
	"proxy.backfill":                "Backfilled proxies from account settings",
	"system_task.clear_history":     "Cleared system task history",
	"model_group.rate_limit_save":   "Saved a request rate limit rule",
	"model_group.rate_limit_delete": "Deleted request rate limit rule (ID: ${id})",
	"model_group.save":              "Saved a model group",
	"model_group.delete":            "Deleted model group (ID: ${id})",
	"model_group.user_group_assign": "Updated model groups assigned to user groups",
	"option.model_pricing_preview":  "Previewed model pricing changes",
	"option.request_policy":         "Updated request routing policy",
	"group_pin.product_save":        "Saved a pinned-group product",
	"group_pin.release":             "Released a user's pinned group",
	"plugin.task_save":              "Uploaded a task plugin",
	"plugin.task_activate":          "Activated task plugin ${key}",
	"plugin.task_version_delete":    "Deleted version ${version} of task plugin ${key}",
	"ip_geo.update":                 "Updated the IP geolocation database",

	// 模型组分配/挂载、代理增删、置顶商品删除、插件状态、价格换算、测活开关、厂商预览
	"model_group.assignment_save":   "Saved channel picks for a model in a model group",
	"model_group.assignment_toggle": "Toggled a channel pick for a model in a model group",
	"model_group.models_save":       "Saved the mounted models of a model group",
	"model_group.model_toggle":      "Toggled a mounted model in a model group",
	"proxy.create":                  "Created a proxy",
	"proxy.delete":                  "Deleted proxy (ID: ${id})",
	"group_pin.product_delete":      "Deleted pinned-group product (ID: ${id})",
	"plugin.task_update":            "Updated a task plugin",
	"plugin.task_status":            "Updated the status of task plugin ${key}",
	"plugin.task_dryrun":            "Dry-ran task plugin ${key}",
	"plugin.task_sources_update":    "Updated the task plugin marketplace sources",
	"option.model_pricing_convert":  "Previewed the model pricing conversion",
	"probe_guard.flag_update":       "Updated probe guard flag (ID: ${id})",
	"vendor.operation_preview":      "Previewed a vendor operation",
	"oidc.application_review":       "Reviewed OIDC application (ID: ${id})",
}

// auditPlaceholderRe 匹配模板里的 ${name} 占位符，用于校验参数是否齐全。
var auditPlaceholderRe = regexp.MustCompile(`\$\{([^}]+)\}`)

// auditContentParamsProvided 检查模板引用的占位符是否全部有值。失败兜底审计（middleware
// 在 handler 手动埋点未触发时记录）没有业务参数，此时不应渲染出空占位的句子，应由
// 调用方回退到 method+route。
func auditContentParamsProvided(tmpl string, params map[string]interface{}) bool {
	for _, m := range auditPlaceholderRe.FindAllStringSubmatch(tmpl, -1) {
		if _, ok := params[m[1]]; !ok {
			return false
		}
	}
	return true
}

// AuditContentEN 按 action 模板渲染英文兜底文本。ok=false 表示该 action 未登记模板，
// 或模板引用的占位符在 params 中缺失（此时返回的 content 为 action 本身，调用方应
// 使用更有上下文的兜底，如 method+route）。
func AuditContentEN(action string, params map[string]interface{}) (string, bool) {
	tmpl, ok := auditContentTemplates[action]
	if !ok {
		return action, false
	}
	if !auditContentParamsProvided(tmpl, params) {
		return action, false
	}
	return os.Expand(tmpl, func(key string) string {
		if v, ok := params[key]; ok {
			return fmt.Sprintf("%v", v)
		}
		return ""
	}), true
}

// HasAuditContentTemplate 报告 action 是否登记了英文模板（不看占位符是否齐全）。
// 供测试与诊断使用：审计兜底表里出现没模板的 action，列表就只能显示 "METHOD route"。
func HasAuditContentTemplate(action string) bool {
	_, ok := auditContentTemplates[action]
	return ok
}
