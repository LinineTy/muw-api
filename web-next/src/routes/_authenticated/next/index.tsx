// @muw-owned

import { createFileRoute } from '@tanstack/react-router'
import z from 'zod'

/**
 * 壳的地址：`/next` 是桌面态，`/next?app=<id>` 表示聚焦某个功能。
 *
 * 功能本身平铺在**内部**路径 `/next/app/<id>` 上（窗口里的实例按它渲染）；
 * 浏览器地址只记「桌面 / 聚焦哪个功能」，页面内部的 tab 不进任何地址。
 */
export const Route = createFileRoute('/_authenticated/next/')({
  validateSearch: z.object({
    /** 聚焦的功能 id（切换、通知、书签用） */
    app: z.string().optional(),
    /** 一次性深链：打开该功能时定位到这条内部路径（深链重定向用，不常驻地址栏） */
    path: z.string().optional(),
  }),
  component: () => null,
})
