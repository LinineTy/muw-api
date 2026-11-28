package common

// AuditRouteActions 将「METHOD + 路由模板」映射为语言无关的操作标识 action。
// 这些是未被 handler 手动埋点的写操作，由中间件兜底记录；前端依据 action 用 i18n
// 本地化展示。未命中的写操作回退为 action="generic"，前端展示 "METHOD route"。
//
// 声明与模板（auditContentTemplates，见 audit_content.go）收在同一个包里：
// 新增管理写接口时两处一起改，避免「登记了路由却没模板」或反过来。
var AuditRouteActions = map[string]string{

	// 用户管理
	"POST /api/user/topup/complete":                    "user.topup_complete",
	"DELETE /api/user/:id/reset_passkey":               "user.reset_passkey",
	"DELETE /api/user/:id/oauth/bindings/:provider_id": "user.oauth_unbind",
	"POST /api/user/:id/channel_blocks":                "user.channel_block",
	"DELETE /api/user/:id/channel_blocks/:channel_id":  "user.channel_unblock",

	// 系统设置（root）
	"POST /api/option/rest_model_ratio":         "option.reset_ratio",
	"DELETE /api/option/channel_affinity_cache": "option.clear_affinity_cache",
	"PUT /api/option/":                          "option.update",
	"PUT /api/option/bulk":                      "option.update_bulk",

	// 通知 / 邮件通道 / 模型自动禁用：这几个 handler 只把选项键写进
	// audit_option_key，action 由这里登记；不登记就退化成 "PUT /api/option/xxx"。
	"PUT /api/option/notifications":            "option.update",
	"PUT /api/option/notification_channels":    "option.update",
	"PUT /api/option/notification_email_shell": "option.update",
	"PUT /api/option/model_guard":              "option.update",
	"POST /api/option/notifications/test":      "option.notifications_test",
	"POST /api/option/notification_deliver":    "option.notification_deliver",

	// 编码套餐用量重置：没有手动埋点，靠路由参数 :id 渲染被重置的账户。
	"POST /api/account/:id/coding_plan/reset": "account.coding_plan_reset",

	// 渠道排序 / 订阅窗口重置 / 附件库：同样没有手动埋点。
	"POST /api/channel/priority/reorder":                               "channel.priority_reorder",
	"POST /api/subscription/admin/user_subscriptions/:id/reset_window": "subscription.reset_window",
	"POST /api/files/":      "file.upload",
	"DELETE /api/files/:id": "file.delete",

	// 自定义 OAuth（root）
	"POST /api/custom-oauth-provider/":          "custom_oauth.create",
	"PUT /api/custom-oauth-provider/:id":        "custom_oauth.update",
	"DELETE /api/custom-oauth-provider/:id":     "custom_oauth.delete",
	"POST /api/custom-oauth-provider/discovery": "custom_oauth.discovery",

	// 性能/缓存（root）
	"DELETE /api/performance/disk_cache": "performance.clear_disk_cache",
	"POST /api/performance/gc":           "performance.gc",
	"DELETE /api/performance/logs":       "performance.clear_logs",
	"POST /api/performance/reset_stats":  "performance.reset_stats",

	// 兑换码
	"PUT /api/redemption/":           "redemption.update",
	"POST /api/redemption/batch":     "redemption.delete_batch",
	"DELETE /api/redemption/:id":     "redemption.delete",
	"DELETE /api/redemption/invalid": "redemption.delete_invalid",

	// 预填组
	"POST /api/prefill_group/":      "prefill_group.create",
	"PUT /api/prefill_group/":       "prefill_group.update",
	"DELETE /api/prefill_group/:id": "prefill_group.delete",

	// 供应商
	"POST /api/vendors/":      "vendor.create",
	"PUT /api/vendors/":       "vendor.update",
	"DELETE /api/vendors/:id": "vendor.delete",

	// 模型元数据
	"POST /api/models/":              "model.create",
	"PUT /api/models/":               "model.update",
	"DELETE /api/models/:id":         "model.delete",
	"POST /api/models/sync_upstream": "model.sync_upstream",

	// 订阅（管理员）
	"POST /api/subscription/admin/plans":    "subscription.plan_create",
	"PUT /api/subscription/admin/plans/:id": "subscription.plan_update",
	"POST /api/subscription/admin/bind":     "subscription.bind",
	// 订阅管理：计划状态/删除、用户订阅的新增/作废/删除/彻底清除
	"PATCH /api/subscription/admin/plans/:id":                        "subscription.plan_status_update",
	"DELETE /api/subscription/admin/plans/:id":                       "subscription.plan_delete",
	"POST /api/subscription/admin/users/:id/subscriptions":           "subscription.user_subscription_create",
	"POST /api/subscription/admin/user_subscriptions/:id/invalidate": "subscription.user_subscription_invalidate",
	"DELETE /api/subscription/admin/user_subscriptions/:id":          "subscription.user_subscription_delete",
	"POST /api/subscription/admin/user_subscriptions/:id/purge":      "subscription.user_subscription_purge",

	// 比率同步（root）
	"POST /api/ratio_sync/fetch": "ratio_sync.fetch",

	// 系统信息（root）
	"DELETE /api/system-info/stale-instances":      "system_info.delete_stale_instances",
	"DELETE /api/system-info/instances/:node_name": "system_info.delete_instance",

	// 图床图片（root）
	"POST /api/images/":      "image.upload",
	"DELETE /api/images/:id": "image.delete",

	// 用户云空间（admin）
	"POST /api/playground/admin/images/cleanup":  "playground.image_cleanup",
	"POST /api/playground/admin/orders/complete": "playground.order_complete",
	"POST /api/playground/admin/orders/reject":   "playground.order_reject",

	// 日志
	"POST /api/system-task/log-cleanup": "log.cleanup_start",

	// 风控
	"POST /api/risk-control/adjust":                        "risk_control.adjust",
	"POST /api/risk-control/revert-deduction":              "risk_control.revert_keyword_deduction",
	"PUT /api/risk-control/markers":                        "risk_control.markers_update",
	"POST /api/risk-control/markers/reset":                 "risk_control.markers_reset",
	"POST /api/risk-control/analyze-markers":               "risk_control.analyze_markers",
	"POST /api/risk-control/marker-analysis/reset-prompt":  "risk_control.marker_analysis_prompt_reset",
	"POST /api/risk-control/regenerate-analysis-token":     "risk_control.regenerate_analysis_token",
	"POST /api/risk-control/fetch-upstream-models":         "risk_control.fetch_upstream_models",
	"POST /api/risk-control/marker-suggestions/:id/accept": "risk_control.marker_accept",
	"POST /api/risk-control/marker-suggestions/:id/reject": "risk_control.marker_reject",
	"POST /api/risk-control/reset-credit-scores":           "risk_control.reset_credit_scores",
	"POST /api/risk-control/revert-deductions":             "risk_control.revert_keyword_deductions",
	"POST /api/risk-control/revert-keyword-hits":           "risk_control.revert_keyword_hits",

	// 视觉兜底
	"POST /api/visual-fallback/reset-prompt": "operation.vision_fallback_prompt_reset",

	// 渠道：能力修复 / 拉取上游模型 / Codex / Ollama / 上游模型检测
	"POST /api/channel/fix":                     "channel.fix_abilities",
	"POST /api/channel/fetch_models":            "channel.fetch_models",
	"POST /api/channel/:id/codex/refresh":       "channel.codex_refresh",
	"POST /api/channel/:id/codex/usage/reset":   "channel.codex_reset_usage",
	"POST /api/channel/ollama/pull":             "channel.ollama_pull",
	"POST /api/channel/ollama/pull/stream":      "channel.ollama_pull_stream",
	"DELETE /api/channel/ollama/delete":         "channel.ollama_delete",
	"POST /api/channel/upstream_updates/detect": "channel.upstream_detect",

	// 代理 / 任务 / 模型组 / 限速 / 插件 / 分组置顶 / 归属地库：这些路由没有手动埋点，
	// 未登记时会退化成 "METHOD route"，审计列表读不出做了什么。
	"POST /api/proxy/:id/test":                           "proxy.test",
	"PUT /api/proxy/:id":                                 "proxy.update",
	"POST /api/proxy/backfill":                           "proxy.backfill",
	"DELETE /api/system-task/history":                    "system_task.clear_history",
	"POST /api/model_group/admin/rate_limit/save":        "model_group.rate_limit_save",
	"DELETE /api/model_group/admin/rate_limit/:id":       "model_group.rate_limit_delete",
	"POST /api/model_group/admin/group/save":             "model_group.save",
	"DELETE /api/model_group/admin/group/:id":            "model_group.delete",
	"POST /api/model_group/admin/user_group/groups/save": "model_group.user_group_assign",
	"POST /api/option/model_pricing/preview":             "option.model_pricing_preview",
	"PATCH /api/option/request_policy":                   "option.request_policy",
	"POST /api/group_pin/admin/product/save":             "group_pin.product_save",
	"POST /api/group_pin/admin/pin/release":              "group_pin.release",
	"POST /api/plugin/task":                              "plugin.task_save",
	"POST /api/plugin/task/:key/activate":                "plugin.task_activate",
	"DELETE /api/plugin/task/:key/versions/:version":     "plugin.task_version_delete",
	"POST /api/ip_geo/update":                            "ip_geo.update",
	"POST /api/account/multi_key/manage":                 "account.multi_key_manage",

	// 模型组分配/挂载、代理增删、置顶商品删除、插件状态、价格换算、测活开关、厂商预览：
	// 同样没有手动埋点，未登记时会退化成 "METHOD route"。
	"POST /api/model_group/admin/assignments/save":   "model_group.assignment_save",
	"POST /api/model_group/admin/assignment/toggle":  "model_group.assignment_toggle",
	"POST /api/model_group/admin/group/models/save":  "model_group.models_save",
	"POST /api/model_group/admin/group/model/toggle": "model_group.model_toggle",
	"POST /api/proxy/":                              "proxy.create",
	"DELETE /api/proxy/:id":                         "proxy.delete",
	"DELETE /api/group_pin/admin/product/:id":       "group_pin.product_delete",
	"PUT /api/plugin/task":                          "plugin.task_update",
	"POST /api/plugin/task/:key/status":             "plugin.task_status",
	"POST /api/plugin/task/:key/dryrun":             "plugin.task_dryrun",
	"PUT /api/plugin/task/marketplace/sources":      "plugin.task_sources_update",
	"POST /api/option/model_pricing/convert":        "option.model_pricing_convert",
	"PUT /api/probe-guard/flags/:id":                "probe_guard.flag_update",
	"POST /api/vendors/operations/preview":          "vendor.operation_preview",
	"POST /api/oauth/admin/applications/:id/review": "oidc.application_review",
}
