import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { toast } from 'sonner'
import ConfirmDialog from '@/components/ConfirmDialog'
import ExportDialog from '@/components/ExportDialog'
import Icon from '@/components/Icon'
import LoadingImage from '@/components/LoadingImage'
import { PageShell, Search } from '@/components/PageShell'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { endpoints, imageFileUrl, type TaskRecord } from '@/api'
import { formatTime } from '@/lib/format'
import { activeTask, isImportTask, taskStatus } from '@/lib/tasks'
import { useStudioStore } from '@/store/useStudioStore'

const filters = [
  ['all', '全部'], ['active', '进行中'], ['succeeded', '已完成'], ['failed', '失败'], ['canceled', '已取消'], ['import', '导入'],
] as const

type Filter = (typeof filters)[number][0]
const TASK_PAGE_SIZE = 20

function matchesFilter(task: TaskRecord, filter: Filter) {
  if (filter === 'active') return activeTask(task)
  if (filter === 'import') return isImportTask(task)
  return filter === 'all' || task.status === filter
}

function statusVariant(status: TaskRecord['status']) {
  if (status === 'failed') return 'destructive' as const
  if (status === 'succeeded') return 'success' as const
  if (status === 'canceled') return 'secondary' as const
  return 'warning' as const
}

export default function HistoryPage() {
  const { tasks, refresh, openTask, selectTask, projectId, projects } = useStudioStore()
  const currentProject = projects.find((project) => project.id === projectId)
  const [older, setOlder] = useState<TaskRecord[]>([])
  const [more, setMore] = useState(true)
  const [filter, setFilter] = useState<Filter>('all')
  const [query, setQuery] = useState('')
  const [busy, setBusy] = useState(false)
  const [loadingMore, setLoadingMore] = useState(false)
  const loadMoreSentinel = useRef<HTMLDivElement | null>(null)
  const [pendingRemove, setPendingRemove] = useState<TaskRecord | null>(null)
  const [exportId, setExportId] = useState<number | null>(null)
  const keyword = query.trim().toLowerCase()
  const paginationCursor = older.at(-1)?.id ?? tasks.slice(0, 100).at(-1)?.id
  const records = [...new Map([...older, ...tasks].map((task) => [task.id, task])).values()].sort((a, b) => b.id - a.id)
  const visible = records.filter((task) =>
    matchesFilter(task, filter) &&
    (!keyword || [task.prompt, isImportTask(task) ? '导入' : task.model_name, String(task.id)].some((value) => value?.toLowerCase().includes(keyword))),
  )

  useEffect(() => {
    setOlder([])
    setMore(true)
    setLoadingMore(false)
    setPendingRemove(null)
    setExportId(null)
    void refresh().catch((err: Error) => toast.error(err.message))
  }, [refresh, projectId])

  async function loadOlder() {
    if (loadingMore || busy || !paginationCursor) return
    setLoadingMore(true)
    try {
      const page = await endpoints.tasks.list({ projectId, before: paginationCursor, limit: TASK_PAGE_SIZE })
      if (useStudioStore.getState().projectId !== projectId) return
      setOlder((items) => [...items, ...page])
      setMore(page.length === TASK_PAGE_SIZE)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '加载任务失败')
    } finally {
      setLoadingMore(false)
    }
  }

  useEffect(() => {
    const node = loadMoreSentinel.current
    if (!node || !more || loadingMore) return
    const observer = new IntersectionObserver((entries) => {
      if (entries.some((entry) => entry.isIntersecting)) void loadOlder()
    }, { rootMargin: '300px' })
    observer.observe(node)
    return () => observer.disconnect()
  }, [more, loadingMore, paginationCursor, projectId, busy])

  async function run(action: () => Promise<void>) {
    if (busy) return
    setBusy(true)
    try {
      await action()
    } catch (err) {
      toast.error('任务操作失败', { description: err instanceof Error ? err.message : '请稍后重试' })
    } finally {
      setBusy(false)
    }
  }

  function performAction(task: TaskRecord, type: 'cancel' | 'retry' | 'remove') {
    void run(async () => {
      await endpoints.tasks[type](task.id)
      toast.success(type === 'remove' ? '任务已删除' : type === 'cancel' ? '已取消排队' : '任务已重试', {
        description: type === 'remove' ? '任务中的素材会保留' : type === 'cancel' ? '该任务不会再开始生成' : '已重新加入生成队列',
      })
      if (type === 'remove') setOlder((items) => items.filter((item) => item.id !== task.id))
      if (type === 'cancel') {
        const updated = await endpoints.tasks.get(task.id)
        setOlder((items) => items.map((item) => item.id === updated.id ? updated : item))
      }
      await refresh()
    })
  }

  function action(task: TaskRecord, type: 'cancel' | 'retry' | 'remove') {
    if (type === 'remove') {
      setPendingRemove(task)
      return
    }
    performAction(task, type)
  }

  function viewTask(task: TaskRecord) {
    if (task.project_id === null) {
      selectTask(task.id)
      return
    }
    openTask(task.project_id, task.id)
  }

  return (
    <PageShell
      label="Activity"
      title="任务管理"
      description={`${currentProject ? `当前项目：${currentProject.name} · ` : ''}查看生成进度、历史结果和导入素材`}
      action={<Search value={query} onChange={setQuery} placeholder="搜索任务编号、模型或任务名称" />}>
      <Tabs value={filter} onValueChange={(value) => setFilter(value as Filter)}>
        <TabsList variant="line" className="mb-4 w-full flex-wrap justify-start">
          {filters.map(([key, label]) => (
            <TabsTrigger key={key} value={key} className="flex-none px-3 text-xs">{label}</TabsTrigger>
          ))}
        </TabsList>
      </Tabs>
      {visible.length === 0 ? <p className="rounded-lg border border-dashed border-border p-8 text-center text-xs text-muted-foreground">没有符合条件的任务</p> :
        <div className="divide-y divide-border rounded-xl border border-border bg-card">
          {visible.map((task) => {
            const imported = isImportTask(task)
            const title = task.prompt || (imported ? '导入素材' : '')
            const exportIds = imported && task.image_ids.length > 1 ? [] : task.image_ids
            return <article key={task.id} className="grid min-w-0 gap-3 p-3 md:grid-cols-[minmax(0,1fr)_auto] md:items-start">
              <div className="flex min-w-0 gap-3">
                <span className="grid size-12 shrink-0 place-items-center overflow-hidden rounded-md bg-secondary text-muted-foreground">
                  {task.image_id ? <LoadingImage src={imageFileUrl(task.image_id)} loading="lazy" alt="" className="size-full" imageClassName="size-full object-cover" /> : <Icon name={imported ? 'upload' : 'clock'} size={18} />}
                </span>
                <div className="min-w-0 space-y-1">
                  <p className="truncate text-xs font-medium" title={title}>{title}</p>
                  <p className="text-[11px] text-muted-foreground">{!imported && task.model_name ? `${task.model_name} · ` : ''}{formatTime(task.created_at)}</p>
                  <div className="flex flex-wrap items-center gap-2 text-[11px] text-muted-foreground">
                    {imported ? <Badge variant="secondary" className="text-[10px]">导入</Badge> :
                      <Badge variant={statusVariant(task.status)} className="text-[10px]">{taskStatus[task.status]}</Badge>}
                    {task.image_ids.length > 0 && <span>{task.image_ids.length} 张</span>}
                    {!imported && task.credits_charged !== null && <span>{task.credits_charged} 积分</span>}
                  </div>
                  {task.error && <p className="break-words text-[11px] text-destructive/85">{task.error}</p>}
                </div>
              </div>
              <div className="flex flex-wrap gap-1.5">
                {(task.project_id !== null || tasks.some((item) => item.id === task.id)) && <Button asChild variant="secondary" size="sm"><Link to="/create" state={{ taskId: task.id, projectId: task.project_id }} onClick={() => viewTask(task)}>查看</Link></Button>}
                {exportIds.map((id, index) => <Button key={id} variant="secondary" size="sm" onClick={() => setExportId(id)}>{exportIds.length > 1 ? '导出 ' + (index + 1) : '导出'}</Button>)}
                {!imported && task.status === 'queued' && <Button variant="secondary" size="sm" disabled={busy} onClick={() => action(task, 'cancel')}>取消排队</Button>}
                {!imported && (task.status === 'failed' || task.status === 'canceled') && <Button variant="secondary" size="sm" disabled={busy} onClick={() => action(task, 'retry')}>重试</Button>}
                {!activeTask(task) && <Button variant="outline" size="sm" disabled={busy} onClick={() => action(task, 'remove')} className="text-destructive hover:bg-destructive/10 hover:text-destructive">删除</Button>}
              </div>
            </article>
          })}
        </div>}
      {more && records.length >= TASK_PAGE_SIZE && <div ref={loadMoreSentinel} className="mt-4 py-4 text-center text-[11px] text-muted-foreground">
        {loadingMore ? '正在加载更早的任务…' : '继续向下滚动加载更多'}
      </div>}
      <ConfirmDialog
        open={pendingRemove !== null}
        onOpenChange={(open) => { if (!open) setPendingRemove(null) }}
        title="删除任务记录"
        description={pendingRemove ? '确定删除该任务？任务中的素材会保留。' : ''}
        confirmText="删除"
        destructive
        onConfirm={() => {
          const task = pendingRemove
          setPendingRemove(null)
          if (task) performAction(task, 'remove')
        }}
      />
      <ExportDialog open={exportId !== null} imageId={exportId} onOpenChange={(open) => { if (!open) setExportId(null) }} />
    </PageShell>
  )
}
