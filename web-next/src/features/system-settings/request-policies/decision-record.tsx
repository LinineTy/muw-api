import { useTranslation } from 'react-i18next'
import type { TFunction } from 'i18next'

import type { PolicyEvent } from './api'
import { policyLabel } from './policy-label'

/** 事件里能读出来的附加信息；分组 / 规则已经在时间轴副行里，不重复。 */
function attemptFacts(
  t: TFunction,
  event: PolicyEvent
): { label: string; value: string }[] {
  const facts: { label: string; value: string }[] = []
  if (event.error_code) {
    facts.push({ label: t('Error code'), value: event.error_code })
  }
  if (event.error_source) {
    facts.push({
      label: t('Error source'),
      value: policyLabel(t, event.error_source),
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
        // 序号只是显示用；key 用事件自身的字段拼，避免 array-index key。
        const isSkip = event.decision.action === 'skip'
        const channelName =
          event.channel_name ?? props.channelNames?.[event.channel_id ?? 0]
        const channel = event.channel_id
          ? ` · ${channelName ? `${channelName} #${event.channel_id}` : `#${event.channel_id}`}`
          : ''
        const account = event.account_id
          ? ` · ${t('Account')} ${event.account_name ? `${event.account_name} (#${event.account_id})` : `#${event.account_id}`}`
          : ''
        // 多 key：第几把 + 尾号，两个都要 —— 只有下标认不出 key，只有尾号认不出轮询位置。
        const key =
          event.key_index !== undefined && event.key_index > 0
            ? ` · ${t('Key')} #${event.key_index}${event.key_hint ? ` ${event.key_hint}` : ''}`
            : ''
        const status =
          event.status && event.decision.action === 'failure'
            ? ` · HTTP ${event.status}`
            : ''
        const facts = attemptFacts(t, event)

        return (
          <li
            key={`${event.attempt}:${event.channel_id ?? 0}:${event.decision.action}:${event.decision.reason}:${event.decision.source}:${event.elapsed_ms}:${event.key_index ?? 0}`}
            className='border-border relative ml-3 min-w-0 border-l pb-5 pl-6 last:border-transparent last:pb-1'
          >
            <span
              aria-hidden='true'
              className='border-border bg-background absolute -left-3 flex size-6 items-center justify-center rounded-full border text-xs'
            >
              {index + 1}
            </span>
            <p className={headlineClass(event.decision.action, isSkip)}>
              {policyLabel(t, event.decision.reason)}
              {channel}
              {account}
              {key}
              {status}
            </p>
            {(event.attempt > 0 ||
              event.group ||
              event.rule ||
              event.status) && (
              <p className='text-muted-foreground text-xs break-words'>
                {event.attempt > 0 ? `${t('Attempt')} ${event.attempt} · ` : ''}
                {event.elapsed_ms} ms
                {event.group ? ` · ${event.group}` : ''}
                {event.rule ? ` · ${event.rule}` : ''}
                {event.status ? ` · HTTP ${event.status}` : ''}
              </p>
            )}
            <p className='text-muted-foreground text-xs'>
              {t('Source')}: {policyLabel(t, event.decision.source)}
              {event.health ? ` · ${policyLabel(t, event.health)}` : ''}
            </p>
            {facts.length > 0 && (
              <dl className='text-muted-foreground mt-1 space-y-0.5 text-xs'>
                {facts.map((fact) => (
                  <div key={fact.label} className='flex gap-2'>
                    <dt className='shrink-0'>{fact.label}:</dt>
                    <dd className='min-w-0 break-all'>{fact.value}</dd>
                  </div>
                ))}
              </dl>
            )}
          </li>
        )
      })}
    </ol>
  )
}
