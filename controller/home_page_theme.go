package controller

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// 主题系统:主题可成套覆盖营销页(/)、About、用户协议、隐私政策四页。
// 选中某来源(default/manual/导入主题)后,把对应内容原子写入 4 个公开 option
// (HomePageContent/About/legal.*),公开接口与前端渲染链路因此不用改。
const (
	homePageThemesOptionKey     = "HomePageThemes"
	homePageThemeSelectedKey    = "HomePageTheme"
	homePageManualOptionKey     = "HomePageManual"
	homePageContentOptionKey    = "HomePageContent"
	aboutOptionKey              = "About"
	legalUserAgreementOptionKey = "legal.user_agreement"
	legalPrivacyPolicyOptionKey = "legal.privacy_policy"

	defaultHomePageThemeID = "default" // 内置 React 营销页 + 各页空态
	manualHomePageThemeID  = "manual"  // 手动预设(用户手填,可编辑)

	maxHomePageThemeNameRunes  = 100
	maxHomePageThemeContentKB  = 500
	maxHomePageThemeContentLen = maxHomePageThemeContentKB * 1024
	maxHomePageThemeCount      = 50
	maxThemeZipBytes           = 2 * 1024 * 1024 // 上传 zip/文件总大小上限
	maxThemeZipTotalLen        = 2 * 1024 * 1024 // 解压后内容总大小上限
	maxThemePreviewBytes       = 200 * 1024      // zip 内预览图大小上限(base64 后存库)
	maxThemeVersionLen         = 200             // zip 内 version.txt 大小上限
	// 主题自带的品牌资产（可选）：让"换主题 = 换整套外观"，三项都能随包带走。
	maxThemeLogoBytes         = 512 * 1024  // zip 内 logo.* 大小上限
	maxThemeShareBytes        = 1024 * 1024 // zip 内 share.*（推荐 1200x630）大小上限
	maxThemeDescriptionRunes  = 300         // zip 内 description.txt 字符数上限
	themeBrandDirName         = "theme"     // 落盘目录 <UploadDir>/theme/<主题ID>/
	themeBrandBackupOptionKey = "HomePageThemeBrandBackup"
)

// 并发导入/选择/删除/手动保存都是"读整库 → 计算 → 整库覆写",用包级互斥锁避免同进程并发丢更新。
var homePageThemeMu sync.Mutex

type HomePageTheme struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Content       string `json:"content"` // 营销页(home)
	About         string `json:"about,omitempty"`
	UserAgreement string `json:"user_agreement,omitempty"`
	PrivacyPolicy string `json:"privacy_policy,omitempty"`
	Preview       string `json:"preview,omitempty"` // 缩略图 base64(来自 zip 内 preview 图)
	Version       string `json:"version,omitempty"` // 版本描述(来自 zip 内 version.txt)
	// 品牌三项：主题包带了就把它们一起应用（选中即生效），没带的沿用站点自己的设置。
	Logo        string `json:"logo,omitempty"`        // 站点图标（落盘后的站内路径）
	ShareImage  string `json:"share_image,omitempty"` // 分享预览图
	Description string `json:"description,omitempty"` // 站点描述（meta description / og:description）
	CreatedAt   int64  `json:"created_at"`
}

type HomePageThemeSummary struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	CreatedAt int64    `json:"created_at"`
	Pages     []string `json:"pages"` // 非空页面的 slug(home/about/user_agreement/privacy_policy)
	Preview   string   `json:"preview,omitempty"`
	Version   string   `json:"version,omitempty"`
}

// HomePageManual 手动预设:四个页面的原文(URL/HTML/Markdown),独立于主题选择存储。
type HomePageManual struct {
	Home          string `json:"home"`
	About         string `json:"about"`
	UserAgreement string `json:"user_agreement"`
	PrivacyPolicy string `json:"privacy_policy"`
}

type SelectHomePageThemeRequest struct {
	ID string `json:"id"`
}

