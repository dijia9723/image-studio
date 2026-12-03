import { useEffect, useLayoutEffect, useRef, useState, type PointerEvent } from 'react'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { toast } from 'sonner'
import ConfirmDialog from '@/components/ConfirmDialog'
import ExportDialog from '@/components/ExportDialog'
import Icon from '@/components/Icon'
import LoadingImage from '@/components/LoadingImage'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { endpoints, imageFileUrl, MAX_REFERENCE_IMAGES, type TaskExchange, type TaskRecord } from '@/api'
import { formatTime } from '@/lib/format'
import { copyImage, imageFileFromResult } from '@/lib/images'
import { activeTask, isImportTask, taskStatus } from '@/lib/tasks'
import { cn } from '@/lib/utils'
import { canImport, importWorkspaceEntries } from '@/lib/workspaceImport'
import { useStudioStore } from '@/store/useStudioStore'
import CanvasViewport from './CanvasViewport'
import ControlPanel from './ControlPanel'
import MaskCanvas from './MaskCanvas'
import ResultGallery, { ImagePreview, ResultSkeleton, type CanvasImage, type ImageAction, type ImageOffset } from './ResultGallery'
import { copyRequestCurl, RecentTaskMenu, TaskExchangeDialog } from './TaskExchangeDialog'
import { taskDraft } from './taskDraft'

type Scope = 'task' | 'recent'

function focusPrompt() {
  const prompt = document.getElementById('prompt')
  prompt?.focus({ preventScroll: true })
  prompt?.scrollIntoView({ block: window.matchMedia('(min-width: 1024px)').matches ? 'nearest' : 'center' })
}

function taskImages(task: TaskRecord): CanvasImage[] {
  return task.image_ids.map((id, index) => ({ id, task, index }))
}

function currentTask(tasks: TaskRecord[], selectedTask: number | null) {
  return tasks.find(({ id }) => id === selectedTask) ?? tasks[0]
}

function taskOutput(task: TaskRecord) {
  try {
    const params: unknown = JSON.parse(task.params)
    if (!params || typeof params !== 'object' || Array.isArray(params)) return { ratio: 9 / 16, count: 1 }
    const { size, count } = params as Record<string, unknown>
    const match = typeof size === 'string' ? /^([1-9]\d{0,4})×([1-9]\d{0,4})$/.exec(size) : null
    return {
      ratio: match ? Number(match[1]) / Number(match[2]) : 9 / 16,
      count: typeof count === 'number' && Number.isInteger(count) && count >= 1 && count <= 4 ? count : 1,
    }
  } catch {
    return { ratio: 9 / 16, count: 1 }
  }
}

