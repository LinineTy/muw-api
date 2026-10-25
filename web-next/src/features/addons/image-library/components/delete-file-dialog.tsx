// @muw-owned
import { Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'

import { useDeleteFile } from '../hooks/use-images'

type DeleteFileDialogProps = {
  fileId: number
  name: string
}

export function DeleteFileDialog({ fileId, name }: DeleteFileDialogProps) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const deleteFile = useDeleteFile()

  return (
    <>
      <Button
        type='button'
        variant='ghost'
        size='icon-sm'
        className='text-destructive hover:text-destructive'
        onClick={() => setOpen(true)}
        aria-label={t('Delete file')}
        title={t('Delete file')}
      >
        <Trash2 className='size-4' aria-hidden='true' />
      </Button>
      <AlertDialog open={open} onOpenChange={setOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('Delete file')}</AlertDialogTitle>
            <AlertDialogDescription className='[overflow-wrap:anywhere]'>
              {t('Are you sure you want to delete "{{name}}"?', { name })}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('Cancel')}</AlertDialogCancel>
            <AlertDialogAction
              variant='destructive'
              onClick={() => {
                setOpen(false)
                deleteFile.mutate(fileId)
              }}
              disabled={deleteFile.isPending}
            >
              {t('Delete')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