type UpdateHomePageManualRequest struct {
	Home          string `json:"home"`
	About         string `json:"about"`
	UserAgreement string `json:"user_agreement"`
	PrivacyPolicy string `json:"privacy_policy"`
}

// zip 内部固定页名(本功能规范):zip 文件名 = 主题名。
var themeZipPageFiles = map[string]string{
	"home.html":      "home",
	"about.html":     "about",
	"agreement.html": "user_agreement",
	"privacy.html":   "privacy_policy",
}

// ============================================================================
// 读写辅助
// ============================================================================

// readHomePageThemeLibrary 在共享读锁下读取并解析主题库,返回主题列表与当前选中 id。
// 库损坏时降级为空库(不阻断管理操作)。
func readHomePageThemeLibrary() ([]HomePageTheme, string) {
	common.OptionMapRWMutex.RLock()
	raw := common.OptionMap[homePageThemesOptionKey]
	selected := common.OptionMap[homePageThemeSelectedKey]
	common.OptionMapRWMutex.RUnlock()

	var themes []HomePageTheme
	if raw != "" {
		if err := common.UnmarshalJsonStr(raw, &themes); err != nil {
			common.SysError("home page theme library is corrupt, reset to empty: " + err.Error())
			return []HomePageTheme{}, selected
		}
	}
	return themes, selected
}

func readHomePageManual() HomePageManual {
	common.OptionMapRWMutex.RLock()
	raw := common.OptionMap[homePageManualOptionKey]
	common.OptionMapRWMutex.RUnlock()
	var manual HomePageManual
	if raw != "" {
		if err := common.UnmarshalJsonStr(raw, &manual); err != nil {
			common.SysError("home page manual option is corrupt, reset to empty: " + err.Error())
		}
	}
	return manual
}

// 一次性迁移:HomePageManual 未初始化时,把现有 HomePageContent/About/legal 值迁移进去。
// 幂等——HomePageManual 已存在则跳过。
func ensureHomePageManualMigration() (HomePageManual, error) {
	common.OptionMapRWMutex.RLock()
	rawManual := common.OptionMap[homePageManualOptionKey]
	rawHome := common.OptionMap[homePageContentOptionKey]
	rawAbout := common.OptionMap[aboutOptionKey]
	rawAgreement := common.OptionMap[legalUserAgreementOptionKey]
	rawPrivacy := common.OptionMap[legalPrivacyPolicyOptionKey]
	selected := common.OptionMap[homePageThemeSelectedKey]
	common.OptionMapRWMutex.RUnlock()

	// 已初始化判定:空串或 InitOptionMap 的默认值 "{}" 都代表"从未写入手动预设",
	// 此时应执行迁移。只判断非空会被 "{}" 挡死——旧主题永远恢复不进来。
	if rawManual != "" && rawManual != "{}" {
		var manual HomePageManual
		if err := common.UnmarshalJsonStr(rawManual, &manual); err != nil {
			return HomePageManual{}, err
		}
		return manual, nil
	}

	manual := HomePageManual{Home: rawHome, About: rawAbout, UserAgreement: rawAgreement, PrivacyPolicy: rawPrivacy}
	manualJSON, err := common.Marshal(manual)
	if err != nil {
		return manual, err
	}
	values := map[string]string{homePageManualOptionKey: string(manualJSON)}
	if manual.Home != "" || manual.About != "" || manual.UserAgreement != "" || manual.PrivacyPolicy != "" {
		// 旧值存在 → 视为手动预设生效,保留 option 值不变
		if selected == "" || selected == defaultHomePageThemeID {
			values[homePageThemeSelectedKey] = manualHomePageThemeID
		}
	}
	if err := model.UpdateOptionsBulk(values); err != nil {
		return manual, err
	}
	return manual, nil
}

