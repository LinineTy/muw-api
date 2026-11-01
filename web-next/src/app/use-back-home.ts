// @muw-owned

import { useCallback } from 'react'
import { useNavigate, useRouteContext } from '@tanstack/react-router'

/**
 * 「返回首页」的落点选择。
 *
 * 窗口里不能整页渲染首页（公开页不属于控制台，塞进窗口就是把整页套一层），
 * 所以实例内交壳处理：壳关掉这个窗口，再把主层导航过去。主层里照旧普通跳转。
 */
export function useBackHome() {
  const navigate = useNavigate()
  const instance = useRouteContext({ from: '__root__' }).appInstance

  return useCallback(() => {
    if (instance) {
      instance.leave('/')
      return
    }
    navigate({ to: '/' })
  }, [instance, navigate])
}
