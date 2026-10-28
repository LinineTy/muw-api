// @muw-owned

package model

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"gorm.io/gorm"
)

// 固定分组（Group Pin）：独立于订阅体系的"永不消失的组锚点"。
// 唯一作用 = 把用户钉在一个分组：管理员改组即建钉（介入即固定），用户也可通过
// group_pin_products 商品购买。锚点态（已配置组优先级）下参与 settle 收敛：
// 用户组 = max(active 订阅锚点, active 固定分组钉)。钉不占订阅"同时持有"名额、
// 不出现在用户订阅列表（独立表），无时长无额度——除分组外没有任何订阅语义。
//
// 单钉模型：一个用户最多一条 active 钉；再次发钉会 release 旧钉（reason=replaced），
// 保证"当前固定分组"语义唯一。

const (
	GroupPinStatusActive   = "active"
	GroupPinStatusReleased = "released"

	GroupPinSourceAdmin    = "admin"
	GroupPinSourcePurchase = "purchase"

	GroupPinReleaseReasonReplaced = "replaced"
)

// GroupPinProduct 固定分组的商品定义：哪些组可钉、价格多少。字段面与订阅套餐的
// "商品面"对齐（标题/副标题/价格/推荐/余额兑换/允许的用户组），只是没有时长、
// 额度、互斥组——钉子不是订阅，不参与订阅互斥替换。
type GroupPinProduct struct {
	Id          int     `json:"id"`
	Title       string  `json:"title" gorm:"type:varchar(128)"`
	Subtitle    string  `json:"subtitle" gorm:"type:varchar(255)"`
	Group       string  `json:"group" gorm:"column:group;type:varchar(64)"`
	PriceAmount float64 `json:"price_amount"`
	Enabled     bool    `json:"enabled" gorm:"default:true"`
	// 与订阅套餐 is_recommended 同义：购买页推荐标。
	IsRecommended bool `json:"is_recommended" gorm:"default:false"`
	// 指针 bool 与订阅套餐 allow_balance_pay 同构：nil/缺失 = 允许（策略性开关）。
	AllowBalancePay *bool `json:"allow_balance_pay"`
	SortOrder       int   `json:"sort_order" gorm:"default:0"`
	// 允许购买的用户组白名单（JSON 数组文本，如 ["tier0","default"]）。空 = 不限。
	AllowedGroups string `json:"allowed_groups" gorm:"type:text"`
	CreatedAt     int64  `json:"created_at" gorm:"bigint"`
	UpdatedAt     int64  `json:"updated_at" gorm:"bigint"`
}

func (GroupPinProduct) TableName() string { return "group_pin_products" }

// AllowedTo reports whether a user group may purchase this product. 语义与订阅
// 套餐 userGroupAllowed 一致：空串/格式错/空数组 = 不限。
func (p *GroupPinProduct) AllowedTo(group string) bool {
	if p == nil || strings.TrimSpace(p.AllowedGroups) == "" || strings.TrimSpace(group) == "" {
		return true
	}
	var groups []string
	if err := common.UnmarshalJsonStr(p.AllowedGroups, &groups); err != nil {
		return true
	}
	return len(groups) == 0 || slices.Contains(groups, group)
}

// BalancePayAllowed 返回是否允许余额兑换（指针缺省 = 允许）。
func (p *GroupPinProduct) BalancePayAllowed() bool {
	return p == nil || p.AllowBalancePay == nil || *p.AllowBalancePay
}

// GroupPin 用户的固定分组记录。active 钉作为永不消失的锚参与组收敛；
// released 钉仅留痕（何时/谁/为何解除）。
type GroupPin struct {
	Id            int    `json:"id"`
	UserId        int    `json:"user_id" gorm:"index"`
	Group         string `json:"group" gorm:"column:group;type:varchar(64)"`
	Status        string `json:"status" gorm:"type:varchar(16);default:'active';index"`
	Source        string `json:"source" gorm:"type:varchar(16);default:'admin'"`
	Note          string `json:"note" gorm:"type:varchar(255)"`
	CreatedAt     int64  `json:"created_at" gorm:"bigint"`
	CreatedBy     int    `json:"created_by"`
	ReleasedAt    int64  `json:"released_at"`
	ReleasedBy    int    `json:"released_by"`
	ReleaseReason string `json:"release_reason" gorm:"type:varchar(255)"`
}

