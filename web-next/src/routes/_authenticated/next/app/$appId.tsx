// @muw-owned

import { createFileRoute } from '@tanstack/react-router'

import { AppFlatView } from '@/app/app-flat-view'

/**
 * 平铺内部路由：`/next/app/<appId>` —— 一个功能一级，没有子路径。
 *
 * 页面内部的 tab / 分区（数据看板的三个视图、日志的四种、模型的 metadata/vendors）
 * 一律是组件自己的状态，不进地址；功能要"记住当前位置"就用实例内存，不再开子路由。
 */
export const Route = createFileRoute('/_authenticated/next/app/$appId')({
  component: AppFlatRoute,
})

function AppFlatRoute() {
  const { appId } = Route.useParams()
  return <AppFlatView appId={appId} />
}
