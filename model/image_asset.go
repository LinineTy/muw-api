package model

import (
	"strconv"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

// 附件类型。media 走图床那套内容校验与公开访问；file 是通用文件区，
// 不做内容校验，落在私有目录，只能登录后经接口取。
const (
	AssetKindMedia = "media"
	AssetKindFile  = "file"
)

// ImageAsset 附件元数据（图床媒体 + 通用文件共用一张表）：
// media 文件存 <UploadDir>/images/<filename>，由 /uploads/ 静态路由对外服务；
// file 文件存 <PrivateUploadDir>/files/<filename>，只能经鉴权接口下载。
// 仅 root 可上传/删除。
type ImageAsset struct {
	Id          int            `json:"id" gorm:"primaryKey"`
	Name        string         `json:"name" gorm:"size:255"`              // 原始文件名（仅展示/下载时用）
	Filename    string         `json:"filename" gorm:"size:255"`          // 落盘文件名；空 = 早期按 <id>.<ext> 命名的记录
	Kind        string         `json:"kind" gorm:"size:16;default:media"` // media | file
	Ext         string         `json:"ext" gorm:"size:8"`
	Size        int64          `json:"size" gorm:"bigint"`
	UploaderId  int            `json:"uploader_id"`
	CreatedTime int64          `json:"created_time" gorm:"bigint"`
	DeletedAt   gorm.DeletedAt `json:"-" gorm:"index"`
}

func (ImageAsset) TableName() string { return "image_assets" }

// EffectiveKind 兼容早期没有 kind 列/取值为空的行：一律当媒体处理。
func (a *ImageAsset) EffectiveKind() string {
	if a.Kind == AssetKindFile {
		return AssetKindFile
	}
	return AssetKindMedia
}

// StoredFilename 返回真实落盘名：新记录用 Filename，早期记录回落 <id>.<ext>。
func (a *ImageAsset) StoredFilename() string {
	if a.Filename != "" {
		return a.Filename
	}
	return strconv.Itoa(a.Id) + "." + a.Ext
}

// InsertImageAsset 新建附件记录，Id 由数据库自增生成。
func InsertImageAsset(asset *ImageAsset) error {
	asset.CreatedTime = common.GetTimestamp()
	if asset.Kind == "" {
		asset.Kind = AssetKindMedia
	}
	return DB.Create(asset).Error
}

// GetImageAssetById 按 Id 查询附件记录（不含软删行）。
func GetImageAssetById(id int) (*ImageAsset, error) {
	var asset ImageAsset
	if err := DB.Where("id = ?", id).First(&asset).Error; err != nil {
		return nil, err
	}
	return &asset, nil
}

// GetImageAssetsByKind 返回某一类附件（不含软删行），按 id 倒序（最新在前）。
// kind 为空字符串时返回全部。
func GetImageAssetsByKind(kind string) ([]*ImageAsset, error) {
	var assets []*ImageAsset
	query := DB.Order("id DESC")
	if kind != "" {
		if kind == AssetKindMedia {
			// 早期记录没有 kind 列，补列之后这些行是 NULL/空串 —— 一律当媒体，
			// 否则历史图片会从媒体列表里集体消失。
			query = query.Where("kind = ? OR kind IS NULL OR kind = ''", kind)
		} else {
			query = query.Where("kind = ?", kind)
		}
	}
	if err := query.Find(&assets).Error; err != nil {
		return nil, err
	}
	return assets, nil
}

// GetAllImageAssets 返回全部附件记录（不含软删行），按 id 倒序（最新在前）。
func GetAllImageAssets() ([]*ImageAsset, error) {
	return GetImageAssetsByKind("")
}

// DeleteImageAssetById 软删附件记录。
func DeleteImageAssetById(id int) error {
	return DB.Delete(&ImageAsset{}, id).Error
}
