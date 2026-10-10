// @muw-owned
import { api } from '@/lib/http-client'

import type { ApiResult, Assignment, ModelGroup } from './types'

export async function listModelGroups(): Promise<ApiResult<ModelGroup[]>> {
  return (await api.get('/api/model_group/admin/groups')).data
}

export async function saveModelGroup(body: {
  id?: number
  name: string
  display_name: string
  remark: string
  enabled: boolean
}): Promise<ApiResult<ModelGroup>> {
  return (await api.post('/api/model_group/admin/group/save', body)).data
}

export async function deleteModelGroup(id: number): Promise<ApiResult<null>> {
  return (await api.delete(`/api/model_group/admin/group/${id}`)).data
}

export async function getModelGroupModels(
  groupId: number
): Promise<ApiResult<string[]>> {
  return (
    await api.get('/api/model_group/admin/group/models', {
      params: { group_id: groupId },
    })
  ).data
}

export async function saveModelGroupModels(
  groupId: number,
  models: string[]
): Promise<ApiResult<null>> {
  return (
    await api.post('/api/model_group/admin/group/models/save', {
      group_id: groupId,
      models,
    })
  ).data
}

export async function listAssignments(params: {
  channel_id?: number
  model_group_id?: number
}): Promise<ApiResult<Assignment[]>> {
  return (await api.get('/api/model_group/admin/assignments', { params })).data
}

export async function toggleAssignment(body: {
  channel_id: number
  group: string
  model: string
  enabled: boolean
}): Promise<ApiResult<null>> {
  return (await api.post('/api/model_group/admin/assignment/toggle', body)).data
}

export async function getUserGroupModelGroups(
  userGroup: string
): Promise<ApiResult<number[]>> {
  return (
    await api.get('/api/model_group/admin/user_group/groups', {
      params: { user_group: userGroup },
    })
  ).data
}

export async function saveUserGroupModelGroups(
  userGroup: string,
  modelGroupIds: number[]
): Promise<ApiResult<null>> {
  return (
    await api.post('/api/model_group/admin/user_group/groups/save', {
      user_group: userGroup,
      model_group_ids: modelGroupIds,
    })
  ).data
}

/** 现有用户组（组名 → 倍率等），只用来给"用户组 → 可用模型组"那张表选一个组。 */
export async function listUserGroups(): Promise<ApiResult<Record<string, unknown>>> {
  return (await api.get('/api/group/')).data
}
