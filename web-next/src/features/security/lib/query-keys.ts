// @muw-owned
// 访问令牌相关查询的键：安全页与 OAuth 申请页共用，避免同一接口生成两份缓存。
export const accessTokenQueryKeys = {
  list: (userId: number | undefined) =>
    ['security', 'access-tokens', 'list', userId] as const,
  catalog: (userId: number | undefined) =>
    ['security', 'access-tokens', 'catalog', userId] as const,
}
