// @muw-owned
// 通知通道的展示名与顺序：key 与后端 notification_setting.Catalog() 一一对应。
// 通道概览、按用户视图、用户详情与审计文案共用这一份，不再各抄一张表。
export const NOTIFY_CHANNEL_ORDER: string[] = [
  'web',
  'email',
  'webhook',
  'bark',
  'gotify',
]

/** 需要用户自己配地址的通道；站内消息恒可用，不参与「是否已配置」。 */
export const EXTERNAL_NOTIFY_CHANNEL_KEYS: string[] = [
  'email',
  'webhook',
  'bark',
  'gotify',
]

export const NOTIFY_CHANNEL_LABEL_KEYS: Record<string, string> = {
  web: 'In-app',
  email: 'Email',
  webhook: 'Webhook',
  bark: 'Bark',
  gotify: 'Gotify',
}
