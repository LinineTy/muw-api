// @muw-owned

type RouteTreeModule = typeof import('@/routeTree.gen')

let routeTreePromise: Promise<RouteTreeModule['routeTree']> | null = null

/**
 * 取壳内实例共用的路由表。
 *
 * 这里必须动态导入：路由表里装着渲染外壳的路由，静态引用会形成
 * `app-host → routeTree.gen → routes → … → authenticated-layout → desktop-shell → app-host`
 * 的循环。promise 缓存在模块级，多个实例只加载一次。
 */
export function loadRouteTree(): Promise<RouteTreeModule['routeTree']> {
  routeTreePromise ??= import('@/routeTree.gen').then((mod) => mod.routeTree)
  return routeTreePromise
}
