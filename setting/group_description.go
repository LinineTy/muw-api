package setting

import (
	"encoding/json"
	"maps"
	"sync"

	"github.com/QuantumNous/new-api/common"
)

// groupDescriptions 是管理端给分组写的描述（组名 → 文本），与「用户可选」解耦：
// 任意分组都能写描述，勾不勾「用户可选」都不影响。面向用户的展示（创建 API 密钥时的
// 分组说明）优先取本表，取不到再回退 userUsableGroups 里那份历史描述。
var groupDescriptions = map[string]string{}
var groupDescriptionsMutex sync.RWMutex

func GetGroupDescriptionsCopy() map[string]string {
	groupDescriptionsMutex.RLock()
	defer groupDescriptionsMutex.RUnlock()

	out := make(map[string]string, len(groupDescriptions))
	maps.Copy(out, groupDescriptions)
	return out
}

// GetGroupDescription 返回分组描述；本表没有（或为空）时回退「用户可选」表里的历史
// 描述，再没有就返回分组名本身（与 GetUsableGroupDescription 同口径）。
func GetGroupDescription(groupName string) string {
	groupDescriptionsMutex.RLock()
	desc, ok := groupDescriptions[groupName]
	groupDescriptionsMutex.RUnlock()
	if ok && desc != "" {
		return desc
	}
	return GetUsableGroupDescription(groupName)
}

func GroupDescriptions2JSONString() string {
	groupDescriptionsMutex.RLock()
	defer groupDescriptionsMutex.RUnlock()

	jsonBytes, err := json.Marshal(groupDescriptions)
	if err != nil {
		common.SysLog(common.LogText("error marshalling group descriptions: %s", err.Error()))
	}
	return string(jsonBytes)
}

func UpdateGroupDescriptionsByJSONString(jsonStr string) error {
	groupDescriptionsMutex.Lock()
	defer groupDescriptionsMutex.Unlock()

	groupDescriptions = make(map[string]string)
	return json.Unmarshal([]byte(jsonStr), &groupDescriptions)
}
