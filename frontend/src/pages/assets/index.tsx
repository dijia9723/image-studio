import { useEffect, useMemo, useRef, useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { toast } from 'sonner'
import ConfirmDialog from '@/components/ConfirmDialog'
import ExportDialog from '@/components/ExportDialog'
import Icon from '@/components/Icon'
import ImageContextMenu from '@/components/ImageContextMenu'
import LoadingImage, { ImageLoading } from '@/components/LoadingImage'
import { PageShell, Search } from '@/components/PageShell'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  endpoints,
  imageFileUrl,
  type ImageRecord,
  type ProjectRecord,
} from '@/api'
import { formatSize } from '@/lib/format'
import { ImagePreviewDialog } from '@/pages/create/ResultGallery'
import { useStudioStore } from '@/store/useStudioStore'

const TABS = [
  { key: 'all', label: '全部' },
  { key: 'today', label: '今天' },
  { key: 'week', label: '本周' },
] as const

type TabKey = (typeof TABS)[number]['key']
const PROJECT_PAGE_SIZE = 24
const assetGridClass = 'grid grid-cols-2 gap-3 lg:grid-cols-3 xl:grid-cols-4'

function withinDays(value: string, days: number) {
  const time = new Date(value).getTime()
  if (Number.isNaN(time)) return false
  return Date.now() - time < days * 86_400_000
}

