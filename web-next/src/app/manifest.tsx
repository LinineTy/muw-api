// @muw-owned
/* eslint-disable react-refresh/only-export-components -- 清单与它的组件注册表同文件是这里的设计 */

import {
  AppWindow,
  BarChart3,
  Box,
  Boxes,
  ClipboardList,
  CreditCard,
  FileImage,
  FileText,
  FlaskConical,
  ImageUp,
  Info,
  Key,
  KeyRound,
  LayoutDashboard,
  ListTodo,
  Megaphone,
  PlugZap,
  Radar,
  Radio,
  Receipt,
  ServerCog,
  Settings,
  ShieldAlert,
  ShieldCheck,
  Ticket,
  User,
  Users,
  Wallet,
  Zap,
} from 'lucide-react'
import { lazy, type ComponentType } from 'react'

import { ROLE } from '@/lib/roles'

import type { AppEntry, AppViewProps } from './types'

/**
 * 把现有页面组件接进统一的 `AppViewProps` 接口。
 *
 * 组件化迁移期间页面组件仍是无参（或自带可选 props）的形态，这一层让清单先
 * 立起来：页面自带 props 走它们的默认值。迁移到位的组件直接接收 `AppViewProps`，
 * 删掉对应适配即可。
 */
function appPage(
  loader: () => Promise<
    | { default: ComponentType<Record<string, never>> }
    | { default: ComponentType<never> }
  >
) {
  return lazy(async () => {
    const mod = (await loader()) as {
      default: ComponentType<Record<string, never>>
    }
    const Page = mod.default
    return { default: (_props: AppViewProps) => <Page /> }
  })
}

const Chat = appPage(() =>
  import('@/features/playground').then((m) => ({ default: m.Playground }))
)
const ApiKeys = appPage(() =>
  import('@/features/keys').then((m) => ({ default: m.ApiKeys }))
)
const UsageLogs = appPage(() =>
  import('@/features/usage-logs').then((m) => ({ default: m.UsageLogs }))
)
const DashboardPage = appPage(() =>
  import('@/features/dashboard').then((m) => ({ default: m.Dashboard }))
)
const Announcements = lazy(() =>
  import('./apps/announcements').then((m) => ({ default: m.Announcements }))
)
const OauthApplications = appPage(() =>
  import('@/features/oauth-provider/applications-page').then((m) => ({
    default: m.OAuthApplicationsPage,
  }))
)
const WalletPage = appPage(() =>
  import('@/features/wallet').then((m) => ({ default: m.Wallet }))
)
const OrdersPage = appPage(() =>
  import('@/features/orders').then((m) => ({ default: m.Orders }))
)
const Profile = appPage(() =>
  import('@/features/profile').then((m) => ({ default: m.Profile }))
)
const Security = appPage(() =>
  import('@/features/security').then((m) => ({ default: m.Security }))
)
const Channels = appPage(() =>
  import('@/features/channels').then((m) => ({ default: m.Channels }))
)
const Accounts = appPage(() =>
  import('@/features/accounts').then((m) => ({ default: m.Accounts }))
)
const Models = appPage(() =>
  import('@/features/models').then((m) => ({ default: m.Models }))
)
const UsersPage = appPage(() =>
  import('@/features/users').then((m) => ({ default: m.Users }))
)
const Redemptions = appPage(() =>
  import('@/features/redemption-codes').then((m) => ({
    default: m.Redemptions,
  }))
)
const Subscriptions = appPage(() =>
  import('@/features/subscriptions').then((m) => ({
    default: m.Subscriptions,
  }))
)
const SystemInfo = appPage(() =>
  import('@/features/system-info').then((m) => ({ default: m.SystemInfo }))
)
const OperationsStats = appPage(() =>
  import('@/features/operations-stats').then((m) => ({
    default: m.OperationsStats,
  }))
)
const TaskPlugins = appPage(() =>
  import('@/features/task-plugins').then((m) => ({ default: m.TaskPlugins }))
)
const AddonsPage = appPage(() =>
  import('@/features/addons').then((m) => ({ default: m.AddonsPage }))
)
const RiskControlPage = appPage(() =>
  import('@/features/risk-control').then((m) => ({
    default: m.RiskControlPage,
  }))
)
const IpAnalysis = appPage(() =>
  import('@/features/ip-analysis').then((m) => ({ default: m.IpAnalysis }))
)
const Proxies = appPage(() =>
  import('@/features/proxies').then((m) => ({ default: m.Proxies }))
)
const ProbeGuard = appPage(() =>
  import('@/features/probe-guard').then((m) => ({ default: m.ProbeGuard }))
)
const ModelGroups = appPage(() =>
  import('@/features/model-groups').then((m) => ({ default: m.ModelGroups }))
)
const SettingsApp = appPage(() =>
  import('@/features/system-settings/overview').then((m) => ({
    default: m.SettingsOverview,
  }))
)

