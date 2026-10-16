// @muw-owned
package controller

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
)

// proxyHealthFailThreshold 连续失败多少次才停用账户（避免网络抖动误停）。
const proxyHealthFailThreshold = 3

// proxyHealthTimeout 单次探测超时。
const proxyHealthTimeout = 12 * time.Second

// proxyHealthHandler 代理存活检查（）：账户配了代理时，定期穿过该代理发一个轻量请求。
// 连接类错误（连不上/超时/407/502/503/504）连续失败到阈值 ⇒ 停用该账户（status=3 +
// 原因 proxy unreachable）；之后仍按同一节拍复查，通了自动恢复。
// 粒度是账户：一个出口挂了不该让绑它的渠道直接不可用，其它出口还能顶上。
type proxyHealthHandler struct{}

func (proxyHealthHandler) Type() string { return model.SystemTaskTypeProxyHealth }

func (proxyHealthHandler) Enabled() bool { return true }

func (proxyHealthHandler) Interval() time.Duration { return 5 * time.Minute }

func (proxyHealthHandler) NewPayload() any { return nil }

func (proxyHealthHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	summary, err := runProxyHealthCheck(ctx)
	if err != nil {
		finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusFailed, nil, err)
		return
	}
	finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusSucceeded, summary, nil)
	if _, perr := model.PruneSystemTaskHistoryByType(model.SystemTaskTypeProxyHealth, 50); perr != nil {
		common.SysLog("[ProxyHealth] prune task history failed: " + perr.Error())
	}
}

// runProxyHealthCheck 扫描配了代理的账户，逐个探测并落状态。
func runProxyHealthCheck(ctx context.Context) (map[string]int, error) {
	accounts, err := model.GetAccountsWithProxy()
	if err != nil {
		return nil, err
	}
	stats := map[string]int{"checked": 0, "skipped": 0, "failed": 0, "disabled": 0, "recovered": 0}
	for _, account := range accounts {
		if ctx.Err() != nil {
			break
		}
		proxyURL := model.AccountProxyURL(account)
		if proxyURL == "" {
			stats["skipped"]++
			continue
		}
		// 没有 base_url 就没有"穿过代理该打哪"的可靠目标，跳过（不猜）。
		if account.BaseURL == nil || strings.TrimSpace(*account.BaseURL) == "" {
			stats["skipped"]++
			continue
		}
		stats["checked"]++
		ok, detail := probeViaProxy(ctx, proxyURL, strings.TrimSpace(*account.BaseURL))
		if !ok {
			stats["failed"]++
			common.SysLog(fmt.Sprintf("[ProxyHealth] account #%d %q probe failed: %s", account.Id, account.Name, detail))
		}
		disabled, recovered := model.RecordAccountProxyResult(account, ok, detail, proxyHealthFailThreshold)
		if disabled {
			stats["disabled"]++
			common.SysLog(fmt.Sprintf("[ProxyHealth] account #%d %q disabled: proxy unreachable (%s)", account.Id, account.Name, detail))
		}
		if recovered {
			stats["recovered"]++
			common.SysLog(fmt.Sprintf("[ProxyHealth] account #%d %q recovered: proxy reachable again", account.Id, account.Name))
		}
	}
	return stats, nil
}

// probeViaProxy 穿过代理请求目标地址。
// 拿到任何 HTTP 响应（除 407/502/503/504）都算"这条链路通"——401/404 同样说明代理和上游都在。
func probeViaProxy(ctx context.Context, proxyURL string, target string) (bool, string) {
	client, err := service.GetHttpClientWithProxy(proxyURL)
	if err != nil {
		return false, "bad proxy url: " + err.Error()
	}
	reqCtx, cancel := context.WithTimeout(ctx, proxyHealthTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
	if err != nil {
		return false, "bad target url: " + err.Error()
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, "dial/transport error: " + err.Error()
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusProxyAuthRequired, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return false, fmt.Sprintf("upstream status %d", resp.StatusCode)
	}
	return true, fmt.Sprintf("status %d", resp.StatusCode)
}

// accountProbeHandler 停用账户恢复探测（）：沿用原有节拍（1 分钟判断到没到点，
// 真正间隔按账户 setting.probe_interval_min 算）。接进系统任务框架后，每轮结果都能在
// 「系统信息 → 系统任务」里看到，不用再翻日志。
type accountProbeHandler struct{}

func (accountProbeHandler) Type() string { return model.SystemTaskTypeAccountProbe }

func (accountProbeHandler) Enabled() bool { return true }

func (accountProbeHandler) Interval() time.Duration { return time.Minute }

func (accountProbeHandler) NewPayload() any { return nil }

func (accountProbeHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	stats, err := runAccountRuleRecoverOnce(ctx)
	if err != nil {
		finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusFailed, nil, err)
		return
	}
	finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusSucceeded, stats, nil)
	if _, perr := model.PruneSystemTaskHistoryByType(model.SystemTaskTypeAccountProbe, 60); perr != nil {
		common.SysLog("[AccountProbe] prune task history failed: " + perr.Error())
	}
}
