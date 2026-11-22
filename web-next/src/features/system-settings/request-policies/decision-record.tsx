import type { TFunction } from 'i18next'
import { ChevronRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'

import type { PolicyEvent } from './api'
import { policyLabel } from './policy-label'

type Fact = { label: string; value: string }

/**
 * 一个事件的字段逐条列出来：一行一个「项目：内容」。
 *
 * 早先挤成 `渠道 #12 · 密钥 #2 · HTTP 429` 这种一行，读起来要一段段数过去；
 * 面板不缺宽度，逐行摆开更好扫。
 */
function eventFacts(
  t: TFunction,
  event: PolicyEvent,
  channelNames?: Record<number, string>
): Fact[] {
  const facts: Fact[] = []
  if (event.channel_id) {
    const name = event.channel_name ?? channelNames?.[event.channel_id]
    facts.push({
      label: t('Channel'),
      value: name ? `${name} #${event.channel_id}` : `#${event.channel_id}`,
    })
  }
  if (event.account_id) {
    facts.push({
      label: t('Account'),
      value: event.account_name
        ? `${event.account_name} (#${event.account_id})`
        : `#${event.account_id}`,
    })
  }
  // 多 key：第几把 + 尾号都要 —— 只有下标认不出 key，只有尾号认不出轮询位置。
  if (event.key_index !== undefined && event.key_index > 0) {
    const hint = event.key_hint ? ` ${event.key_hint}` : ''
    facts.push({ label: t('Key'), value: `#${event.key_index}${hint}` })
  }
  if (event.attempt > 0) {
    facts.push({ label: t('Attempt'), value: String(event.attempt) })
  }
  if (event.elapsed_ms) {
    facts.push({ label: t('Duration'), value: `${event.elapsed_ms} ms` })
  }
  if (event.status) {
    facts.push({ label: t('Status'), value: `HTTP ${event.status}` })
  }
  if (event.group) facts.push({ label: t('Group'), value: event.group })
  if (event.rule) facts.push({ label: t('Rule'), value: event.rule })
  if (event.error_code) {
    // 错误码要落到人话（context_window_exceeded → 输入超出上下文窗口），
    // 原文保留在括号里，排查时仍能和上游日志对上。
    facts.push({
      label: t('Error code'),
      value: policyLabel(t, event.error_code),
    })
  }
  if (event.error_source) {
    facts.push({
      label: t('Error source'),
      value: policyLabel(t, event.error_source),
    })
  }
  if (event.health) {
    facts.push({
      label: t('Channel health'),
      value: policyLabel(t, event.health),
    })
  }
  if (event.budget_left !== undefined && event.budget_left !== null) {
    facts.push({
      label: t('Remaining retries'),
      value: String(event.budget_left),
    })
  }
  if (event.backoff_ms) {
    facts.push({ label: t('Backoff wait'), value: `${event.backoff_ms} ms` })
  }
  facts.push({
    label: t('Source'),
    value: policyLabel(t, event.decision.source),
  })
  return facts
}

function headlineClass(action: string, isSkip: boolean): string {
  if (action === 'stop') return 'font-medium text-amber-700 dark:text-amber-400'
  if (action === 'failure') return 'font-medium text-destructive'
  if (action === 'success') {
    return 'font-medium text-emerald-700 dark:text-emerald-400'
  }
  if (isSkip) return 'text-muted-foreground font-medium'
  return 'font-medium'
}

type AttemptGroup = {
  /** 分组用的尝试序号；0 表示不属于任何一次上游尝试（全局事件）。 */
  attempt: number
  events: PolicyEvent[]
}

/**
 * 按「尝试」把事件聚成一组。
 *
 * 一次请求会为每个上游尝试留好几条事件（选中渠道 → 失败 → 决定重试 → 下一条渠道……），
 * 平铺成一条时间轴时，看一次请求重试了几次得从头数。这里同一次尝试的事件归到一张卡片里，
 * 卡片头写尝试序号与这次打到的渠道，里面才是逐条明细。
 *
 * 收尾事件（成功/停止）不带 attempt，跟着它前面那次尝试走。
 *
 * 卡片默认收起：一次重试四轮的请求先只露出四块「第 N 次 / 渠道 / 结果 / 耗时」，
 * 哪一轮值得看再点开，整页不会被几十条判据铺满。
 */
function groupByAttempt(events: PolicyEvent[]): AttemptGroup[] {
  const groups: AttemptGroup[] = []
  let currentAttempt = 0
  for (const event of events) {
    if (event.attempt && event.attempt > 0) {
      currentAttempt = event.attempt
      if (
        groups.length === 0 ||
        groups[groups.length - 1].attempt !== currentAttempt
      ) {
        groups.push({ attempt: currentAttempt, events: [] })
      }
      groups[groups.length - 1].events.push(event)
      continue
    }
    // 没有 attempt 的事件：挂到当前组；当前还没开组时单独成一组。
    if (groups.length === 0) {
      groups.push({ attempt: 0, events: [event] })
    } else {
      groups[groups.length - 1].events.push(event)
    }
  }
  return groups
}

/** 一侧的结论：这一跳最后是成功、失败还是中途停下。 */
function groupOutcome(group: AttemptGroup): PolicyEvent | null {
  for (let index = group.events.length - 1; index >= 0; index -= 1) {
    const action = group.events[index].decision.action
    if (action === 'success' || action === 'stop' || action === 'failure') {
      return group.events[index]
    }
  }
  return null
}

export function PolicyDecisionRecord(props: {
  events: PolicyEvent[] | null
  channelNames?: Record<number, string>
}) {
  const { t } = useTranslation()
  const groups = groupByAttempt(props.events ?? [])
  // elapsed_ms 是「自请求开始」的累计毫秒（后端 ElapsedMS = time.Since(StartedAt)），
  // 单次尝试的耗时 = 本组最后一条 − 上一组最后一条；把组内各条相加会把累计值重复计。
  let previousEndMs = 0
  const groupDurationsMs = groups.map((group) => {
    const lastElapsed = group.events[group.events.length - 1]?.elapsed_ms ?? 0
    const duration = Math.max(lastElapsed - previousEndMs, 0)
    previousEndMs = Math.max(previousEndMs, lastElapsed)
    return duration
  })

  return (
    <ol aria-label={t('Request decision flow')} className='space-y-2 text-sm'>
      {groups.map((group, groupIndex) => {
        const outcome = groupOutcome(group)
        const first = group.events[0]
        const channelName =
          first.channel_name ??
          (first.channel_id
            ? props.channelNames?.[first.channel_id]
            : undefined)
        const totalMs = groupDurationsMs[groupIndex] ?? 0

        return (
          <li
            key={`attempt-${group.attempt}-${first.channel_id ?? 0}`}
            className='border-border overflow-hidden rounded-md border'
          >
            <Collapsible>
              <CollapsibleTrigger className='surface-tint-40 hover:surface-tint-60 flex w-full flex-wrap items-center gap-x-2 gap-y-1 px-3 py-2 text-left transition-colors'>
                <ChevronRight className='text-muted-foreground size-3.5 shrink-0 transition-transform data-[panel-open]:rotate-90' />
                <span className='text-muted-foreground text-xs'>
                  {group.attempt > 0
                    ? `${t('Attempt')} ${group.attempt}`
                    : t('Request')}
                </span>
                {channelName ? (
                  <span className='font-medium'>{channelName}</span>
                ) : null}
                {first.channel_id ? (
                  <span className='text-muted-foreground text-xs'>
                    #{first.channel_id}
                  </span>
                ) : null}
                {first.account_name ? (
                  <span className='text-muted-foreground text-xs'>
                    {first.account_name}
                  </span>
                ) : null}
                <span className='ml-auto flex items-center gap-2 text-xs'>
                  {outcome ? (
                    <span
                      className={headlineClass(outcome.decision.action, false)}
                    >
                      {policyLabel(t, outcome.decision.reason)}
                    </span>
                  ) : null}
                  {totalMs > 0 ? (
                    <span className='text-muted-foreground tabular-nums'>
                      {totalMs} ms
                    </span>
                  ) : null}
                </span>
              </CollapsibleTrigger>

              <CollapsibleContent>
                <ul className='divide-border divide-y'>
                  {group.events.map((event) => {
                    const facts = eventFacts(t, event, props.channelNames)
                    const isSkip = event.decision.action === 'skip'
                    return (
                      <li
                        key={`${event.decision.action}:${event.decision.reason}:${event.decision.source}:${event.elapsed_ms}:${event.key_index ?? 0}`}
                        className='px-3 py-2'
                      >
                        <p
                          className={headlineClass(
                            event.decision.action,
                            isSkip
                          )}
                        >
                          {policyLabel(t, event.decision.reason)}
                        </p>
                        {facts.length > 0 ? (
                          <dl className='text-muted-foreground mt-1 space-y-0.5 text-xs'>
                            {facts.map((fact) => (
                              <div key={fact.label} className='flex gap-2'>
                                <dt className='w-28 shrink-0'>
                                  {fact.label}：
                                </dt>
                                <dd className='min-w-0 break-all'>
                                  {fact.value}
                                </dd>
                              </div>
                            ))}
                          </dl>
                        ) : null}
                      </li>
                    )
                  })}
                </ul>
              </CollapsibleContent>
            </Collapsible>
          </li>
        )
      })}
    </ol>
  )
}