func (GroupPin) TableName() string { return "group_pins" }

func (p *GroupPinProduct) BeforeCreate(tx *gorm.DB) error {
	now := common.GetTimestamp()
	p.CreatedAt = now
	p.UpdatedAt = now
	return nil
}

func (p *GroupPinProduct) BeforeUpdate(tx *gorm.DB) error {
	p.UpdatedAt = common.GetTimestamp()
	return nil
}

// activeGroupPinGroupTx 返回用户当前 active 固定分组的组名（无钉返回空串）。
// settle 收敛把它当作永不消失的锚点候选。
func activeGroupPinGroupTx(tx *gorm.DB, userId int) (string, error) {
	if tx == nil || userId <= 0 {
		return "", errors.New("invalid pin query args")
	}
	var pin GroupPin
	err := tx.Where("status = ? AND user_id = ?", GroupPinStatusActive, userId).
		Order("id desc").First(&pin).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(pin.Group), nil
}

// PinUserGroupTx 给用户建固定分组钉（管理员改组 / 用户购买共用）。事务内：
//  1. release 该用户现有 active 钉（reason=replaced，单钉模型保证"当前固定分组"唯一）；
//  2. 建新 active 钉；
//  3. 钉组优先级 ≥ 当前组才切组（同购买 R1 ≥ 语义）——给更高组的用户发低组钉只记钉
//     不动组，其更高订阅到期后 settle 自然回落到钉组。
//
// 返回是否切了组；调用方在切组后负责刷用户组缓存。组存在性由调用方校验
// （controller 层对照 group ratio 配置），此处只拦空值。
func PinUserGroupTx(tx *gorm.DB, userId int, group, source, note string, operatorId int) (bool, error) {
	if tx == nil || userId <= 0 {
		return false, errors.New("invalid pin args")
	}
	group = strings.TrimSpace(group)
	if group == "" {
		return false, errors.New("固定分组目标不能为空")
	}
	if source != GroupPinSourceAdmin && source != GroupPinSourcePurchase {
		return false, errors.New("invalid pin source")
	}
	if !common.SubscriptionGroupUpgradeEnabled {
		return false, errors.New("订阅分组功能未启用")
	}
	now := common.GetTimestamp()
	if err := tx.Model(&GroupPin{}).
		Where("status = ? AND user_id = ?", GroupPinStatusActive, userId).
		Updates(map[string]interface{}{
			"status":         GroupPinStatusReleased,
			"released_at":    now,
			"released_by":    operatorId,
			"release_reason": GroupPinReleaseReasonReplaced,
		}).Error; err != nil {
		return false, err
	}
	pin := &GroupPin{
		UserId:    userId,
		Group:     group,
		Status:    GroupPinStatusActive,
		Source:    source,
		Note:      strings.TrimSpace(note),
		CreatedAt: now,
		CreatedBy: operatorId,
	}
	if err := tx.Create(pin).Error; err != nil {
		return false, err
	}
	currentGroup, err := getUserGroupByIdTx(tx, userId)
	if err != nil {
		return false, err
	}
	if group == currentGroup || GroupPriority(group) < GroupPriority(currentGroup) {
		return false, nil
	}
	if err := tx.Model(&User{}).Where("id = ?", userId).Update("group", group).Error; err != nil {
		return false, err
	}
	return true, nil
}

