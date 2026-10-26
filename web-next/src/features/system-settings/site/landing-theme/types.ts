// @muw-owned
// 主题可成套覆盖四页:营销页(home)/About/用户协议/隐私政策。
export type LandingThemeSummary = {
  id: string
  name: string
  created_at: number
  /** 非空页面的 slug:home/about/user_agreement/privacy_policy */
  pages: string[]
  /** 主题自带品牌项的 slug:logo/share_image/description */
  branding?: string[]
  /** 缩略图 data URI(来自 zip 内 preview 图) */
  preview?: string
  /** 版本描述(来自 zip 内 version.txt),卡片右下角展示 */
  version?: string
}

export type LandingTheme = LandingThemeSummary & {
  content: string
  about?: string
  user_agreement?: string
  privacy_policy?: string
  /** 站点没自己设图标时用这个(站内路径 /uploads/theme/<id>/...) */
  logo?: string
  /** 站点没自己设分享图时用这个 */
  share_image?: string
  /** 站点没自己写描述时用这个 */
  description?: string
}

// 手动预设:四个页面的原文(URL/HTML/Markdown)
export type LandingManual = {
  home: string
  about: string
  user_agreement: string
  privacy_policy: string
}

export type LandingThemeListData = {
  themes: LandingThemeSummary[]
  selected: string
  manual: LandingManual
}

export type LandingThemeListResponse = {
  success: boolean
  message?: string
  data?: LandingThemeListData
}

export type LandingThemeDetailResponse = {
  success: boolean
  message?: string
  data?: LandingTheme
}

export type SimpleResponse = {
  success: boolean
  message?: string
}
