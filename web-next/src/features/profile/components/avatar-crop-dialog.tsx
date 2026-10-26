// @muw-owned
import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Slider } from '@/components/ui/slider'

const VIEW_SIZE = 288
const OUTPUT_SIZE = 512
const MIN_ZOOM = 1
const MAX_ZOOM = 4

type AvatarCropDialogProps = {
  open: boolean
  file: File | null
  busy?: boolean
  onCancel: () => void
  onConfirm: (blob: Blob) => void
}

type CropState = {
  zoom: number
  offsetX: number
  offsetY: number
}

/**
 * 头像裁剪：选完图先进这里，拖动/缩放取景，点「确认」才真正上传。
 * 取消就是把这张图和取景一起丢掉 —— 后悔还来得及。
 *
 * 输出 512×512：PNG 源保透明出 PNG，其余一律 JPEG（体积小得多）。
 * GIF 动图裁一刀就变静态图，所以这个对话框对 GIF 不做裁剪，点确认即原图上传。
 */
export function AvatarCropDialog({
  open,
  file,
  busy = false,
  onCancel,
  onConfirm,
}: AvatarCropDialogProps) {
  const { t } = useTranslation()
  const canvasRef = useRef<HTMLCanvasElement>(null)
  const imageRef = useRef<HTMLImageElement | null>(null)
  const dragRef = useRef<{ x: number; y: number } | null>(null)
  const isGif = file?.type === 'image/gif'
  const [ready, setReady] = useState(false)
  const [crop, setCrop] = useState<CropState>({
    zoom: 1,
    offsetX: 0,
    offsetY: 0,
  })

  // 换图时重新加载并复位取景。
  useEffect(() => {
    if (!open || !file) return
    setReady(false)
    setCrop({ zoom: 1, offsetX: 0, offsetY: 0 })
    const objectUrl = URL.createObjectURL(file)
    const img = new Image()
    img.onload = () => {
      imageRef.current = img
      setReady(true)
    }
    img.src = objectUrl
    return () => {
      URL.revokeObjectURL(objectUrl)
      imageRef.current = null
    }
  }, [open, file])

  const clampOffsets = useCallback((next: CropState) => {
    const img = imageRef.current
    if (!img) return next
    const scale = coverScale(img, VIEW_SIZE) * next.zoom
    const maxX = Math.max(0, (img.naturalWidth * scale - VIEW_SIZE) / 2)
    const maxY = Math.max(0, (img.naturalHeight * scale - VIEW_SIZE) / 2)
    return {
      zoom: next.zoom,
      offsetX: Math.min(maxX, Math.max(-maxX, next.offsetX)),
      offsetY: Math.min(maxY, Math.max(-maxY, next.offsetY)),
    }
  }, [])

  // 重画取景框
  useEffect(() => {
    const canvas = canvasRef.current
    const img = imageRef.current
    if (!canvas || !img || !ready) return
    const dpr = Math.min(2, window.devicePixelRatio || 1)
    canvas.width = VIEW_SIZE * dpr
    canvas.height = VIEW_SIZE * dpr
    const ctx = canvas.getContext('2d')
    if (!ctx) return
    ctx.setTransform(1, 0, 0, 1, 0, 0)
    ctx.clearRect(0, 0, canvas.width, canvas.height)
    drawCrop(ctx, img, crop, VIEW_SIZE, dpr)
  }, [crop, ready])

  const handlePointerDown = (event: React.PointerEvent<HTMLCanvasElement>) => {
    event.currentTarget.setPointerCapture(event.pointerId)
    dragRef.current = { x: event.clientX, y: event.clientY }
  }

  const handlePointerMove = (event: React.PointerEvent<HTMLCanvasElement>) => {
    const start = dragRef.current
    if (!start) return
    const dx = event.clientX - start.x
    const dy = event.clientY - start.y
    dragRef.current = { x: event.clientX, y: event.clientY }
    setCrop((prev) =>
      clampOffsets({
        ...prev,
        offsetX: prev.offsetX + dx,
        offsetY: prev.offsetY + dy,
      })
    )
  }

  const handlePointerUp = () => {
    dragRef.current = null
  }

  const handleWheel = (event: React.WheelEvent<HTMLCanvasElement>) => {
    event.preventDefault()
    const delta = event.deltaY < 0 ? 0.12 : -0.12
    setCrop((prev) =>
      clampOffsets({
        ...prev,
        zoom: Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, prev.zoom + delta)),
      })
    )
  }

  const handleConfirm = () => {
    // GIF 动图裁一刀就变静态图了，这里只做「确认」，原图原样上传。
    if (isGif && file) {
      onConfirm(file)
      return
    }
    const img = imageRef.current
    if (!img) return
    const canvas = document.createElement('canvas')
    canvas.width = OUTPUT_SIZE
    canvas.height = OUTPUT_SIZE
    const ctx = canvas.getContext('2d')
    if (!ctx) return
    drawCrop(ctx, img, crop, OUTPUT_SIZE, 1)
    const keepAlpha = file?.type === 'image/png'
    canvas.toBlob(
      (blob) => {
        if (blob) onConfirm(blob)
      },
      keepAlpha ? 'image/png' : 'image/jpeg',
      0.92
    )
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next && !busy) onCancel()
      }}
    >
      <DialogContent className='sm:max-w-md'>
        <DialogHeader>
          <DialogTitle>{t('Adjust avatar')}</DialogTitle>
          <DialogDescription>
            {isGif
              ? t(
                  'GIF avatars are uploaded as-is; cropping would flatten them.'
                )
              : t('Drag to reposition, scroll or use the slider to zoom.')}
          </DialogDescription>
        </DialogHeader>

        <div className='flex flex-col items-center gap-4'>
          <div className='bg-muted relative size-72 overflow-hidden rounded-2xl'>
            <canvas
              ref={canvasRef}
              style={{ width: VIEW_SIZE, height: VIEW_SIZE }}
              className={`size-72 touch-none ${isGif ? 'cursor-default' : 'cursor-grab active:cursor-grabbing'}`}
              onPointerDown={handlePointerDown}
              onPointerMove={handlePointerMove}
              onPointerUp={handlePointerUp}
              onPointerCancel={handlePointerUp}
              onWheel={handleWheel}
            />
            {/* 圆形取景提示：头像按圆/圆角方形展示，裁成正方形最稳妥 */}
            <div className='pointer-events-none absolute inset-0 rounded-2xl ring-1 ring-black/10 ring-inset' />
          </div>

          <div
            className={`flex w-full items-center gap-3 ${isGif ? 'invisible' : ''}`}
          >
            <span className='text-muted-foreground text-xs'>{t('Zoom')}</span>
            <Slider
              value={[crop.zoom]}
              min={MIN_ZOOM}
              max={MAX_ZOOM}
              step={0.01}
              disabled={!ready}
              onValueChange={(value) => {
                const next = Array.isArray(value) ? value[0] : value
                setCrop((prev) => clampOffsets({ ...prev, zoom: next }))
              }}
              className='flex-1'
            />
          </div>
        </div>

        <DialogFooter>
          <Button
            type='button'
            variant='outline'
            onClick={onCancel}
            disabled={busy}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='button'
            onClick={handleConfirm}
            disabled={!ready || busy}
          >
            {busy ? t('Saving...') : t('Confirm')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

/** 让图片刚好盖满方形视口的缩放比 */
function coverScale(img: HTMLImageElement, viewSize: number): number {
  return Math.max(viewSize / img.naturalWidth, viewSize / img.naturalHeight)
}

/**
 * 把「取景框里看到的那一块」画到目标画布上。
 * size 是目标边长（视口或导出尺寸），dpr 只影响绘制精度，不影响取景。
 */
function drawCrop(
  ctx: CanvasRenderingContext2D,
  img: HTMLImageElement,
  crop: CropState,
  size: number,
  dpr: number
) {
  const scale = coverScale(img, VIEW_SIZE) * crop.zoom
  // 取景框在图片坐标系里的边长（视口与导出用同一比例，故与 size 无关）
  const side = VIEW_SIZE / scale
  const centerX = img.naturalWidth / 2 - crop.offsetX / scale
  const centerY = img.naturalHeight / 2 - crop.offsetY / scale
  const sx = centerX - side / 2
  const sy = centerY - side / 2
  ctx.save()
  ctx.setTransform(1, 0, 0, 1, 0, 0)
  ctx.clearRect(0, 0, size * dpr, size * dpr)
  ctx.scale(dpr, dpr)
  ctx.imageSmoothingQuality = 'high'
  ctx.drawImage(img, sx, sy, side, side, 0, 0, size, size)
  ctx.restore()
}