// ReleaseGroupPinTx 解除固定分组钉并收敛用户组（锚点态）。事务内：
//  1. 锁行校验 active 钉存在，置 released；
//  2. settle 重算：剩余锚点（active 订阅 upgrade_group，钉已释放不再贡献）取最高；
//  3. 彻底断档时兜底 = 最近一条带组信息的 ended 订阅的降级目标（与其到期走同一
//     drain 语义），没有 ended 订阅则回落运营配置的默认用户分组；且只允许真降（同级也拦）。
//
// 返回收敛后的组与是否变更；调用方在变更后负责刷用户组缓存。
func ReleaseGroupPinTx(tx *gorm.DB, pinId, operatorId int, reason string) (string, bool, error) {
	if tx == nil || pinId <= 0 {
		return "", false, errors.New("invalid release args")
	}
	var pin GroupPin
	if err := lockForUpdate(tx).Where("id = ?", pinId).First(&pin).Error; err != nil {
		return "", false, err
	}
	if pin.Status != GroupPinStatusActive {
		return "", false, nil
	}
	if err := tx.Model(&pin).Updates(map[string]interface{}{
		"status":         GroupPinStatusReleased,
		"released_at":    common.GetTimestamp(),
		"released_by":    operatorId,
		"release_reason": strings.TrimSpace(reason),
	}).Error; err != nil {
		return "", false, err
	}
	// 已知取舍(legacy 态,未配置 SubscriptionGroupPriorities):钉释放只落库、
	// 不收敛用户组——锚点重算(settleUserSubscriptionGroupTx)在未配置优先级时整体
	// 关闭,避免"全 0 优先级"把同级比较误伤成永不回退。此时用户会留在钉住的分组,
	// 直到下一次订阅生命周期事件(到期/取消)按 legacy 语义回退。
	// 想要"释放即回退",运营侧配好组优先级即可进入锚点态。
	if !common.SubscriptionGroupUpgradeEnabled || !SubscriptionGroupPrioritiesEnabled() {
		return "", false, nil
	}
	drain := defaultGroupFallbackTx(tx, pin.UserId)
	return settleUserSubscriptionGroupTx(tx, pin.UserId, drain)
}

// defaultGroupFallbackTx 断档兜底目标：最近一条带组信息的 ended 订阅按其降级目标
// 兜底（与到期 drain 同语义）；没有 ended 订阅则回落运营配置的默认用户分组，防幽灵高档。
func defaultGroupFallbackTx(tx *gorm.DB, userId int) string {
	var lastExpired UserSubscription
	err := tx.Where("user_id = ? AND status = ? AND (downgrade_group <> '' OR upgrade_group <> '')",
		userId, "expired").
		Order("end_time desc, id desc").First(&lastExpired).Error
	if err != nil {
		return defaultUserGroupFallback()
	}
	if target := subscriptionDrainGroup(&lastExpired); target != "" {
		return target
	}
	return defaultUserGroupFallback()
}