// homePageThemeContentValues 返回选中来源应写入 4 个公开 option 的内容。
func homePageThemeContentValues(themes []HomePageTheme, selected string, manual HomePageManual) map[string]string {
	var src HomePageManual
	switch selected {
	case defaultHomePageThemeID:
		// 全空
	case manualHomePageThemeID:
		src = manual
	default:
		if theme, ok := findHomePageTheme(themes, selected); ok {
			src = HomePageManual{
				Home:          theme.Content,
				About:         theme.About,
				UserAgreement: theme.UserAgreement,
				PrivacyPolicy: theme.PrivacyPolicy,
			}
		}
	}
	return map[string]string{
		homePageContentOptionKey:    src.Home,
		aboutOptionKey:              src.About,
		legalUserAgreementOptionKey: src.UserAgreement,
		legalPrivacyPolicyOptionKey: src.PrivacyPolicy,
	}
}

// writeHomePageThemeLibrary 原子写主题库 + 选中 id + 4 页内容(单事务落库后刷内存 map)。
func writeHomePageThemeLibrary(themes []HomePageTheme, selected string, manual HomePageManual) error {
	themesJSON, err := common.Marshal(themes)
	if err != nil {
		return err
	}
	values := homePageThemeContentValues(themes, selected, manual)
	values[homePageThemesOptionKey] = string(themesJSON)
	values[homePageThemeSelectedKey] = selected
	mergeThemeBranding(values, themes, selected)
	return model.UpdateOptionsBulk(values)
}

// themeBrandBackup 记录"应用主题品牌之前"的三项站点设置，切回自带品牌的来源时还原。
type themeBrandBackup struct {
	Logo            string `json:"logo"`
	ShareImage      string `json:"share_image"`
	SiteDescription string `json:"site_description"`
}

// mergeThemeBranding 实现"连带"：主题自带品牌三项时一起写进 option；
// 切换到不带品牌的来源（default / manual / 无品牌的旧主题）时，把之前那份还原回去。
// 首次连带前先把站点原有设置快照进 HomePageThemeBrandBackup，用户手动改这三项时由
// option 保存流程清掉快照（手动设置优先）。
func mergeThemeBranding(values map[string]string, themes []HomePageTheme, selected string) {
	backupRaw := strings.TrimSpace(common.OptionMap[themeBrandBackupOptionKey])
	theme, ok := findHomePageTheme(themes, selected)
	carries := ok && (theme.Logo != "" || theme.ShareImage != "" || theme.Description != "")
	if carries {
		if backupRaw == "" {
			snapshot, err := common.Marshal(themeBrandBackup{
				Logo:            common.Logo,
				ShareImage:      common.OptionMap["ShareImage"],
				SiteDescription: common.OptionMap["SiteDescription"],
			})
			if err == nil {
				values[themeBrandBackupOptionKey] = string(snapshot)
			}
		}
		if theme.Logo != "" {
			values["Logo"] = theme.Logo
		}
		if theme.ShareImage != "" {
			values["ShareImage"] = theme.ShareImage
		}
		if theme.Description != "" {
			values["SiteDescription"] = theme.Description
		}
		return
	}
	if backupRaw == "" {
		return
	}
	var backup themeBrandBackup
	if err := common.UnmarshalJsonStr(backupRaw, &backup); err != nil {
		values[themeBrandBackupOptionKey] = ""
		return
	}
	values["Logo"] = backup.Logo
	values["ShareImage"] = backup.ShareImage
	values["SiteDescription"] = backup.SiteDescription
	values[themeBrandBackupOptionKey] = ""
}

// writeThemeBrandFiles 把主题自带的图标与分享图落到 <UploadDir>/theme/<主题ID>/，
// 返回站内路径。归属只看这条主题记录，文件名里不编任何身份。
func writeThemeBrandFiles(themeID string, logo []byte, logoExt string, share []byte, shareExt string) (string, string, error) {
	dir := filepath.Join(common.UploadDir, themeBrandDirName, themeID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", err
	}
	var logoURL, shareURL string
	if len(logo) > 0 {
		name := "logo." + logoExt
		if err := os.WriteFile(filepath.Join(dir, name), logo, 0o644); err != nil {
			return "", "", err
		}
		logoURL = "/uploads/" + themeBrandDirName + "/" + themeID + "/" + name
	}
	if len(share) > 0 {
		name := "share." + shareExt
		if err := os.WriteFile(filepath.Join(dir, name), share, 0o644); err != nil {
			return "", "", err
		}
		shareURL = "/uploads/" + themeBrandDirName + "/" + themeID + "/" + name
	}
	return logoURL, shareURL, nil
}