function AssetCard({
  item,
  projects,
  currentProjectId,
  onDelete,
  onEdit,
  onExport,
  onPreview,
  onAddToProject,
}: {
  item: ImageRecord
  projects: ProjectRecord[]
  currentProjectId: number | null
  onDelete: (id: number) => void
  onEdit: (id: number) => void
  onExport: (id: number) => void
  onPreview: (id: number) => void
  onAddToProject: (projectId: number, imageId: number) => void
}) {
  return (
    <Card className="group gap-0 overflow-hidden py-0">
      <div className="relative overflow-hidden">
        <ImageContextMenu imageId={item.id} onDelete={onDelete}>
          <button type="button" onClick={() => onPreview(item.id)} className="block w-full cursor-zoom-in" aria-label={`预览 ${item.prompt || item.file_name}`}>
            <LoadingImage
              src={imageFileUrl(item.id)}
              className="aspect-[4/5] w-full"
              imageClassName="size-full object-cover transition-transform duration-300 group-hover:scale-[1.02]"
              alt={item.prompt || item.file_name}
              loading="lazy"
              draggable={false}
            />
          </button>
        </ImageContextMenu>
        <div className="absolute inset-x-0 bottom-0 flex flex-wrap items-center justify-end gap-1 bg-gradient-to-t from-black/75 p-2 pt-6 transition md:opacity-0 md:group-hover:opacity-100 md:group-focus-within:opacity-100">
          <Select value="" onValueChange={(value) => onAddToProject(Number(value), item.id)}>
            <SelectTrigger
              size="sm"
              className="h-7 w-auto min-w-20 border-white/15 bg-popover/90 px-1.5 text-[9px]"
              aria-label="导入到项目"
            >
              <SelectValue placeholder="导入到项目" />
            </SelectTrigger>
            <SelectContent>
              {projects.map((project) => (
                <SelectItem key={project.id} value={String(project.id)} disabled={project.id === currentProjectId} className="text-[10px]">
                  {project.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          {item.format.toLowerCase() !== 'gif' && <Button variant="secondary" size="icon-sm" aria-label="用作编辑输入" title="用作编辑输入" onClick={() => onEdit(item.id)}>
            <Icon name="wand" size={14} />
          </Button>}
          <Button variant="secondary" size="icon-sm" title="导出" onClick={() => onExport(item.id)}>
            <Icon name="download" size={14} />
          </Button>
          <Button
            variant="ghost"
            size="icon-sm"
            onClick={() => onDelete(item.id)}
            className="text-destructive hover:bg-destructive/10 hover:text-destructive"
            title="删除"
          >
            <Icon name="trash" size={14} />
          </Button>
        </div>
      </div>
      <div className="p-3">
        <h3 className="truncate text-xs font-medium">{item.prompt || item.file_name}</h3>
        <p className="mt-1 text-[9px] text-muted-foreground">
          {item.width} × {item.height} · {item.format.toUpperCase()}
          {item.size ? ` · ${formatSize(item.size)}` : ''}
        </p>
      </div>
    </Card>
  )
}

export default function AssetsPage() {
  const location = useLocation()
  const navigate = useNavigate()
  const projectId = useStudioStore((state) => state.projectId)
  const storeProjects = useStudioStore((state) => state.projects)
  const projectName = storeProjects.find((project) => project.id === projectId)?.name ?? ''

  const [images, setImages] = useState<ImageRecord[]>([])
  const [projects, setProjects] = useState<ProjectRecord[]>([])
  const [tab, setTab] = useState<TabKey>('all')
  const [query, setQuery] = useState('')
  const [loading, setLoading] = useState(true)
  const [loadingMore, setLoadingMore] = useState(false)
  const [hasMore, setHasMore] = useState(false)
  const [pendingDelete, setPendingDelete] = useState<number | null>(null)
  const [exportId, setExportId] = useState<number | null>(null)
  const [preview, setPreview] = useState<ImageRecord | null>(null)
  const loadScope = useRef<symbol | null>(null)
  const editRequest = useRef<AbortController | null>(null)
  const loadMoreSentinel = useRef<HTMLDivElement | null>(null)

  useEffect(() => {
    const scope = Symbol()
    loadScope.current = scope
    setLoading(true)
    setLoadingMore(false)
    setHasMore(false)
    setQuery('')
    setTab('all')
    setPendingDelete(null)
    setExportId(null)
    setPreview(null)
    async function load() {
      try {
        const [imageList, projectList] = await Promise.all([
          projectId ? endpoints.projects.images(projectId, undefined, PROJECT_PAGE_SIZE) : endpoints.images.list({ limit: PROJECT_PAGE_SIZE }),
          endpoints.projects.list(),
        ])
        if (loadScope.current !== scope) return
        setImages(imageList)
        setProjects(projectList)
        setHasMore(imageList.length === PROJECT_PAGE_SIZE)
      } catch (err) {
        if (loadScope.current === scope) {
          setImages([])
          toast.error(err instanceof Error ? err.message : '加载素材失败')
        }
      } finally {
        if (loadScope.current === scope) setLoading(false)
      }
    }
    void load()
    return () => {
      loadScope.current = null
      editRequest.current?.abort()
    }
  }, [location.key, projectId])

  async function loadMore() {
    const cursor = images.at(-1)?.id
    const scope = loadScope.current
    if (!cursor || loadingMore) return
    setLoadingMore(true)
    try {
      const page = projectId
        ? await endpoints.projects.images(projectId, cursor, PROJECT_PAGE_SIZE)
        : await endpoints.images.list({ before: cursor, limit: PROJECT_PAGE_SIZE })
      if (loadScope.current !== scope) return
      setImages((current) => [...current, ...page])
      setHasMore(page.length === PROJECT_PAGE_SIZE)
    } catch (error) {
      if (loadScope.current === scope) toast.error(error instanceof Error ? error.message : '加载素材失败')
    } finally {
      if (loadScope.current === scope) setLoadingMore(false)
    }
  }

  async function editAsset(imageId: number) {
    editRequest.current?.abort()
    const request = new AbortController()
    editRequest.current = request
    try {
      const file = await endpoints.images.editInput(imageId, request.signal)
      if (request.signal.aborted) return
      useStudioStore.getState().stageEditInput(file)
      navigate('/create')
    } catch (error) {
      if (!request.signal.aborted) toast.error(error instanceof Error ? error.message : '读取图片失败')
    } finally {
      if (editRequest.current === request) editRequest.current = null
    }
  }

  useEffect(() => {
    const node = loadMoreSentinel.current
    if (!node || !hasMore || loadingMore) return
    const observer = new IntersectionObserver((entries) => {
      if (entries.some((entry) => entry.isIntersecting)) void loadMore()
    }, { rootMargin: '300px' })
    observer.observe(node)
    return () => observer.disconnect()
  }, [hasMore, loadingMore, images.length, projectId])

  const counts = useMemo(
    () => ({
      all: images.length,
      today: images.filter((item) => withinDays(item.created_at, 1)).length,
      week: images.filter((item) => withinDays(item.created_at, 7)).length,
    }),
    [images],
  )

  const filtered = useMemo(() => {
    const keyword = query.trim().toLowerCase()
    return images.filter((item) => {
      if (keyword && !`${item.prompt} ${item.file_name}`.toLowerCase().includes(keyword)) return false
      if (tab === 'today') return withinDays(item.created_at, 1)
      if (tab === 'week') return withinDays(item.created_at, 7)
      return true
    })
  }, [images, query, tab])

  const removeImage = async (id: number) => {
    try {
      await useStudioStore.getState().removeImage(id)
      setImages((current) => current.filter((item) => item.id !== id))
      setPreview((current) => current?.id === id ? null : current)
      toast.success('图片已删除')
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '删除失败')
    }
  }

  const addToProject = async (projectIdValue: number, imageId: number) => {
    try {
      await endpoints.projects.addImage(projectIdValue, imageId)
      const state = useStudioStore.getState()
      toast.success('素材已导入项目', { action: { label: '打开项目', onClick: () => {
        state.openTask(projectIdValue)
        navigate('/create')
      } } })
      void state.refreshProjects().catch(() => undefined)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '加入项目失败')
    }
  }

  return (
    <PageShell
      label="Library"
      title="素材库"
      description="当前项目的生成结果、导入素材和收藏内容"
      action={<Search value={query} onChange={setQuery} placeholder="搜索提示词或文件名" />}
    >
      {projectId && (
        <div className="mb-4 flex items-center gap-2 text-[10px] text-muted-foreground">
          当前项目：{projectName || `#${projectId}`}
        </div>
      )}

      <Tabs value={tab} onValueChange={(value) => setTab(value as TabKey)}>
        <TabsList variant="line" className="mb-5 w-full justify-start">
          {TABS.map((item) => (
            <TabsTrigger key={item.key} value={item.key} className="flex-none px-3 text-[11px]">
              {item.label} {counts[item.key]}
            </TabsTrigger>
          ))}
        </TabsList>
      </Tabs>

      {loading ? (
        <div role="status" className={assetGridClass}>
          <span className="sr-only">正在加载素材…</span>
          {Array.from({ length: 4 }, (_, index) => (
            <Card key={index} className="gap-0 overflow-hidden py-0">
              <ImageLoading className="aspect-[4/5]" />
              <div aria-hidden="true" className="h-14" />
            </Card>
          ))}
        </div>
      ) : filtered.length === 0 ? (
        <div className="grid place-items-center rounded-lg border border-dashed border-border py-20 text-muted-foreground">
          <Icon name="image" size={28} />
          <p className="mt-3 text-[11px]">{images.length === 0 ? '还没有生成图片，去工作台创建第一个任务' : '没有匹配的图片'}</p>
        </div>
      ) : (
        <div className={assetGridClass}>
          {filtered.map((item) => (
            <AssetCard
              key={item.id}
              item={item}
              projects={projects}
              currentProjectId={projectId}
              onDelete={setPendingDelete}
              onEdit={editAsset}
              onExport={setExportId}
              onPreview={(id) => setPreview(images.find((item) => item.id === id) ?? null)}
              onAddToProject={addToProject}
            />
          ))}
        </div>
      )}
      {!loading && hasMore && <div ref={loadMoreSentinel} className="mt-4 py-4 text-center text-[11px] text-muted-foreground">
        {loadingMore ? '正在加载更多素材…' : '继续向下滚动加载更多'}
      </div>}
      <ConfirmDialog
        open={pendingDelete !== null}
        onOpenChange={(open) => { if (!open) setPendingDelete(null) }}
        title="删除图片"
        description="确定删除这张图片？图片会从本地和所有关联项目中移除。"
        confirmText="删除"
        destructive
        onConfirm={() => {
          const id = pendingDelete
          setPendingDelete(null)
          if (id !== null) void removeImage(id)
        }}
      />
      <ImagePreviewDialog
        image={preview && { id: preview.id, alt: preview.prompt || preview.file_name, prompt: preview.prompt }}
        onClose={() => setPreview(null)}
        onDelete={setPendingDelete}
        onSaved={(record) => setImages((current) => current.map((item) => item.id === record.id ? record : item))}
      />
      <ExportDialog open={exportId !== null} imageId={exportId} onOpenChange={(open) => { if (!open) setExportId(null) }} />
    </PageShell>
  )
}