// GetGroupPinProductById 按主键读固定分组商品。
func GetGroupPinProductById(id int) (*GroupPinProduct, error) {
	if id <= 0 {
		return nil, errors.New("invalid pin product id")
	}
	var p GroupPinProduct
	if err := DB.First(&p, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

// GetEnabledGroupPinProducts 返回上架的固定分组商品（用户购买页，按 sort_order 升序）。
func GetEnabledGroupPinProducts() ([]GroupPinProduct, error) {
	var products []GroupPinProduct
	err := DB.Where("enabled = ?", true).Order("sort_order asc, id asc").Find(&products).Error
	return products, err
}

// GroupPinTierVerdict 是「这个用户买这枚钉会不会改变档位」的判定结果。
//
// Blocked：硬拦（低于基准档，或干脆就是当前那枚钉）。
// SameTierSwitch：与现钉**同档但不是同一个组** —— 例如两个 priority 相同的用户组。换过去
// 确实有意义（换的是用户组，用户组各自挂着不同的模型池与限制），所以放行；但用户以为自己在
// "升级"时最容易吃亏，前端必须弹二次确认，把"档位不变、换的是用户组"讲明白。
type GroupPinTierVerdict struct {
	Blocked bool
	Reason  string
	// Code 是给前端做多语言映射用的机器码（Reason 是中文兜底）：
	// pin_already_held = 重复买手上那枚；pin_tier_lower = 低于现钉档位。
	Code           string
	SameTierSwitch bool
}

// EvaluateGroupPinTier 判定购买该固定分组商品的档位效果。
//
// **判据只看钉子层**：已有 active 钉就与现钉比，没有钉则不判。当前组可能是订阅临时撑起来
// 的，拿它当基准会把「手上 1 钉、订阅在 3、想换成 2 钉」这种正常操作也拦掉（换完钉组仍是 3，
// 订阅到期才落到 2，正是钉子的用法）；而无钉时买任何一档**都不会降级** —— PinUserGroupTx
// 只在钉组优先级 ≥ 当前组时才改组，所以无需替他判断这钱花得值不值。
//
// 同档同组 = 重复买同一枚钉，无任何变化，拦；同档不同组 = 换用户组（组下挂着不同的模型池
// 与限制），放行但要求前端二次确认。组优先级未配置（两组都是 0）时不判，保持 legacy 行为。
func EvaluateGroupPinTier(userId int, product *GroupPinProduct) (*GroupPinTierVerdict, error) {
	verdict := &GroupPinTierVerdict{}
	if product == nil || userId <= 0 || !SubscriptionGroupPrioritiesEnabled() {
		return verdict, nil
	}
	pinGroup, err := activeGroupPinGroupTx(DB, userId)
	if err != nil {
		return nil, err
	}
	if pinGroup == "" {
		// 钉子层没有基准就不判：买什么都不会降低当前分组。
		return verdict, nil
	}
	base := strings.TrimSpace(pinGroup)
	target := strings.TrimSpace(product.Group)
	newPriority := GroupPriority(target)
	basePriority := GroupPriority(base)
	if newPriority == 0 && basePriority == 0 {
		return verdict, nil
	}
	switch {
	case newPriority > basePriority:
		// 升档：正常购买。
	case newPriority == basePriority && target == base:
		verdict.Blocked = true
		verdict.Reason = "已持有该固定分组，无需重复购买"
		verdict.Code = "pin_already_held"
	case newPriority == basePriority:
		verdict.SameTierSwitch = true
	default:
		verdict.Blocked = true
		verdict.Reason = "已持有高于该档位的固定分组"
		verdict.Code = "pin_tier_lower"
	}
	return verdict, nil
}

// ValidateGroupPinProductForUser 校验固定分组商品当前对某用户可购买：上架、订阅分组
// 功能开启、目标组存在于分组倍率配置、用户组在白名单内。余额与 epay 两条通道共用，
// 防止其中一条漏掉门禁（epay 直连曾绕过白名单）。
func ValidateGroupPinProductForUser(userId int, product *GroupPinProduct) error {
	if product == nil {
		return errors.New("固定分组商品不存在")
	}
	if !product.Enabled {
		return errors.New("该固定分组商品未上架")
	}
	if !common.SubscriptionGroupUpgradeEnabled {
		return errors.New("订阅分组功能未启用")
	}
	// 组存在性校验（与套餐 upgrade_group 同口径）。
	if _, ok := ratio_setting.GetGroupRatioCopy()[product.Group]; !ok {
		return errors.New("固定分组目标不存在")
	}
	// 允许的用户组白名单（与订阅套餐 allowed_groups 同口径）。
	userGroup, err := getUserGroupByIdTx(nil, userId)
	if err != nil {
		return err
	}
	if !product.AllowedTo(userGroup) {
		return errors.New("当前分组不允许购买该固定分组")
	}
	// 档位判定（钉子层与订阅锚分开）：低于或等于基准档一律拒绝；同档不同组放行，
	// 由前端二次确认（换的是可用模型面，不是档位）。
	verdict, err := EvaluateGroupPinTier(userId, product)
	if err != nil {
		return err
	}
	if verdict.Blocked {
		return errors.New(verdict.Reason)
	}
	return nil
}

// createGroupPinOrderTx records a successful wallet-based group-pin order
// （余额购钉的订单流水，kind=group_pin；订阅订单走 createBalanceOrderTx）。
func createGroupPinOrderTx(tx *gorm.DB, userId, pinProductId int, money float64, now int64) error {
	order := &SubscriptionOrder{
		UserId:          userId,
		Kind:            OrderKindGroupPin,
		PinProductId:    pinProductId,
		Money:           money,
		TradeNo:         NewSubscriptionTradeNo("PINGRP", userId),
		PaymentMethod:   PaymentMethodBalance,
		PaymentProvider: PaymentProviderBalance,
		Status:          common.TopUpStatusSuccess,
		CreateTime:      now,
		CompleteTime:    now,
	}
	return tx.Create(order).Error
}

// PurchaseGroupPin 用户余额购买固定分组。事务内：锁用户行 → 余额校验扣减 →
// PinUserGroupTx（source=purchase，切组同 ≥ 语义）→ 订单流水。返回结果消息。
func PurchaseGroupPin(userId, pinProductId int) (string, error) {
	if userId <= 0 || pinProductId <= 0 {
		return "", errors.New("invalid purchase pin args")
	}
	product, err := GetGroupPinProductById(pinProductId)
	if err != nil {
		return "", errors.New("固定分组商品不存在")
	}
	if err := ValidateGroupPinProductForUser(userId, product); err != nil {
		return "", err
	}
	// 余额兑换开关（与订阅套餐 allow_balance_pay 同口径）。
	if !product.BalancePayAllowed() {
		return "", errors.New("该固定分组不允许使用余额兑换")
	}
	requiredQuota, err := calcSubscriptionBalanceQuota(product.PriceAmount)
	if err != nil {
		return "", err
	}
	now := GetDBTimestamp()
	pinChanged := false
	err = DB.Transaction(func(tx *gorm.DB) error {
		var userRow User
		if err := lockForUpdate(tx).Where("id = ?", userId).First(&userRow).Error; err != nil {
			return err
		}
		if requiredQuota > 0 && userRow.Quota < requiredQuota {
			return errors.New("余额不足")
		}
		if requiredQuota > 0 {
			if err := tx.Model(&User{}).Where("id = ?", userId).
				Update("quota", gorm.Expr("quota - ?", requiredQuota)).Error; err != nil {
				return err
			}
		}
		changed, err := PinUserGroupTx(tx, userId, product.Group, GroupPinSourcePurchase, product.Title, userId)
		if err != nil {
			return err
		}
		pinChanged = changed
		return createGroupPinOrderTx(tx, userId, product.Id, product.PriceAmount, now)
	})
	if err != nil {
		return "", err
	}
	if pinChanged {
		refreshSubscriptionUserGroupCache(userId, "group pin purchase")
	}
	if requiredQuota > 0 {
		// 与订阅余额购买同口径：DB 已扣，缓存必须同步，否则用户端余额停在旧值。
		if err := cacheDecrUserQuota(userId, int64(requiredQuota)); err != nil {
			common.SysLog("failed to decrease user quota cache after group pin purchase: " + err.Error())
		}
	}
	// 与订阅余额购买一致地落一条 type=1 购买日志：此前余额购钉只在订单中心留单，
	// 计费/账单记录里没有任何痕迹（在线支付通道经 CompleteSubscriptionOrder 有日志）。
	RecordTopupLogWithPayment(userId,
		fmt.Sprintf("固定分组购买成功，商品: %s，金额: %.2f，扣除额度: %d", product.Title, product.PriceAmount, requiredQuota),
		PaymentMethodBalance)
	return fmt.Sprintf("固定分组已生效: %s", product.Group), nil
}