func validateHomePageThemeName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxHomePageThemeNameRunes {
		return errors.New("主题名称不能为空且不能超过 100 个字符")
	}
	return nil
}

func findHomePageTheme(themes []HomePageTheme, id string) (*HomePageTheme, bool) {
	for i := range themes {
		if themes[i].ID == id {
			return &themes[i], true
		}
	}
	return nil, false
}

// homePageThemePages 返回主题非空页面的 slug 列表(供前端展示覆盖标签)。
func homePageThemePages(theme *HomePageTheme) []string {
	pages := make([]string, 0, 4)
	if theme.Content != "" {
		pages = append(pages, "home")
	}
	if theme.About != "" {
		pages = append(pages, "about")
	}
	if theme.UserAgreement != "" {
		pages = append(pages, "user_agreement")
	}
	if theme.PrivacyPolicy != "" {
		pages = append(pages, "privacy_policy")
	}
	return pages
}

// ============================================================================
// zip 解析
// ============================================================================

// zip 内可选预览图文件名 → mime(存完整 data URI 供卡片示意图)。
func themePreviewMime(name string) (string, bool) {
	switch name {
	case "preview.png":
		return "image/png", true
	case "preview.jpg", "preview.jpeg":
		return "image/jpeg", true
	case "preview.webp":
		return "image/webp", true
	}
	return "", false
}

// themeBrandImageFile 判断 zip 内的品牌图文件名：logo.<ext> / share.<ext>。
// 返回 (哪一项, 规范扩展名)。
func themeBrandImageFile(name string) (string, string, bool) {
	dot := strings.LastIndex(name, ".")
	if dot < 0 {
		return "", "", false
	}
	ext := strings.TrimPrefix(name[dot:], ".")
	switch ext {
	case "jpeg":
		ext = "jpg"
	case "png", "jpg", "webp":
	default:
		return "", "", false
	}
	switch name[:dot] {
	case "logo":
		return "logo", ext, true
	case "share":
		return "share", ext, true
	}
	return "", "", false
}

// themeZipAssets 是 zip 里四页正文之外的可选内容。
type themeZipAssets struct {
	Preview     string // data URI
	Version     string
	Logo        []byte
	LogoExt     string
	ShareImage  []byte
	ShareExt    string
	Description string
}

// readZipEntry 读一个 zip 条目，超过 limit 直接报错（错误文案由调用方给）。
func readZipEntry(file *zip.File, limit int64, tooLarge string) ([]byte, error) {
	if file.UncompressedSize64 > uint64(limit) {
		return nil, errors.New(tooLarge)
	}
	rc, err := file.Open()
	if err != nil {
		return nil, errors.New("无法读取 zip 内文件: " + file.Name)
	}
	defer rc.Close()
	content, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, errors.New("无法读取 zip 内文件: " + file.Name)
	}
	if int64(len(content)) > limit {
		return nil, errors.New(tooLarge)
	}
	return content, nil
}

