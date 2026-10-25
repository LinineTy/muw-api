// @muw-owned
// 图床/文件区共用的类型判定与格式化工具。
// 后端按内容魔数校验并决定扩展名,前端据此区分图片/视频渲染。

export const IMAGE_EXTENSIONS = new Set(['png', 'jpg', 'jpeg', 'gif', 'webp'])

export const VIDEO_EXTENSIONS = new Set(['mp4', 'm4v', 'mov', 'webm', 'mkv'])

/** 按扩展名判断是否为视频（画廊卡片用，ext 来自后端存储）。 */
export function isVideoExt(ext: string): boolean {
  return VIDEO_EXTENSIONS.has(ext.toLowerCase())
}

/** 人类可读的体积：B / KB / MB / GB。 */
export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  const kb = bytes / 1024
  if (kb < 1024) return `${kb.toFixed(1)} KB`
  const mb = kb / 1024
  if (mb < 1024) return `${mb.toFixed(1)} MB`
  return `${(mb / 1024).toFixed(1)} GB`
}
