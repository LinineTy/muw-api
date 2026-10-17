// @muw-owned
package controller

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

// 代理实体（proxy app）的管理端：出口一条一行，账户通过 setting.proxy_id 引用。
// 列表里地址打掩码（不回传密码），单条详情回传完整字段供编辑表单回填。

// proxyListItem 列表项：掩码地址 + 被引用账户数 + 最近探测结果。
type proxyListItem struct {
	model.Proxy
	URL             string `json:"url"`
	HostPort        string `json:"host_port"`
	HasAuth         bool   `json:"has_auth"`
	ReferencedCount int64  `json:"referenced_count"`
}

// proxyCreateRequest 新建请求：既支持结构化字段，也支持直接粘一条 URL（手填即新建）。
type proxyCreateRequest struct {
	URL          string  `json:"url"`
	Name         string  `json:"name"`
	Type         string  `json:"type"`
	Host         string  `json:"host"`
	Port         int     `json:"port"`
	Username     string  `json:"username"`
	Password     string  `json:"password"`
	Remark       string  `json:"remark"`
	Enabled      *bool   `json:"enabled"`
	ProbeMethod  *string `json:"probe_method"`
	ProbeSources *string `json:"probe_sources"`
}

// proxyUpdateRequest 更新请求：零值不覆盖（用指针区分"没传"和"传了空"）。
type proxyUpdateRequest struct {
	Name         *string `json:"name"`
	Type         *string `json:"type"`
	Host         *string `json:"host"`
	Port         *int    `json:"port"`
	Username     *string `json:"username"`
	Password     *string `json:"password"`
	Remark       *string `json:"remark"`
	Enabled      *bool   `json:"enabled"`
	ProbeMethod  *string `json:"probe_method"`
	ProbeSources *string `json:"probe_sources"`
}

// maxProbeSources 一条出口最多配几条探测源：一轮要把每条都打一遍，配太多会拖长这一轮。
const maxProbeSources = 8

// maxProbeSourcesBytes 探测源文本总长上限：结果列是定长列，别让极端输入撑爆。
const maxProbeSourcesBytes = 2000

// normalizeProbeSources 探测源文本归一化成"每行一条 URL"：只认 http/https、去重、保序；
// 超过上限直接报错：一轮要把每条都打一遍，配太多会拖长这一轮。
func normalizeProbeSources(raw string) (string, error) {
	out := make([]string, 0, 4)
	seen := map[string]bool{}
	for _, line := range strings.Split(raw, "\n") {
		target := strings.TrimSpace(line)
		if target == "" {
			continue
		}
		if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
			return "", fmt.Errorf("探测探测源要写完整 URL（http:// 或 https:// 开头）：%s", target)
		}
		if seen[target] {
			continue
		}
		seen[target] = true
		out = append(out, target)
	}
	if len(out) > maxProbeSources {
		return "", fmt.Errorf("探测探测源最多 %d 条", maxProbeSources)
	}
	joined := strings.Join(out, "\n")
	if len(joined) > maxProbeSourcesBytes {
		return "", fmt.Errorf("探测探测源合计太长（最多 %d 个字符）", maxProbeSourcesBytes)
	}
	return joined, nil
}

// encodeProbeResults 逐探测源结果序列化（落库与回给前端的都是这份 JSON）。
func encodeProbeResults(results []proxyProbeResult) string {
	if len(results) == 0 {
		return ""
	}
	// 错误文本先截断：结果列定长，一条超长错误不该把整串撑出去
	trimmed := make([]proxyProbeResult, 0, len(results))
	for _, item := range results {
		if len(item.Error) > 200 {
			item.Error = item.Error[:200]
		}
		trimmed = append(trimmed, item)
	}
	payload, err := json.Marshal(trimmed)
	if err != nil || len(payload) > 2000 {
		return ""
	}
	return string(payload)
}

// proxyParamId 取路径里的代理 id 并转 int（解析失败返回 0，由 handler 兜住）。
func proxyParamId(c *gin.Context) int {
	id, _ := strconv.Atoi(c.Param("id"))
	return id
}

