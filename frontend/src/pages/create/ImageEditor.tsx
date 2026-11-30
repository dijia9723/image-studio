import { useEffect, useRef, useState, type CSSProperties, type PointerEvent as ReactPointerEvent } from 'react'
import {
  CopyPlus,
  Crop,
  Download,
  FlipHorizontal2,
  FlipVertical2,
  Loader2,
  RotateCcw,
  RotateCw,
  Save,
  Undo2,
} from 'lucide-react'
import { toast } from 'sonner'
import { bumpImageVersion, endpoints, imageFileUrl, type ImageRecord } from '@/api'
import ConfirmDialog from '@/components/ConfirmDialog'
import ExportDialog from '@/components/ExportDialog'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import CanvasViewport from './CanvasViewport'

type CropRect = { x: number; y: number; w: number; h: number }
type Corner = 'nw' | 'ne' | 'sw' | 'se'
type DragMode = 'move' | Corner

const FULL_CROP: CropRect = { x: 0, y: 0, w: 1, h: 1 }
const MIN_SIZE = 16
const PADDING = 24

const PRESETS: { key: string; label: string; ratio?: number }[] = [
  { key: 'free', label: '自由' },
  { key: 'original', label: '原图' },
  { key: '1:1', label: '1:1', ratio: 1 },
  { key: '4:3', label: '4:3', ratio: 4 / 3 },
  { key: '3:4', label: '3:4', ratio: 3 / 4 },
  { key: '16:9', label: '16:9', ratio: 16 / 9 },
  { key: '9:16', label: '9:16', ratio: 9 / 16 },
]

function clamp(value: number, min: number, max: number) {
  return Math.min(max, Math.max(min, value))
}

function mimeFor(format?: string) {
  switch ((format ?? '').toLowerCase()) {
    case 'jpg':
    case 'jpeg':
      return 'image/jpeg'
    case 'webp':
      return 'image/webp'
    default:
      return 'image/png'
  }
}

function extensionFor(format?: string) {
  const value = (format ?? '').toLowerCase()
  return value === 'webp' ? 'webp' : value === 'jpg' || value === 'jpeg' ? 'jpg' : 'png'
}

function baseName(name?: string) {
  const value = (name ?? '').split(/[\\/]/).pop() ?? ''
  const dot = value.lastIndexOf('.')
  return (dot > 0 ? value.slice(0, dot) : value) || 'image'
}

// fitRatio 计算居中的、满足像素宽高比的归一化选区。
function fitRatio(ratio: number, fullW: number, fullH: number): CropRect {
  const aspect = fullW / fullH
  let w = 1
  let h = 1
  if (ratio >= aspect) h = aspect / ratio
  else w = ratio / aspect
  return { x: (1 - w) / 2, y: (1 - h) / 2, w, h }
}

// resizeCrop 按拖动的角与是否锁定比例计算新的归一化选区。
function resizeCrop(start: CropRect, mode: DragMode, dx: number, dy: number, ratio: number | null, width: number, height: number): CropRect {
  if (mode === 'move') {
    return {
      ...start,
      x: clamp(start.x + dx / width, 0, 1 - start.w),
      y: clamp(start.y + dy / height, 0, 1 - start.h),
    }
  }
  const left = start.x * width
  const top = start.y * height
  const right = (start.x + start.w) * width
  const bottom = (start.y + start.h) * height
  const signX = mode === 'se' || mode === 'ne' ? 1 : -1
  const signY = mode === 'se' || mode === 'sw' ? 1 : -1
  const anchorX = signX > 0 ? left : right
  const anchorY = signY > 0 ? top : bottom
  const maxW = signX > 0 ? width - anchorX : anchorX
  const maxH = signY > 0 ? height - anchorY : anchorY
  const minW = Math.min(maxW, MIN_SIZE)
  const minH = Math.min(maxH, MIN_SIZE)
  let w = clamp(start.w * width + signX * dx, minW, maxW)
  let h = clamp(start.h * height + signY * dy, minH, maxH)
  if (ratio) {
    h = w / ratio
    if (h < minH) {
      h = minH
      w = h * ratio
    }
    if (h > maxH) {
      h = maxH
      w = h * ratio
    }
    if (w > maxW) {
      w = maxW
      h = w / ratio
    }
  }
  return {
    x: (signX > 0 ? anchorX : anchorX - w) / width,
    y: (signY > 0 ? anchorY : anchorY - h) / height,
    w: w / width,
    h: h / height,
  }
}

