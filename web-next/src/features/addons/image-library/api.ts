// @muw-owned
import { api } from '@/lib/api'

import type {
  ImageAsset,
  ImageListResponse,
  SimpleResponse,
  UploadImageResponse,
} from './types'

export async function getImages(): Promise<ImageListResponse> {
  const res = await api.get('/api/images/')
  return res.data
}

// 上传媒体:multipart 字段 file,后端按内容校验并落到 <UploadDir>/images/,
// 落盘名是 <image>-<时间戳>-<随机串>.<ext>(不带用户名/用户 ID:媒体 URL 是公开的,
// 文件名只承担唯一与猜不到,归属看 image_assets.uploader_id)。
export async function uploadImage(file: File): Promise<UploadImageResponse> {
  const formData = new FormData()
  formData.append('file', file)
  const res = await api.post('/api/images/', formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
  })
  return res.data
}

export async function deleteImage(id: number): Promise<SimpleResponse> {
  const res = await api.delete(`/api/images/${id}`)
  return res.data
}

// ============================================================================
// 文件区（通用附件库）
// ============================================================================

export async function getFiles(): Promise<ImageListResponse> {
  const res = await api.get('/api/files/')
  return res.data
}

// 上传文件:不做内容校验,原样落到私有目录;下载需要登录。
export async function uploadFile(file: File): Promise<UploadImageResponse> {
  const formData = new FormData()
  formData.append('file', file)
  const res = await api.post('/api/files/', formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
  })
  return res.data
}

export async function deleteFile(id: number): Promise<SimpleResponse> {
  const res = await api.delete(`/api/files/${id}`)
  return res.data
}

/**
 * 下载文件区的文件。
 *
 * 这里不能直接给 <a href>：下载口要求登录，浏览器直接跳过去拿不到鉴权头
 * （带 cookie 也要看部署形态），所以先按 blob 取回来，再触发本地保存。
 */
export async function downloadFile(file: ImageAsset): Promise<void> {
  const res = await api.get(file.url, { responseType: 'blob' })
  const objectUrl = URL.createObjectURL(res.data as Blob)
  const anchor = document.createElement('a')
  anchor.href = objectUrl
  anchor.download = file.name || `file-${file.id}.${file.ext}`
  document.body.appendChild(anchor)
  anchor.click()
  anchor.remove()
  setTimeout(() => URL.revokeObjectURL(objectUrl), 1000)
}
