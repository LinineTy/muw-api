// @muw-owned

/** 代理实体：一条出口一行，账户通过 setting.proxy_id 引用。 */
export type ProxyRecord = {
  id: number;
  name: string;
  type: string;
  host: string;
  port: number;
  username: string;
  password?: string;
  enabled: boolean;
  remark: string;
  last_probe_at: number;
  last_probe_ok: boolean;
  last_error: string;
  fail_streak: number;
  created_at: number;
  updated_at: number;
};

/** 列表项：后端额外带上掩码地址与被引用账户数。 */
export type ProxyListItem = ProxyRecord & {
  url: string;
  host_port: string;
  has_auth: boolean;
  referenced_count: number;
};

export type ProxyPayload = {
  url?: string;
  name?: string;
  type?: string;
  host?: string;
  port?: number;
  username?: string;
  password?: string;
  remark?: string;
  enabled?: boolean;
};
