// @muw-owned
// 附件记录(与后端 model.ImageAsset 对应)。kind 区分媒体(图片/视频,公开访问)
// 与文件区(任意文件,需登录下载);ext 决定媒体按图片还是视频渲染。
export type ImageAsset = {
  id: number
  name: string
  /** media = 图床媒体；file = 通用文件区 */
  kind: 'media' | 'file'
  /** 文件扩展名,如 png/mp4/webm/zip */
  ext: string
  /** 访问路径:媒体是 /uploads/images/...,文件是 /api/files/<id>/download */
  url: string
  size: number
  uploader_id: number
  created_time: number
}

export type ImageListResponse = {
  success: boolean
  message?: string
  data?: ImageAsset[]
}

export type UploadImageResponse = {
  success: boolean
  message?: string
  data?: { id: number; url: string }
}

export type SimpleResponse = {
  success: boolean
  message?: string
}
