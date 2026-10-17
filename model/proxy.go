package model

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"gorm.io/gorm"
)

// ⚠️ 这些列**不要**写 `default:`（哪怕留空）—— 见下方 2026-10-17 的生产事故：
// GORM 见到 default 标签就把零值字段从 INSERT 里省掉，而列是 NOT NULL 且没有库默认值，
// MySQL 严格模式直接 1364 / SQLite NOT NULL constraint failed，出口根本建不出来。
// 需要"零值也要显式写库"的列一律只留 `not null`，由代码给值。
//
// Proxy 是一条可供账户使用的出口代理（）。此前代理只以 setting.proxy 的 URL
// 字符串挂在账户上：同一出口被 N 个账户重复配置、各探各的，状态也各记各的。实体化后
// 一条出口一行，探测按代理做，账户通过 setting.proxy_id 引用（老字段保留一个发版周期）。
type Proxy struct {
	Id   int    `gorm:"primaryKey" json:"id"`
	Name string `gorm:"type:varchar(64);not null;index" json:"name"`
	// Type 取 http / https / socks5 / socks5h，与客户端支持的四种一致。
	Type     string `gorm:"type:varchar(16);not null;default:http" json:"type"`
	Host     string `gorm:"type:varchar(255);not null" json:"host"`
	Port     int    `gorm:"type:int;not null;default:0" json:"port"`
	Username string `gorm:"type:varchar(255);not null" json:"username"`
	// Password 明文存（ 2026-10-17 决定）：与渠道/账户密钥同一处置口径，库里本来
	// 就有等价的明文串，加密只会让排障与跨库同步更麻烦。
	Password string `gorm:"type:varchar(255);not null" json:"password"`
	Enabled  bool   `gorm:"not null" json:"enabled"`
	Remark   string `gorm:"type:varchar(255);not null" json:"remark"`
	// ProbeMethod 探测方式：'' / 'both' 两档都跑，'tcp' 只跑纯 TCP（端口是否活着），
	// 'http' 只跑经代理打探测源。TCP 那一档不参与停用判断。
	ProbeMethod string `gorm:"type:varchar(16);not null;default:''" json:"probe_method"`
	// ProbeSources 指定探测探测源（每行一条 URL；空 = 按绑定账户/渠道自动解析）。
	// 同一条出口可能服务不止一种上游，探测源按出口换。
	ProbeSources string `gorm:"type:varchar(2048);not null;default:''" json:"probe_sources"`
	// ProbeResults 上一次逐探测源结果（JSON 数组，展示用，不参与停用判断）。
	ProbeResults string `gorm:"type:varchar(2048);not null;default:''" json:"probe_results"`
	// 探测结果按代理记：一轮一个出口只探一次，账户读这里而不是自己去探。
	LastProbeAt int64 `gorm:"type:bigint;not null;default:0" json:"last_probe_at"`
	// LastProbeMs 上一次探测耗时（毫秒；0 = 还没探过）
	LastProbeMs int64 `gorm:"type:bigint;not null;default:0" json:"last_probe_ms"`
	// LastConnectOk/LastConnectMs：纯 TCP 握手那一档（节点延迟）。与上面经代理打真实目标的
	// HTTP 探测并列 —— TCP 只说明端口活着，后者才说明这条出口能不能干活。
	LastConnectOk bool  `gorm:"not null" json:"last_connect_ok"`
	LastConnectMs int64 `gorm:"type:bigint;not null;default:0" json:"last_connect_ms"`
	// LastConnectAt TCP 那一档上次探测时间（与 HTTP 档的 last_probe_at 分开记）
	LastConnectAt int64  `gorm:"type:bigint;not null;default:0" json:"last_connect_at"`
	LastProbeOk   bool   `gorm:"not null" json:"last_probe_ok"`
	LastError     string `gorm:"type:varchar(255);not null" json:"last_error"`
	// FailStreak 连续失败次数（探测粒度在代理上，所以计数也在这，不在账户上）。
	FailStreak int   `gorm:"type:int;not null;default:0" json:"fail_streak"`
	CreatedAt  int64 `gorm:"type:bigint;not null;default:0" json:"created_at"`
	UpdatedAt  int64 `gorm:"type:bigint;not null;default:0" json:"updated_at"`
}

