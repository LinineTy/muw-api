// @muw-owned
package controller

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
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

// proxyHealthProbe 探测一条出口。抽成变量：测试要能按出口计数，而不是真发网络请求。
var proxyHealthProbe = probeProxyForHealth

// runProxyHealthCheck 扫描代理实体，逐个探测并落状态，再按结果协调名下账户。
func runProxyHealthCheck(ctx context.Context) (map[string]int, error) {
	proxies, err := model.GetAllProxies()
	if err != nil {
		return nil, err
	}
	stats := map[string]int{"checked": 0, "skipped": 0, "failed": 0, "disabled": 0, "recovered": 0, "fallback": 0, "connect_failed": 0, "tcp_only": 0}
	for _, proxy := range proxies {
		if ctx.Err() != nil {
			break
		}
		if !proxy.Enabled {
			stats["skipped"]++
			continue
		}
		connectMs := int64(0)
		if probeMethodRunsTCP(proxy.ProbeMethod) {
			connectOk, ms := probeProxyTCP(proxy)
			connectMs = ms
			model.ApplyProxyConnectResult(proxy, connectOk, ms)
			if !connectOk {
				stats["connect_failed"]++
			}
		}
		if !probeMethodRunsHTTP(proxy.ProbeMethod) {
			// 只跑 TCP 那一档：不判断"能不能干活"，也就不动探测状态与账户
			stats["checked"]++
			stats["tcp_only"]++
			continue
		}
		ok, detail, target, elapsedMs, fallbackTarget, results := proxyHealthProbe(ctx, proxy)
		stats["checked"]++
		if err := model.SetProxyProbeResults(proxy, encodeProbeResults(results)); err != nil {
			common.SysLog(fmt.Sprintf("[ProxyHealth] proxy #%d store probe results failed: %v", proxy.Id, err))
		}
		if fallbackTarget {
			// 用通用探测源探活：这条出口没有可解析的上游，只能说明它还活着，不代表服务可用
			stats["fallback"]++
		}
		if !ok {
			stats["failed"]++
			common.SysLog(fmt.Sprintf("[ProxyHealth] proxy #%d %q probe failed after %dms (tcp %dms): %s (target %s)", proxy.Id, proxy.Name, elapsedMs, connectMs, detail, target))
		}
		tripped, recovered := model.ApplyProxyProbeResult(proxy, ok, detail, elapsedMs, proxyHealthFailThreshold)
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

// 探测源要挑"这条出口真会去打的上游"。顺序与中继一致：账户自己的 base_url →
// 该账户绑定的渠道（渠道自己的 base_url → 渠道类型默认上游，如 OpenCode Zen 的
// https://opencode.ai/inference）。
//
// ⚠️ 不能只看账户的 base_url：Zen 这类账户本就不填 base_url（上游由渠道类型决定），
// 只看账户会让这些出口永远没有探测源 —— 手动"探一下"直接报错、定时探测永远跳过
// （2026-10-17 反馈"mihomo 节点全是探测失败"就是这个）。
func proxyProbeSource(proxy *model.Proxy) (target string, fallback bool) {
	accounts, err := model.GetAccountsByProxy(proxy)
	if err != nil {
		accounts = nil
	}
	for _, account := range accounts {
		if account == nil {
			continue
		}
		if account.BaseURL != nil {
			if resolved := strings.TrimSpace(*account.BaseURL); resolved != "" {
				return resolved, false
			}
		}
		channels, err := model.GetChannelsBoundToAccount(account.Id)
		if err != nil {
			continue
		}
		for _, channel := range channels {
			if channel == nil {
				continue
			}
			if resolved := strings.TrimSpace(channel.GetBaseURL()); resolved != "" {
				return resolved, false
			}
		}
	}
	if len(probeFallbackSources) > 0 {
		return probeFallbackSources[0], true
	}
	return "", true
}

// probeFallbackSources 出口自己解析不出上游时的通用兜底探测源——只回答"这条出口还活着吗"。
//
// ⚠️ 别用它替代真上游：2026-10-17 实测，出口 73 打 microsoft/apple/github/jsdelivr 全
// 200，打它真正要服务的 zen（opencode.ai）却 000 ⇒ 只用通用探测源会把它误判成"好"。
// 真上游探失败时也不会再拿兜底探测源去"救"（那正是"这条出口服务不了它的上游"的信号）。
var probeFallbackSources = []string{
	"https://www.microsoft.com/",
	"https://www.apple.com/",
	"https://github.com/",
}

// probeProxyForHealth 探一条出口：有真上游就打真上游；没有真上游时依次试通用兜底探测源。
// probeProxyTCP 纯 TCP 握手到出口端口（代理软件里「节点延迟」那一档）。
// 只回答「端口活着吗 + 多快」，不代表能用 —— 能不能用看下面经代理打真上游的探测。
func probeProxyTCP(proxy *model.Proxy) (bool, int64) {
	hostPort := net.JoinHostPort(proxy.Host, strconv.Itoa(proxy.Port))
	started := time.Now()
	conn, err := net.DialTimeout("tcp", hostPort, proxyHealthTimeout)
	elapsedMs := time.Since(started).Milliseconds()
	if err != nil {
		return false, elapsedMs
	}
	_ = conn.Close()
	return true, elapsedMs
}

// proxyProbeResult 单个探测源的探测结果（存进 proxies.probe_results 给页面按条展示）。
type proxyProbeResult struct {
	Target   string `json:"target"`
	Ok       bool   `json:"ok"`
	Ms       int64  `json:"ms"`
	Error    string `json:"error"`
	Fallback bool   `json:"fallback"`
}

// splitProbeSources 把库里存的"每行一条"探测源切成列表（去空行、去重、保序）。
func splitProbeSources(raw string) []string {
	out := make([]string, 0, 4)
	seen := map[string]bool{}
	for _, line := range strings.Split(raw, "\n") {
		target := strings.TrimSpace(line)
		if target == "" || seen[target] {
			continue
		}
		seen[target] = true
		out = append(out, target)
	}
	return out
}

// normalizeProbeMethodName 探测方式归一：只认 tcp / http，其余（含空）都按 both。
func normalizeProbeMethodName(method string) string {
	switch strings.ToLower(strings.TrimSpace(method)) {
	case "tcp":
		return "tcp"
	case "http":
		return "http"
	default:
		return "both"
	}
}

// probeMethodRunsTCP / probeMethodRunsHTTP 按方式决定跑哪一档。
func probeMethodRunsTCP(method string) bool {
	m := normalizeProbeMethodName(method)
	return m == "both" || m == "tcp"
}

func probeMethodRunsHTTP(method string) bool {
	m := normalizeProbeMethodName(method)
	return m == "both" || m == "http"
}

// proxyProbeSources 这条出口这一轮要打的探测源：
//  1. 自己配了探测源 ⇒ 只打配的那些（配错正是要看见失败，不再兜底）；
//  2. 没配 ⇒ 按绑定账户/渠道自动解析一条（proxyProbeSource）；
//  3. 解析不出 ⇒ 通用兜底列表，只回答"这条出口还活着吗"，标记 fallback。
func proxyProbeSources(proxy *model.Proxy) (targets []string, fallback bool) {
	if custom := splitProbeSources(proxy.ProbeSources); len(custom) > 0 {
		return custom, false
	}
	target, fb := proxyProbeSource(proxy)
	if target == "" {
		return nil, true
	}
	return []string{target}, fb
}

// probeProxyForHealth 穿过代理把所有探测源打一遍：
// 指定的（或自动解析出的）探测源要求**条条可达**才算这条出口能用；通用兜底探测源只要求
// 任一条通（它只回答"还活着吗"，不代表服务可用）。
func probeProxyForHealth(ctx context.Context, proxy *model.Proxy) (ok bool, detail, target string, elapsedMs int64, fallback bool, results []proxyProbeResult) {
	targets, fallback := proxyProbeSources(proxy)
	if len(targets) == 0 {
		targets, fallback = probeFallbackSources, true
	}
	allOk, anyOk := true, false
	firstFailure := ""
	for _, candidate := range targets {
		oneOk, oneDetail, ms := probeViaProxy(ctx, proxy.ProxyURL(), candidate)
		elapsedMs += ms
		results = append(results, proxyProbeResult{
			Target: candidate, Ok: oneOk, Ms: ms, Error: oneDetail, Fallback: fallback,
		})
		if oneOk {
			anyOk = true
			continue
		}
		allOk = false
		if firstFailure == "" {
			firstFailure = oneDetail
		}
	}
	target = strings.Join(targets, ", ")
	if fallback {
		ok = anyOk
	} else {
		ok = allOk
	}
	if ok {
		return true, "", target, elapsedMs, fallback, results
	}
	return false, firstFailure, target, elapsedMs, fallback, results
}

// probeViaProxy 穿过代理请求目标地址。
// 拿到任何 HTTP 响应（除 407/502/503/504）都算"这条链路通"——401/404 同样说明代理和上游都在。
func probeViaProxy(ctx context.Context, proxyURL string, target string) (bool, string, int64) {
	client, err := service.GetHttpClientWithProxy(proxyURL)
	if err != nil {
		return false, "bad proxy url: " + err.Error(), 0
	}
	reqCtx, cancel := context.WithTimeout(ctx, proxyHealthTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
	if err != nil {
		return false, "bad target url: " + err.Error(), 0
	}
	started := time.Now()
	resp, err := client.Do(req)
	elapsedMs := time.Since(started).Milliseconds()
	if err != nil {
		return false, "dial/transport error: " + err.Error(), elapsedMs
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusProxyAuthRequired, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return false, fmt.Sprintf("upstream status %d", resp.StatusCode), elapsedMs
	}
	return true, fmt.Sprintf("status %d", resp.StatusCode), elapsedMs
}
