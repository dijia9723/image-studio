import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import * as DropdownMenu from '@radix-ui/react-dropdown-menu'
import { Crop, Eye, FlipHorizontal2, FlipVertical2, Info, Loader2, Move, Redo2, RotateCcw, RotateCw, Scaling, SlidersHorizontal, Undo2 } from 'lucide-react'
import { toast } from 'sonner'
import { bumpImageVersion, endpoints, imageFileUrl, type ImageRecord } from '@/api'
import ConfirmDialog from '@/components/ConfirmDialog'
import ExportDialog from '@/components/ExportDialog'
import ImageContextMenu from '@/components/ImageContextMenu'
import { ImageLoading } from '@/components/LoadingImage'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import CanvasViewport from './CanvasViewport'
import ImageCropOverlay from './ImageCropOverlay'
import { AdjustmentControls, ResizeControls } from './ImageEditControls'
import ImagePreviewActions, { previewMenuClass, previewMenuItemClass } from './ImagePreviewActions'
import ImagePreviewInspector from './ImagePreviewInspector'
import {
  adjustmentFilter, cropPixels, DEFAULT_ADJUSTMENTS, drawEditedImage, equalCrop, fitCrop, FULL_CROP, MAX_OUTPUT_PIXELS, rotateCrop,
  type Adjustments, type CropRect, type Size,
} from './imageEdits'

type Tool = 'pan' | 'crop' | 'resize' | 'adjust'
type CropRatio = number | 'original' | null
type Edit = {
  rotation: number
  flipX: boolean
  flipY: boolean
  crop: CropRect
  ratio: CropRatio
  scale: Size
  adjustments: Adjustments
}

const INITIAL_EDIT: Edit = {
  rotation: 0, flipX: false, flipY: false, crop: FULL_CROP, ratio: null,
  scale: { width: 1, height: 1 }, adjustments: DEFAULT_ADJUSTMENTS,
}

const tools = [
  { id: 'pan', label: '平移', icon: Move }, { id: 'crop', label: '裁剪', icon: Crop },
  { id: 'resize', label: '尺寸', icon: Scaling }, { id: 'adjust', label: '调整', icon: SlidersHorizontal },
] as const

const ratios: { label: string; ratio: CropRatio }[] = [
  { label: '自由', ratio: null }, { label: '原比例', ratio: 'original' }, { label: '1:1', ratio: 1 },
  { label: '3:2', ratio: 3 / 2 }, { label: '2:3', ratio: 2 / 3 }, { label: '4:3', ratio: 4 / 3 }, { label: '3:4', ratio: 3 / 4 },
  { label: '16:9', ratio: 16 / 9 }, { label: '9:16', ratio: 9 / 16 },
]

function outputExtension(format?: string) {
  const value = format?.toLowerCase()
  return value === 'webp' ? 'webp' : value === 'jpg' || value === 'jpeg' ? 'jpg' : 'png'
}

function sameEdit(a: Edit, b: Edit) {
  return a.rotation === b.rotation && a.flipX === b.flipX && a.flipY === b.flipY && a.ratio === b.ratio &&
    a.scale.width === b.scale.width && a.scale.height === b.scale.height && equalCrop(a.crop, b.crop) &&
    a.adjustments.brightness === b.adjustments.brightness && a.adjustments.contrast === b.adjustments.contrast &&
    a.adjustments.saturation === b.adjustments.saturation
}

