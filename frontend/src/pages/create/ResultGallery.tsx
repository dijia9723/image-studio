import { Fragment, useEffect, useState, type CSSProperties, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import * as ContextMenu from '@radix-ui/react-context-menu'
import * as Dialog from '@radix-ui/react-dialog'
import * as DropdownMenu from '@radix-ui/react-dropdown-menu'
import { Copy, Download, Ellipsis, ImageOff, Info, Maximize2, Settings2, Trash2, WandSparkles, X } from 'lucide-react'
import { useNavigate } from 'react-router-dom'
import { toast } from 'sonner'
import { endpoints, imageFileUrl, MAX_EDIT_IMAGE_BYTES, type ImageRecord, type TaskRecord } from '@/api'
import ExportDialog from '@/components/ExportDialog'
import ImageContextMenu from '@/components/ImageContextMenu'
import LoadingImage, { ImageLoading } from '@/components/LoadingImage'
import { Button } from '@/components/ui/button'
import { formatSize, formatTime } from '@/lib/format'
import { imageFileFromResult } from '@/lib/images'
import { isImportTask } from '@/lib/tasks'
import { cn } from '@/lib/utils'
import { useStudioStore } from '@/store/useStudioStore'
import CanvasViewport from './CanvasViewport'
import ImageEditor from './ImageEditor'
import ImagePreviewActions from './ImagePreviewActions'
import ImagePreviewInspector from './ImagePreviewInspector'

const formatLabels: Record<string, string> = { jpg: 'JPEG', jpeg: 'JPEG', png: 'PNG', webp: 'WebP', gif: 'GIF' }

function formatLabel(format?: string) {
  if (!format) return '—'
  return formatLabels[format.toLowerCase()] ?? format.toUpperCase()
}

function formatDateTime(value?: string) {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString('zh-CN', { hour12: false })
}

function DetailRow({ label, children }: { label: string; children: ReactNode }) {
  return <div className="flex items-start justify-between gap-3">
    <dt className="shrink-0 text-muted-foreground">{label}</dt>
    <dd className="min-w-0 break-all text-right">{children}</dd>
  </div>
}

export type CanvasImage = { id: number; task: TaskRecord; index: number }
export type ImageAction = 'preview' | 'copy' | 'edit' | 'reuse' | 'export' | 'delete'
export type ImageOffset = { x: number; y: number }

const imageActions = [
  { id: 'preview', label: '查看大图', icon: Maximize2 },
  { id: 'copy', label: '复制图片', icon: Copy },
  { id: 'edit', label: '用作编辑输入', icon: WandSparkles },
  { id: 'reuse', label: '复用生成设置', icon: Settings2 },
  { id: 'export', label: '导出图片', icon: Download },
  { id: 'delete', label: '删除图片', icon: Trash2 },
] as const

const menuClass = 'z-50 min-w-40 rounded-lg border border-border bg-popover p-1 text-popover-foreground shadow-xl'
const itemClass = 'flex cursor-pointer items-center gap-2 rounded-md px-2.5 py-2 text-xs outline-none data-highlighted:bg-accent data-disabled:pointer-events-none data-disabled:opacity-45'

function ImageMenuItems({ menu, editing, failed, imported, batch, onAction }: {
  menu: typeof ContextMenu | typeof DropdownMenu
  editing: boolean
  failed: boolean
  imported: boolean
  batch: boolean
  onAction: (action: ImageAction) => void
}) {
  return imageActions.filter(({ id }) => !imported || id !== 'reuse').map(({ id, label, icon: Glyph }) => (
    <Fragment key={id}>
      {id === 'delete' && <menu.Separator className="my-1 h-px bg-border" />}
      <menu.Item
        className={cn(itemClass, id === 'delete' && 'text-destructive data-highlighted:bg-destructive/10')}
        disabled={(id === 'edit' && editing) || (failed && (id === 'copy' || id === 'edit' || id === 'preview'))}
        onSelect={() => onAction(id)}
      >
        <Glyph size={14} aria-hidden="true" />
        {id === 'edit' && editing ? '读取图片中…' : batch && id === 'edit' ? '批量编辑' : batch && id === 'export' ? '批量导出' : label}
      </menu.Item>
    </Fragment>
  ))
}

function ResultCard({ image, selected, batch, single, editing, offset, onSelect, onMenuOpen, onAction }: {
  image: CanvasImage
  selected: boolean
  batch: boolean
  single: boolean
  editing: boolean
  offset?: ImageOffset
  onSelect: (extend: boolean) => void
  onMenuOpen: () => void
  onAction: (action: ImageAction) => void
}) {
  const [dimensions, setDimensions] = useState('')
  const [failedSource, setFailedSource] = useState<string>()
  const [ratio, setRatio] = useState(9 / 16)
  const src = imageFileUrl(image.id)
  const failed = failedSource === src
  const imported = isImportTask(image.task)
  const label = `${imported ? '图片' : '结果'} ${image.index + 1}`
  const description = label
  const cardStyle = {
    '--ratio': ratio,
    '--max-h': single ? 'clamp(14rem,55dvh,36rem)' : 'clamp(10rem,32dvh,20rem)',
    translate: offset ? `${offset.x}px ${offset.y}px` : undefined,
  } as CSSProperties

  return (
    <ContextMenu.Root modal={false} onOpenChange={(open) => { if (open) onMenuOpen() }}>
      <ContextMenu.Trigger asChild>
        <article data-result-card="" style={cardStyle} className={cn('relative mx-auto w-full min-w-0 max-w-[calc(var(--max-h)*var(--ratio))] overflow-hidden rounded-xl border bg-card shadow-sm transition-colors', selected ? 'z-10 border-primary/90 ring-1 ring-primary/30' : 'border-border hover:border-white/25')}>
          <button
            type="button"
            data-canvas-pan=""
            data-result-image-id={image.id}
            id={`canvas-image-${image.id}`}
            aria-label={`选择${description}`}
            aria-pressed={selected}
            onClick={(event) => onSelect(event.ctrlKey || event.metaKey)}
            onDoubleClick={(event) => { if (!failed && !event.ctrlKey && !event.metaKey) onAction('preview') }}
            style={{ aspectRatio: ratio }}
            className="relative grid w-full place-items-center overflow-hidden bg-black/25 outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary"
          >
            <LoadingImage
              src={src}
              alt={image.task.prompt || description}
              className="pointer-events-none size-full min-h-0"
              imageClassName="size-full min-h-0 select-none object-contain"
              draggable={false}
              loading={single ? 'eager' : 'lazy'}
              onLoad={(event) => {
                const { naturalWidth, naturalHeight } = event.currentTarget
                if (naturalWidth > 0 && naturalHeight > 0) setRatio(naturalWidth / naturalHeight)
                setDimensions(`${naturalWidth} × ${naturalHeight}`)
                setFailedSource(undefined)
              }}
              onError={() => setFailedSource(src)}
              fallback={<span className="grid justify-items-center gap-2 text-xs">
                <ImageOff size={23} aria-hidden="true" />图片加载失败
              </span>}
            />
          </button>
          {selected && <div className="space-y-1 border-t border-border px-2.5 py-2">
            {image.task.prompt && <p className="line-clamp-4 whitespace-pre-wrap break-words text-[11px] leading-relaxed text-muted-foreground" title={image.task.prompt}>{image.task.prompt}</p>}
            <div className="flex items-center gap-3 text-[10px] text-muted-foreground tabular-nums">
              {dimensions && <span>{dimensions}</span>}
              {!imported && image.task.model_name && <span>{image.task.model_name}</span>}
              {image.task.created_at && <span>{formatTime(image.task.created_at)}</span>}
              <DropdownMenu.Root modal={false} onOpenChange={(open) => { if (open) onMenuOpen() }}>
                <DropdownMenu.Trigger asChild>
                  <Button type="button" variant="ghost" size="icon-sm" className="ml-auto size-7 shrink-0 text-muted-foreground" aria-label={`${description}的更多操作`} title="更多操作">
                    <Ellipsis size={16} aria-hidden="true" />
                  </Button>
                </DropdownMenu.Trigger>
                <DropdownMenu.Portal>
                  <DropdownMenu.Content align="end" sideOffset={6} collisionPadding={8} className={menuClass}>
                    <ImageMenuItems menu={DropdownMenu} editing={editing} failed={failed} imported={imported} batch={batch} onAction={onAction} />
                  </DropdownMenu.Content>
                </DropdownMenu.Portal>
              </DropdownMenu.Root>
            </div>
          </div>}
        </article>
      </ContextMenu.Trigger>
      <ContextMenu.Portal>
        <ContextMenu.Content collisionPadding={8} className={menuClass}>
          <ImageMenuItems menu={ContextMenu} editing={editing} failed={failed} imported={imported} batch={batch} onAction={onAction} />
        </ContextMenu.Content>
      </ContextMenu.Portal>
    </ContextMenu.Root>
  )
}

export function ResultSkeleton({ count, ratio }: { count: number; ratio: number }) {
  const single = count === 1
  const cardStyle = {
    '--ratio': ratio,
    '--max-h': single ? 'clamp(14rem,55dvh,36rem)' : 'clamp(10rem,32dvh,20rem)',
  } as CSSProperties

  return (
    <div aria-busy="true" className={cn('mx-auto grid w-full items-start gap-3', single ? 'max-w-3xl' : 'grid-cols-[repeat(auto-fit,minmax(min(100%,9.5rem),1fr))] max-w-7xl sm:grid-cols-[repeat(auto-fit,minmax(min(100%,13rem),1fr))]')}>
      {Array.from({ length: count }, (_, index) => <div key={index} style={cardStyle}
        className="mx-auto w-full min-w-0 max-w-[calc(var(--max-h)*var(--ratio))] overflow-hidden rounded-xl border border-border bg-card shadow-sm">
        <ImageLoading className="w-full" style={{ aspectRatio: ratio }} />
      </div>)}
    </div>
  )
}

export default function ResultGallery({ images, selectedIds, showTask, editingIds, offsets, onSelect, onAction }: {
  images: CanvasImage[]
  selectedIds: number[]
  showTask: boolean
  editingIds: number[]
  offsets?: Record<number, ImageOffset>
  onSelect: (id: number, extend: boolean) => void
  onAction: (action: ImageAction, image: CanvasImage) => void
}) {
  const single = images.length === 1
  const twoRows = !showTask && images.length === 4
  const selected = new Set(selectedIds)
  const editing = new Set(editingIds)
  return (
    <div className={cn('mx-auto grid w-full items-start gap-3', single ? 'max-w-3xl' : 'grid-cols-[repeat(auto-fit,minmax(min(100%,9.5rem),1fr))]',
      !single && (twoRows ? 'max-w-4xl sm:grid-cols-2' : 'max-w-7xl sm:grid-cols-[repeat(auto-fit,minmax(min(100%,13rem),1fr))]'))}>
      {images.map((image) => <ResultCard
        key={image.id}
        image={image}
        selected={selected.has(image.id)}
        batch={selected.size > 1 && selected.has(image.id)}
        single={single}
        editing={editing.has(image.id)}
        offset={offsets?.[image.id]}
        onSelect={(extend) => onSelect(image.id, extend)}
        onMenuOpen={() => { if (!selected.has(image.id)) onSelect(image.id, false) }}
        onAction={(action) => onAction(action, image)}
      />)}
    </div>
  )
}

export type PreviewTarget = {
  id: number
  alt: string
  prompt?: string
  origin?: { model?: string | null; createdAt?: string }
}

function ReadOnlyPreview({ image, fileName, headerActions, information, onAddToCanvas, onDelete }: {
  image: PreviewTarget
  fileName?: string
  headerActions: HTMLDivElement | null
  information: ReactNode
  onAddToCanvas: (file: File) => Promise<void>
  onDelete: (id: number) => void
}) {
  const [exportOpen, setExportOpen] = useState(false)
  const [adding, setAdding] = useState(false)
  const [showInfo, setShowInfo] = useState(false)

  async function add() {
    if (adding) return
    setAdding(true)
    try {
      await onAddToCanvas(await imageFileFromResult(image.id, fileName))
    } catch (error) {
      toast.error('添加到画布失败', { description: error instanceof Error ? error.message : '请重试' })
    } finally {
      setAdding(false)
    }
  }

  return <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-black/30 md:flex-row">
    {headerActions && createPortal(<>
      <Button type="button" variant={showInfo ? 'secondary' : 'ghost'} size="icon-sm" className="md:hidden"
        aria-label="图片信息" title="图片信息" aria-expanded={showInfo} onClick={() => setShowInfo((current) => !current)}><Info aria-hidden="true" /></Button>
      <ImagePreviewActions disabled={adding} onExport={() => setExportOpen(true)} onAddToCanvas={() => void add()} />
    </>, headerActions)}
    <CanvasViewport canZoom className="min-h-0 min-w-0">
      <ImageContextMenu imageId={image.id} onDelete={onDelete} disabled={adding}>
        <div className="contents">
          <LoadingImage src={imageFileUrl(image.id)} alt={image.alt} draggable={false}
            className="mx-auto w-fit max-w-full rounded-lg data-[image-state=loading]:h-[min(45dvh,24rem)] data-[image-state=loading]:w-[min(100%,36rem)] data-[image-state=failed]:h-32 data-[image-state=failed]:w-full"
            imageClassName="max-h-[calc(94dvh-9rem)] max-w-full select-none object-contain" />
        </div>
      </ImageContextMenu>
    </CanvasViewport>
    <ImagePreviewInspector title="图片信息" openOnSmallScreens={showInfo} onClose={showInfo ? () => setShowInfo(false) : undefined}>
      {information}
    </ImagePreviewInspector>
    <ExportDialog open={exportOpen} imageId={image.id} fileName={fileName} onOpenChange={setExportOpen} />
  </div>
}

function ImageInformation({ image, info, prompt }: { image: PreviewTarget; info: ImageRecord | null; prompt?: string }) {
  return <div className="space-y-4 text-xs">
    <dl className="space-y-1.5">
      <DetailRow label="尺寸">{info ? `${info.width} × ${info.height}` : '—'}</DetailRow>
      <DetailRow label="格式">{formatLabel(info?.format)}</DetailRow>
      <DetailRow label="大小">{formatSize(info?.size ?? 0) || '—'}</DetailRow>
      <DetailRow label="文件名">{info?.file_name || '—'}</DetailRow>
      <DetailRow label="创建时间">{formatDateTime(info?.created_at)}</DetailRow>
    </dl>
    {image.origin && <section className="space-y-1.5">
      <h4 className="text-[11px] font-medium text-muted-foreground">生成信息</h4>
      <dl className="space-y-1.5">
        <DetailRow label="模型">{image.origin.model || '—'}</DetailRow>
        <DetailRow label="生成时间">{formatDateTime(image.origin.createdAt)}</DetailRow>
      </dl>
    </section>}
    {prompt && <section className="space-y-1.5">
      <h4 className="text-[11px] font-medium text-muted-foreground">提示词</h4>
      <p className="whitespace-pre-wrap break-words leading-relaxed text-foreground/90">{prompt}</p>
    </section>}
  </div>
}

export function ImagePreviewDialog({ image, onClose, onDelete, onSaved }: {
  image: PreviewTarget | null
  onClose: () => void
  onDelete: (id: number) => void
  onSaved?: (image: ImageRecord) => void
}) {
  const navigate = useNavigate()
  const [record, setRecord] = useState<ImageRecord | null>(null)
  const [headerActions, setHeaderActions] = useState<HTMLDivElement | null>(null)
  const imageId = image?.id
  const info = record?.id === imageId ? record : null
  useEffect(() => {
    if (imageId === undefined) {
      setRecord(null)
      return
    }
    const controller = new AbortController()
    setRecord(null)
    void endpoints.images.get(imageId, controller.signal).then((record) => {
      if (!controller.signal.aborted) setRecord(record)
    }).catch(() => undefined)
    return () => controller.abort()
  }, [imageId])

  const prompt = info?.prompt || image?.prompt
  const editable = Boolean(info && info.format.toLowerCase() !== 'gif')
  const information = image && <ImageInformation image={image} info={info} prompt={prompt} />

  async function addToCanvas(file: File) {
    if (file.size > MAX_EDIT_IMAGE_BYTES) throw new Error('图片超过 20 MB，无法导入')
    const { projectId, tasks, selectedTask } = useStudioStore.getState()
    if (projectId === null) throw new Error('请先打开项目')
    const current = tasks.find((task) => task.id === selectedTask) ?? tasks[0]
    const target = current && isImportTask(current) && current.status === 'succeeded' && current.project_id === projectId
      ? current.id : undefined
    const imported = await endpoints.projects.importImage(projectId, file, target)
    const state = useStudioStore.getState()
    const taskId = imported.task_id ?? undefined
    onClose()
    state.openTask(projectId, taskId)
    navigate('/create', { state: { projectId, taskId } })
    void state.refreshProjects().catch(() => undefined)
    toast.success('已添加到画布')
  }

  return (
    <Dialog.Root open={image !== null} onOpenChange={(open) => { if (!open) onClose() }}>
      {image && <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/80 backdrop-blur-sm" />
        <Dialog.Content
          className="fixed top-1/2 left-1/2 z-50 flex h-[94dvh] w-[min(96vw,72rem)] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden rounded-xl border border-border bg-card shadow-2xl outline-none"
          onCloseAutoFocus={(event) => {
            event.preventDefault()
            document.getElementById(`canvas-image-${image.id}`)?.focus()
          }}
        >
          <div className="flex min-w-0 shrink-0 items-center gap-1 border-b border-border px-2.5 py-2 sm:gap-2 sm:px-4">
            <div className="min-w-0 flex-1">
              <Dialog.Title className="text-sm font-medium">图片预览</Dialog.Title>
              <Dialog.Description className="mt-0.5 truncate text-xs text-muted-foreground" title={prompt}>
                {prompt || image.alt}
              </Dialog.Description>
            </div>
            <div ref={setHeaderActions} className="flex shrink-0 items-center gap-0.5 sm:gap-1.5" />
            <Dialog.Close asChild><Button type="button" variant="ghost" size="icon-sm" aria-label="关闭大图"><X aria-hidden="true" /></Button></Dialog.Close>
          </div>
          <div className="flex min-h-0 min-w-0 flex-1">
            {editable ? <ImageEditor
              key={image.id}
              imageId={image.id}
              fileName={info?.file_name}
              format={info?.format}
              headerActions={headerActions}
              information={information}
              onAddToCanvas={addToCanvas}
              onDelete={onDelete}
              onSaved={(record) => {
                onSaved?.(record)
                onClose()
              }}
            /> : <ReadOnlyPreview key={image.id} image={image} fileName={info?.file_name} headerActions={headerActions}
              information={information} onAddToCanvas={addToCanvas} onDelete={onDelete} />}
          </div>
        </Dialog.Content>
      </Dialog.Portal>}
    </Dialog.Root>
  )
}

export function ImagePreview({ image, onClose, onDelete, onSaved }: {
  image: CanvasImage | null
  onClose: () => void
  onDelete: (id: number) => void
  onSaved?: (record: ImageRecord) => void
}) {
  const imported = image ? isImportTask(image.task) : false
  return <ImagePreviewDialog
    image={image && {
      id: image.id,
      alt: image.task.prompt,
      prompt: image.task.prompt,
      origin: imported ? undefined : { model: image.task.model_name, createdAt: image.task.created_at },
    }}
    onClose={onClose}
    onDelete={onDelete}
    onSaved={onSaved}
  />
}
