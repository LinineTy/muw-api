// @muw-owned

/**
 * 窗口内的「未保存改动」登记处。
 *
 * 关窗口 / 关全部都不经过路由，`useBlocker` 那套拦不住；所以由窗口内容自己上报
 * 「我这儿有没保存的东西」，关窗的一方在动手前问一次。这里放在路由与 store 之外，
 * 是因为它既不属于导航也不属于窗口几何 —— 只是一个当下的事实。
 */
const dirtyInstances = new Set<string>()

/** 标记 / 清除某个实例的未保存状态（内容组件负责，窗口关闭方只读） */
export function setInstanceDirty(instanceId: string, dirty: boolean) {
  if (dirty) dirtyInstances.add(instanceId)
  else dirtyInstances.delete(instanceId)
}

/** 这个实例是否有未保存的改动 */
export function instanceHasUnsavedChanges(instanceId: string): boolean {
  return dirtyInstances.has(instanceId)
}

/** 是否有任意实例还有未保存的改动（「全部关闭」用） */
export function anyInstanceHasUnsavedChanges(): boolean {
  return dirtyInstances.size > 0
}

/** 实例消失时清账（关窗、刷新恢复等路径共用） */
export function forgetInstanceDirty(instanceId: string) {
  dirtyInstances.delete(instanceId)
}