// parseThemeZip 解压 zip 并提取各页面内容与可选资产。
// 命名规范：固定页名 home/about/agreement/privacy.html；可选 preview.{png,jpg,jpeg,webp}、
// version.txt、logo.{png,jpg,jpeg,webp}、share.{png,jpg,jpeg,webp}、description.txt；
// 忽略 __MACOSX/、.DS_Store、其他文件；缺的页面为空。zip slip 与大小均有防护。
func parseThemeZip(zipBytes []byte) (HomePageManual, themeZipAssets, error) {
	reader, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return HomePageManual{}, themeZipAssets{}, errors.New("无法解析 zip 文件")
	}

	manual := HomePageManual{}
	assets := themeZipAssets{}
	totalLen := 0
	for _, file := range reader.File {
		// zip 内部路径统一用 / 分隔；用 path 包做规范化，避免 Windows 下反斜杠导致的 zip slip 漏检。
		name := path.Clean(file.Name)
		if name == ".." || strings.HasPrefix(name, "../") || strings.HasPrefix(name, "/") {
			return HomePageManual{}, themeZipAssets{}, errors.New("zip 内含非法路径: " + file.Name)
		}
		base := path.Base(name)
		if base == ".DS_Store" || strings.HasPrefix(name, "__MACOSX") {
			continue
		}
		lowerBase := strings.ToLower(base)

		if mime, ok := themePreviewMime(lowerBase); ok {
			content, err := readZipEntry(file, maxThemePreviewBytes, "zip 内预览图超过 200KB 限制: "+file.Name)
			if err != nil {
				return HomePageManual{}, themeZipAssets{}, err
			}
			assets.Preview = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(content)
			continue
		}

		if kind, ext, ok := themeBrandImageFile(lowerBase); ok {
			limit := int64(maxThemeLogoBytes)
			if kind == "share" {
				limit = maxThemeShareBytes
			}
			content, err := readZipEntry(file, limit, "zip 内 "+base+" 超过大小限制")
			if err != nil {
				return HomePageManual{}, themeZipAssets{}, err
			}
			if kind == "logo" {
				assets.Logo, assets.LogoExt = content, ext
			} else {
				assets.ShareImage, assets.ShareExt = content, ext
			}
			continue
		}

		// 可选 version.txt：简短版本描述（如 "1.0.0"），卡片右下角展示。
		if lowerBase == "version.txt" {
			content, err := readZipEntry(file, maxThemeVersionLen, "zip 内版本文件超过 200 字节限制: "+file.Name)
			if err != nil {
				return HomePageManual{}, themeZipAssets{}, err
			}
			if !utf8.Valid(content) {
				return HomePageManual{}, themeZipAssets{}, errors.New("zip 内版本文件不是合法 UTF-8 文本: " + file.Name)
			}
			assets.Version = strings.TrimSpace(string(content))
			continue
		}

		// 可选 description.txt：站点描述（写进 meta description / og:description）。
		if lowerBase == "description.txt" {
			content, err := readZipEntry(file, int64(maxThemeDescriptionRunes*4), "zip 内 description.txt 过大: "+file.Name)
			if err != nil {
				return HomePageManual{}, themeZipAssets{}, err
			}
			if !utf8.Valid(content) {
				return HomePageManual{}, themeZipAssets{}, errors.New("zip 内 description.txt 不是合法 UTF-8 文本: " + file.Name)
			}
			text := strings.TrimSpace(string(content))
			if utf8.RuneCountInString(text) > maxThemeDescriptionRunes {
				return HomePageManual{}, themeZipAssets{}, errors.New("zip 内 description.txt 超过 300 字")
			}
			assets.Description = text
			continue
		}

		slug, ok := themeZipPageFiles[lowerBase]
		if !ok {
			continue // 非固定页名文件忽略
		}
		content, err := readZipEntry(file, maxHomePageThemeContentLen, "zip 内文件超过 500KB 限制: "+file.Name)
		if err != nil {
			return HomePageManual{}, themeZipAssets{}, err
		}
		if !utf8.Valid(content) {
			return HomePageManual{}, themeZipAssets{}, errors.New("zip 内文件不是合法 UTF-8 文本: " + file.Name)
		}
		totalLen += len(content)
		if totalLen > maxThemeZipTotalLen {
			return HomePageManual{}, themeZipAssets{}, errors.New("zip 解压后内容超过 2MB 限制")
		}
		text := string(content)
		switch slug {
		case "home":
			manual.Home = text
		case "about":
			manual.About = text
		case "user_agreement":
			manual.UserAgreement = text
		case "privacy_policy":
			manual.PrivacyPolicy = text
		}
	}

	if manual.Home == "" {
		return HomePageManual{}, themeZipAssets{}, errors.New("zip 内缺少必需的 home.html")
	}
	return manual, assets, nil
}

