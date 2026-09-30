// @muw-owned

import { createFileRoute } from '@tanstack/react-router'

/**
 * 功能地址：`/next/app/<appId>` —— 平铺一级，一个功能一条路径。
 *
 * 页面内部的 tab / 分区不进地址（那是组件自己的状态），所以这里没有更深的路由；
 * 外壳按这个参数聚焦对应实例（`use-shell-routing`）。
 */
export const Route = createFileRoute('/_authenticated/next/app/$appId')({
  component: () => null,
})
