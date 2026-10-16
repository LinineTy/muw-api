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

// proxyHealthHandler 代理存活检查（）：一轮只探**每个代理**一次（代理已实体化，
// 同一出口被 N 个账户共用时不再重复探），结果记在 proxies 上。连接类错误（连不上/超时/
// 407/502/503/504）连续失败到阈值 ⇒ 停用该代理下的所有账户（status=3 + 原因
// proxy unreachable）；通了自动把因这个原因停用的账户拉回。停用动作仍是账户级：
// 一个出口挂了只让这几条出口退场，绑它的渠道不会被连带停用。
type proxyHealthHandler struct{}

func (proxyHealthHandler) Type() string { return model.SystemTaskTypeProxyHealth }

func (proxyHealthHandler) Enabled() bool { return true }

func (proxyHealthHandler) Interval() time.Duration { return 5 * time.Minute }

func (proxyHealthHandler) NewPayload() any { return nil }

// HistoryRetention proxy_health 每 5 分钟一次，留最近 20 条足够回溯。
func (proxyHealthHandler) HistoryRetention() int { return 20 }

func (proxyHealthHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	// 框架的 runner 是串行的：本任务必须自己兜住 panic，绝不能把队列带崩。
	defer func() {
		if r := recover(); r != nil {
			common.SysLog(fmt.Sprintf("[ProxyHealth] panic recovered: %v", r))
			finishSystemTaskHandler(task, runnerID, model.SystemTaskStatusFailed, nil,
				fmt.Errorf("panic: %v", r))
		}
	}()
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

// runProxyHealthCheck 扫描代理实体，逐个探测并落状态，再按结果协调名下账户。
func runProxyHealthCheck(ctx context.Context) (map[string]int, error) {
	proxies, err := model.GetAllProxies()
	if err != nil {
		return nil, err
	}
	stats := map[string]int{"checked": 0, "skipped": 0, "failed": 0, "disabled": 0, "recovered": 0}
	for _, proxy := range proxies {
		if ctx.Err() != nil {
			break
		}
		if !proxy.Enabled {
			stats["skipped"]++
			continue
		}
		target := proxyProbeTarget(proxy)
		if target == "" {
			// 没有可靠目标就不猜：跳过，统计里看得见。
			stats["skipped"]++
			continue
		}
		stats["checked"]++
		ok, detail := probeViaProxy(ctx, proxy.ProxyURL(), target)
		if !ok {
			stats["failed"]++
			common.SysLog(fmt.Sprintf("[ProxyHealth] proxy #%d %q probe failed: %s", proxy.Id, proxy.Name, detail))
		}
		tripped, recovered := model.ApplyProxyProbeResult(proxy, ok, detail, proxyHealthFailThreshold)
		if tripped {
			disabled, derr := model.DisableAccountsForProxy(proxy, detail)
			if derr != nil {
				common.SysLog(fmt.Sprintf("[ProxyHealth] disable accounts of proxy #%d failed: %v", proxy.Id, derr))
			}
			stats["disabled"] += len(disabled)
			common.SysLog(fmt.Sprintf("[ProxyHealth] proxy #%d %q unreachable (%s): disabled %d account(s)", proxy.Id, proxy.Name, detail, len(disabled)))
		}
		if recovered {
			back, rerr := model.RecoverAccountsForProxy(proxy)
			if rerr != nil {
				common.SysLog(fmt.Sprintf("[ProxyHealth] recover accounts of proxy #%d failed: %v", proxy.Id, rerr))
			}
			stats["recovered"] += len(back)
			common.SysLog(fmt.Sprintf("[ProxyHealth] proxy #%d %q reachable again: recovered %d account(s)", proxy.Id, proxy.Name, len(back)))
		}
	}
	return stats, nil
}

// proxyProbeTarget 取这条代理的探测目标：用它名下第一个有 base_url 的账户（打真实上游比
// 打固定靶子更有意义），一个都没有就返回空串表示本轮跳过。
func proxyProbeTarget(proxy *model.Proxy) string {
	accounts, err := model.GetAccountsByProxy(proxy)
	if err != nil {
		return ""
	}
	for _, account := range accounts {
		if account == nil || account.BaseURL == nil {
			continue
		}
		if target := strings.TrimSpace(*account.BaseURL); target != "" {
			return target
		}
	}
	return ""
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