// ============================================================================
// 接口
// ============================================================================

// GetHomePageThemes 返回主题摘要(不含内容) + 手动预设 + 当前选中 id。首次调用触发旧值迁移。
func GetHomePageThemes(c *gin.Context) {
	themes, selected := readHomePageThemeLibrary()
	manual, err := ensureHomePageManualMigration()
	if err != nil {
		common.SysError("home page manual migration failed: " + err.Error())
	}
	summaries := make([]HomePageThemeSummary, 0, len(themes))
	for i := range themes {
		summaries = append(summaries, HomePageThemeSummary{
			ID:        themes[i].ID,
			Name:      themes[i].Name,
			CreatedAt: themes[i].CreatedAt,
			Pages:     homePageThemePages(&themes[i]),
			Preview:   themes[i].Preview,
			Version:   themes[i].Version,
		})
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"themes":   summaries,
			"selected": selected,
			"manual":   manual,
		},
	})
}

// GetHomePageTheme 返回单个导入主题的完整内容(预览用)。default/manual 由前端直接渲染,无需拉取。
func GetHomePageTheme(c *gin.Context) {
	id := c.Param("id")
	if id == defaultHomePageThemeID || id == manualHomePageThemeID {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "该预设没有可单独预览的内容",
		})
		return
	}
	themes, _ := readHomePageThemeLibrary()
	theme, ok := findHomePageTheme(themes, id)
	if !ok {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "主题不存在",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    theme,
	})
}

// ImportHomePageTheme 导入主题(multipart: file 为 .zip 或 .html + 可选 name),并自动选中生效。
func ImportHomePageTheme(c *gin.Context) {
	homePageThemeMu.Lock()
	defer homePageThemeMu.Unlock()

	// 限制请求体大小,防超大上传
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxThemeZipBytes)

	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "请上传 .zip 或 .html 文件",
		})
		return
	}
	file, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "无法读取上传文件",
		})
		return
	}
	content, err := io.ReadAll(io.LimitReader(file, maxThemeZipBytes+1))
	file.Close()
	if err != nil || len(content) > maxThemeZipBytes {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "文件超过 2MB 限制",
		})
		return
	}

	name := strings.TrimSpace(c.PostForm("name"))
	lowerName := strings.ToLower(fileHeader.Filename)
	var theme HomePageTheme
	var brandLogo, brandShare []byte
	var brandLogoExt, brandShareExt string
	if strings.HasSuffix(lowerName, ".zip") {
		manual, assets, err := parseThemeZip(content)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
		if name == "" {
			name = strings.TrimSuffix(fileHeader.Filename, path.Ext(fileHeader.Filename))
		}
		theme = HomePageTheme{
			Content:       manual.Home,
			About:         manual.About,
			UserAgreement: manual.UserAgreement,
			PrivacyPolicy: manual.PrivacyPolicy,
			Preview:       assets.Preview,
			Version:       assets.Version,
			Description:   assets.Description,
		}
		brandLogo, brandLogoExt = assets.Logo, assets.LogoExt
		brandShare, brandShareExt = assets.ShareImage, assets.ShareExt
	} else {
		if name == "" {
			name = strings.TrimSuffix(fileHeader.Filename, path.Ext(fileHeader.Filename))
		}
		theme = HomePageTheme{Content: string(content)}
	}

	if err := validateHomePageThemeName(name); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	if theme.Content == "" || len([]byte(theme.Content)) > maxHomePageThemeContentLen {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "营销页内容不能为空且不能超过 500KB",
		})
		return
	}

	themes, _ := readHomePageThemeLibrary()
	if len(themes) >= maxHomePageThemeCount {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "主题数量已达上限(50 个)",
		})
		return
	}

	theme.ID = uuid.NewString()
	theme.Name = name
	theme.CreatedAt = time.Now().Unix()
	if len(brandLogo) > 0 || len(brandShare) > 0 {
		logoURL, shareURL, err := writeThemeBrandFiles(theme.ID, brandLogo, brandLogoExt, brandShare, brandShareExt)
		if err != nil {
			common.SysError("failed to store theme branding: " + err.Error())
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "主题自带的图标/分享图保存失败",
			})
			return
		}
		theme.Logo, theme.ShareImage = logoURL, shareURL
	}
	themes = append(themes, theme)
	manual := readHomePageManual()
	if err := writeHomePageThemeLibrary(themes, theme.ID, manual); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "home_page_theme.import", map[string]interface{}{
		"theme_id":   theme.ID,
		"theme_name": theme.Name,
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"id":       theme.ID,
			"selected": theme.ID,
		},
	})
}

