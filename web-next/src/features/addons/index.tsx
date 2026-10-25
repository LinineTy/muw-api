// @muw-owned
import { Upload } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

import { FileRow } from './image-library/components/file-row'
import { ImageCard } from './image-library/components/image-card'
import { UploadFileDialog } from './image-library/components/upload-file-dialog'
import { UploadImageDialog } from './image-library/components/upload-image-dialog'
import { useFiles, useImages } from './image-library/hooks/use-images'

function ImageLibrary() {
  const { t } = useTranslation()
  const { data: images, isLoading, isError, error } = useImages()

  if (isLoading) {
    return (
      <div className='grid grid-cols-2 gap-3 @md/content:grid-cols-3 @xl/content:grid-cols-4'>
        {[0, 1, 2, 3, 4, 5, 6, 7].map((index) => (
          <Skeleton key={index} className='aspect-[4/3] w-full rounded-lg' />
        ))}
      </div>
    )
  }

  if (isError) {
    return <p className='text-destructive text-xs'>{error?.message}</p>
  }

  if (!images || images.length === 0) {
    return <p className='text-muted-foreground text-xs'>{t('No media yet')}</p>
  }

  return (
    <div className='grid grid-cols-2 gap-3 @md/content:grid-cols-3 @xl/content:grid-cols-4'>
      {images.map((image) => (
        <ImageCard key={image.id} image={image} />
      ))}
    </div>
  )
}

function FileLibrary() {
  const { t } = useTranslation()
  const { data: files, isLoading, isError, error } = useFiles()

  if (isLoading) {
    return (
      <div className='space-y-2'>
        {[0, 1, 2].map((index) => (
          <Skeleton key={index} className='h-12 w-full rounded-lg' />
        ))}
      </div>
    )
  }

  if (isError) {
    return <p className='text-destructive text-xs'>{error?.message}</p>
  }

  if (!files || files.length === 0) {
    return <p className='text-muted-foreground text-xs'>{t('No files yet')}</p>
  }

  return (
    <Card size='sm' className='gap-0 overflow-hidden py-0'>
      <div className='divide-border divide-y'>
        {files.map((file) => (
          <FileRow key={file.id} file={file} />
        ))}
      </div>
    </Card>
  )
}

/**
 * 附件库（原图床）：
 * - 媒体区：图片/视频，内容校验与公开访问与原来完全一样；
 * - 文件区：任意文件，不校验内容，落在私有目录，只有登录后才能下载。
 */
export function AddonsPage() {
  const { t } = useTranslation()
  const [tab, setTab] = useState<'media' | 'files'>('media')
  const [showUploadImage, setShowUploadImage] = useState(false)
  const [showUploadFile, setShowUploadFile] = useState(false)

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        <span className='inline-flex min-w-0 items-center gap-2'>
          <span className='truncate'>{t('Attachment Library')}</span>
          <Badge variant='outline' className='shrink-0'>
            Root
          </Badge>
        </span>
      </SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button
          type='button'
          size='sm'
          onClick={() =>
            tab === 'media' ? setShowUploadImage(true) : setShowUploadFile(true)
          }
        >
          <Upload
            data-icon='inline-start'
            className='size-4'
            aria-hidden='true'
          />
          {tab === 'media' ? t('Upload') : t('Upload file')}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <Tabs
          value={tab}
          onValueChange={(value) => setTab(value as 'media' | 'files')}
          className='space-y-4'
        >
          <TabsList>
            <TabsTrigger value='media'>{t('Media')}</TabsTrigger>
            <TabsTrigger value='files'>{t('Files')}</TabsTrigger>
          </TabsList>

          <TabsContent value='media' className='space-y-4'>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Upload images or videos to reference them in themes. Copy the absolute URL and paste it into your theme HTML.'
              )}
            </p>
            <ImageLibrary />
          </TabsContent>

          <TabsContent value='files' className='space-y-4'>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Any file type, up to 200MB. Unlike media, these files are not publicly reachable: downloading requires signing in.'
              )}
            </p>
            <FileLibrary />
          </TabsContent>
        </Tabs>

        <UploadImageDialog
          open={showUploadImage}
          onOpenChange={setShowUploadImage}
        />
        <UploadFileDialog
          open={showUploadFile}
          onOpenChange={setShowUploadFile}
        />
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
