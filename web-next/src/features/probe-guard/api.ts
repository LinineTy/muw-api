// @muw-owned
import { api } from '@/lib/http-client'

import type { Paged, ProbeFlag, ProbeGuardStats } from './types'

export async function getProbeFlags(params: {
  status?: string
  user_id?: number
  page?: number
  page_size?: number
}): Promise<{ success: boolean; message?: string; data?: Paged<ProbeFlag> }> {
  const res = await api.get('/api/probe-guard/flags', { params })
  return res.data
}

export async function getProbeGuardStats(): Promise<{
  success: boolean
  message?: string
  data?: ProbeGuardStats
}> {
  const res = await api.get('/api/probe-guard/stats')
  return res.data
}

export async function updateProbeFlag(
  id: number,
  body: { status: string; action?: string; remark?: string }
): Promise<{ success: boolean; message?: string; data?: unknown }> {
  const res = await api.put(`/api/probe-guard/flags/${id}`, body)
  return res.data
}
