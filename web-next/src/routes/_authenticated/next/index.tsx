// @muw-owned

import { createFileRoute } from '@tanstack/react-router'
import z from 'zod'

/** 新一代壳（组件化）的入口页：外壳本身由布局层渲染，路由只负责占据地址。 */
export const Route = createFileRoute('/_authenticated/next/')({
  validateSearch: z.object({
    /** 要打开的应用 id（深链、通知、书签用） */
    app: z.string().optional(),
  }),
  component: () => null,
})
