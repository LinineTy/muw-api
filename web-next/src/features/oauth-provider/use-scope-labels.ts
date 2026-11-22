// @muw-owned
// scope 文案来自作用域词表（不按角色裁剪）：授权详情里可能躺着当前账号已无权授予的
// scope，它们同样需要文案。这里统一取一次并缓存。
import { useQuery } from '@tanstack/react-query'
import { useMemo } from 'react'

import { getAccessTokenScopes } from '@/features/security/api'

import { scopeCatalogLabels, type ScopeCatalogLabels } from './scopes'

export function useScopeCatalogLabels(): ScopeCatalogLabels {
  const { data } = useQuery({
    queryKey: ['access-token-scopes'],
    queryFn: getAccessTokenScopes,
    staleTime: 5 * 60 * 1000,
  })
  return useMemo(() => scopeCatalogLabels(data?.resources), [data])
}
