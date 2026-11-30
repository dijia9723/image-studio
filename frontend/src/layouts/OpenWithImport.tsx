import { useEffect, useRef } from 'react'
import { useNavigate } from 'react-router-dom'
import { toast } from 'sonner'
import { endpoints } from '@/api'
import { usesNativeFileDrop } from '@/lib/droppedImages'
import { loadOpenWithEntries } from '@/lib/openWith'
import { importWorkspaceEntries } from '@/lib/workspaceImport'
import { useStudioStore } from '@/store/useStudioStore'

function whenReady(): Promise<void> {
  if (useStudioStore.getState().ready) return Promise.resolve()
  return new Promise((resolve) => {
    const unsubscribe = useStudioStore.subscribe((state) => {
      if (!state.ready) return
      unsubscribe()
      resolve()
    })
  })
}

// OpenWithImport 处理资源管理器通过“打开方式”传入的文件与文件夹，行为与拖拽导入一致。
export default function OpenWithImport() {
  const navigate = useNavigate()
  const navigateRef = useRef(navigate)

  useEffect(() => {
    navigateRef.current = navigate
  }, [navigate])

  useEffect(() => {
    let active = true
    let running = false
    let queued = false
    let queuedEdit = false

    async function drain(edit: boolean) {
      while (active) {
        const pending = await endpoints.openWith.pending()
        if (!pending.entries.length) {
          if (active && pending.unreadable) toast.error('无法读取打开方式传入的文件或文件夹')
          return
        }
        const progress = toast.loading('正在读取本地文件…', { description: '正在解析文件和文件夹' })
        const entries = await loadOpenWithEntries(pending)
        if (edit && entries.files.length === 1 && !entries.folders.length && !entries.unreadable) {
          edit = false
          useStudioStore.getState().stageEditInput(entries.files[0])
          toast.success('已载入编辑原图', { id: progress })
          continue
        }
        edit = false
        const state = useStudioStore.getState()
        await importWorkspaceEntries(entries, {
          navigate: navigateRef.current,
          progress,
          initial: { projectId: state.projectId, upload: state.upload },
        })
      }
    }

    async function run(edit = false) {
      if (running) {
        // 拖放事件可能早于上一轮读取完成，排队后补一次，避免路径丢失。
        queued = true
        queuedEdit = queuedEdit || edit
        return
      }
      running = true
      try {
        await whenReady()
        let currentEdit = edit
        while (active) {
          await drain(currentEdit)
          currentEdit = queuedEdit
          queuedEdit = false
          if (!queued) break
          queued = false
        }
      } catch (error) {
        toast.error('导入失败', { description: error instanceof Error ? error.message : '请稍后重试' })
      } finally {
        running = false
      }
    }

    void run()
    const onOpen = (event: Event) => {
      const detail = (event as CustomEvent<{ edit?: boolean }>).detail
      void run(detail?.edit === true)
    }
    window.addEventListener('image-studio:open-paths', onOpen)
    // 原生拖放平台由 Wails 事件触发，窗口聚焦无需再轮询待导入路径。
    const onFocus = () => { if (!usesNativeFileDrop()) void run() }
    window.addEventListener('focus', onFocus)
    return () => {
      active = false
      window.removeEventListener('image-studio:open-paths', onOpen)
      window.removeEventListener('focus', onFocus)
    }
  }, [])

  return null
}