export default function ImageEditor({ imageId, fileName, format, headerActions, information, onAddToCanvas, onDelete, onSaved }: {
  imageId: number
  fileName?: string
  format?: string
  headerActions: HTMLDivElement | null
  information: ReactNode
  onAddToCanvas: (file: File) => Promise<void>
  onDelete: (id: number) => void
  onSaved: (record: ImageRecord) => void
}) {
  const frameRef = useRef<HTMLDivElement>(null)
  const [source, setSource] = useState<{ url: string; image: HTMLImageElement; blob: Blob } | null>(null)
  const [loadError, setLoadError] = useState('')
  const [frame, setFrame] = useState<Size>({ width: 0, height: 0 })
  const [history, setHistory] = useState<{ past: Edit[]; edit: Edit; future: Edit[] }>({ past: [], edit: INITIAL_EDIT, future: [] })
  const [tool, setTool] = useState<Tool>('pan')
  const [showInfo, setShowInfo] = useState(false)
  const [comparing, setComparing] = useState(false)
  const [cropDragging, setCropDragging] = useState(false)
  const [adjustmentDraft, setAdjustmentDraft] = useState<Adjustments | null>(null)
  const [busy, setBusy] = useState(false)
  const [exportOpen, setExportOpen] = useState(false)
  const [confirming, setConfirming] = useState(false)

  useEffect(() => {
    const controller = new AbortController()
    let url = ''
    setSource(null)
    setLoadError('')
    void fetch(imageFileUrl(imageId), { signal: controller.signal })
      .then((response) => {
        if (!response.ok) throw new Error('无法读取图片')
        return response.blob()
      })
      .then(async (blob) => {
        if (controller.signal.aborted) return
        url = URL.createObjectURL(blob)
        const image = new Image()
        image.src = url
        await image.decode()
        if (!controller.signal.aborted) setSource({ url, image, blob })
      })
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
    const measure = () => setFrame((current) => current.width === node.clientWidth && current.height === node.clientHeight
      ? current : { width: node.clientWidth, height: node.clientHeight })
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(node)
    return () => observer.disconnect()
  }, [])

  const { edit, past, future } = history
  const natural = { width: source?.image.naturalWidth ?? 1, height: source?.image.naturalHeight ?? 1 }
  const quarterTurn = edit.rotation % 180 !== 0
  const full = quarterTurn ? { width: natural.height, height: natural.width } : natural
  const pixels = cropPixels(edit.crop, full)
  const output = {
    width: Math.max(1, Math.round(pixels.width * edit.scale.width)),
    height: Math.max(1, Math.round(pixels.height * edit.scale.height)),
  }
  const filter = adjustmentFilter(edit.adjustments)
  const hasChanges = edit.rotation !== 0 || edit.flipX || edit.flipY || pixels.width !== full.width || pixels.height !== full.height ||
    output.width !== pixels.width || output.height !== pixels.height || filter !== 'none'
  const tooLarge = hasChanges && output.width * output.height > MAX_OUTPUT_PIXELS
  const editingDisabled = !source || busy || cropDragging
  const editingCrop = tool === 'crop' && !comparing
  const ratio = edit.ratio === 'original' ? full.width / full.height : edit.ratio

  const shownFull = comparing ? natural : full
  const shown = comparing || editingCrop ? shownFull : output
  const shownCrop = comparing || editingCrop ? { x: 0, y: 0, ...shownFull } : pixels
  const fit = Math.min(Math.max(1, frame.width - 48) / shown.width, Math.max(1, frame.height - 48) / shown.height)
  const previewWidth = shown.width * fit
  const previewHeight = shown.height * fit
  const scaleX = previewWidth / shownCrop.width
  const scaleY = previewHeight / shownCrop.height
  const shownQuarterTurn = !comparing && quarterTurn

  function commit(next: Edit) {
    setAdjustmentDraft(null)
    setComparing(false)
    setHistory((current) => sameEdit(current.edit, next) ? current : { edit: next, past: [...current.past, current.edit], future: [] })
  }

  function undo() {
    setAdjustmentDraft(null)
    setComparing(false)
    setHistory((current) => {
      const previous = current.past.at(-1)
      return previous ? { edit: previous, past: current.past.slice(0, -1), future: [current.edit, ...current.future] } : current
    })
  }

  function redo() {
    setAdjustmentDraft(null)
    setComparing(false)
    setHistory((current) => {
      const next = current.future[0]
      return next ? { edit: next, past: [...current.past, current.edit], future: current.future.slice(1) } : current
    })
  }

  function handleShortcuts(event: KeyboardEvent<HTMLDivElement>) {
    if (event.defaultPrevented || editingDisabled || event.altKey || (!event.ctrlKey && !event.metaKey)) return
    const target = event.target
    if (!(target instanceof HTMLElement) || (!event.currentTarget.contains(target) && !headerActions?.contains(target)) || target.isContentEditable ||
      target.closest('input, textarea, select, [role="menu"]')) return
    const key = event.key.toLowerCase()
    if (key !== 'z' && key !== 'y') return
    event.preventDefault()
    if (key === 'y' || event.shiftKey) redo()
    else undo()
  }

  function selectTool(next: Tool) {
    setAdjustmentDraft(null)
    setComparing(false)
    setShowInfo(false)
    setTool(next)
  }

  function rotate(clockwise: boolean) {
    const nextRatio = typeof edit.ratio === 'number' ? 1 / edit.ratio : edit.ratio
    commit({ ...edit, rotation: (edit.rotation + (clockwise ? 90 : 270)) % 360,
      flipX: edit.flipY, flipY: edit.flipX, crop: rotateCrop(edit.crop, clockwise), ratio: nextRatio,
      scale: { width: edit.scale.height, height: edit.scale.width } })
  }

  function flip(horizontal: boolean) {
    const { crop } = edit
    commit(horizontal
      ? { ...edit, flipX: !edit.flipX, crop: { ...crop, x: 1 - (crop.x + crop.w) } }
      : { ...edit, flipY: !edit.flipY, crop: { ...crop, y: 1 - (crop.y + crop.h) } })
  }

  function chooseRatio(next: CropRatio) {
    const aspect = next === 'original' ? full.width / full.height : next
    commit({ ...edit, ratio: next, crop: aspect === null ? edit.crop : fitCrop(aspect, full) })
  }

  async function renderEditedFile(extension = outputExtension(format)) {
    if (!source) throw new Error('图片尚未加载')
    const canvas = drawEditedImage(source.image, full, pixels, output, edit.rotation, edit.flipX, edit.flipY, filter)
    const mime = extension === 'jpg' ? 'image/jpeg' : `image/${extension}`
    const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, mime, 0.92))
    if (!blob) throw new Error('无法生成编辑后的图片')
    const base = (fileName || `image-${imageId}`).replace(/\.[^.]+$/, '')
    return new File([blob], `${base}-编辑.${outputExtension(blob.type.split('/')[1])}`, { type: blob.type })
  }

  async function save(mode: 'add' | 'overwrite') {
    if (editingDisabled || !source || tooLarge) return
    setBusy(true)
    try {
      const file = hasChanges ? await renderEditedFile() : new File([source.blob], fileName || `image-${imageId}.${outputExtension(format)}`, { type: source.blob.type })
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

  const activeTool = source && tool !== 'pan' ? tool : null
  const toolTitle = { crop: '裁剪', resize: '调整尺寸', adjust: '图片调整' }
  const activePanel = showInfo ? null : activeTool
  const panelTitle = activePanel ? toolTitle[activePanel] : '图片信息'
  const transforms = [
    { label: '向左旋转', icon: RotateCcw, action: () => rotate(false) },
    { label: '向右旋转', icon: RotateCw, action: () => rotate(true) },
    { label: '水平翻转', icon: FlipHorizontal2, action: () => flip(true) },
    { label: '垂直翻转', icon: FlipVertical2, action: () => flip(false) },
  ]

  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col bg-black/30 md:flex-row" onKeyDown={handleShortcuts}>
      {headerActions && createPortal(<>
        <div className="flex items-center gap-0.5" role="group" aria-label="编辑历史">
          <Button type="button" variant="ghost" size="icon-sm" title="撤销 (Ctrl+Z)" aria-label="撤销" disabled={editingDisabled || !past.length} onClick={undo}><Undo2 aria-hidden="true" /></Button>
          <Button type="button" variant="ghost" size="icon-sm" title="重做 (Ctrl+Y)" aria-label="重做" disabled={editingDisabled || !future.length} onClick={redo}><Redo2 aria-hidden="true" /></Button>
          <Button type="button" variant={comparing ? 'secondary' : 'ghost'} size="icon-sm" aria-pressed={comparing}
            aria-label={comparing ? '返回编辑' : '查看原图'} title={comparing ? '返回编辑' : '查看原图'}
            disabled={editingDisabled || !hasChanges} onClick={() => setComparing((current) => !current)}><Eye aria-hidden="true" /></Button>
        </div>
        <Button type="button" variant={showInfo ? 'secondary' : 'ghost'} size="icon-sm" aria-pressed={showInfo}
          className={cn(!activePanel && !showInfo && 'md:hidden')} aria-label="图片信息" title="图片信息"
          disabled={cropDragging} onClick={() => setShowInfo((current) => !current)}><Info aria-hidden="true" /></Button>
        <ImagePreviewActions disabled={editingDisabled} saveDisabled={tooLarge} overwriteDisabled={!hasChanges} resetDisabled={sameEdit(edit, INITIAL_EDIT)}
          onExport={() => setExportOpen(true)} onAddToCanvas={() => void save('add')}
          onOverwrite={() => setConfirming(true)} onReset={() => commit(INITIAL_EDIT)} />
      </>, headerActions)}

      <div className="flex shrink-0 items-center gap-0.5 border-b border-border bg-card px-2 py-1.5 md:w-18 md:flex-col md:border-r md:border-b-0 md:px-1.5 md:py-2"
        role="group" aria-label="图片编辑工具">
        <div className="flex items-center gap-0.5 md:w-full md:flex-col">
          {tools.map(({ id, label, icon: Icon }) => (
            <Button key={id} type="button" variant={tool === id ? 'secondary' : 'ghost'} size="sm" title={label}
              aria-pressed={tool === id} disabled={editingDisabled} onClick={() => selectTool(id)}
              className="gap-1 px-1.5 md:h-auto md:w-full md:flex-col md:gap-1 md:px-0 md:py-2.5">
              <Icon aria-hidden="true" />{label}
            </Button>
          ))}
        </div>
        <div className="mt-2 hidden w-full grid-cols-2 gap-0.5 border-t border-border pt-2 md:grid" role="group" aria-label="旋转与翻转">
          {transforms.map(({ label, icon: Icon, action }) => (
            <Button key={label} type="button" variant="ghost" size="icon-sm" className="size-7"
              aria-label={label} title={label} disabled={editingDisabled} onClick={action}><Icon aria-hidden="true" /></Button>
          ))}
        </div>
        <DropdownMenu.Root modal={false}>
          <DropdownMenu.Trigger asChild>
            <Button type="button" variant="ghost" size="icon-sm" className="ml-auto md:hidden" aria-label="旋转与翻转"
              title="旋转与翻转" disabled={editingDisabled}><RotateCw aria-hidden="true" /></Button>
          </DropdownMenu.Trigger>
          <DropdownMenu.Portal>
            <DropdownMenu.Content align="end" sideOffset={6} collisionPadding={8} className={previewMenuClass} aria-label="旋转与翻转">
              {transforms.map(({ label, icon: Icon, action }) => <DropdownMenu.Item key={label} className={previewMenuItemClass} onSelect={action}>
                <Icon size={14} aria-hidden="true" />{label}
              </DropdownMenu.Item>)}
            </DropdownMenu.Content>
          </DropdownMenu.Portal>
        </DropdownMenu.Root>
      </div>

      <div ref={frameRef} className="relative flex min-h-0 min-w-0 flex-1 flex-col">
        {source ? (
          <CanvasViewport key={`${comparing ? 'original' : editingCrop ? 'crop' : 'result'}:${shown.width}x${shown.height}`}
            canZoom touchPan className="min-h-0" interactionLocked={cropDragging || busy}>
            <ImageContextMenu imageId={imageId} onDelete={onDelete} disabled={busy || cropDragging}>
              <div data-image-editor-preview="" className="relative mx-auto" style={{ width: previewWidth, height: previewHeight }}>
                <div className="pointer-events-none absolute inset-0 overflow-hidden">
                  <img src={source.url} alt="" draggable={false} className="absolute max-w-none select-none" style={{
                    width: natural.width * (shownQuarterTurn ? scaleY : scaleX),
                    height: natural.height * (shownQuarterTurn ? scaleX : scaleY),
                    left: (shownFull.width / 2 - shownCrop.x) * scaleX,
                    top: (shownFull.height / 2 - shownCrop.y) * scaleY,
                    transform: `translate(-50%, -50%) scale(${!comparing && edit.flipX ? -1 : 1}, ${!comparing && edit.flipY ? -1 : 1}) rotate(${comparing ? 0 : edit.rotation}deg)`,
                    filter: comparing ? 'none' : adjustmentFilter(adjustmentDraft ?? edit.adjustments),
                  }} />
                </div>
                {editingCrop && <ImageCropOverlay crop={edit.crop} source={full} ratio={ratio}
                  onCommit={(crop) => commit({ ...edit, crop })} onDraggingChange={setCropDragging} />}
              </div>
            </ImageContextMenu>
          </CanvasViewport>
        ) : loadError ? (
          <div role="alert" className="grid size-full place-items-center text-xs text-muted-foreground">{loadError}</div>
        ) : (
          <div role="status" className="grid flex-1 place-items-center p-4">
            <span className="sr-only">正在加载图片…</span>
            <ImageLoading className="h-[min(45dvh,24rem)] w-full max-w-xl rounded-lg" />
          </div>
        )}
        {source && <div className="pointer-events-none absolute bottom-3 left-3 z-20 max-w-[calc(100%-9.5rem)] rounded-md border border-border bg-card/95 px-2 py-1.5 text-[11px] text-muted-foreground shadow-sm">
          <span className="tabular-nums">输出 {output.width} × {output.height} px</span>
          {tooLarge && <span role="alert" className="block text-destructive">图片尺寸过大，请缩小输出尺寸</span>}
        </div>}
        {busy && <div className="absolute inset-0 grid place-items-center bg-black/40 text-xs text-foreground">
          <span className="inline-flex items-center gap-2 rounded-md bg-card/90 px-3 py-2 shadow-lg">
            <Loader2 size={14} className="animate-spin" aria-hidden="true" />正在处理…
          </span>
        </div>}
      </div>

      <ImagePreviewInspector title={panelTitle} openOnSmallScreens={!!activePanel || showInfo}
        onClose={showInfo ? () => setShowInfo(false) : activePanel && !cropDragging ? () => selectTool('pan') : undefined}>
        {activePanel === null && information}
        {activeTool && <div hidden={showInfo}>
          {activeTool === 'crop' && <div className="grid gap-3">
            <div className="grid grid-cols-5 gap-1 md:grid-cols-3" role="group" aria-label="裁剪比例">
              {ratios.map(({ label, ratio: option }) => {
                const selected = edit.ratio === option || (typeof edit.ratio === 'number' && typeof option === 'number' && Math.abs(edit.ratio - option) < 1e-9)
                return <Button key={label} type="button" size="sm" variant={selected ? 'secondary' : 'outline'} aria-pressed={selected}
                  className="h-8 min-w-0 px-1 tabular-nums" disabled={editingDisabled} onClick={() => chooseRatio(option)}>{label}</Button>
              })}
            </div>
            <p className="hidden text-[11px] text-muted-foreground md:block">空格或中键拖动画布</p>
            <div className="flex flex-wrap justify-end gap-1.5">
              <Button type="button" variant="ghost" size="sm" disabled={editingDisabled} onClick={() => commit({ ...edit, crop: ratio ? fitCrop(ratio, full) : FULL_CROP })}>重置选区</Button>
              <Button type="button" variant="secondary" size="sm" disabled={editingDisabled} onClick={() => selectTool('pan')}>完成裁剪</Button>
            </div>
          </div>}
          {activeTool === 'resize' && <ResizeControls size={output} disabled={editingDisabled}
            onApply={(size) => commit({ ...edit, scale: { width: size.width / pixels.width, height: size.height / pixels.height } })} />}
          {activeTool === 'adjust' && <AdjustmentControls value={adjustmentDraft ?? edit.adjustments} disabled={editingDisabled} onPreview={(next) => {
            setComparing(false)
            setAdjustmentDraft(next)
          }} onCancel={() => setAdjustmentDraft(null)} onCommit={(adjustments) => commit({ ...edit, adjustments })} />}
        </div>}
      </ImagePreviewInspector>

      <ExportDialog open={exportOpen} imageId={imageId} fileName={fileName} onOpenChange={setExportOpen}
        editedSource={hasChanges ? { format: outputExtension(format), render: () => renderEditedFile('png') } : undefined} />
      <ConfirmDialog open={confirming} onOpenChange={setConfirming} title="覆盖原图"
        description="将用当前编辑结果替换原图文件，此操作不可恢复。" confirmText="覆盖" destructive
        onConfirm={() => { setConfirming(false); void save('overwrite') }} />
    </div>
  )
}
