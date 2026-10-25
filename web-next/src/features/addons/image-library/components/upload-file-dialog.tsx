// @muw-owned
/**
 * 文件区上传：不做内容校验（后端也不校验），只限制大小。
 * 选中后先展示名字与体积，点「上传」才真正提交。
 */
import { Upload } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'

import { useUploadFile } from '../hooks/use-images'
import { formatBytes } from '../lib/media'

const MAX_FILE_BYTES = 200 * 1024 * 1024

type UploadFileDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function UploadFileDialog({
  open,
  onOpenChange,
}: UploadFileDialogProps) {
  const { t } = useTranslation()
  const fileInputRef = useRef<HTMLInputElement>(null)
  const uploadFile = useUploadFile()

  const [file, setFile] = useState<File | null>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    if (open) return
    // 关闭后清空选择，避免下次打开还留着上一份
    setFile(null)
    setError('')
    if (fileInputRef.current) fileInputRef.current.value = ''
  }, [open])

  const handleSelect = (selected: File | undefined) => {
    setError('')
    if (!selected) return
    if (selected.size > MAX_FILE_BYTES) {
      setError(t('File must be 200MB or smaller'))
      setFile(null)
      return
    }
    if (selected.size === 0) {
      setError(t('File is empty'))
      setFile(null)
      return
    }
    setFile(selected)
  }

  const handleUpload = async () => {
    if (!file) return
    try {
      const res = await uploadFile.mutateAsync(file)
      if (res.success) {
        onOpenChange(false)
      } else {
        setError(res.message || t('Upload failed'))
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : t('Upload failed'))
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader>
          <DialogTitle>{t('Upload file')}</DialogTitle>
          <DialogDescription>
            {t(
              'Any file type is accepted (up to 200MB). Downloads require signing in.'
            )}
          </DialogDescription>
        </DialogHeader>

        <div className='space-y-3'>
          <input
            ref={fileInputRef}
            type='file'
            className='hidden'
            onChange={(event) => handleSelect(event.target.files?.[0])}
          />
          <Button
            type='button'
            variant='outline'
            className='w-full justify-start gap-2'
            onClick={() => fileInputRef.current?.click()}
          >
            <Upload className='size-4' aria-hidden='true' />
            {file ? t('Choose another file') : t('Choose a file')}
          </Button>

          {file ? (
            <p className='text-muted-foreground truncate text-xs'>
              {file.name} · {formatBytes(file.size)}
            </p>
          ) : null}

          {error ? <p className='text-destructive text-xs'>{error}</p> : null}
        </div>

        <DialogFooter>
          <DialogClose render={<Button type='button' variant='outline' />}>
            {t('Cancel')}
          </DialogClose>
          <Button
            type='button'
            onClick={handleUpload}
            disabled={!file || uploadFile.isPending}
          >
            {uploadFile.isPending ? t('Uploading...') : t('Upload')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