// 概览页删除后独立出来的三块内容（纯组件，不经过路由），合成一个应用、内部用页签切换
const ServiceInfo = lazy(() =>
  import('./apps/service-info').then((m) => ({ default: m.ServiceInfo }))
)

/**
 * 应用清单 —— 抽屉、搜索、A-Z、窗口标题、可见性判定都从这里推导。
 *
 * 约定：
 * - `id` 稳定，深链 `?app=<id>` 与实例身份都用它，不随文案改动
 * - `title` 是 i18n key（本项目约定 key 即英文原句）
 * - `scope: 'admin'` 的应用只出现在管理视图
 * - `visibility.module` 指向后台侧栏模块配置，管理员据此控制用户可见性
 * - `entryPath` 是实例内部的入口地址（memory history 的初始项）
 */
export const APP_MANIFEST: AppEntry[] = [
  // —— 普通视图 ——
  {
    id: 'chat',
    title: 'Chat',
    icon: FlaskConical,
    category: 'chat',
    scope: 'user',
    visibility: { module: { section: 'chat', module: 'playground' } },
    component: Chat,
    entryPath: '/playground',
    legacyPaths: ['/playground'],
  },
  {
    id: 'keys',
    title: 'API Keys',
    icon: Key,
    category: 'console',
    scope: 'user',
    visibility: { module: { section: 'console', module: 'token' } },
    component: ApiKeys,
    entryPath: '/keys',
    legacyPaths: ['/keys'],
  },
  {
    id: 'usage-logs',
    title: 'Usage Logs',
    icon: FileText,
    category: 'console',
    scope: 'user',
    visibility: { module: { section: 'console', module: 'log' } },
    component: UsageLogs,
    entryPath: '/usage-logs/common',
    legacyPaths: ['/usage-logs', '/usage-logs/common'],
  },
  {
    id: 'dashboard',
    title: 'Dashboard',
    icon: LayoutDashboard,
    category: 'console',
    scope: 'user',
    visibility: { module: { section: 'console', module: 'detail' } },
    component: DashboardPage,
    legacyPaths: [
      '/dashboard',
      '/dashboard/models',
      '/dashboard/flow',
      '/dashboard/users',
    ],
  },
  {
    id: 'announcements',
    title: 'Announcements',
    icon: Megaphone,
    category: 'console',
    scope: 'user',
    visibility: {
      module: { section: 'console', module: 'announcement' },
      statusFlag: 'announcements_enabled',
    },
    component: Announcements,
  },
  {
    id: 'wallet',
    title: 'Wallet',
    icon: Wallet,
    category: 'personal',
    scope: 'user',
    visibility: { module: { section: 'personal', module: 'topup' } },
    component: WalletPage,
    entryPath: '/wallet',
    legacyPaths: ['/wallet'],
  },
  {
    id: 'orders',
    title: 'Order Center',
    icon: Receipt,
    category: 'personal',
    scope: 'user',
    visibility: { module: { section: 'personal', module: 'orders' } },
    component: OrdersPage,
    entryPath: '/orders',
    legacyPaths: ['/orders'],
  },
  {
    id: 'profile',
    title: 'Profile',
    icon: User,
    category: 'personal',
    scope: 'user',
    visibility: { module: { section: 'personal', module: 'personal' } },
    component: Profile,
    entryPath: '/profile',
    legacyPaths: ['/profile'],
  },
  {
    id: 'security',
    title: 'Security & Access',
    icon: ShieldCheck,
    category: 'personal',
    scope: 'user',
    visibility: { module: { section: 'personal', module: 'security' } },
    component: Security,
    entryPath: '/security',
    legacyPaths: ['/security'],
  },
  {
    id: 'oauth-applications',
    title: 'Developer applications',
    icon: AppWindow,
    category: 'personal',
    scope: 'user',
    visibility: { module: { section: 'personal', module: 'developer' } },
    component: OauthApplications,
    entryPath: '/oauth/applications',
    legacyPaths: ['/oauth/applications'],
  },

  {
    id: 'service-info',
    title: 'Service Information',
    icon: Info,
    category: 'console',
    scope: 'user',
    visibility: { module: { section: 'addon', module: 'service_info' } },
    component: ServiceInfo,
  },

  // —— 管理视图 ——
  {
    id: 'drawing-logs',
    title: 'Drawing Logs',
    icon: FileImage,
    category: 'console',
    scope: 'admin',
    visibility: { module: { section: 'console', module: 'midjourney' } },
    component: UsageLogs,
    entryPath: '/usage-logs/drawing',
    legacyPaths: ['/usage-logs/drawing'],
  },
  {
    id: 'task-logs',
    title: 'Task Logs',
    icon: ListTodo,
    category: 'console',
    scope: 'admin',
    visibility: { module: { section: 'console', module: 'task' } },
    component: UsageLogs,
    entryPath: '/usage-logs/task',
    legacyPaths: ['/usage-logs/task'],
  },
  {
    id: 'audit-logs',
    title: 'Audit Logs',
    icon: ClipboardList,
    category: 'console',
    // 普通用户在页面内会自动降级到 /api/audit/self（只看自己的），
    // 所以这里按「谁能打开」而不是「谁能看全部」来定 scope。
    scope: 'user',
    visibility: { module: { section: 'console', module: 'audit' } },
    component: UsageLogs,
    entryPath: '/usage-logs/audit',
    legacyPaths: ['/usage-logs/audit'],
  },
  {
    id: 'channels',
    title: 'Channels',
    icon: Radio,
    category: 'admin',
    scope: 'admin',
    visibility: { module: { section: 'admin', module: 'channel' } },
    component: Channels,
    entryPath: '/channels',
    legacyPaths: ['/channels'],
  },
  {
    id: 'accounts',
    title: 'Accounts',
    icon: KeyRound,
    category: 'admin',
    scope: 'admin',
    visibility: { module: { section: 'admin', module: 'channel' } },
    component: Accounts,
    entryPath: '/accounts',
    legacyPaths: ['/accounts'],
  },
  {
    id: 'models',
    title: 'Models',
    icon: Box,
    category: 'admin',
    scope: 'admin',
    visibility: { module: { section: 'admin', module: 'models' } },
    component: Models,
    entryPath: '/models/metadata',
    legacyPaths: ['/models', '/models/metadata'],
  },
  {
    id: 'users',
    title: 'Users',
    icon: Users,
    category: 'admin',
    scope: 'admin',
    visibility: { module: { section: 'admin', module: 'user' } },
    component: UsersPage,
    entryPath: '/users',
    legacyPaths: ['/users'],
  },
  {
    id: 'redemption-codes',
    title: 'Redemption Codes',
    icon: Ticket,
    category: 'admin',
    scope: 'admin',
    visibility: { module: { section: 'admin', module: 'redemption' } },
    component: Redemptions,
    entryPath: '/redemption-codes',
    legacyPaths: ['/redemption-codes'],
  },
  {
    id: 'subscriptions',
    title: 'Subscriptions',
    icon: CreditCard,
    category: 'admin',
    scope: 'admin',
    visibility: { module: { section: 'admin', module: 'subscription' } },
    component: Subscriptions,
    entryPath: '/subscriptions',
    legacyPaths: ['/subscriptions'],
  },
  {
    id: 'system-info',
    title: 'System Info',
    icon: ServerCog,
    category: 'admin',
    scope: 'admin',
    visibility: {
      requiredRole: ROLE.SUPER_ADMIN,
      module: { section: 'admin', module: 'system_info' },
    },
    component: SystemInfo,
    entryPath: '/system-info',
    legacyPaths: ['/system-info'],
  },
  {
    id: 'operations-stats',
    title: 'Operations Stats',
    icon: BarChart3,
    category: 'admin',
    scope: 'admin',
    visibility: {
      requiredRole: ROLE.ADMIN,
      module: { section: 'admin', module: 'operations_stats' },
    },
    component: OperationsStats,
    entryPath: '/operations-stats',
    legacyPaths: ['/operations-stats'],
  },
  {
    id: 'task-plugins',
    title: 'Task Plugins',
    icon: PlugZap,
    category: 'admin',
    scope: 'admin',
    visibility: {
      requiredRole: ROLE.SUPER_ADMIN,
      module: { section: 'admin', module: 'task_plugins' },
    },
    component: TaskPlugins,
    entryPath: '/task-plugins',
    legacyPaths: ['/task-plugins'],
  },
  {
    id: 'image-host',
    title: 'Attachment Library',
    icon: ImageUp,
    category: 'addon',
    scope: 'admin',
    visibility: {
      requiredRole: ROLE.SUPER_ADMIN,
      module: { section: 'addon', module: 'image_host' },
    },
    component: AddonsPage,
    entryPath: '/addon',
    legacyPaths: ['/addon'],
  },
  {
    id: 'risk-control',
    title: 'Risk Control',
    icon: ShieldAlert,
    category: 'addon',
    scope: 'admin',
    visibility: {
      requiredRole: ROLE.SUPER_ADMIN,
      module: { section: 'addon', module: 'risk_control' },
    },
    component: RiskControlPage,
    entryPath: '/risk-control',
    legacyPaths: ['/risk-control'],
  },
  {
    id: 'ip-analysis',
    title: 'IP Analysis',
    icon: Radar,
    category: 'addon',
    scope: 'admin',
    visibility: {
      requiredRole: ROLE.SUPER_ADMIN,
      module: { section: 'addon', module: 'ip_analysis' },
    },
    component: IpAnalysis,
    entryPath: '/ip-analysis',
    legacyPaths: ['/ip-analysis'],
  },
  {
    id: 'probe-guard',
    title: 'Probe Guard',
    icon: ShieldAlert,
    category: 'addon',
    scope: 'admin',
    visibility: {
      module: { section: 'addon', module: 'probe_guard' },
      requiredRole: ROLE.SUPER_ADMIN,
    },
    component: ProbeGuard,
  },
  {
    id: 'proxies',
    title: 'Proxies',
    icon: Zap,
    category: 'addon',
    scope: 'admin',
    visibility: {
      module: { section: 'addon', module: 'proxy' },
      requiredRole: ROLE.SUPER_ADMIN,
    },
    component: Proxies,
  },
  {
    id: 'model-groups',
    title: 'Model groups',
    icon: Boxes,
    category: 'addon',
    scope: 'admin',
    visibility: {
      module: { section: 'addon', module: 'model_groups' },
      requiredRole: ROLE.SUPER_ADMIN,
    },
    component: ModelGroups,
  },
  {
    id: 'settings',
    title: 'System Settings',
    icon: Settings,
    category: 'admin',
    scope: 'admin',
    visibility: { requiredRole: ROLE.SUPER_ADMIN },
    component: SettingsApp,
    // 设置自带一套分层路由（分组 → 条目），入口是分组卡片页
    entryPath: '/system-settings',
    legacyPaths: ['/system-settings', '/settings'],
  },
]

/** 按 id 取应用 */
export function getApp(appId: string): AppEntry | undefined {
  return APP_MANIFEST.find((app) => app.id === appId)
}

/**
 * 旧路径 → 应用（最长**命中**前缀优先）。
 *
 * ⚠️ 比的是这次真正命中的那条路径的长度，不是应用声明过的最长路径：日志那四个应用
 * 共用同一批地址（usage-logs 声明了 `/usage-logs/common`、task-logs 声明了
 * `/usage-logs/task`），按"声明过的最长"比就会把 `/usage-logs/task` 判给 usage-logs，
 * 于是任务日志实例里一次自身导航被当成"跳到别的应用" ⇒ 两个实例互相开、路由递归
 * （实测：Maximum call stack size exceeded）。
 */
export function matchAppByLegacyPath(pathname: string): AppEntry | undefined {
  let best: { app: AppEntry; length: number } | undefined
  for (const app of APP_MANIFEST) {
    for (const path of app.legacyPaths ?? []) {
      if (pathname !== path && !pathname.startsWith(`${path}/`)) continue
      if (!best || path.length > best.length) {
        best = { app, length: path.length }
      }
    }
  }
  return best?.app
}
