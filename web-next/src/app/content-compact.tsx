// @muw-owned
import {
  useEffect,
  useMemo,
  useRef,
  useState,
  type ComponentProps,
  type ReactNode,
} from 'react'

import {
  CONTENT_COMPACT_WIDTH,
  ContentCompactContext,
} from './content-compact-context'

/**
 * 实例内容容器：既是 `@container/content` 的容器，也负责把"容器宽度 < 断点"这件事
 * 变成 React 上下文（供无法用 CSS 容器查询表达的地方用 —— 例如 DataTablePage 要切
 * 卡片视图、SectionPageLayout 要竖排）。
 *
 * 用 ResizeObserver 而不是媒体查询：判据必须是**窗口**宽度，不是浏览器视口宽度。
 */
export function ContentCompactContainer({
  children,
  className,
  ...rest
}: { children: ReactNode } & ComponentProps<'div'>) {
  const ref = useRef<HTMLDivElement>(null)
  const [compact, setCompact] = useState(false)

  useEffect(() => {
    const el = ref.current
    if (!el || typeof ResizeObserver === 'undefined') return
    const update = (width: number) => {
      setCompact((prev) => {
        const next = width < CONTENT_COMPACT_WIDTH
        return prev === next ? prev : next
      })
    }
    update(el.getBoundingClientRect().width)
    const observer = new ResizeObserver((entries) => {
      for (const entry of entries) update(entry.contentRect.width)
    })
    observer.observe(el)
    return () => observer.disconnect()
  }, [])

  const value = useMemo(() => compact, [compact])

  return (
    <ContentCompactContext.Provider value={value}>
      <div
        ref={ref}
        data-compact={compact ? 'true' : undefined}
        className={className}
        {...rest}
      >
        {children}
      </div>
    </ContentCompactContext.Provider>
  )
}
