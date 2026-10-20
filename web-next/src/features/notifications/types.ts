// @muw-owned

/** 站内消息（后端 model.UserNotification）。正文是纯文本台账，按 pre-wrap 渲染。 */
export interface UserNotificationItem {
  id: number
  user_id: number
  type: string
  title: string
  content: string
  created_at: number
  /** 0 = 未读 */
  read_at: number
}

export interface UserNotificationTypeCount {
  type: string
  total: number
  /** 该类未读数 */
  unread: number
}

export interface UserNotificationPage {
  items: UserNotificationItem[]
  total: number
  /** 未读数：始终是「全部未读」，不受 unread_only / type 过滤影响 */
  unread: number
  /** 各类型条数与未读（分栏角标用），同样不受 type 过滤影响 */
  counts: UserNotificationTypeCount[]
  page: number
  page_size: number
}
