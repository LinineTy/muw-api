// @muw-owned
/**
 * 状态栏与偏好抽屉共用的小尺寸图标按钮配方（32px 球体 + 配套图标）。
 *
 * 悬停/激活只换底色与缩放，不改尺寸 —— 锚在它上面的弹层才不会跟着位移。
 */
export const FAB_BALL_SM =
  'text-muted-foreground hover:text-foreground flex size-8 items-center justify-center' +
  ' transition-all duration-300 ease-[cubic-bezier(0.16,1,0.3,1)]' +
  ' hover:bg-accent not-data-[state=open]:hover:scale-[1.08]' +
  ' not-data-[state=open]:active:scale-95 rounded-full data-[state=open]:rounded-lg'

/** 与 32px 球体配套的图标尺寸 */
export const FAB_ICON_SM = 'size-4'
