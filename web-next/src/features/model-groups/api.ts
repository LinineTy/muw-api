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

export interface ModelGroupMount {
  model_name: string
  enabled: boolean
}

export async function getModelGroupModels(
  groupId: number
): Promise<ApiResult<ModelGroupMount[]>> {
  return (
    await api.get('/api/model_group/admin/group/models', {
      params: { group_id: groupId },
    })
  ).data
}

/** 单条开关：这个组还给不给用这个模型。关掉不动"服务渠道"的勾选。 */
export async function toggleModelGroupMount(
  groupId: number,
  modelName: string,
  enabled: boolean
): Promise<ApiResult<null>> {
  return (
    await api.post('/api/model_group/admin/group/model/toggle', {
      group_id: groupId,
      model_name: modelName,
      enabled,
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

/** 现有用户组清单（身份维度：真实用户在用的组 ∪ 配过倍率的组 ∪ 已有分配的组）。 */
export async function listUserGroups(): Promise<ApiResult<string[]>> {
  return (await api.get('/api/model_group/admin/user_groups')).data
}

export type RateLimit = {
  id: number
  scope: string
  channel_name?: string
  user_name?: string
  account_name?: string
  model_group_id: number
  group_name: string
  channel_id: number
  account_id: number
  model_name: string
  user_id: number
  rpm: number
  qps: number
  window_seconds: number
  window_total: number
  window_success: number
  concurrency: number
  enabled: boolean
}

export async function listRateLimits(
  scope?: string
): Promise<ApiResult<RateLimit[]>> {
  return (
    await api.get('/api/model_group/admin/rate_limits', { params: { scope } })
  ).data
}

export async function saveRateLimit(
  body: Partial<RateLimit>
): Promise<ApiResult<RateLimit>> {
  return (await api.post('/api/model_group/admin/rate_limit/save', body)).data
}

export async function deleteRateLimit(id: number): Promise<ApiResult<null>> {
  return (await api.delete(`/api/model_group/admin/rate_limit/${id}`)).data
}

/**
 * 列表接口单页上限 100（超过会被后端降级），要取全清单必须翻页。
 * 最多翻 10 页（1000 条），够覆盖渠道/账户量级。
 */
async function fetchPagedItems<T>(url: string, maxPages = 10): Promise<T[]> {
  const rows: T[] = []
  for (let page = 1; page <= maxPages; page += 1) {
    const res = await api.get(url, { params: { p: page, page_size: 100 } })
    const items = (res.data?.data?.items ?? []) as T[]
    rows.push(...items)
    const total = Number(res.data?.data?.total ?? rows.length)
    if (rows.length >= total || items.length === 0) break
  }
  return rows
}

export type AccountOption = { id: number; name: string }

/** 账户选项：供「账户」维度选账户用。列表每项是 { account, channel_count, ... }，需解包。 */
export async function listAccountOptions(): Promise<AccountOption[]> {
  const rows = await fetchPagedItems<{
    account?: { id: number; name: string }
  }>('/api/account/')
  return rows
    .map((row) => row.account)
    .filter((account): account is NonNullable<typeof account> => !!account)
    .map((account) => ({ id: account.id, name: account.name }))
}

export type ChannelOption = { id: number; name: string; models: string[] }

/** 渠道选项（供"渠道 × 模型"这条限速选渠道用）。 */
export async function listChannelOptions(
  maxPages = 10
): Promise<ChannelOption[]> {
  const rows = await fetchPagedItems<{
    id: number
    name: string
    models?: string
  }>('/api/channel/', maxPages)
  return rows.map((c) => ({
    id: c.id,
    name: c.name,
    models: (c.models ?? '')
      .split(',')
      .map((m) => m.trim())
      .filter(Boolean),
  }))
}

export type UserOption = { id: number; username: string; display_name?: string }

/** 用户选项：按关键字搜索（用户量大，不一次拉全）。 */
export async function searchUserOptions(
  keyword: string
): Promise<UserOption[]> {
  const res = await api.get('/api/user/search', {
    params: { keyword, p: 1, page_size: 20 },
  })
  const items = (res.data?.data?.items ?? []) as UserOption[]
  return items.map((u) => ({
    id: u.id,
    username: u.username,
    display_name: u.display_name,
  }))
}

export type ModelChannelOption = {
  channel_id: number
  channel_name: string
  enabled: boolean
  /** 1 启用 / 2 手动停用 / 3 自动停用 —— 停用的在界面上打标志 */
  status: number
}

export type ModelChannelsView = {
  model_name: string
  channels: ModelChannelOption[]
}

/** 模型组的"模型 × 渠道"矩阵：池是该模型的全局渠道池，enabled = 本组是否已挑中。 */
export async function listModelGroupChannels(
  modelGroupId: number
): Promise<ApiResult<ModelChannelsView[]>> {
  return (
    await api.get('/api/model_group/admin/group/channels', {
      params: { model_group_id: modelGroupId },
    })
  ).data
}

/** 保存某个模型在该组里挑中的渠道（整集合覆盖）。 */
export async function saveModelGroupModelChannels(body: {
  model_group_id: number
  model_name: string
  channel_ids: number[]
}): Promise<ApiResult<null>> {
  return (await api.post('/api/model_group/admin/assignments/save', body)).data
}