// maskProxyURL 掩码：密码替换成 ***，用户名保留（排障时看得出是哪个账号）。
func maskProxyURL(proxy *model.Proxy) string {
	hostPort := proxy.Host
	if proxy.Port > 0 {
		hostPort = proxy.Host + ":" + strconv.Itoa(proxy.Port)
	}
	scheme := model.NormalizeProxyScheme(proxy.Type)
	if proxy.Username == "" && proxy.Password == "" {
		return scheme + "://" + hostPort
	}
	if proxy.Password == "" {
		return scheme + "://" + proxy.Username + "@" + hostPort
	}
	return scheme + "://" + proxy.Username + ":***@" + hostPort
}

// GetProxies 列表：地址掩码（不回传密码）+ 被引用账户数 + 最近探测结果（RootAuth）。
func GetProxies(c *gin.Context) {
	proxies, err := model.GetAllProxies()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	items := make([]proxyListItem, 0, len(proxies))
	for _, proxy := range proxies {
		if proxy == nil {
			continue
		}
		count, cerr := model.CountAccountsUsingProxy(proxy.Id)
		if cerr != nil {
			common.ApiError(c, cerr)
			return
		}
		masked := *proxy
		masked.Password = ""
		items = append(items, proxyListItem{
			Proxy:           masked,
			URL:             maskProxyURL(proxy),
			HostPort:        proxy.Host + ":" + strconv.Itoa(proxy.Port),
			HasAuth:         proxy.Username != "" || proxy.Password != "",
			ReferencedCount: count,
		})
	}
	common.ApiSuccess(c, items)
}

// GetProxy 单条详情：回传完整字段（含明文密码）供编辑表单回填（RootAuth）。
func GetProxy(c *gin.Context) {
	proxy, err := model.GetProxyById(proxyParamId(c))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if proxy == nil {
		common.ApiErrorMsg(c, "代理不存在")
		return
	}
	common.ApiSuccess(c, proxy)
}

// CreateProxy 新建：可以只粘一条 URL（手填），也可以给结构化字段。同址已存在时直接
// 返回既有那条（幂等，避免同一出口建出多行）。
func CreateProxy(c *gin.Context) {
	req := proxyCreateRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	candidate := &model.Proxy{}
	if strings.TrimSpace(req.URL) != "" {
		parsed, err := model.ParseProxyURL(req.URL)
		if err != nil {
			common.ApiErrorMsg(c, err.Error())
			return
		}
		candidate = parsed
	} else {
		candidate.Type = req.Type
		candidate.Host = strings.TrimSpace(req.Host)
		candidate.Port = req.Port
		candidate.Username = req.Username
		candidate.Password = req.Password
	}
	if candidate.Host == "" || candidate.Port <= 0 {
		common.ApiErrorMsg(c, "代理地址不完整")
		return
	}
	existing, err := model.FindProxyByAddress(candidate.Type, candidate.Host, candidate.Port)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if existing != nil {
		common.ApiSuccess(c, gin.H{"id": existing.Id, "existed": true})
		return
	}
	if strings.TrimSpace(req.Name) != "" {
		candidate.Name = strings.TrimSpace(req.Name)
	} else {
		candidate.Name = candidate.Host + ":" + strconv.Itoa(candidate.Port)
	}
	candidate.Remark = req.Remark
	candidate.Enabled = true
	if req.Enabled != nil {
		candidate.Enabled = *req.Enabled
	}
	if err := model.CreateProxy(candidate); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"id": candidate.Id, "existed": false})
}