func (Proxy) TableName() string {
	return "proxies"
}

// ensureProxyTable 幂等建表。存量库走「已最新版本则跳过 AutoMigrate」的路径，新表必须
// 在这里显式建，否则读列表直接 no such table（与 invite_trap_graces 同一处置）。
func ensureProxyTable(db *gorm.DB) error {
	if !db.Migrator().HasTable(&Proxy{}) {
		return db.Migrator().CreateTable(&Proxy{})
	}
	// 老库的表已存在：新列在这里补（存量库跳过 AutoMigrate，缺列就是 1146/1364 那类事故）
	for _, column := range []struct{ name, field string }{
		{"last_probe_ms", "LastProbeMs"},
		{"last_connect_ok", "LastConnectOk"},
		{"last_connect_ms", "LastConnectMs"},
		{"last_connect_at", "LastConnectAt"},
		{"probe_method", "ProbeMethod"},
		{"probe_sources", "ProbeSources"},
		{"probe_results", "ProbeResults"},
	} {
		if !db.Migrator().HasColumn(&Proxy{}, column.name) {
			if err := db.Migrator().AddColumn(&Proxy{}, column.field); err != nil {
				return err
			}
		}
	}
	return nil
}

// NormalizeProxyScheme 归一化协议：空值按 http（与历史 setting.proxy 行为一致），
// 其它只认客户端支持的四种（common/proxy_url.go 接受 http/https/socks5/socks5h）。
func NormalizeProxyScheme(scheme string) string {
	switch strings.ToLower(strings.TrimSpace(scheme)) {
	case "https":
		return "https"
	case "socks5":
		return "socks5"
	case "socks5h":
		return "socks5h"
	default:
		return "http"
	}
}

func defaultProxyPort(scheme string) int {
	switch NormalizeProxyScheme(scheme) {
	case "https":
		return 443
	case "socks5", "socks5h":
		return 1080
	default:
		return 80
	}
}

// NormalizeProxyHost 主机小写化，便于查重（IPv6 字面量保持原样）。
func NormalizeProxyHost(host string) string {
	return strings.ToLower(strings.TrimSpace(host))
}

// ProxyKey 代理查重键：协议 + 主机 + 端口。同一出口换账号密码仍算同一条代理。
func ProxyKey(proxyType string, host string, port int) string {
	return fmt.Sprintf("%s://%s:%d", NormalizeProxyScheme(proxyType), NormalizeProxyHost(host), port)
}

// ProxyURL 组装可用的代理地址字符串（发送侧直接吃这个）。用户名/密码可能含 @ : 等
// 字符，统一走 url.UserPassword 转义。
func (p *Proxy) ProxyURL() string {
	if p == nil || strings.TrimSpace(p.Host) == "" || p.Port <= 0 {
		return ""
	}
	u := &url.URL{
		Scheme: NormalizeProxyScheme(p.Type),
		Host:   net.JoinHostPort(NormalizeProxyHost(p.Host), strconv.Itoa(p.Port)),
	}
	if p.Username != "" || p.Password != "" {
		u.User = url.UserPassword(p.Username, p.Password)
	}
	return u.String()
}

// ParseProxyURL 把一条代理 URL 拆成 Proxy 字段，供「手填即新建」与存量 setting.proxy
// 的回填共用。返回查重键，调用方据此避免重复行。
func ParseProxyURL(raw string) (*Proxy, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("代理地址为空")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, err
	}
	host := parsed.Hostname()
	if host == "" {
		return nil, errors.New("代理地址缺少主机")
	}
	proxyType := NormalizeProxyScheme(parsed.Scheme)
	port := defaultProxyPort(proxyType)
	if parsed.Port() != "" {
		port, err = strconv.Atoi(parsed.Port())
		if err != nil || port <= 0 || port > 65535 {
			return nil, errors.New("代理端口不合法")
		}
	}
	p := &Proxy{
		Type: proxyType,
		Host: NormalizeProxyHost(host),
		Port: port,
	}
	if parsed.User != nil {
		p.Username = parsed.User.Username()
		p.Password, _ = parsed.User.Password()
	}
	return p, nil
}

// GetAllProxies 列表（管理端展示 + 账户抽屉下拉共用）。
func GetAllProxies() ([]*Proxy, error) {
	proxies := make([]*Proxy, 0)
	if err := DB.Order("id asc").Find(&proxies).Error; err != nil {
		return nil, err
	}
	return proxies, nil
}