export default function CreatePage() {
  const { key: navigationKey, state: navigationState } = useLocation()
  const navigate = useNavigate()
  const { tasks, models, modelId, projectId, selectedTask, selectTask, mode, canvasView, drafts, upload, format, refresh, setMode, update } = useStudioStore()

  useEffect(() => {
    if (!navigationState?.focusPrompt) return
    focusPrompt()
  }, [navigationState])

  const [editPreview, setEditPreview] = useState<{ file: File; url: string } | null>(null)
  const [selection, setSelection] = useState<{ key: string; ids: number[] } | null>(null)
  const positions = useRef<{ key: string; offsets: Record<number, ImageOffset> } | null>(null)
  const [galleryScope, setGalleryScope] = useState<{ taskId: number | undefined; value: Scope } | null>(null)
  const [editingIds, setEditingIds] = useState<number[]>([])
  const [busy, setBusy] = useState(false)
  const [previewImage, setPreviewImage] = useState<CanvasImage | null>(null)
  const [inspection, setInspection] = useState<{ task: TaskRecord; tab: 'request' | 'curl'; exchange?: TaskExchange } | null>(null)
  const [pendingDelete, setPendingDelete] = useState<{ id: number; index?: number } | null>(null)
  const [pendingTaskDelete, setPendingTaskDelete] = useState<TaskRecord | null>(null)
  const [exportIds, setExportIds] = useState<number[] | null>(null)
  const editRequest = useRef<AbortController | null>(null)
  const fileInput = useRef<HTMLInputElement>(null)
  const appendInput = useRef(true)
  const recentList = useRef<HTMLDivElement>(null)
  const recentDrag = useRef<{ id: number; startX: number; startY: number; startScroll: number; moved: boolean } | null>(null)
  const suppressRecentClick = useRef(false)
  const [draggingRecent, setDraggingRecent] = useState(false)
  const [dropActive, setDropActive] = useState(false)
  const [dragImage, setDragImage] = useState<number | null>(null)
  const importZone = useRef<HTMLDivElement>(null)
  const ghostRef = useRef<HTMLDivElement>(null)
  const cancelResultDrag = useRef<(() => void) | null>(null)
  const resultDragging = useRef(false)

  useEffect(() => {
    let active = true
    let queue = Promise.resolve()

    function paste(event: ClipboardEvent) {
      if (event.defaultPrevented || !event.clipboardData) return
      const target = event.target
      if (target instanceof HTMLElement && (target.isContentEditable || target.closest('input, textarea, select'))) return
      if (document.querySelector('[data-state="open"][role="dialog"], [data-state="open"][role="alertdialog"]')) return

      const files = Array.from(event.clipboardData.files).filter((file) => file.type.startsWith('image/') || canImport(file))
      if (!files.length) return
      event.preventDefault()
      const initial = useStudioStore.getState()
      const destination = initial.projectId
      const initialTask = currentTask(initial.tasks, initial.selectedTask)
      const taskId = initialTask?.project_id === destination ? initialTask?.id : initial.selectedTask ?? undefined
      queue = queue.then(() => {
        const state = useStudioStore.getState()
        if (!active || state.projectId !== destination) return
        const appendToTaskId = taskId ?? state.selectedTask ?? undefined
        return importWorkspaceEntries({ files, folders: [], unreadable: 0 }, {
          initial,
          navigate,
          progress: toast.loading('正在粘贴图片…'),
          appendToTaskId,
          shouldOpen: () => {
            const latest = useStudioStore.getState()
            return active && latest.projectId === destination &&
              (latest.selectedTask ?? currentTask(latest.tasks, null)?.id) === (appendToTaskId ?? currentTask(state.tasks, null)?.id)
          },
        })
      })
    }

    window.addEventListener('paste', paste)
    return () => {
      active = false
      window.removeEventListener('paste', paste)
    }
  }, [navigate])

  const recentTasks = tasks.slice(0, 20)
  const current = currentTask(tasks, selectedTask)
  const imported = Boolean(current && isImportTask(current))
  const recentImageIds = new Set<number>()
  const recentImages = recentTasks.flatMap(taskImages).filter(({ id }) => {
    if (recentImageIds.has(id)) return false
    recentImageIds.add(id)
    return true
  })
  const scope = galleryScope && galleryScope.taskId === current?.id ? galleryScope.value : 'task'
  const images = scope === 'recent' ? recentImages : current ? taskImages(current) : []
  const canvasKey = `${projectId}/${scope}/${scope === 'task' ? current?.id ?? '' : ''}`
  const selectedIds = new Set(selection?.key === canvasKey ? selection.ids : images[0] ? [images[0].id] : [])
  const selectedImages = images.filter(({ id }) => selectedIds.has(id))
  const visibleSelection = selectedImages.map(({ id }) => id)
  const multiSelected = selectedImages.length > 1
  const readingSelection = editingIds.some((id) => visibleSelection.includes(id))
  const editing = mode === 'edit'
  const showInput = editing && canvasView === 'input'
  const inputUrl = editPreview?.file === upload ? editPreview?.url : undefined
  const editModel = models.find((item) => item.id === (editing ? modelId : drafts.edit?.modelId))
  const editFormat = editing ? format : drafts.edit?.format
  const enableMask = editModel?.provider !== 'gemini' && editModel?.provider !== 'dashscope' && editModel?.provider !== 'codex' && !(editModel?.supports_gif && editFormat === 'GIF')

  useLayoutEffect(() => {
    setGalleryScope(null)
    setSelection(null)
    const state = useStudioStore.getState()
    const taskId = navigationState?.taskId
    if (typeof taskId !== 'number') {
      if (state.selectedTask !== null) state.update({ selectedTask: null })
    } else if (typeof navigationState.projectId === 'number' && navigationState.projectId !== state.projectId) {
      state.openTask(navigationState.projectId, taskId)
    } else if (state.selectedTask !== taskId) {
      state.selectTask(taskId)
    }
  }, [navigationKey, navigationState])

  function chooseInput(append = true) {
    appendInput.current = append
    fileInput.current?.click()
  }

  function selectResult(id: number, extend: boolean) {
    editRequest.current?.abort()
    const ids = !extend ? [id] : visibleSelection.includes(id)
      ? visibleSelection.filter((itemId) => itemId !== id)
      : [...visibleSelection, id]
    setSelection({ key: canvasKey, ids })
  }

  function clearResultSelection() {
    if (!visibleSelection.length) return
    editRequest.current?.abort()
    setSelection({ key: canvasKey, ids: [] })
  }

  function dragResults(target: Element) {
    const button = target.closest<HTMLElement>('[data-result-image-id]')
    if (!button) return
    const id = Number(button.dataset.resultImageId)
    const group = visibleSelection.includes(id) ? visibleSelection : [id]
    if (!visibleSelection.includes(id)) selectResult(id, false)

    if (positions.current?.key !== canvasKey) positions.current = { key: canvasKey, offsets: {} }
    const state = positions.current
    const cards = group.map((imageId) => ({
      id: imageId,
      card: document.getElementById(`canvas-image-${imageId}`)?.closest<HTMLElement>('[data-result-card]'),
    }))

    return (x: number, y: number) => {
      if (positions.current !== state) return
      for (const { id: imageId, card } of cards) {
        if (!card?.isConnected) continue
        const prior = state.offsets[imageId] ?? { x: 0, y: 0 }
        const next = { x: prior.x + x, y: prior.y + y }
        state.offsets[imageId] = next
        card.style.translate = `${next.x}px ${next.y}px`
      }
    }
  }

  function resetResultPositions() {
    if (positions.current?.key !== canvasKey) return
    for (const id of Object.keys(positions.current.offsets)) {
      document.getElementById(`canvas-image-${id}`)?.closest<HTMLElement>('[data-result-card]')?.style.removeProperty('translate')
    }
    positions.current = null
  }

  useEffect(() => {
    if (!upload) { setEditPreview(null); return }
    const url = URL.createObjectURL(upload)
    setEditPreview({ file: upload, url })
    return () => URL.revokeObjectURL(url)
  }, [upload])

  useEffect(() => {
    setPreviewImage(null)
    setInspection(null)
    setPendingDelete(null)
    setExportIds(null)
    return () => {
      editRequest.current?.abort()
      cancelResultDrag.current?.()
    }
  }, [projectId])

  async function handleTask(retry: boolean) {
    if (!current || busy) return
    setBusy(true)
    try {
      if (retry) {
        const task = await endpoints.tasks.retry(current.id)
        const latest = useStudioStore.getState()
        if (latest.projectId === projectId) {
          update({ tasks: [task, ...latest.tasks.filter((item) => item.id !== task.id)], selectedTask: task.id })
        }
        toast.success('任务已重试', { description: '已重新加入生成队列' })
      } else {
        await endpoints.tasks.cancel(current.id)
        toast.success('已取消排队', { description: '该任务不会再开始生成' })
      }
      await refresh()
    } catch (err) {
      toast.error('任务操作失败', { description: err instanceof Error ? err.message : '请稍后重试' })
    } finally {
      setBusy(false)
    }
  }

  async function editImages(items: CanvasImage[], asReferences = false) {
    if (items.length === 0) return
    if (asReferences && items.length > MAX_REFERENCE_IMAGES) {
      toast.error(`最多可选择 ${MAX_REFERENCE_IMAGES} 张参考图`)
      return
    }
    editRequest.current?.abort()
    const state = useStudioStore.getState()

    const request = new AbortController()
    editRequest.current = request
    setEditingIds(items.map(({ id }) => id))
    try {
      const inputs: { id: number; file: File }[] = []
      for (const { id } of items) {
        try {
          inputs.push({ id, file: await endpoints.images.editInput(id, request.signal) })
        } catch (error) {
          if (items.length === 1 || request.signal.aborted) throw error
          throw new Error(`图片 #${id}：${error instanceof Error ? error.message : '读取失败'}`)
        }
      }
      const latest = useStudioStore.getState()
      if (request.signal.aborted || latest.projectId !== state.projectId || latest.selectedTask !== state.selectedTask ||
          latest.upload !== state.upload || latest.referenceImages !== state.referenceImages ||
          latest.mode !== state.mode || latest.canvasView !== state.canvasView ||
          latest.modelId !== state.modelId) return

      const preferredModelId = items[0].task.model_id
      const model = asReferences ? latest.stageEditReferences(inputs.map(({ file }) => file), { preferredModelId }) : inputs.length > 1
        ? latest.stageEditBatch(inputs, preferredModelId)
        : latest.stageEditInput(inputs[0].file, preferredModelId)
      toast.success(asReferences ? `已载入 ${inputs.length} 张参考图` : inputs.length > 1 ? `已载入 ${inputs.length} 张编辑原图` : '已载入编辑原图', {
        description: model ? undefined : '请在模型管理启用支持图片编辑的模型',
      })
    } catch (error) {
      if (!request.signal.aborted) toast.error('读取图片失败', { description: error instanceof Error ? error.message : '请刷新后重试' })
    } finally {
      if (editRequest.current === request) {
        editRequest.current = null
        setEditingIds([])
      }
    }
  }

  function reuseDraft(task: TaskRecord) {
    if (isImportTask(task)) return
    editRequest.current?.abort()
    setMode('create')
    const available = models.filter((model) => model.visible !== false && model.available)
    const original = available.find((model) => model.id === task.model_id)
    const model = original ?? available.find((item) => item.id === useStudioStore.getState().modelId) ?? available[0]
    update(taskDraft(task, model))
    requestAnimationFrame(focusPrompt)
    if (original) toast.success('生成设置已载入', { description: '已应用该任务的模型与参数' })
    else if (model) toast.info('原模型不可用', { description: `已改用 ${model.name}` })
    else toast.info('生成设置已载入', { description: '请选择可用的模型' })
  }

  async function useTaskAsInput(task: TaskRecord) {
    if (!task.image_id) return
    try {
      const file = await imageFileFromResult(task.image_id)
      const model = useStudioStore.getState().stageEditInput(file, task.model_id)
      toast.success('已载入编辑原图', { description: model ? undefined : '请在模型管理启用支持图片编辑的模型' })
    } catch (error) {
      toast.error('读取图片失败', { description: error instanceof Error ? error.message : '请刷新后重试' })
    }
  }

  async function copyTaskPrompt(task: TaskRecord) {
    if (!task.prompt) return
    try {
      await navigator.clipboard.writeText(task.prompt)
      toast.success('已复制提示词')
    } catch {
      toast.error('复制提示词失败')
    }
  }

  async function retryTask(task: TaskRecord) {
    try {
      const created = await endpoints.tasks.retry(task.id)
      const latest = useStudioStore.getState()
      if (latest.projectId === projectId) {
        update({ tasks: [created, ...latest.tasks.filter((item) => item.id !== created.id)], selectedTask: created.id })
      }
      toast.success('任务已重试', { description: '已重新加入生成队列' })
      await refresh()
    } catch (error) {
      toast.error('任务操作失败', { description: error instanceof Error ? error.message : '请稍后重试' })
    }
  }

  function actOnImage(action: ImageAction, image: CanvasImage) {
    const group = visibleSelection.includes(image.id) ? selectedImages : [image]
    if (!visibleSelection.includes(image.id)) selectResult(image.id, false)
    switch (action) {
      case 'preview': setPreviewImage(image); break
      case 'copy': void copyImage(image.id); break
      case 'export': setExportIds(group.map(({ id }) => id)); break
      case 'delete': setPendingDelete(image); break
      case 'edit': void editImages(group); break
      case 'reuse': reuseDraft(image.task); break
    }
  }

  async function deleteTask(task: TaskRecord) {
    try {
      await endpoints.tasks.remove(task.id)
      const latest = useStudioStore.getState()
      update({ tasks: latest.tasks.filter((item) => item.id !== task.id) })
      toast.success('任务已删除', { description: '任务中的素材会保留' })
      await refresh()
    } catch (error) {
      toast.error('删除任务失败', { description: error instanceof Error ? error.message : '请稍后重试' })
    }
  }

  async function deleteImage(id: number) {
    try {
      await useStudioStore.getState().removeImage(id)
      setPreviewImage((image) => image?.id === id ? null : image)
      toast.success('图片已删除', { description: '已从本地和关联项目中移除' })
    } catch (error) {
      toast.error('删除图片失败', { description: error instanceof Error ? error.message : '请稍后重试' })
    }
  }

  function startRecentDrag(event: PointerEvent<HTMLDivElement>) {
    if (event.pointerType !== 'mouse' || event.button !== 0) return
    if (!event.currentTarget.contains(event.target as Node)) return
    if ((event.target as Element).closest('[data-recent-drag]')) return
    const list = recentList.current
    if (!list) return
    recentDrag.current = { id: event.pointerId, startX: event.clientX, startY: event.clientY, startScroll: list.scrollLeft, moved: false }
    suppressRecentClick.current = false
  }

  function moveRecentDrag(event: PointerEvent<HTMLDivElement>) {
    const active = recentDrag.current
    const list = recentList.current
    if (!active || !list || active.id !== event.pointerId) return
    const dx = event.clientX - active.startX
    const dy = event.clientY - active.startY
    if (!active.moved) {
      // 等方向明确后再决定：横向明显大于纵向才滚动，避免和向上拖拽导入抢手势。
      if (Math.abs(dx) < 8 || Math.abs(dx) <= Math.abs(dy)) return
      if (resultDragging.current) return
      active.moved = true
      cancelResultDrag.current?.()
      cancelResultDrag.current = null
      suppressRecentClick.current = true
      setDraggingRecent(true)
      list.setPointerCapture(event.pointerId)
    }
    list.scrollLeft = active.startScroll - dx
    event.preventDefault()
  }

  function endRecentDrag(event: PointerEvent<HTMLDivElement>) {
    if (recentDrag.current?.id !== event.pointerId) return
    recentDrag.current = null
    setDraggingRecent(false)
  }

  function openRecentTask(task: TaskRecord) {
    editRequest.current?.abort()
    selectTask(task.id)
    setGalleryScope({ taskId: task.id, value: 'task' })
    setSelection(null)
  }

  async function copyRecentTaskCurl(task: TaskRecord) {
    let exchange: TaskExchange | null
    try {
      exchange = await endpoints.tasks.exchange(task.id)
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '无法读取原始请求')
      return
    }
    if (projectId !== useStudioStore.getState().projectId) return
    if (!exchange) {
      setInspection({ task, tab: 'request' })
      return
    }
    try {
      await copyRequestCurl(exchange)
      if (!exchange.inline_body) setInspection({ task, tab: 'curl', exchange })
    } catch {
      toast.error('无法访问剪贴板，可选中命令手动复制')
      setInspection({ task, tab: 'curl', exchange })
    }
  }

  async function importResultImage(imageId: number) {
    const destination = useStudioStore.getState().projectId
    if (destination === null) {
      toast.error('请先打开项目', { description: '导入素材前需要先打开或创建项目' })
      return
    }
    const target = current && isImportTask(current) && current.status === 'succeeded' && current.project_id === destination
      ? current.id : undefined
    const progress = toast.loading('正在导入图片…', { description: '正在读取并保存到当前项目' })
    try {
      const file = await imageFileFromResult(imageId)
      const image = await endpoints.projects.importImage(destination, file, target, target ? undefined : file.name)
      const state = useStudioStore.getState()
      if (state.projectId === destination) {
        if (image.task_id) state.selectTask(image.task_id)
        await state.refresh()
        setSelection(null)
        void state.refreshProjects().catch(() => undefined)
      }
      toast.success(target ? '已加入当前导入任务' : '已导入素材', {
        id: progress,
        description: target ? '图片已追加到当前导入任务' : '已创建新的导入任务',
      })
    } catch (error) {
      toast.error('导入失败', { id: progress, description: error instanceof Error ? error.message : '请稍后重试' })
    }
  }

  function startResultDrag(event: PointerEvent<HTMLElement>, task: TaskRecord, anyDirection = false) {
    if (event.pointerType === 'touch' || event.button !== 0 || !task.image_id) return
    suppressRecentClick.current = false
    const imageId = task.image_id
    const startX = event.clientX
    const startY = event.clientY
    let active = false
    let inside = false

    function inZone(clientX: number, clientY: number, margin = 0) {
      const rect = importZone.current?.getBoundingClientRect()
      return Boolean(rect && clientX >= rect.left - margin && clientX <= rect.right + margin && clientY >= rect.top - margin && clientY <= rect.bottom + margin)
    }

    function move(current: globalThis.PointerEvent) {
      if (!active) {
        const dx = current.clientX - startX
        const dy = current.clientY - startY
        if (Math.hypot(dx, dy) < 8) return
        // 向上拖且纵向明显占优才启动导入，斜向/横向交给滚动处理。
        if (!anyDirection && (-dy < 10 || -dy <= Math.abs(dx))) return
        active = true
        resultDragging.current = true
        suppressRecentClick.current = true
        document.body.style.userSelect = 'none'
        document.body.style.cursor = 'grabbing'
        setDragImage(imageId)
      }
      if (ghostRef.current) ghostRef.current.style.transform = `translate(${current.clientX - 32}px, ${current.clientY - 32}px)`
      // 已进入后用 16px 缓冲区判断，避免边界抖动导致遮罩闪烁。
      const over = inZone(current.clientX, current.clientY, inside ? 16 : 0)
      if (over !== inside) {
        inside = over
        setDropActive(over)
      }
      current.preventDefault()
    }

    function finish(current: globalThis.PointerEvent) {
      cleanup()
      if (!active) {
        setDropActive(false)
        return
      }
      const over = inZone(current.clientX, current.clientY)
      setDragImage(null)
      setDropActive(false)
      if (over) {
        if (showInput) void editImages([{ id: imageId, task, index: 0 }])
        else void importResultImage(imageId)
      }
    }

    function cancel() {
      cleanup()
      setDragImage(null)
      setDropActive(false)
    }

    function cleanup() {
      document.body.style.userSelect = ''
      document.body.style.cursor = ''
      resultDragging.current = false
      if (cancelResultDrag.current === cancel) cancelResultDrag.current = null
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', finish)
      window.removeEventListener('pointercancel', cancel)
      window.removeEventListener('blur', cancel)
    }

    cancelResultDrag.current = cancel
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', finish)
    window.addEventListener('pointercancel', cancel)
    window.addEventListener('blur', cancel)
  }

  const statusVariant = current?.status === 'failed' ? 'destructive'
    : current?.status === 'succeeded' ? 'success' : current?.status === 'canceled' ? 'secondary' : 'warning'
  const compactResultActions = editing && !showInput
  const editLabel = readingSelection ? '读取图片中…' : multiSelected ? '批量编辑' : '编辑所选图片'
  const exportLabel = multiSelected ? '批量导出' : '导出所选'

  return (
    <div className="grid min-h-[calc(100dvh-44px)] lg:h-[calc(100dvh-44px)] lg:grid-cols-[minmax(0,1fr)_330px] lg:grid-rows-[minmax(0,1fr)] lg:overflow-clip xl:grid-cols-[minmax(0,1fr)_340px]">
      <section className="flex min-h-0 min-w-0 flex-col">
        <div className="flex min-h-11 shrink-0 flex-wrap items-center gap-x-2 gap-y-1.5 border-b border-border bg-card px-3 py-1.5 lg:flex-nowrap">
          <h1 className={cn('shrink-0 text-sm font-semibold', compactResultActions && 'lg:max-xl:sr-only')}>图片工作台</h1>
          <Tabs className="shrink-0" value={mode} onValueChange={(value) => {
            if (value !== 'create' && value !== 'edit') return
            editRequest.current?.abort()
            setMode(value)
          }}>
            <TabsList aria-label="创作方式">
              <TabsTrigger value="create" className="gap-1.5 px-2.5 text-xs"><Icon name="sparkles" size={13} />文生图</TabsTrigger>
              <TabsTrigger value="edit" className="gap-1.5 px-2.5 text-xs"><Icon name="wand" size={13} />图片编辑</TabsTrigger>
            </TabsList>
          </Tabs>
          <Button type="button" variant="ghost" size="sm" onClick={focusPrompt} className="ml-auto px-1.5 lg:hidden">提示词与设置</Button>
          {editing && <ToggleGroup type="single" value={canvasView} aria-label="画布视图" onValueChange={(value) => {
            if (value === 'input' || value === 'results') {
              editRequest.current?.abort()
              update({ canvasView: value })
            }
          }} className="shrink-0">
            <ToggleGroupItem value="input" size="sm" className="h-7 px-2 text-xs">编辑原图</ToggleGroupItem>
            <ToggleGroupItem value="results" size="sm" className="h-7 px-2 text-xs">任务结果</ToggleGroupItem>
          </ToggleGroup>}
          {!showInput && <>
            {current && <Badge variant={imported ? 'secondary' : statusVariant} className="shrink-0 text-[10px]">{imported ? '导入' : taskStatus[current.status]}</Badge>}
            {recentImages.length > 0 && <ToggleGroup type="single" value={scope} aria-label="结果范围" onValueChange={(value) => {
              if (value === 'task' || value === 'recent') {
                editRequest.current?.abort()
                setGalleryScope({ taskId: current?.id, value })
              }
            }} className="shrink-0 gap-0.5 rounded-md border border-border bg-background p-0.5">
              <ToggleGroupItem value="task" className="h-7 rounded px-2 text-xs data-[state=on]:bg-secondary data-[state=on]:text-foreground">当前任务</ToggleGroupItem>
              <ToggleGroupItem value="recent" className="h-7 rounded px-2 text-xs data-[state=on]:bg-secondary data-[state=on]:text-foreground">近期结果</ToggleGroupItem>
            </ToggleGroup>}
            {selectedImages.length > 0 && <div className="ml-auto flex shrink-0 items-center gap-1.5">
              {multiSelected && <span role="status" className="text-xs tabular-nums text-muted-foreground">已选 {selectedImages.length} 张</span>}
              {multiSelected && <Button size="sm" aria-label="用作参考图" title="用作参考图" onClick={() => void editImages(selectedImages, true)} disabled={readingSelection}>
                <Icon name="image" size={14} /><span className="lg:max-xl:sr-only">用作参考图</span>
              </Button>}
              <Button size="sm" variant={multiSelected ? 'outline' : 'default'} aria-label={editLabel} title={editLabel} onClick={() => void editImages(selectedImages)} disabled={readingSelection}>
                <Icon name="wand" size={14} /><span className={cn(compactResultActions && 'lg:max-xl:sr-only')}>{editLabel}</span>
              </Button>
              <Button variant="outline" size="sm" aria-label={exportLabel} title={exportLabel} onClick={() => setExportIds(visibleSelection)}>
                <Icon name="download" size={14} /><span className={cn(compactResultActions && 'lg:max-xl:sr-only')}>{exportLabel}</span>
              </Button>
            </div>}
            {!imported && current?.status === 'queued' && <Button variant="secondary" size="sm" disabled={busy} onClick={() => void handleTask(false)}>取消排队</Button>}
            {!imported && (current?.status === 'failed' || current?.status === 'canceled') && <Button variant="secondary" size="sm" disabled={busy} onClick={() => void handleTask(true)}>重试任务</Button>}
          </>}
        </div>

        <div ref={importZone} data-edit-drop-target={showInput ? '' : undefined} data-file-drop-target="" className="relative flex min-h-0 flex-1 flex-col">
          {(showInput || inputUrl) && <div className={showInput ? 'flex min-h-0 flex-1 flex-col' : 'hidden'}>
            <CanvasViewport key={inputUrl ?? 'editor'} canZoom={showInput && Boolean(inputUrl)}>
              {inputUrl ? <MaskCanvas src={inputUrl} enableMask={enableMask} /> : (
                <div className="mx-auto grid max-w-md justify-items-center gap-3 text-center">
                  <span className="grid size-12 place-items-center rounded-xl border border-border bg-card text-primary"><Icon name="image" size={22} /></span>
                  <h2 className="text-sm font-medium">添加参考图</h2>
                  <p className="text-xs text-muted-foreground">可拖入最多 {MAX_REFERENCE_IMAGES} 张 PNG、JPEG 或 WebP，单张最大 20 MB</p>
                  <div className="flex flex-wrap justify-center gap-2">
                    <Button size="sm" onClick={() => chooseInput()}><Icon name="upload" size={14} />选择本地图片</Button>
                    {selectedImages.length > 0 && <Button size="sm" variant="outline" onClick={() => void editImages(selectedImages, multiSelected)} disabled={readingSelection}>
                      {readingSelection ? '读取图片中…' : multiSelected ? `用所选 ${selectedImages.length} 张作参考` : '使用当前结果'}
                    </Button>}
                  </div>
                </div>
              )}
            </CanvasViewport>
          </div>}
          {!showInput && <CanvasViewport key={canvasKey} canZoom={images.length > 0} onItemDrag={dragResults} onBackgroundClick={clearResultSelection}
            onReset={resetResultPositions}>
            {images.length > 0 ? <>
              <ResultGallery images={images} selectedIds={visibleSelection} showTask={scope === 'recent'} editingIds={editingIds}
                offsets={positions.current?.key === canvasKey ? positions.current.offsets : undefined} onSelect={selectResult} onAction={actOnImage} />
              {scope === 'task' && current && activeTask(current) && <div className="mt-3"><ResultSkeleton {...taskOutput(current)} /></div>}
            </> : current && activeTask(current) ? (
              <ResultSkeleton {...taskOutput(current)} />
            ) : (
              <div className="mx-auto max-w-lg space-y-3 text-center text-xs">
                <div className="mx-auto grid size-12 place-items-center rounded-xl border border-border bg-secondary text-primary">
                  <Icon name={current && activeTask(current) ? 'clock' : 'image'} size={22} />
                </div>
                <p className="font-medium">{imported ? '导入任务' : current ? taskStatus[current.status] : '生成或导入的图片将在这里显示'}</p>
                {current?.error && <p className="break-words text-destructive">{current.error}</p>}
                {current?.status === 'succeeded' && <p className="text-muted-foreground">此任务的素材已删除</p>}
                {(current?.status === 'failed' || current?.status === 'canceled') && (current.credits_charged ?? 0) > 0 && <p className="text-muted-foreground">已退还 {current.credits_charged} 积分</p>}
              </div>
            )}
          </CanvasViewport>}
          {dropActive && <div className="pointer-events-none absolute inset-0 z-20 grid place-items-center bg-background/70 p-6 backdrop-blur-xs">
            <div className="grid justify-items-center gap-2 rounded-xl border border-dashed border-primary bg-card px-8 py-7 text-center shadow-xl">
              <span className="grid size-10 place-items-center rounded-lg bg-primary/15 text-primary"><Icon name="upload" size={22} /></span>
              <p className="text-sm font-semibold">{showInput ? '松开以用作编辑原图' : '松开以导入当前项目'}</p>
            </div>
          </div>}
        </div>

        <div className="shrink-0 border-t border-border bg-card">
          <div className="flex items-center justify-between px-4 py-2 text-xs">
            <span>最近任务 · {tasks.filter(activeTask).length} 进行中</span>
            <Link to="/history" className="text-primary">全部任务</Link>
          </div>
          {recentTasks.length === 0 ? <p className="px-4 pb-4 text-xs text-muted-foreground">暂无任务</p> :
            <div ref={recentList} onPointerDown={startRecentDrag} onPointerMove={moveRecentDrag} onPointerUp={endRecentDrag}
              onPointerCancel={endRecentDrag} onLostPointerCapture={endRecentDrag}
              onClickCapture={(event) => {
                if (!suppressRecentClick.current || !event.currentTarget.contains(event.target as Node)) return
                suppressRecentClick.current = false
                event.preventDefault()
                event.stopPropagation()
              }}
              onDragStart={(event) => event.preventDefault()}
              className={`flex select-none gap-2 overflow-x-auto px-3 pb-3 ${draggingRecent ? 'cursor-grabbing' : 'cursor-grab'}`}>
              {recentTasks.map((task) => (
                <RecentTaskMenu key={task.id} task={task}
                  onInspect={() => setInspection({ task, tab: 'request' })}
                  onCopy={() => void copyRecentTaskCurl(task)}
                  onCopyPrompt={() => void copyTaskPrompt(task)}
                  onReuse={() => reuseDraft(task)}
                  onUseAsInput={() => void useTaskAsInput(task)}
                  onRetry={() => void retryTask(task)}
                  onDeleteImage={(id) => setPendingDelete({ id })}
                  onDelete={() => setPendingTaskDelete(task)}>
                <div role="button" tabIndex={0} aria-pressed={!showInput && scope === 'task' && current?.id === task.id}
                  onClick={() => openRecentTask(task)}
                  onPointerDown={(event) => {
                    if ((event.target as Element).closest('[data-recent-drag]')) return
                    startResultDrag(event, task)
                  }}
                  onKeyDown={(event) => {
                    if (event.key !== 'Enter' && event.key !== ' ') return
                    event.preventDefault()
                    openRecentTask(task)
                  }}
                  title={task.image_id ? showInput ? '拖到画布可作为编辑原图' : '向上拖到画布可导入，左右拖动可横向滚动' : undefined}
                  className="flex w-52 shrink-0 cursor-pointer items-center gap-2 rounded-lg border border-border bg-white/[0.02] p-2 text-left transition hover:border-white/20 aria-pressed:border-primary">
                  <span data-recent-drag={task.image_id ? '' : undefined}
                    onPointerDown={(event) => startResultDrag(event, task, true)}
                    title={task.image_id ? showInput ? '拖到画布可作为编辑原图' : '拖到画布可作为导入素材' : undefined}
                    className="grid size-10 shrink-0 cursor-grab place-items-center overflow-hidden rounded bg-secondary text-muted-foreground">
                    {task.image_id ? <LoadingImage src={imageFileUrl(task.image_id)} className="size-full" imageClassName="size-full object-cover" alt="" loading="lazy" draggable={false} /> : <Icon name={activeTask(task) ? 'clock' : 'image'} size={15} />}
                  </span>
                  <span className="min-w-0">
                    <span className="block truncate text-[11px]">{task.prompt || (isImportTask(task) ? '导入素材' : '生成任务')}</span>
                    <span className="mt-1 block truncate text-[10px] text-muted-foreground">{isImportTask(task) ? `导入 · ${task.image_ids.length} 张` : taskStatus[task.status]} · {formatTime(task.created_at)}</span>
                  </span>
                </div>
                </RecentTaskMenu>
              ))}
            </div>}
        </div>
      </section>
      <ControlPanel inputUrl={inputUrl} onChooseInput={chooseInput} />
      <input ref={fileInput} type="file" accept="image/png,image/jpeg,image/webp" multiple hidden onChange={(event) => {
        const files = Array.from(event.currentTarget.files ?? [])
        event.currentTarget.value = ''
        if (!files.length) return
        editRequest.current?.abort()
        try {
          useStudioStore.getState().stageEditReferences(files, { append: appendInput.current })
        } catch (error) {
          toast.error(error instanceof Error ? error.message : '无法读取图片')
        }
      }} />
      <ImagePreview image={previewImage} onClose={() => setPreviewImage(null)}
        onDelete={(id) => setPendingDelete({ id, index: previewImage?.index })} onSaved={() => { void refresh() }} />
      {dragImage !== null && <div ref={ghostRef} style={{ transform: 'translate(-9999px, -9999px)' }}
        className="pointer-events-none fixed top-0 left-0 z-[70] size-16 overflow-hidden rounded-lg border border-primary/70 bg-card shadow-2xl will-change-transform">
        <LoadingImage src={imageFileUrl(dragImage)} alt="" className="size-full" imageClassName="size-full object-cover" draggable={false} />
      </div>}
      <ExportDialog open={exportIds !== null} imageIds={exportIds ?? undefined} onOpenChange={(open) => { if (!open) setExportIds(null) }} />
      {inspection && <TaskExchangeDialog key={inspection.task.id}
        task={tasks.find(({ id }) => id === inspection.task.id) ?? inspection.task}
        initialTab={inspection.tab} initialExchange={inspection.exchange} onClose={() => setInspection(null)} />}
      <ConfirmDialog open={pendingDelete !== null} onOpenChange={(open) => { if (!open) setPendingDelete(null) }}
        title="删除图片"
        description={`${pendingDelete?.index === undefined ? '确定删除这张图片？' : `确定删除第 ${pendingDelete.index + 1} 张图片？`}图片会从本地和所有关联项目中移除。`}
        confirmText="删除" destructive onConfirm={() => {
          const image = pendingDelete
          setPendingDelete(null)
          if (image) void deleteImage(image.id)
        }} />
      <ConfirmDialog open={pendingTaskDelete !== null} onOpenChange={(open) => { if (!open) setPendingTaskDelete(null) }}
        title="删除任务记录" description="确定删除该任务？任务中的素材会保留。"
        confirmText="删除" destructive onConfirm={() => {
          const task = pendingTaskDelete
          setPendingTaskDelete(null)
          if (task) void deleteTask(task)
        }} />
    </div>
  )
}
