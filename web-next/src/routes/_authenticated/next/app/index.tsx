// @muw-owned

import { createFileRoute } from '@tanstack/react-router'

/**
 * 壳的桌面态地址：外壳本身由布局层渲染，这里只占地址。
 * 刷新 / 从功能退回桌面都落这儿，恢复上次那批实例但不聚焦。
 */
export const Route = createFileRoute('/_authenticated/next/app/')({
  component: () => null,
})
