// @muw-owned
import { api } from "@/lib/api";

import type { ProxyListItem, ProxyPayload, ProxyRecord } from "./types";

export async function listProxies(): Promise<ProxyListItem[]> {
  const res = await api.get("/api/proxy/");
  return res.data?.data ?? [];
}

export async function getProxy(id: number): Promise<ProxyRecord> {
  const res = await api.get(`/api/proxy/${id}`);
  return res.data?.data;
}

export async function createProxy(
  payload: ProxyPayload,
): Promise<{ id: number; existed: boolean }> {
  const res = await api.post("/api/proxy/", payload);
  return res.data?.data;
}

export async function updateProxy(
  id: number,
  payload: ProxyPayload,
): Promise<void> {
  await api.put(`/api/proxy/${id}`, payload);
}

export async function deleteProxy(id: number): Promise<void> {
  await api.delete(`/api/proxy/${id}`);
}

export async function testProxy(
  id: number,
): Promise<{ ok: boolean; detail: string; target: string }> {
  const res = await api.post(`/api/proxy/${id}/test`);
  return res.data?.data;
}

export async function backfillProxies(
  dryRun: boolean,
): Promise<{ task_id?: string } | undefined> {
  const res = await api.post("/api/proxy/backfill", { dry_run: dryRun });
  return res.data?.data;
}
