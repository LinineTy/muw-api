// @muw-owned
import { Download, File as FileIcon } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { formatTimestamp } from '@/lib/format'

import { useDownloadFile } from '../hooks/use-images'
import { formatBytes } from '../lib/media'
import type { ImageAsset } from '../types'
import { DeleteFileDialog } from './delete-file-dialog'

type FileRowProps = {
  file: ImageAsset
}

// 文件区一行：名字 + 体积/时间 + 下载/删除。
// 下载走鉴权接口（blob 取回再保存），所以用按钮而不是 <a href>。
export function FileRow({ file }: FileRowProps) {
  const { t } = useTranslation()
  const download = useDownloadFile()
  const [downloading, setDownloading] = useState(false)

  const handleDownload = async () => {
    setDownloading(true)
    try {
      await download.mutateAsync(file)
    } finally {
      setDownloading(false)
    }
  }

  return (
    <div className='flex items-center gap-3 px-3 py-2.5'>
      <FileIcon
        className='text-muted-foreground size-4 shrink-0'
        aria-hidden='true'
      />
      <div className='min-w-0 flex-1'>
        <p className='truncate text-xs font-medium' title={file.name}>
          {file.name || `file-${file.id}.${file.ext}`}
        </p>
        <p className='text-muted-foreground truncate text-[11px]'>
          {formatBytes(file.size)} · {formatTimestamp(file.created_time)}
        </p>
      </div>
      <Button
        type='button'
        variant='ghost'
        size='icon-sm'
        disabled={downloading}
        onClick={() => {
          void handleDownload()
        }}
        aria-label={t('Download')}
        title={t('Download')}
      >
        <Download className='size-4' aria-hidden='true' />
      </Button>
      <DeleteFileDialog fileId={file.id} name={file.name} />
    </div>
  )
}