// GetProxyById 单条查询；未找到返回 nil, nil 由调用方决定口径。
func GetProxyById(id int) (*Proxy, error) {
	if id <= 0 {
		return nil, errors.New("id 为空！")
	}
	var proxy Proxy
	err := DB.Where("id = ?", id).First(&proxy).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &proxy, nil
}

// FindProxyByAddress 按查重键找已存在的代理，找不到返回 nil, nil。
func FindProxyByAddress(proxyType string, host string, port int) (*Proxy, error) {
	var proxy Proxy
	err := DB.Where("type = ? AND host = ? AND port = ?",
		NormalizeProxyScheme(proxyType), NormalizeProxyHost(host), port).First(&proxy).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &proxy, nil
}

// CreateProxy 新建；调用方负责先查重（手填同一个出口不要反复建行）。
func CreateProxy(proxy *Proxy) error {
	if proxy == nil {
		return errors.New("代理为空")
	}
	if strings.TrimSpace(proxy.Host) == "" || proxy.Port <= 0 {
		return errors.New("代理地址不完整")
	}
	now := common.GetTimestamp()
	proxy.CreatedAt = now
	proxy.UpdatedAt = now
	proxy.Type = NormalizeProxyScheme(proxy.Type)
	proxy.Host = NormalizeProxyHost(proxy.Host)
	if err := DB.Create(proxy).Error; err != nil {
		return err
	}
	InvalidateProxyURLCache(proxy.Id)
	return nil
}

// UpdateProxy 保存代理（含启停、改名、改地址与探测结果）。
func UpdateProxy(proxy *Proxy) error {
	if proxy == nil || proxy.Id <= 0 {
		return errors.New("代理不存在")
	}
	proxy.Type = NormalizeProxyScheme(proxy.Type)
	proxy.Host = NormalizeProxyHost(proxy.Host)
	proxy.UpdatedAt = common.GetTimestamp()
	if err := DB.Model(proxy).Select("name", "type", "host", "port", "username", "password",
		"enabled", "remark", "probe_method", "probe_sources",
		"last_probe_at", "last_probe_ok", "last_error", "updated_at").Updates(proxy).Error; err != nil {
		return err
	}
	InvalidateProxyURLCache(proxy.Id)
	return nil
}

// DeleteProxy 删除；引用检查在调用侧（被账户引用时禁止删）。
func DeleteProxy(id int) error {
	if id <= 0 {
		return errors.New("id 为空！")
	}
	if err := DB.Where("id = ?", id).Delete(&Proxy{}).Error; err != nil {
		return err
	}
	InvalidateProxyURLCache(id)
	return nil
}

// ApplyProxyProbeResult 写回一次探测结果（代理级；一轮一个出口只探一次）并维护连续
// 失败计数，返回"是否刚达到停用阈值"与"是否从失败态恢复"。
func ApplyProxyProbeResult(proxy *Proxy, ok bool, errText string, elapsedMs int64, threshold int) (tripped bool, recovered bool) {
	if proxy == nil || proxy.Id <= 0 {
		return false, false
	}
	if len(errText) > 250 {
		errText = errText[:250]
	}
	proxy.LastProbeAt = common.GetTimestamp()
	proxy.LastProbeOk = ok
	proxy.LastProbeMs = elapsedMs
	wasFailing := proxy.FailStreak >= threshold
	if ok {
		proxy.FailStreak = 0
		proxy.LastError = ""
		tripped = false
		recovered = wasFailing
	} else {
		proxy.FailStreak++
		proxy.LastError = errText
		tripped = proxy.FailStreak >= threshold && !wasFailing
		recovered = false
	}
	proxy.UpdatedAt = common.GetTimestamp()
	_ = DB.Model(&Proxy{}).Where("id = ?", proxy.Id).Updates(map[string]any{
		"last_probe_at": proxy.LastProbeAt,
		"last_probe_ms": proxy.LastProbeMs,
		"last_probe_ok": proxy.LastProbeOk,
		"last_error":    proxy.LastError,
		"fail_streak":   proxy.FailStreak,
		"updated_at":    proxy.UpdatedAt,
	}).Error
	InvalidateProxyURLCache(proxy.Id)
	return tripped, recovered
}

