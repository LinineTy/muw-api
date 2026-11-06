import { useTranslation } from 'react-i18next'
import type { TFunction } from 'i18next'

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
    facts.push({ label: t('Error code'), value: event.error_code })
  }
  if (event.error_source) {
    facts.push({
      label: t('Error source'),
      value: policyLabel(t, event.error_source),
    })
  }
  if (event.health) {
    facts.push({ label: t('Channel health'), value: policyLabel(t, event.health) })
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
  facts.push({ label: t('Source'), value: policyLabel(t, event.decision.source) })
  return facts
}

function headlineClass(action: string, isSkip: boolean): string {
  if (action === 'stop') return 'font-medium text-amber-700 dark:text-amber-400'
  if (isSkip) return 'text-muted-foreground font-medium'
  return 'font-medium'
}

export function PolicyDecisionRecord(props: {
  events: PolicyEvent[] | null
  channelNames?: Record<number, string>
}) {
  const { t } = useTranslation()
  return (
    <ol aria-label={t('Request decision flow')} className='space-y-0 text-sm'>
      {(props.events ?? []).map((event, index) => {
        const isSkip = event.decision.action === 'skip'
        const facts = eventFacts(t, event, props.channelNames)

        return (
          <li
            key={`${event.attempt}:${event.channel_id ?? 0}:${event.decision.action}:${event.decision.reason}:${event.decision.source}:${event.elapsed_ms}:${event.key_index ?? 0}`}
            className='border-border relative ml-3 min-w-0 border-l pb-4 pl-6 last:border-transparent last:pb-1'
          >
            <span
              aria-hidden='true'
              className='border-border bg-background absolute -left-3 flex size-6 items-center justify-center rounded-full border text-xs'
            >
              {index + 1}
            </span>
            <p className={headlineClass(event.decision.action, isSkip)}>
              {policyLabel(t, event.decision.reason)}
            </p>
            <dl className='text-muted-foreground mt-1 space-y-0.5 text-xs'>
              {facts.map((fact) => (
                <div key={fact.label} className='flex gap-2'>
                  <dt className='w-28 shrink-0'>{fact.label}：</dt>
                  <dd className='min-w-0 break-all'>{fact.value}</dd>
                </div>
              ))}
            </dl>
          </li>
        )
      })}
    </ol>
  )
}
