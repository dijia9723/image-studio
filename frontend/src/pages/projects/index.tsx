import { useEffect, useRef, useState, type FormEvent, type MouseEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { toast } from 'sonner'
import ConfirmDialog from '@/components/ConfirmDialog'
import Icon from '@/components/Icon'
import LoadingImage, { ImageLoading } from '@/components/LoadingImage'
import { PageShell } from '@/components/PageShell'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { endpoints, imageFileUrl, type ProjectRecord } from '@/api'
import { formatTime } from '@/lib/format'
import { useStudioStore } from '@/store/useStudioStore'

const projectGridClass = 'grid gap-4 lg:grid-cols-2 xl:grid-cols-3'

function ProjectCard({ project, onDelete }: { project: ProjectRecord; onDelete: (project: ProjectRecord) => void }) {
  const navigate = useNavigate()
  const openTask = useStudioStore((state) => state.openTask)
  const covers = project.covers.map((id) => imageFileUrl(id))

  return (
    <Card className="group relative gap-0 overflow-hidden py-0 transition hover:border-white/15">
      <button
        onClick={() => {
          openTask(project.id)
          navigate('/create')
        }}
        className="block w-full text-left"
      >
        <div className={`grid h-44 auto-rows-fr gap-px bg-border ${covers.length <= 1 ? 'grid-cols-1' : 'grid-cols-2'}`}>
          {covers.length === 0 ? (
            <div className="grid place-items-center bg-secondary text-muted-foreground/50">
              <Icon name="image" size={26} />
            </div>
          ) : (
            covers.map((src) => <LoadingImage key={src} src={src} alt="" imageClassName="size-full object-cover" loading="lazy" />)
          )}
        </div>
        <div className="flex items-center justify-between p-4">
          <span className="min-w-0">
            <b className="block truncate text-xs font-medium">{project.name}</b>
            <i className="mt-1 block text-[9px] not-italic text-muted-foreground">
              {project.image_count} 个文件 · {formatTime(project.updated_at)}更新
            </i>
          </span>
          <Icon name="arrow" size={15} />
        </div>
      </button>
      <Button
        variant="ghost"
        size="icon-sm"
        onClick={() => onDelete(project)}
        className="absolute right-2 top-2 bg-black/50 text-destructive opacity-0 backdrop-blur transition hover:bg-destructive/20 hover:text-destructive group-hover:opacity-100"
        title="删除项目"
      >
        <Icon name="trash" size={13} />
      </Button>
    </Card>
  )
}

export default function ProjectsPage() {
  const createProject = useStudioStore((state) => state.createProject)
  const refreshProjects = useStudioStore((state) => state.refreshProjects)
  const [projects, setProjects] = useState<ProjectRecord[]>([])
  const [creating, setCreating] = useState(false)
  const [name, setName] = useState('')
  const [createError, setCreateError] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [loading, setLoading] = useState(true)
  const [pendingDelete, setPendingDelete] = useState<ProjectRecord | null>(null)
  const createTrigger = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    let active = true
    void endpoints.projects.list().then((items) => {
      if (!active) return
      setProjects((current) => [...current, ...items.filter((item) => !current.some(({ id }) => id === item.id))])
    }).catch((error) => {
      if (active) toast.error(error instanceof Error ? error.message : '加载项目失败')
    }).finally(() => {
      if (active) setLoading(false)
    })
    return () => { active = false }
  }, [])

  function openCreate(event: MouseEvent<HTMLButtonElement>) {
    createTrigger.current = event.currentTarget
    setName('')
    setCreateError('')
    setCreating(true)
  }

  function changeCreating(open: boolean) {
    if (!submitting) setCreating(open)
  }

  const create = async (event: FormEvent) => {
    event.preventDefault()
    if (!name.trim() || submitting) return
    setSubmitting(true)
    setCreateError('')
    try {
      const created = await createProject(name.trim())
      setProjects((current) => [created, ...current.filter(({ id }) => id !== created.id)])
      setCreating(false)
      toast.success('项目已创建')
    } catch (err) {
      setCreateError(err instanceof Error ? err.message : '创建项目失败')
    } finally {
      setSubmitting(false)
    }
  }

  const remove = async (project: ProjectRecord) => {
    try {
      await endpoints.projects.remove(project.id)
      setProjects((current) => current.filter((item) => item.id !== project.id))
      await refreshProjects()
      toast.success('项目已删除')
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '删除项目失败')
    }
  }

  return (
    <PageShell
      label="Projects"
      title="项目"
      description="按创作主题整理画布和素材"
      action={
        <Button type="button" size="sm" aria-haspopup="dialog" onClick={openCreate}>
          <Icon name="plus" size={14} />
          新建项目
        </Button>
      }
    >
      {loading ? (
        <div role="status" className={projectGridClass}>
          <span className="sr-only">正在加载项目…</span>
          {Array.from({ length: 3 }, (_, index) => (
            <Card key={index} className="min-h-[250px] gap-0 overflow-hidden py-0">
              <ImageLoading className="h-44" />
            </Card>
          ))}
        </div>
      ) : (
        <div className={projectGridClass}>
          {projects.map((project) => (
            <ProjectCard key={project.id} project={project} onDelete={setPendingDelete} />
          ))}
          <Button
            type="button"
            variant="outline"
            aria-haspopup="dialog"
            onClick={openCreate}
            className="h-auto min-h-[250px] w-full flex-col gap-2 border-dashed text-muted-foreground hover:text-foreground"
          >
            <Icon name="plus" size={24} />
            <span className="text-xs font-normal">新建项目</span>
          </Button>
        </div>
      )}
      <Dialog open={creating} onOpenChange={changeCreating}>
        <DialogContent closeDisabled={submitting} className="max-w-sm" onCloseAutoFocus={(event) => {
          event.preventDefault()
          createTrigger.current?.focus()
        }}>
          <DialogHeader className="pr-8">
            <DialogTitle>新建项目</DialogTitle>
            <DialogDescription>输入名称创建一个空白项目。</DialogDescription>
          </DialogHeader>
          <form onSubmit={create} className="grid gap-4">
            <div className="grid gap-2">
              <Label htmlFor="project-name">项目名称</Label>
              <Input id="project-name" value={name} onChange={(event) => setName(event.target.value)}
                placeholder="例如：产品设计" readOnly={submitting} />
              {createError && <p role="alert" className="text-xs text-destructive">{createError}</p>}
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" size="sm" disabled={submitting} onClick={() => changeCreating(false)}>取消</Button>
              <Button type="submit" size="sm" disabled={!name.trim() || submitting}>{submitting ? '创建中…' : '创建'}</Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={pendingDelete !== null}
        onOpenChange={(open) => { if (!open) setPendingDelete(null) }}
        title="删除项目"
        description={pendingDelete ? `确定删除项目「${pendingDelete.name}」？项目内的任务和图片会移到最近更新的其他项目。` : ''}
        confirmText="删除"
        destructive
        onConfirm={() => {
          const project = pendingDelete
          setPendingDelete(null)
          if (project) void remove(project)
        }}
      />
    </PageShell>
  )
}
