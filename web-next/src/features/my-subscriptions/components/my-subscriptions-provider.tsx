// @muw-owned
import {
  createContext,
  useContext,
  useState,
  useEffect,
  useCallback,
  useMemo,
  useRef,
} from 'react'

import {
  getGroupPinProducts,
  getMyGroupPin,
  getPublicPlans,
  getSelfSubscriptionFull,
  type GroupPin,
  type GroupPinProduct,
} from '@/features/subscriptions/api'
import type {
  PlanRecord,
  SelfSubscriptionData,
  SubscriptionPlan,
} from '@/features/subscriptions/types'
import { useTopupInfo } from '@/features/wallet/hooks'
import type { TopupInfo } from '@/features/wallet/types'
import { useWindowActivated } from '@/hooks/use-window-activated'
import { getSelf } from '@/lib/api'

type MySubscriptionsContextValue = {
  selfData: SelfSubscriptionData | null
  plans: PlanRecord[]
  // 合并了订阅自带套餐快照的查找表（含已禁用套餐），用户侧所有 planMap.get 统一用它。
  planMap: Map<number, SubscriptionPlan>
  // 固定分组商品（独立表）与当前用户的 active 钉；与套餐卡片同网格展示。
  pinProducts: GroupPinProduct[]
  myPin: GroupPin | null
  topupInfo: TopupInfo | null
  userQuota: number
  userGroup: string
  loading: boolean
  refreshing: boolean
  refresh: (force?: boolean) => Promise<void>
}

// 页面可见时的自动刷新间隔：订阅状态（生效/到期/暂停）会在服务端自己变化，
// 前端不主动拉就永远停在打开那一刻的快照上（用户反馈过"过了时间也没恢复"）。
const AUTO_REFRESH_MS = 60_000
// 最小刷新间隔：避免"挂载 + 聚焦 + 可见"在同一瞬间叠加成多次请求。
const MIN_REFRESH_GAP_MS = 5_000

const MySubscriptionsContext =
  createContext<MySubscriptionsContextValue | null>(null)

export function MySubscriptionsProvider({
  children,
}: {
  children: React.ReactNode
}) {
  const [selfData, setSelfData] = useState<SelfSubscriptionData | null>(null)
  const [plans, setPlans] = useState<PlanRecord[]>([])
  const [pinProducts, setPinProducts] = useState<GroupPinProduct[]>([])
  const [myPin, setMyPin] = useState<GroupPin | null>(null)
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)
  const [userQuota, setUserQuota] = useState(0)
  const [userGroup, setUserGroup] = useState('')
  const lastLoadedAtRef = useRef(0)
  const refreshingRef = useRef(false)

  const { topupInfo } = useTopupInfo()

  const fetchSelfSubscription = useCallback(async () => {
    try {
      const res = await getSelfSubscriptionFull()
      if (res.success && res.data) {
        setSelfData(res.data)
      }
    } catch {
      // ignore
    }
  }, [])

  const fetchPlans = useCallback(async () => {
    try {
      const res = await getPublicPlans()
      if (res.success) {
        setPlans(res.data || [])
      }
    } catch {
      setPlans([])
    }
  }, [])

  const fetchGroupPins = useCallback(async () => {
    try {
      const [productsRes, pinRes] = await Promise.all([
        getGroupPinProducts(),
        getMyGroupPin(),
      ])
      if (productsRes.success) setPinProducts(productsRes.data || [])
      setMyPin(pinRes.data?.status === 'active' ? pinRes.data : null)
    } catch {
      setPinProducts([])
    }
  }, [])

  const fetchSelf = useCallback(async () => {
    try {
      const self = await getSelf()
      if (self.success) {
        setUserQuota(self.data?.quota ?? 0)
        setUserGroup(self.data?.group || '')
      }
    } catch {
      // ignore
    }
  }, [])

  useEffect(() => {
    let cancelled = false
    const init = async () => {
      setLoading(true)
      await Promise.all([
        fetchPlans(),
        fetchSelfSubscription(),
        fetchGroupPins(),
      ])
      try {
        const self = await getSelf()
        if (!cancelled && self.success) {
          setUserQuota(self.data?.quota ?? 0)
          setUserGroup(self.data?.group || '')
        }
      } catch {
        // ignore
      }
      if (!cancelled) {
        lastLoadedAtRef.current = Date.now()
        setLoading(false)
      }
    }
    init()
    return () => {
      cancelled = true
    }
  }, [fetchPlans, fetchSelfSubscription, fetchGroupPins])

  const refresh = useCallback(
    async (force = false) => {
      // 同一瞬间的多次触发（挂载 + 聚焦 + 可见）只算一次；force 留给用户点刷新。
      if (!force && Date.now() - lastLoadedAtRef.current < MIN_REFRESH_GAP_MS) {
        return
      }
      if (refreshingRef.current) return
      refreshingRef.current = true
      setRefreshing(true)
      try {
        await fetchSelfSubscription()
        await fetchSelf()
        // 购买固定分组会切用户组并新建钉，商品/钉状态要一起刷新。
        await fetchGroupPins()
        lastLoadedAtRef.current = Date.now()
      } finally {
        refreshingRef.current = false
        setRefreshing(false)
      }
    },
    [fetchSelfSubscription, fetchSelf, fetchGroupPins]
  )

  // 窗口被切到前台（保活 iframe 不会重挂载）时强制刷一次：用户从别的窗口买完
  // 订阅切回来，看到的必须是新状态，而不是打开那一刻的快照。
  useWindowActivated(() => {
    void refresh(true)
  })

  // 窗口重新聚焦 / 标签页重新可见 / 页面停留时定时刷 —— 订阅状态是服务端随时间变的，
  // 只靠"打开那一刻拉一次"会让用户看到过期状态（到期/恢复都不动）。
  useEffect(() => {
    const onVisible = () => {
      if (document.visibilityState === 'visible') {
        void refresh()
      }
    }
    window.addEventListener('focus', onVisible)
    document.addEventListener('visibilitychange', onVisible)
    const timer = window.setInterval(() => {
      if (document.visibilityState === 'visible') {
        void refresh()
      }
    }, AUTO_REFRESH_MS)
    return () => {
      window.removeEventListener('focus', onVisible)
      document.removeEventListener('visibilitychange', onVisible)
      window.clearInterval(timer)
    }
  }, [refresh])

  // 公开套餐（enabled-only）为主，订阅记录自带的套餐快照覆盖合并——停售/禁用的
  // 套餐仍能查到套餐名/周期/限额，避免已订阅卡片退化成 #id、升降配拿不到 oldPlan。
  const planMap = useMemo(() => {
    const map = new Map<number, SubscriptionPlan>()
    for (const p of plans) {
      if (p?.plan?.id) map.set(p.plan.id, p.plan)
    }
    for (const s of selfData?.all_subscriptions ?? []) {
      if (s?.plan?.id) map.set(s.plan.id, s.plan)
    }
    return map
  }, [plans, selfData])

  return (
    <MySubscriptionsContext.Provider
      value={{
        selfData,
        plans,
        planMap,
        pinProducts,
        myPin,
        topupInfo,
        userQuota,
        userGroup,
        loading,
        refreshing,
        refresh,
      }}
    >
      {children}
    </MySubscriptionsContext.Provider>
  )
}

// eslint-disable-next-line react-refresh/only-export-components
export function useMySubscriptions() {
  const ctx = useContext(MySubscriptionsContext)
  if (!ctx) {
    throw new Error(
      'useMySubscriptions has to be used within <MySubscriptionsProvider>'
    )
  }
  return ctx
}
