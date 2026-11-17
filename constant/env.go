package constant

var StreamingTimeout int
var DifyDebug bool
var MaxFileDownloadMB int
var StreamScannerMaxBufferMB int
var ForceStreamOption bool
var CountToken bool
var GetMediaToken bool
var GetMediaTokenNotStream bool
var UpdateTask bool
var MaxRequestBodyMB int
var AnonymousRequestBodyLimitKB int
var AzureDefaultAPIVersion string
var NotifyLimitCount int
var NotificationLimitDurationMinute int
var GenerateDefaultToken bool
var ErrorLogEnabled bool

// RecordPreConsumeErrorLog 预扣费失败(余额/订阅/配额不足)错误日志开关。
// 默认关：这类高频预期错误刷日志，仅需要审计"谁在持续额度不足"的部署才开启。
var RecordPreConsumeErrorLog bool

// RecordNoChannelErrorLog 选不到渠道(渠道全挂/全部熔断)的错误日志开关。
// 默认开：这类失败原先完全不出现在使用日志里，查账只能翻模型健康记录与客户端响应。
// 一次请求至多一条（错误带 SkipRetry，当轮重试即终止）。
var RecordNoChannelErrorLog bool

// RecordContextWindowErrorLog 上下文超限(配置性拒绝)错误日志开关。
// 默认开：这类失败不经过渠道错误路径，使用日志里原本查不到"谁在发超长请求"。
var RecordContextWindowErrorLog bool
var TaskQueryLimit int
var TaskTimeoutMinutes int
var TaskPollMaxFailures = 20
var TaskPluginProtocolTimeoutSeconds int
var TaskPluginProtocolTickMilliseconds int
var TaskPluginProtocolTickJitterMilliseconds int
var TaskPluginProtocolHeartbeatSeconds int

// temporary variable for sora patch, will be removed in future
var TaskPricePatches []string

// TrustedRedirectDomains is a list of trusted domains for redirect URL validation.
// Domains support subdomain matching (e.g., "example.com" matches "sub.example.com").
var TrustedRedirectDomains []string