// GetAccountsByProxy 取"当前实际指向这条代理"的账户：proxy_id 引用它的，或老 setting.proxy
// 字符串归一化后与它同址的（回填未跑到的库也认）。比较只看协议+主机+端口。
func GetAccountsByProxy(proxy *Proxy) ([]*Account, error) {
	if proxy == nil || proxy.Id <= 0 {
		return nil, nil
	}
	key := ProxyKey(proxy.Type, proxy.Host, proxy.Port)
	var accounts []*Account
	if err := DB.Order("id asc").Find(&accounts).Error; err != nil {
		return nil, err
	}
	out := make([]*Account, 0, len(accounts))
	for _, account := range accounts {
		if account == nil {
			continue
		}
		if account.GetSetting().ProxyId == proxy.Id {
			out = append(out, account)
			continue
		}
		if raw := AccountProxyURL(account); raw != "" {
			if parsed, err := ParseProxyURL(raw); err == nil {
				if ProxyKey(parsed.Type, parsed.Host, parsed.Port) == key {
					out = append(out, account)
				}
			}
		}
	}
	return out, nil
}

// CountAccountsUsingProxy 统计引用该代理的账户数（删除前的保护）。setting 是 JSON 文本，
// 账户量级很小，直接在 Go 里解 JSON 比在 SQL 里 json_extract 更稳（SQLite/MySQL 通吃）。
func CountAccountsUsingProxy(proxyId int) (int64, error) {
	if proxyId <= 0 {
		return 0, errors.New("id 为空！")
	}
	var accounts []*Account
	if err := DB.Select("id", "setting").Find(&accounts).Error; err != nil {
		return 0, err
	}
	var count int64
	for _, account := range accounts {
		if account == nil {
			continue
		}
		if account.GetSetting().ProxyId == proxyId {
			count++
		}
	}
	return count, nil
}

// ---- 解析（给请求热路径用）----
//
// 账户的 GetSetting() 在每次请求上都会被调用，不能每次都查库，所以解析结果放进一个
// 短 TTL 的进程内缓存；代理改/删/启停时显式失效，多副本靠 TTL 收敛（30s）。
const proxyURLResolveCacheTTL = 30

type proxyURLResolveEntry struct {
	url      string
	expireAt int64
}

var proxyURLResolveCache sync.Map // proxy_id -> proxyURLResolveEntry

// ResolveProxyURLById 解析一条代理能否用于请求：不存在或已停用返回空串，调用方据此
// 回退老的 setting.proxy 字符串（回填未跑到的库、老客户端行为都不变）。
func ResolveProxyURLById(id int) string {
	if id <= 0 {
		return ""
	}
	now := common.GetTimestamp()
	if cached, ok := proxyURLResolveCache.Load(id); ok {
		if entry, valid := cached.(proxyURLResolveEntry); valid && entry.expireAt > now {
			return entry.url
		}
	}
	resolved := ""
	proxy, err := GetProxyById(id)
	if err != nil {
		common.SysLog(common.LogText("resolve proxy failed: proxy_id=%d err=%v", id, err))
	} else if proxy != nil && proxy.Enabled {
		resolved = proxy.ProxyURL()
	}
	proxyURLResolveCache.Store(id, proxyURLResolveEntry{url: resolved, expireAt: now + proxyURLResolveCacheTTL})
	return resolved
}

// InvalidateProxyURLCache 让某个代理的解析结果立即失效（增删改后调用）。
func InvalidateProxyURLCache(id int) {
	if id > 0 {
		proxyURLResolveCache.Delete(id)
	}
}

// ---- 回填（存量 setting.proxy 字符串 → 代理实体）----

// ProxyBackfillSummary 回填统计，进系统任务历史。
type ProxyBackfillSummary struct {
	Scanned int `json:"scanned"`
	Linked  int `json:"linked"`
	Created int `json:"created"`
	Reused  int `json:"reused"`
	Skipped int `json:"skipped"`
	Failed  int `json:"failed"`
}

