// @muw-owned
// scope 文案的唯一来源是访问令牌目录（与权限表同源），这里统一取一次并缓存。
import { useQuery } from '@tanstack/react-query'
import { useMemo } from 'react'

import { getAccessTokenCatalog } from '@/features/security/api'

import { scopeCatalogLabels, type ScopeCatalogLabels } from './scopes'

export function useScopeCatalogLabels(): ScopeCatalogLabels {
  const { data } = useQuery({
    queryKey: ['access-token-catalog'],
    queryFn: getAccessTokenCatalog,
    staleTime: 5 * 60 * 1000,
  })
  return useMemo(() => scopeCatalogLabels(data), [data])
}
