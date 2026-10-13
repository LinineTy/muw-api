// @muw-owned
package model

import (
	"testing"
)

func TestAggregateChannelTestRecordsKeepsTopFailureReasons(t *testing.T) {
	records := []ChannelTestRecord{
		{Id: 1, ChannelId: 7, ModelName: "deepseek-v4-flash", Success: false, ErrorKind: ErrorKindUpstream, ErrorReason: "status_code=500, internal error", CreatedAt: 10},
		{Id: 2, ChannelId: 7, ModelName: "deepseek-v4-flash", Success: false, ErrorKind: ErrorKindUpstream, ErrorReason: "status_code=500, internal error", CreatedAt: 20},
		{Id: 3, ChannelId: 7, ModelName: "deepseek-v4-flash", Success: false, ErrorKind: ErrorKindUpstream, ErrorReason: "status_code=500, internal error", CreatedAt: 30},
		{Id: 4, ChannelId: 7, ModelName: "deepseek-v4-flash", Success: false, ErrorKind: ErrorKindUpstream, ErrorReason: "status_code=429, rps exhausted", CreatedAt: 40},
		{Id: 5, ChannelId: 7, ModelName: "deepseek-v4-flash", Success: false, ErrorKind: ErrorKindClient, ErrorReason: "context length exceeded", CreatedAt: 50},
		{Id: 6, ChannelId: 7, ModelName: "deepseek-v4-flash", Success: true, CreatedAt: 60},
	}

	rows := AggregateChannelTestRecords(records, 0, 60, 60)
	if len(rows) != 1 {
		t.Fatalf("期望 1 行，实际 %d", len(rows))
	}
	top := rows[0].TopErrors
	if len(top) != 3 {
		t.Fatalf("期望 3 条失败原因，实际 %d（%#v）", len(top), top)
	}
	if top[0].Reason != "status_code=500, internal error" || top[0].Count != 3 {
		t.Fatalf("次数最多的原因应排第一，实际 %#v", top[0])
	}
	if top[1].Count != 1 || top[2].Count != 1 {
		t.Fatalf("同次数按文案稳定排序，实际 %#v", top)
	}
	if rows[0].UpstreamErrorCount != 4 || rows[0].ClientErrorCount != 1 {
		t.Fatalf("分类计数被改动了: upstream=%d client=%d", rows[0].UpstreamErrorCount, rows[0].ClientErrorCount)
	}
}

func TestMaskChannelIdentityDropsTopErrors(t *testing.T) {
	rows := []ModelHealthRow{{ChannelId: 7, TopErrors: []FailureBreakdownItem{{Reason: "boom", Count: 2}}}}
	masked := MaskChannelIdentityForViewer(rows)
	if len(masked) != 1 || len(masked[0].TopErrors) != 0 {
		t.Fatalf("非管理员不该拿到失败原因明细: %#v", masked[0].TopErrors)
	}
}