// BackfillProxiesFromAccountSettings 把账户上仍在用老 setting.proxy 的出口实体化：按
// 协议+主机+端口去重建代理行，并把 proxy_id 写回账户（老字段保留一个发版周期，回退路径
// 不动）。幂等：已带 proxy_id 的账户直接跳过。dryRun=true 只统计、不写库。
func BackfillProxiesFromAccountSettings(dryRun bool) (*ProxyBackfillSummary, error) {
	summary := &ProxyBackfillSummary{}
	var accounts []*Account
	if err := DB.Order("id asc").Find(&accounts).Error; err != nil {
		return nil, err
	}
	summary.Scanned = len(accounts)
	for _, account := range accounts {
		if account == nil {
			continue
		}
		raw := AccountProxyURL(account)
		// 先看原始 setting 里的 proxy_id：GetSetting 会把 proxy_id 解析成地址，不能拿
		// 解析后的值判断"是否已实体化"。
		var rawSetting dto.ChannelSettings
		if account.Setting != nil && *account.Setting != "" {
			if err := common.Unmarshal([]byte(*account.Setting), &rawSetting); err != nil {
				summary.Failed++
				continue
			}
		}
		if rawSetting.ProxyId > 0 {
			summary.Skipped++
			continue
		}
		if raw == "" {
			summary.Skipped++
			continue
		}
		parsed, err := ParseProxyURL(raw)
		if err != nil {
			summary.Failed++
			common.SysLog(common.LogText("proxy backfill: parse failed: account_id=%d err=%v", account.Id, err))
			continue
		}
		existing, err := FindProxyByAddress(parsed.Type, parsed.Host, parsed.Port)
		if err != nil {
			summary.Failed++
			common.SysLog(common.LogText("proxy backfill: lookup failed: account_id=%d err=%v", account.Id, err))
			continue
		}
		if existing == nil {
			parsed.Name = fmt.Sprintf("%s:%d", parsed.Host, parsed.Port)
			parsed.Enabled = true
			if !dryRun {
				if err := CreateProxy(parsed); err != nil {
					summary.Failed++
					common.SysLog(common.LogText("proxy backfill: create failed: account_id=%d err=%v", account.Id, err))
					continue
				}
			}
			summary.Created++
			existing = parsed
		} else {
			// 同址已存在：以账户当前在用的那份凭据为准（账户才是真相源）。
			if !dryRun && (existing.Username != parsed.Username || existing.Password != parsed.Password) {
				existing.Username, existing.Password = parsed.Username, parsed.Password
				if err := UpdateProxy(existing); err != nil {
					summary.Failed++
					continue
				}
			}
			summary.Reused++
		}
		if dryRun {
			summary.Linked++
			continue
		}
		if existing.Id <= 0 {
			summary.Failed++
			continue
		}
		rawSetting.ProxyId = existing.Id
		account.SetSetting(rawSetting)
		if err := DB.Model(&Account{}).Where("id = ?", account.Id).Update("setting", account.Setting).Error; err != nil {
			summary.Failed++
			continue
		}
		summary.Linked++
	}
	return summary, nil
}

// ApplyProxyConnectResult 写回一次纯 TCP 握手的结果（展示用：节点延迟）。
// ⚠️ 它不参与停用/恢复判定 —— 端口活着不代表这条出口能干活（73 就是 TCP 通、打 zen 全 000），
// 只有经代理打真上游的探测才驱动停用。
// SetProxyProbeResults 只写逐探测源结果那一列（展示用，不参与停用判断）。
func SetProxyProbeResults(proxy *Proxy, results string) error {
	if proxy == nil || proxy.Id <= 0 {
		return nil
	}
	proxy.ProbeResults = results
	return DB.Model(&Proxy{}).Where("id = ?", proxy.Id).
		Update("probe_results", results).Error
}

func ApplyProxyConnectResult(proxy *Proxy, ok bool, elapsedMs int64) {
	if proxy == nil || proxy.Id <= 0 {
		return
	}
	proxy.LastConnectOk = ok
	proxy.LastConnectMs = elapsedMs
	proxy.LastConnectAt = common.GetTimestamp()
	proxy.UpdatedAt = common.GetTimestamp()
	_ = DB.Model(&Proxy{}).Where("id = ?", proxy.Id).Updates(map[string]any{
		"last_connect_ok": proxy.LastConnectOk,
		"last_connect_ms": proxy.LastConnectMs,
		"last_connect_at": proxy.LastConnectAt,
		"updated_at":      proxy.UpdatedAt,
	})
}
