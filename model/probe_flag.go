// @muw-owned
package model

import (
	"errors"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// ProbeFlag 测活命中的待处置记录。一行 = 一次"同一极短话术在窗口内跨 N 个模型"的命中。
//
// 定位：只记录判定结果供人复核，不直接改用户状态；Action 配成 freeze/disable 时由
// 调用方（service/probe_guard.go）另走既有的处置出口。保留策略与对话留存无关，
// 命中是低频事件（实测全站每月个位数），不设 TTL。
type ProbeFlag struct {
	Id             int64  `json:"id" gorm:"primaryKey"`
	UserId         int    `json:"user_id" gorm:"index:idx_probe_flag_user_time,priority:1;index"`
	Username       string `json:"username" gorm:"type:varchar(64)"`
	TokenName      string `json:"token_name" gorm:"type:varchar(64)"`
	PromptHash     string `json:"prompt_hash" gorm:"type:varchar(64);index"`
	PromptSample   string `json:"prompt_sample" gorm:"type:varchar(255)"` // 归一化后的样本话术
	Models         string `json:"models" gorm:"type:varchar(512)"`        // 命中的模型清单（逗号分隔）
	DistinctModels int    `json:"distinct_models"`
	RequestCount   int    `json:"request_count"`
	WindowStart    int64  `json:"window_start" gorm:"bigint"`
	WindowEnd      int64  `json:"window_end" gorm:"bigint"`
	Score          int    `json:"score"`
	Status         string `json:"status" gorm:"type:varchar(16);index"` // tagged | confirmed | dismissed
	Remark         string `json:"remark" gorm:"type:varchar(255)"`
	// Kind 判定来源：prompt_scan（同一话术跨多模型）/ cadence（行为节律）。
	// 存量行由列默认值回落成 prompt_scan。
	Kind string `json:"kind" gorm:"type:varchar(16);index;default:prompt_scan"`
	// Evidence 命中证据（JSON 摘要）：节律类记连续时长/请求数/间隔中位与最长/
	// 话术数/样本/模型/非流式占比，让复核的人不必回翻对话留存与时间戳。
	Evidence  string `json:"evidence" gorm:"type:text"`
	CreatedAt int64  `json:"created_at" gorm:"bigint;index:idx_probe_flag_user_time,priority:2;index"`
}

func (ProbeFlag) TableName() string { return "probe_flags" }

// EnsureProbeFlagTable 幂等建表（迁移列表里挂一个空 Up，走这里真正建表）。
func EnsureProbeFlagTable(db *gorm.DB) error {
	return db.AutoMigrate(&ProbeFlag{})
}

// DisableUserByProbeGuard 测活命中后的停用：复用钓鱼码/蜜罐那条既有出口（status 置禁用
// + 把原因写进 remark，认证版本递增、浏览器会话撤销、用户缓存同步发布；额度与令牌不动）。
// 仅当设置里的 Action = disable 时才会走到这里 —— 默认只打标。
func DisableUserByProbeGuard(userId int, reason string) error {
	return DisableUserByTrap(userId, reason)
}

const (
	ProbeFlagStatusTagged    = "tagged"    // 已打标，待人复核
	ProbeFlagStatusConfirmed = "confirmed" // 人已确认（已处置）
	ProbeFlagStatusDismissed = "dismissed" // 人已驳回（误判，白名单）
)

// 判据来源：两条判据共用一个待处置队列，用 Kind 区分。
const (
	ProbeFlagKindPromptScan = "prompt_scan" // 同一句极短话术跨多个模型
	ProbeFlagKindCadence    = "cadence"     // 单模型/少话术 + 长时间机器节律
)

// ensureProbeFlagCadenceColumns 幂等补 probe_flags 的 kind / evidence 列。
// 存量库在"已是最新"时跳过 AutoMigrate，所以新列必须在这里显式补一次；
// 新库由 AutoMigrate 直接带上（两条路径都要能跑通）。
func ensureProbeFlagCadenceColumns(db *gorm.DB) error {
	if !db.Migrator().HasTable(&ProbeFlag{}) {
		return nil
	}
	for _, name := range []string{"kind", "evidence"} {
		if db.Migrator().HasColumn(&ProbeFlag{}, name) {
			continue
		}
		if err := db.Migrator().AddColumn(&ProbeFlag{}, name); err != nil {
			return err
		}
	}
	// 存量行补成 prompt_scan（新增列若已带 default，MySQL 会回填；这里兜一次空值）。
	return db.Model(&ProbeFlag{}).Where("kind = ? OR kind IS NULL", "").Update("kind", ProbeFlagKindPromptScan).Error
}

func InsertProbeFlag(flag *ProbeFlag) error {
	if flag == nil || flag.UserId <= 0 {
		return errors.New("invalid probe flag")
	}
	if flag.Status == "" {
		flag.Status = ProbeFlagStatusTagged
	}
	if flag.Kind == "" {
		flag.Kind = ProbeFlagKindPromptScan
	}
	if flag.CreatedAt == 0 {
		flag.CreatedAt = common.GetTimestamp()
	}
	return DB.Create(flag).Error
}

// CountRecentProbeFlags 统计某用户在某时刻之后已落表的命中数（冷却用：同一用户同一
// 话术在冷却期内不再重复落表，避免刷表）。
func CountRecentProbeFlags(userId int, promptHash string, since int64) (int64, error) {
	var n int64
	tx := DB.Model(&ProbeFlag{}).Where("user_id = ? AND created_at >= ?", userId, since)
	if promptHash != "" {
		tx = tx.Where("prompt_hash = ?", promptHash)
	}
	err := tx.Count(&n).Error
	return n, err
}

// CountRecentProbeFlagsByKind 按判据来源统计某时刻之后的命中数（节律判据的冷却用：
// 两条判据各自冷却，别互相压掉）。
func CountRecentProbeFlagsByKind(userId int, kind string, since int64) (int64, error) {
	var n int64
	err := DB.Model(&ProbeFlag{}).
		Where("user_id = ? AND kind = ? AND created_at >= ?", userId, kind, since).
		Count(&n).Error
	return n, err
}

// ListProbeFlags 分页列表（管理端）。status 为空表示不限；userId>0 只看该用户。
func ListProbeFlags(status string, userId int, startIdx int, num int) (flags []*ProbeFlag, total int64, err error) {
	if num <= 0 {
		num = common.MaxRecentItems
	}
	tx := DB.Model(&ProbeFlag{})
	if status != "" {
		tx = tx.Where("status = ?", status)
	}
	if userId > 0 {
		tx = tx.Where("user_id = ?", userId)
	}
	if err = tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err = tx.Order("id desc").Limit(num).Offset(startIdx).Find(&flags).Error
	return flags, total, err
}

func GetProbeFlag(id int64) (*ProbeFlag, error) {
	var flag ProbeFlag
	if err := DB.First(&flag, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &flag, nil
}

// UpdateProbeFlagStatus 人复核后改状态（tagged → confirmed / dismissed），顺带记一句备注。
func UpdateProbeFlagStatus(id int64, status string, remark string) error {
	if status != ProbeFlagStatusConfirmed && status != ProbeFlagStatusDismissed && status != ProbeFlagStatusTagged {
		return errors.New("invalid probe flag status")
	}
	updates := map[string]any{"status": status}
	if remark != "" {
		if len(remark) > 255 {
			remark = remark[:255]
		}
		updates["remark"] = remark
	}
	return DB.Model(&ProbeFlag{}).Where("id = ?", id).Updates(updates).Error
}

// CountProbeFlagsByStatus 概览用：各状态命中数。
func CountProbeFlagsByStatus() (map[string]int64, error) {
	type row struct {
		Status string
		N      int64
	}
	var rows []row
	if err := DB.Model(&ProbeFlag{}).Select("status, COUNT(*) as n").Group("status").Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, r := range rows {
		out[r.Status] = r.N
	}
	return out, nil
}
