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
		ch := members[0]
		res := testChannel(ctx, ch, 0, resolveChannelTestModel(ch, ""), "", false)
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
