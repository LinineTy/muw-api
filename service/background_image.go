// @muw-owned
package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const (
	// maxBackgroundImageBytes 单张背景图上限：背景图只做底纹，没必要收超大图。
	maxBackgroundImageBytes = 15 << 20 // 15MB
	backgroundDirName       = "background"
	backgroundFetchTimeout  = 20 * time.Second
	maxBackgroundRedirects  = 3
)

var backgroundImageExtByFormat = map[string]string{
	"png":  "png",
	"jpeg": "jpg",
	"gif":  "gif",
	"webp": "webp",
}

// LocalizeBackgroundImage 把管理员填的背景图地址落成本地文件，并算出主色相。
//
//   - 站内路径（以 / 开头）：只校验存在性，不搬文件；
//   - http(s) 外链：服务端拉回来存到 <UploadDir>/background/，
//     从此前端拿到的是同源地址 —— 跨域读不到像素的问题也就不存在了。
//
// 返回值 hue 为 -1 表示这张图取不到颜色（纯灰/纯黑白），调用方据此清掉旧色相。
func LocalizeBackgroundImage(rawURL string, uploaderID int) (string, int, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return "", -1, nil
	}

	if strings.HasPrefix(rawURL, "/") {
		filePath, err := resolveLocalUploadPath(rawURL)
		if err != nil {
			return "", -1, err
		}
		hue, err := hueOfFile(filePath)
		if err != nil {
			return "", -1, err
		}
		cleanupPreviousBackground(rawURL)
		return rawURL, hue, nil
	}

	data, err := fetchRemoteImage(rawURL)
	if err != nil {
		return "", -1, err
	}

	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", -1, errors.New("背景图不是可识别的图片（支持 PNG/JPEG/GIF/WebP）")
	}
	ext, ok := backgroundImageExtByFormat[format]
	if !ok {
		return "", -1, errors.New("背景图格式不支持（仅 PNG/JPEG/GIF/WebP）")
	}

	dir := filepath.Join(common.UploadDir, backgroundDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", -1, fmt.Errorf("存储目录不可写：%w", err)
	}
	filename := common.UniqueUploadPath(dir, common.BuildUploadFilename("bg", "", uploaderID, ext))
	if err := os.WriteFile(filepath.Join(dir, filename), data, 0o644); err != nil {
		return "", -1, fmt.Errorf("背景图保存失败：%w", err)
	}

	localURL := "/uploads/" + backgroundDirName + "/" + filename
	cleanupPreviousBackground(localURL)
	return localURL, ExtractHueFromImage(img), nil
}

// cleanupPreviousBackground 换图时顺手删掉上一张由本功能落地的文件，
// 避免 /uploads/background/ 越攒越多。只删该目录下的，别误伤图床里的图。
func cleanupPreviousBackground(newURL string) {
	previous := strings.TrimSpace(common.OptionMap["BackgroundImage"])
	if previous == "" || previous == newURL || !strings.HasPrefix(previous, "/uploads/"+backgroundDirName+"/") {
		return
	}
	if oldPath, err := resolveLocalUploadPath(previous); err == nil {
		_ = os.Remove(oldPath)
	}
}

// resolveLocalUploadPath 把 /uploads/... 映射回磁盘路径，并挡住目录穿越。
func resolveLocalUploadPath(localURL string) (string, error) {
	clean := path.Clean("/" + strings.TrimPrefix(localURL, "/"))
	if !strings.HasPrefix(clean, "/uploads/") {
		return "", errors.New("只支持 http(s) 外链或 /uploads/ 下的站内图片")
	}
	rel := strings.TrimPrefix(clean, "/uploads/")
	if rel == "" || strings.Contains(rel, "..") {
		return "", errors.New("无效的站内图片路径")
	}
	filePath := filepath.Join(common.UploadDir, filepath.FromSlash(rel))
	if info, err := os.Stat(filePath); err != nil || info.IsDir() {
		return "", errors.New("站内图片不存在")
	}
	return filePath, nil
}

func hueOfFile(filePath string) (int, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return -1, errors.New("站内图片读取失败")
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return -1, errors.New("站内图片不是可识别的图片")
	}
	return ExtractHueFromImage(img), nil
}

// fetchRemoteImage 拉取外链图片，带大小上限与 SSRF 防护：
// 只允许 http(s)，拨号时校验真实 IP 必须是公网地址（防 DNS rebinding），
// 重定向最多 3 跳且每跳重新校验。
func fetchRemoteImage(rawURL string) ([]byte, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, errors.New("只支持 http(s) 外链或 /uploads/ 下的站内图片")
	}

	client := &http.Client{
		Timeout:   backgroundFetchTimeout,
		Transport: &http.Transport{DialContext: safeDialContext},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxBackgroundRedirects {
				return errors.New("重定向次数过多")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return errors.New("重定向到了不支持的协议")
			}
			return nil
		},
	}

	resp, err := client.Get(rawURL)
	if err != nil {
		return nil, errors.New("背景图拉取失败：" + err.Error())
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("背景图拉取失败：对方返回 HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxBackgroundImageBytes {
		return nil, errors.New("背景图不能超过 15MB")
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBackgroundImageBytes+1))
	if err != nil {
		return nil, errors.New("背景图下载中断：" + err.Error())
	}
	if len(data) > maxBackgroundImageBytes {
		return nil, errors.New("背景图不能超过 15MB")
	}
	if len(data) == 0 {
		return nil, errors.New("背景图为空")
	}
	return data, nil
}

// safeDialContext 在拨号前解析目标地址，拒绝内网/回环/链路本地地址。
func safeDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	for _, ip := range ips {
		if !isPublicIP(ip.IP) {
			continue
		}
		dialer := &net.Dialer{Timeout: 10 * time.Second}
		return dialer.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
	}
	return nil, errors.New("目标地址不允许访问")
}

func isPublicIP(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsUnspecified() || ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() {
		return false
	}
	return true
}

// BackfillBackgroundHue 给老站补算背景图色相。
//
// BackgroundImageHue 是本功能新加的配置键：升级后已有背景图的站（包括本站）
// 这个键是空的，前端就只能回落默认蓝 —— 正是「刷新还是变蓝」的根因。
// 启动时若发现「配了图、没色相」，就地算一次存起来（只处理站内 /uploads/ 路径，
// 外链要联网，留给管理员下次保存背景图时落地）。
// 取不到颜色（纯灰/纯黑白）存 -1，前端按"没有色相"处理，同时也避免每次启动重算。
func BackfillBackgroundHue() error {
	raw := strings.TrimSpace(common.OptionMap["BackgroundImage"])
	stored := strings.TrimSpace(common.OptionMap["BackgroundImageHue"])
	if raw == "" || stored != "" {
		return nil
	}
	if !strings.HasPrefix(raw, "/") {
		return nil
	}
	filePath, err := resolveLocalUploadPath(raw)
	if err != nil {
		return nil
	}
	hue, err := hueOfFile(filePath)
	if err != nil {
		return nil
	}
	return model.UpdateOption("BackgroundImageHue", strconv.Itoa(hue))
}
