// @muw-owned

import { Megaphone } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { IconBadge } from '@/components/ui/icon-badge'
import { ScrollArea } from '@/components/ui/scroll-area'
import { AnnouncementDetailModal } from '@/features/dashboard/components/overview/announcement-detail-dialog'
import { useAnnouncements } from '@/features/dashboard/hooks/use-status-data'
import { getPreviewText } from '@/features/dashboard/lib'
import type { AnnouncementItem } from '@/features/dashboard/types'
import { getAnnouncementColorClass } from '@/lib/colors'
import { formatDateTimeObject } from '@/lib/time'
import { cn } from '@/lib/utils'

/** 公告：原概览页的独有内容块，概览删除后独立成应用（桌面挂件/公告球另有一份） */
export function Announcements() {
  const { t } = useTranslation()
  const { items, loading } = useAnnouncements()
  const [selected, setSelected] = useState<AnnouncementItem | null>(null)
  const [open, setOpen] = useState(false)

  return (
    <div className='mx-auto flex h-full w-full max-w-3xl flex-col p-4'>
      <div className='mb-3 flex items-center gap-2'>
        <IconBadge tone='warning' size='sm'>
          <Megaphone />
        </IconBadge>
        <span className='text-sm font-medium'>{t('Announcements')}</span>
      </div>

      <ScrollArea className='min-h-0 flex-1'>
        {loading ? (
          <p className='text-muted-foreground px-1 py-6 text-sm'>
            {t('Loading...')}
          </p>
        ) : items.length === 0 ? (
          <p className='text-muted-foreground px-1 py-6 text-sm'>
            {t('No announcements at this time')}
          </p>
        ) : (
          <ul className='space-y-2'>
            {items.map((item, index) => (
              <li key={item.id ?? index}>
                <button
                  type='button'
                  data-testid='announcement-item'
                  onClick={() => {
                    setSelected(item)
                    setOpen(true)
                  }}
                  className='hover:bg-accent/60 flex w-full items-start gap-2 rounded-lg px-2 py-2 text-left transition-colors'
                >
                  <span
                    className={cn(
                      'mt-1.5 inline-block size-2 shrink-0 rounded-full',
                      getAnnouncementColorClass(item.type)
                    )}
                  />
                  <span className='min-w-0 flex-1'>
                    <span className='line-clamp-2 text-sm'>
                      {getPreviewText(item.content)}
                    </span>
                    {item.publishDate ? (
                      <span className='text-muted-foreground mt-0.5 block text-xs'>
                        {formatDateTimeObject(new Date(item.publishDate))}
                      </span>
                    ) : null}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </ScrollArea>

      <AnnouncementDetailModal
        open={open}
        onOpenChange={setOpen}
        announcement={selected}
      />
    </div>
  )
}
