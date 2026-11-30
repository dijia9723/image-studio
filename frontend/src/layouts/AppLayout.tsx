import { useEffect } from 'react'
import { Outlet } from 'react-router-dom'
import Header from '@/components/Header'
import MobileNav from '@/components/MobileNav'
import Sidebar from '@/components/Sidebar'
import { isDesktopWebview } from '@/lib/desktopRuntime'
import { activeTask } from '@/lib/tasks'
import { useStudioStore } from '@/store/useStudioStore'
import OpenWithImport from './OpenWithImport'
import WorkspaceDrop from './WorkspaceDrop'

export default function AppLayout() {
  const init = useStudioStore((state) => state.init)
  const refresh = useStudioStore((state) => state.refresh)
  const hasActive = useStudioStore((state) => state.tasks.some(activeTask))

  useEffect(() => {
    void init()
  }, [init])

  useEffect(() => {
    if (!hasActive) return
    let stopped = false
    let timer: number
    async function poll() {
      try { await refresh() } catch { /* Keep the last confirmed task list. */ }
      if (!stopped) timer = window.setTimeout(poll, 1600)
    }
    timer = window.setTimeout(poll, 1200)
    return () => { stopped = true; clearTimeout(timer) }
  }, [hasActive, refresh])

  return (
    <div data-file-drop-target="" className="min-h-screen bg-background text-foreground">
      <Header />
      <Sidebar />
      <main className="min-h-screen pt-11 pb-14 md:pb-0 md:pl-13">
        <Outlet />
      </main>
      <MobileNav />
      <WorkspaceDrop />
      {isDesktopWebview && <OpenWithImport />}
    </div>
  )
}