// SelectHomePageTheme 切换当前生效来源(default/manual/导入主题)。
func SelectHomePageTheme(c *gin.Context) {
	homePageThemeMu.Lock()
	defer homePageThemeMu.Unlock()

	var req SelectHomePageThemeRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "无效的参数",
		})
		return
	}

	themes, _ := readHomePageThemeLibrary()
	if req.ID != defaultHomePageThemeID && req.ID != manualHomePageThemeID {
		if _, ok := findHomePageTheme(themes, req.ID); !ok {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "主题不存在",
			})
			return
		}
	}

	manual := readHomePageManual()
	if err := writeHomePageThemeLibrary(themes, req.ID, manual); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "home_page_theme.select", map[string]interface{}{
		"theme_id": req.ID,
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}

// UpdateHomePageManual 保存手动预设并生效(切到手动模式)。
func UpdateHomePageManual(c *gin.Context) {
	homePageThemeMu.Lock()
	defer homePageThemeMu.Unlock()

	var req UpdateHomePageManualRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "无效的参数",
		})
		return
	}
	for _, page := range []string{req.Home, req.About, req.UserAgreement, req.PrivacyPolicy} {
		if len([]byte(page)) > maxHomePageThemeContentLen {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": "单页内容不能超过 500KB",
			})
			return
		}
	}

	manual := HomePageManual{
		Home:          req.Home,
		About:         req.About,
		UserAgreement: req.UserAgreement,
		PrivacyPolicy: req.PrivacyPolicy,
	}
	manualJSON, err := common.Marshal(manual)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	themes, _ := readHomePageThemeLibrary()
	values := homePageThemeContentValues(themes, manualHomePageThemeID, manual)
	values[homePageManualOptionKey] = string(manualJSON)
	values[homePageThemeSelectedKey] = manualHomePageThemeID
	if err := model.UpdateOptionsBulk(values); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "home_page_theme.manual_update", map[string]interface{}{})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}

// DeleteHomePageTheme 删除导入主题;若删除的是当前生效主题,自动回退 default。
func DeleteHomePageTheme(c *gin.Context) {
	homePageThemeMu.Lock()
	defer homePageThemeMu.Unlock()

	id := c.Param("id")
	if id == defaultHomePageThemeID || id == manualHomePageThemeID {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "内置预设不可删除",
		})
		return
	}

	themes, selected := readHomePageThemeLibrary()
	theme, ok := findHomePageTheme(themes, id)
	if !ok {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "主题不存在",
		})
		return
	}

	newThemes := make([]HomePageTheme, 0, len(themes))
	for _, theme := range themes {
		if theme.ID != id {
			newThemes = append(newThemes, theme)
		}
	}

	newSelected := selected
	if selected == id {
		newSelected = defaultHomePageThemeID
	}
	manual := readHomePageManual()
	if err := writeHomePageThemeLibrary(newThemes, newSelected, manual); err != nil {
		common.ApiError(c, err)
		return
	}
	// 主题自带的品牌图随主题一起消失；删除失败不影响主流程。
	if err := os.RemoveAll(filepath.Join(common.UploadDir, themeBrandDirName, id)); err != nil {
		common.SysError("failed to remove theme branding dir: " + err.Error())
	}
	recordManageAudit(c, "home_page_theme.delete", map[string]interface{}{
		"theme_id":   id,
		"theme_name": theme.Name,
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
	})
}
