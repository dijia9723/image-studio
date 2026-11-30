import { Link } from 'react-router-dom'
import Icon from '@/components/Icon'
import { Button } from '@/components/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { appName } from '@/lib/desktopRuntime'
import { useStudioStore } from '@/store/useStudioStore'

export default function Header() {
  const nativeTitlebar = new URLSearchParams(window.location.search).get('native-titlebar') === '1'
  const balance = useStudioStore((state) => state.balance)
  const projects = useStudioStore((state) => state.projects)
  const projectId = useStudioStore((state) => state.projectId)
  const setProject = useStudioStore((state) => state.setProject)

  return (
    <header className="fixed inset-x-0 top-0 z-40 flex h-11 items-center border-b border-border bg-background/95 px-3 backdrop-blur-md">
      {!nativeTitlebar && <div className="flex w-auto shrink-0 items-center gap-2.5 md:w-[200px]">
        <img src={`${import.meta.env.BASE_URL}image-studio-logo.png`} alt="" width={26} height={26} className="size-6.5 shrink-0" />
        <span className="text-sm font-semibold tracking-tight">{appName}</span>
      </div>}
      <div className="flex min-w-0 flex-1 items-center gap-2 px-2 text-xs text-muted-foreground">
        <span className="hidden md:inline">工作空间</span>
        <span className="hidden md:inline">/</span>
        <Select value={projectId ? String(projectId) : ''} onValueChange={(value) => setProject(Number(value))}>
          <SelectTrigger
            size="sm"
            aria-label="切换项目"
            className="h-7 w-auto max-w-[46vw] gap-1.5 border-none bg-transparent px-1.5 text-xs text-foreground/80 shadow-none hover:bg-accent md:max-w-56"
          >
            <Icon name="layers" size={12} />
            <SelectValue placeholder={projects.length > 0 ? '选择项目' : '加载项目…'} />
          </SelectTrigger>
          <SelectContent align="start" className="max-w-64">
            {projects.map((project) => (
              <SelectItem key={project.id} value={String(project.id)} className="text-xs">
                {project.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <div className="ml-auto flex items-center gap-3">
        <Button
          asChild
          variant="secondary"
          size="sm"
          className="hidden h-7 gap-1.5 px-2.5 text-[11px] font-normal text-muted-foreground sm:inline-flex"
        >
          <Link to="/settings" title="查看积分账户">
            <Icon name="sparkles" size={11} />
            积分 {balance}
          </Link>
        </Button>
      </div>
    </header>
  )
}