export function ImagePreviewActions({ onExport, onAddToCanvas, onOverwrite, disabled, overwriteDisabled }: {
  onExport: () => void
  onAddToCanvas: () => void
  onOverwrite?: () => void
  disabled?: boolean
  overwriteDisabled?: boolean
}) {
  return <div className="ml-auto flex flex-wrap items-center justify-end gap-1.5">
    <Button type="button" variant="outline" size="sm" disabled={disabled} onClick={onExport}>
      <Download aria-hidden="true" />导出
    </Button>
    <Button type="button" variant="secondary" size="sm" disabled={disabled} onClick={onAddToCanvas}>
      <CopyPlus aria-hidden="true" />添加到画布
    </Button>
    <Button type="button" size="sm" disabled={disabled || !onOverwrite || overwriteDisabled} onClick={onOverwrite}>
      <Save aria-hidden="true" />覆盖原图
    </Button>
  </div>
}

export default function ImageEditor({ imageId, fileName, format, onAddToCanvas, onSaved }: {
  imageId: number
  fileName?: string
  format?: string
  onAddToCanvas: (file: File) => Promise<void>
  onSaved: (record: ImageRecord) => void
}) {
  const frameRef = useRef<HTMLDivElement>(null)
  const boxRef = useRef<HTMLDivElement>(null)
  const dragCleanup = useRef<(() => void) | null>(null)
  const [source, setSource] = useState<{ url: string; image: HTMLImageElement; blob: Blob } | null>(null)
  const [loadError, setLoadError] = useState('')
  const [frame, setFrame] = useState({ width: 0, height: 0 })
  const [rotation, setRotation] = useState(0)
  const [flipH, setFlipH] = useState(false)
  const [flipV, setFlipV] = useState(false)
  const [crop, setCrop] = useState<CropRect>(FULL_CROP)
  const [preset, setPreset] = useState('free')
  const [busy, setBusy] = useState(false)
  const [exportOpen, setExportOpen] = useState(false)
  const [confirming, setConfirming] = useState(false)

  useEffect(() => {
    const controller = new AbortController()
    let url = ''
    setSource(null)
    setLoadError('')
    fetch(imageFileUrl(imageId), { signal: controller.signal })
      .then((response) => {
        if (!response.ok) throw new Error('无法读取图片')
        return response.blob()
      })
      .then((blob) => new Promise<void>((resolve, reject) => {
        url = URL.createObjectURL(blob)
        const image = new Image()
        image.onload = () => {
          if (!controller.signal.aborted) setSource({ url, image, blob })
          resolve()
        }
        image.onerror = () => reject(new Error('图片解析失败'))
        image.src = url
      }))
      .catch((error) => {
        if (!controller.signal.aborted) setLoadError(error instanceof Error ? error.message : '无法读取图片')
      })
    return () => {
      controller.abort()
      if (url) URL.revokeObjectURL(url)
    }
  }, [imageId])

  useEffect(() => {
    const node = frameRef.current
    if (!node) return
    const measure = () => setFrame({ width: node.clientWidth, height: node.clientHeight })
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(node)
    return () => observer.disconnect()
  }, [])

  useEffect(() => () => dragCleanup.current?.(), [])

  const naturalWidth = source?.image.naturalWidth ?? 0
  const naturalHeight = source?.image.naturalHeight ?? 0
  const rotated = rotation % 180 !== 0
  const fullWidth = rotated ? naturalHeight : naturalWidth
  const fullHeight = rotated ? naturalWidth : naturalHeight
  const scale = fullWidth > 0 && fullHeight > 0 && frame.width > 0 && frame.height > 0
    ? Math.min(Math.max(1, frame.width - PADDING * 2) / fullWidth, Math.max(1, frame.height - PADDING * 2) / fullHeight)
    : 0
  const boxWidth = fullWidth * scale
  const boxHeight = fullHeight * scale
  const activeRatio = preset === 'free' ? null
    : preset === 'original' ? fullWidth / fullHeight
      : PRESETS.find((item) => item.key === preset)?.ratio ?? null
  const hasChanges = rotation !== 0 || flipH || flipV || crop.x > 0.001 || crop.y > 0.001 || crop.w < 0.999 || crop.h < 0.999

  function rotate(delta: number) {
    setRotation((current) => (current + delta + 360) % 360)
    setCrop(FULL_CROP)
    setPreset('free')
  }

  function flip(horizontal: boolean) {
    if (horizontal) {
      setFlipH((current) => !current)
      setCrop((current) => ({ ...current, x: 1 - current.x - current.w }))
    } else {
      setFlipV((current) => !current)
      setCrop((current) => ({ ...current, y: 1 - current.y - current.h }))
    }
  }

  function reset() {
    setRotation(0)
    setFlipH(false)
    setFlipV(false)
    setCrop(FULL_CROP)
    setPreset('free')
  }

  function choosePreset(key: string) {
    setPreset(key)
    if (key === 'free') return
    const ratio = key === 'original' ? fullWidth / fullHeight
      : PRESETS.find((item) => item.key === key)?.ratio
    if (ratio) setCrop(fitRatio(ratio, fullWidth, fullHeight))
  }

  function startDrag(mode: DragMode) {
    return (event: ReactPointerEvent) => {
      if (!source || busy) return
      event.preventDefault()
      event.stopPropagation()
      const startX = event.clientX
      const startY = event.clientY
      const startCrop = crop
      // 画布可以缩放，按当前实际显示尺寸换算才与指针移动一致。
      const box = boxRef.current?.getBoundingClientRect()
      if (!box || box.width <= 0 || box.height <= 0) return
      const move = (pointer: PointerEvent) => {
        setCrop(resizeCrop(startCrop, mode, pointer.clientX - startX, pointer.clientY - startY, activeRatio, box.width, box.height))
      }
      const finish = () => {
        window.removeEventListener('pointermove', move)
        window.removeEventListener('pointerup', finish)
        window.removeEventListener('pointercancel', finish)
        dragCleanup.current = null
      }
      dragCleanup.current?.()
      dragCleanup.current = finish
      window.addEventListener('pointermove', move)
      window.addEventListener('pointerup', finish)
      window.addEventListener('pointercancel', finish)
    }
  }

  async function renderEditedFile(outputFormat = extensionFor(format)) {
    const image = source?.image
    if (!image || fullWidth <= 0 || fullHeight <= 0) throw new Error('图片尚未加载')
    const canvas = document.createElement('canvas')
    canvas.width = fullWidth
    canvas.height = fullHeight
    const context = canvas.getContext('2d')
    if (!context) throw new Error('当前环境不支持图片处理')
    context.save()
    context.translate(fullWidth / 2, fullHeight / 2)
    context.rotate((rotation * Math.PI) / 180)
    context.scale(flipH ? -1 : 1, flipV ? -1 : 1)
    context.drawImage(image, -naturalWidth / 2, -naturalHeight / 2, naturalWidth, naturalHeight)
    context.restore()

    const cropWidth = Math.max(1, Math.round(crop.w * fullWidth))
    const cropHeight = Math.max(1, Math.round(crop.h * fullHeight))
    const cropX = clamp(Math.round(crop.x * fullWidth), 0, fullWidth - cropWidth)
    const cropY = clamp(Math.round(crop.y * fullHeight), 0, fullHeight - cropHeight)
    const output = document.createElement('canvas')
    output.width = cropWidth
    output.height = cropHeight
    const outputContext = output.getContext('2d')
    if (!outputContext) throw new Error('当前环境不支持图片处理')
    outputContext.drawImage(canvas, cropX, cropY, cropWidth, cropHeight, 0, 0, cropWidth, cropHeight)
    const blob = await new Promise<Blob | null>((resolve) => output.toBlob(resolve, mimeFor(outputFormat), 0.92))
    if (!blob) throw new Error('导出图片失败')
    const extension = extensionFor(blob.type.split('/')[1])
    return new File([blob], `${baseName(fileName)}-编辑.${extension}`, { type: blob.type })
  }

  async function save(mode: 'add' | 'overwrite') {
    if (busy || !source) return
    setBusy(true)
    try {
      const file = hasChanges ? await renderEditedFile() : new File([source.blob], fileName || `image-${imageId}.${extensionFor(format)}`, { type: source.blob.type })
      if (mode === 'add') {
        await onAddToCanvas(file)
      } else {
        const record = await endpoints.images.replace(imageId, file)
        bumpImageVersion(imageId)
        toast.success('已覆盖原图')
        onSaved(record)
      }
    } catch (error) {
      toast.error(mode === 'add' ? '添加到画布失败' : '覆盖失败', { description: error instanceof Error ? error.message : '请重试' })
    } finally {
      setBusy(false)
    }
  }

  const cropStyle = {
    left: crop.x * boxWidth,
    top: crop.y * boxHeight,
    width: crop.w * boxWidth,
    height: crop.h * boxHeight,
    boxShadow: '0 0 0 9999px rgba(0, 0, 0, 0.55)',
  } as CSSProperties
  // 未裁剪时让图片区域可拖动画布，只有四角控制点拦截指针。
  const fullCrop = crop.w >= 0.999 && crop.h >= 0.999

  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col bg-black/30">
      <div ref={frameRef} className="relative flex min-h-0 flex-1 flex-col">
        {!source ? (
          loadError
            ? <div className="grid size-full place-items-center text-xs text-muted-foreground">{loadError}</div>
            : <div className="grid size-full place-items-center gap-2 text-xs text-muted-foreground">
              <Loader2 size={18} className="animate-spin" aria-hidden="true" />正在加载图片…
            </div>
        ) : (
          <CanvasViewport canZoom>
            {scale > 0 && <div ref={boxRef} className="relative mx-auto overflow-hidden" style={{ width: boxWidth, height: boxHeight }}>
              <img
                src={source.url}
                alt=""
                draggable={false}
                className="pointer-events-none absolute top-1/2 left-1/2 max-w-none select-none"
                style={{
                  width: naturalWidth * scale,
                  height: naturalHeight * scale,
                  transform: `translate(-50%, -50%) rotate(${rotation}deg) scale(${flipH ? -1 : 1}, ${flipV ? -1 : 1})`,
                }}
              />
              <div
                role="presentation"
                data-canvas-interactive=""
                onPointerDown={startDrag('move')}
                className={cn('absolute border border-white/90', fullCrop ? 'pointer-events-none' : 'cursor-move')}
                style={cropStyle}
              >
                <div className="pointer-events-none absolute inset-0 grid grid-cols-3 grid-rows-3" aria-hidden="true">
                  {Array.from({ length: 9 }, (_, index) => <span key={index} className="border border-white/20" />)}
                </div>
                {(['nw', 'ne', 'sw', 'se'] as const).map((corner) => (
                  <span
                    key={corner}
                    role="presentation"
                    data-canvas-interactive=""
                    onPointerDown={startDrag(corner)}
                    className={cn('pointer-events-auto absolute size-3 rounded-sm border border-white bg-white/90',
                      corner === 'nw' && '-top-1.5 -left-1.5 cursor-nwse-resize',
                      corner === 'ne' && '-top-1.5 -right-1.5 cursor-nesw-resize',
                      corner === 'sw' && '-bottom-1.5 -left-1.5 cursor-nesw-resize',
                      corner === 'se' && '-right-1.5 -bottom-1.5 cursor-nwse-resize')}
                  />
                ))}
              </div>
            </div>}
          </CanvasViewport>
        )}
        {busy && <div className="absolute inset-0 grid place-items-center bg-black/40 text-xs text-foreground">
          <span className="inline-flex items-center gap-2 rounded-md bg-card/90 px-3 py-2 shadow-lg">
            <Loader2 size={14} className="animate-spin" aria-hidden="true" />正在处理…
          </span>
        </div>}
      </div>

      <div className="flex shrink-0 flex-wrap items-center gap-2 border-t border-border bg-card px-3 py-2">
        <div className="flex items-center gap-0.5 rounded-lg border border-border p-0.5">
          <Button type="button" variant="ghost" size="icon-sm" title="向左旋转" aria-label="向左旋转" disabled={!!busy} onClick={() => rotate(-90)}>
            <RotateCcw aria-hidden="true" />
          </Button>
          <Button type="button" variant="ghost" size="icon-sm" title="向右旋转" aria-label="向右旋转" disabled={!!busy} onClick={() => rotate(90)}>
            <RotateCw aria-hidden="true" />
          </Button>
          <Button type="button" variant="ghost" size="icon-sm" title="水平翻转" aria-label="水平翻转" disabled={!!busy} onClick={() => flip(true)}>
            <FlipHorizontal2 aria-hidden="true" />
          </Button>
          <Button type="button" variant="ghost" size="icon-sm" title="垂直翻转" aria-label="垂直翻转" disabled={!!busy} onClick={() => flip(false)}>
            <FlipVertical2 aria-hidden="true" />
          </Button>
          <Button type="button" variant="ghost" size="icon-sm" title="重置" aria-label="重置" disabled={!!busy || !hasChanges} onClick={reset}>
            <Undo2 aria-hidden="true" />
          </Button>
        </div>
        <div className="flex flex-wrap items-center gap-1">
          <span className="inline-flex items-center gap-1 text-[11px] text-muted-foreground"><Crop size={13} aria-hidden="true" />比例</span>
          {PRESETS.map((item) => (
            <Button key={item.key} type="button" variant={preset === item.key ? 'secondary' : 'ghost'} size="sm"
              className="h-7 px-2 text-[11px]" disabled={!!busy} onClick={() => choosePreset(item.key)}>
              {item.label}
            </Button>
          ))}
        </div>
        <ImagePreviewActions
          disabled={busy || !source}
          overwriteDisabled={!hasChanges}
          onExport={() => setExportOpen(true)}
          onAddToCanvas={() => void save('add')}
          onOverwrite={() => setConfirming(true)}
        />
      </div>

      <ExportDialog open={exportOpen} imageId={imageId} fileName={fileName} onOpenChange={setExportOpen}
        editedSource={hasChanges ? { format: extensionFor(format), render: () => renderEditedFile('png') } : undefined} />
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title="覆盖原图"
        description="将用当前裁剪、旋转和翻转后的结果替换原图文件，此操作不可恢复。"
        confirmText="覆盖"
        destructive
        onConfirm={() => { setConfirming(false); void save('overwrite') }}
      />
    </div>
  )
}