// UpdateProxy 更新（含启停）。只覆盖传了的字段。
func UpdateProxy(c *gin.Context) {
	proxy, err := model.GetProxyById(proxyParamId(c))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if proxy == nil {
		common.ApiErrorMsg(c, "代理不存在")
		return
	}
	req := proxyUpdateRequest{}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	if req.Name != nil {
		proxy.Name = strings.TrimSpace(*req.Name)
	}
	if req.Type != nil {
		proxy.Type = *req.Type
	}
	if req.Host != nil {
		proxy.Host = strings.TrimSpace(*req.Host)
	}
	if req.Port != nil {
		proxy.Port = *req.Port
	}
	if req.Username != nil {
		proxy.Username = *req.Username
	}
	if req.Password != nil {
		proxy.Password = *req.Password
	}
	if req.Remark != nil {
		proxy.Remark = *req.Remark
	}
	if req.Enabled != nil {
		proxy.Enabled = *req.Enabled
	}
	if req.ProbeMethod != nil {
		proxy.ProbeMethod = normalizeProbeMethodName(*req.ProbeMethod)
	}
	if req.ProbeSources != nil {
		normalized, nerr := normalizeProbeSources(*req.ProbeSources)
		if nerr != nil {
			common.ApiErrorMsg(c, nerr.Error())
			return
		}
		proxy.ProbeSources = normalized
	}
	if proxy.Host == "" || proxy.Port <= 0 {
		common.ApiErrorMsg(c, "代理地址不完整")
		return
	}
	if err := model.UpdateProxy(proxy); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"id": proxy.Id})
}

// DeleteProxy 删除：被账户引用时拒绝（先解绑再删，避免把在用出口悄悄删掉）。
func DeleteProxy(c *gin.Context) {
	id := proxyParamId(c)
	proxy, err := model.GetProxyById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if proxy == nil {
		common.ApiErrorMsg(c, "代理不存在")
		return
	}
	count, err := model.CountAccountsUsingProxy(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if count > 0 {
		common.ApiErrorMsg(c, "该代理仍被 "+strconv.Itoa(int(count))+" 个账户引用，请先改绑")
		return
	}
	if err := model.DeleteProxy(id); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

// TestProxy 手动探一次（管理端"测一下"按钮）：结果同时写回代理行。
func TestProxy(c *gin.Context) {
	proxy, err := model.GetProxyById(proxyParamId(c))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if proxy == nil {
		common.ApiErrorMsg(c, "代理不存在")
		return
	}
	if proxy.ProxyURL() == "" {
		common.ApiErrorMsg(c, "代理地址不完整")
		return
	}
	connectOk, connectMs := false, int64(0)
	if probeMethodRunsTCP(proxy.ProbeMethod) {
		connectOk, connectMs = probeProxyTCP(proxy)
		model.ApplyProxyConnectResult(proxy, connectOk, connectMs)
	}
	if !probeMethodRunsHTTP(proxy.ProbeMethod) {
		common.ApiSuccess(c, gin.H{
			"ok": true, "detail": "", "target": "", "ms": 0, "fallback": false,
			"connect_ok": connectOk, "connect_ms": connectMs,
			"tcp_only": true, "results": []proxyProbeResult{},
		})
		return
	}
	ok, detail, target, elapsedMs, fallback, results := probeProxyForHealth(c.Request.Context(), proxy)
	_, _ = model.ApplyProxyProbeResult(proxy, ok, detail, elapsedMs, proxyHealthFailThreshold)
	if serr := model.SetProxyProbeResults(proxy, encodeProbeResults(results)); serr != nil {
		common.SysLog(fmt.Sprintf("[Proxy] proxy #%d store probe results failed: %v", proxy.Id, serr))
	}
	common.ApiSuccess(c, gin.H{
		"ok": ok, "detail": detail, "target": target, "ms": elapsedMs, "fallback": fallback,
		"connect_ok": connectOk, "connect_ms": connectMs, "results": results,
	})
}

// BackfillProxies 触发一次回填（把老 setting.proxy 字符串实体化成代理行）。dry_run 默认
// 用 true，真正写入要显式传 false。
func BackfillProxies(c *gin.Context) {
	req := struct {
		DryRun *bool `json:"dry_run"`
	}{}
	_ = c.ShouldBindJSON(&req)
	dryRun := true
	if req.DryRun != nil {
		dryRun = *req.DryRun
	}
	payload := map[string]any{"dry_run": dryRun}
	task, _, err := service.EnqueueSystemTask(model.SystemTaskTypeProxyBackfill, payload)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, task)
}
