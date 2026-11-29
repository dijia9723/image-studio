import { useCallback, useEffect, useState } from 'react'
import type { FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { toast } from 'sonner'
import ConfirmDialog from '@/components/ConfirmDialog'
import Icon from '@/components/Icon'
import { PageShell } from '@/components/PageShell'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { endpoints, imageFileUrl, type ProjectRecord } from '@/api'
import { formatTime } from '@/lib/format'
import { useStudioStore } from '@/store/useStudioStore'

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
        <div className={`grid h-44 gap-px bg-border ${covers.length === 1 ? 'grid-cols-1' : 'grid-cols-2'}`}>
          {covers.length === 0 ? (
            <div className="grid place-items-center bg-secondary text-muted-foreground/50">
              <Icon name="image" size={26} />
            </div>
          ) : (
            covers.map((src) => <img key={src} src={src} className="h-full w-full object-cover" loading="lazy" />)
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
  const navigate = useNavigate()
  const setProject = useStudioStore((state) => state.setProject)
  const refreshProjects = useStudioStore((state) => state.refreshProjects)
  const [projects, setProjects] = useState<ProjectRecord[]>([])
  const [creating, setCreating] = useState(false)
  const [name, setName] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [loading, setLoading] = useState(true)
  const [pendingDelete, setPendingDelete] = useState<ProjectRecord | null>(null)

  const load = useCallback(async () => {
    try {
      setProjects(await endpoints.projects.list())
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '加载项目失败')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const create = async (event: FormEvent) => {
    event.preventDefault()
    if (!name.trim() || submitting) return
    setSubmitting(true)
    try {
      const created = await endpoints.projects.create({ name: name.trim() })
      setName('')
      setCreating(false)
      toast.success('项目已创建')
      await load()
      setProject(created.id)
      await refreshProjects()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '创建项目失败')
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
        <Button size="sm" className="text-xs" onClick={() => setCreating(true)}>
          <Icon name="plus" size={14} />
          新建项目
        </Button>
      }
    >
      {creating && (
        <form onSubmit={create} className="mb-4 flex flex-wrap items-center gap-2">
          <Input
            autoFocus
            value={name}
            onChange={(event) => setName(event.target.value)}
            placeholder="项目名称，例如：霓虹魔法少女"
            className="h-9 w-full max-w-xs text-xs"
          />
          <Button type="submit" size="sm" className="text-xs" disabled={!name.trim() || submitting}>
            {submitting ? '创建中…' : '创建'}
          </Button>
          <Button type="button" variant="outline" size="sm" className="text-xs" onClick={() => setCreating(false)}>
            取消
          </Button>
        </form>
      )}

      {loading ? (
        <p className="py-16 text-center text-[11px] text-muted-foreground">正在加载项目…</p>
      ) : (
        <div className="grid gap-4 lg:grid-cols-2 xl:grid-cols-3">
          {projects.map((project) => (
            <ProjectCard key={project.id} project={project} onDelete={setPendingDelete} />
          ))}
          <Button
            variant="outline"
            onClick={() => (projects.length === 0 ? setCreating(true) : navigate('/create'))}
            className="h-auto min-h-[250px] w-full flex-col gap-2 border-dashed text-muted-foreground hover:text-foreground"
          >
            <Icon name="plus" size={24} />
            <span className="text-xs font-normal">
              {projects.length === 0 ? '新建空白项目' : '去工作台创建作品'}
            </span>
          </Button>
        </div>
      )}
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
