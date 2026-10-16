// @muw-owned
package controller

import (
	"context"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/bytedance/gopkg/util/gopool"
)

// 手动规则停用的账户：定期探测，通了就恢复。
//
// 为什么需要主动探测：规则命中停的是【账户】（额度/凭证是账户属性），而账户一旦
// 不可用就不会再被选路选中 —— 不会再有请求去打它，"等下一次请求自然恢复"这条路
// 是不通的。所以只能反过来探：借它的一条绑定渠道发一次最小请求，通了就放回去。
//
// 探测本身复用渠道测活的那套（testChannel），不另造轮子。
const (
	accountRuleRecoverInterval = 5 * time.Minute
	accountRuleRecoverBatch    = 20
)

// StartAccountRuleRecoverTask 启动探测恢复任务（进程内单实例，与其它系统任务一致）。
func StartAccountRuleRecoverTask() {
	gopool.Go(func() {
		time.Sleep(accountRuleRecoverInterval)
		for {
			runAccountRuleRecoverOnce(context.Background())
			time.Sleep(accountRuleRecoverInterval)
		}
	})
}

func runAccountRuleRecoverOnce(ctx context.Context) {
	accounts, err := model.GetAccountsDisabledByManualRule(accountRuleRecoverBatch)
	if err != nil {
		logger.LogWarn(ctx, "account rule recover: list disabled accounts failed: "+err.Error())
		return
	}
	if len(accounts) == 0 {
		return
	}
	// 探测需要一个真实用户身份：testChannel 靠它装载用户缓存与计费上下文。
	// 之前传 0，GetUserCache 直接回 "ID is empty!"，探测在第一步就失败 —— 被停的
	// 账户因此永远回不来（这层坑与流式无关，比下面那条更外层）。
	probeUserID, userErr := resolveChannelTestUserID(nil)
	if userErr != nil {
		logger.LogWarn(ctx, "account rule recover: resolve probe user failed: "+userErr.Error())
		return
	}
	changed := false
	for _, account := range accounts {
		members, merr := model.GetChannelsBoundToAccount(account.Id)
		if merr != nil || len(members) == 0 {
			continue
		}
		// 探测要用账户自己的凭证：先把账户挂到渠道上（与请求路径同一套装载）。
		if err := model.LoadChannelsAccounts(members); err != nil {
			logger.LogWarn(ctx, "account rule recover: load bound accounts failed: "+err.Error())
			continue
		}
		// 探测必须打在被停的那个账户自己身上：账户一停，选路就会跳过它
		//（getNextKeyAcrossAccounts 只认启用账户），拿渠道原样探只会拿到「没有可用账户」。
		// 这里给账户/渠道做一份内存副本（不落库）：副本置为可用、且只挂它这一条，
		// 探测用的便是它自己的凭证与出口。
		probeAccount := *account
		probeAccount.Status = common.ChannelStatusEnabled
		probeChannel := *members[0]
		probeChannel.Account = &probeAccount
		probeChannel.BoundAccounts = []*model.Account{&probeAccount}
		res := testChannel(ctx, &probeChannel, probeUserID, resolveChannelTestModel(&probeChannel, ""), "",
			shouldUseStreamForAutomaticChannelTest(&probeChannel))
		if res.newAPIError != nil || res.localErr != nil {
			continue
		}
		if service.EnableAccountWithChannels(ctx, account, members,
			model.ChannelStatusReasonManualRuleMatched, model.ChannelStatusReasonManualRuleRecovered) {
			changed = true
			logger.LogInfo(ctx, "account rule recover: account re-enabled: account_id="+
				common.Interface2String(account.Id))
		}
	}
	if changed {
		model.InitChannelCache()
	}
}
