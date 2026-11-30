import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { toast } from 'sonner'
import Icon from '@/components/Icon'
import { isFileDrag, readDroppedItems, usesNativeFileDrop } from '@/lib/droppedImages'
import { importWorkspaceEntries } from '@/lib/workspaceImport'
import { useStudioStore } from '@/store/useStudioStore'

function editTarget(event: DragEvent) {
  return event.target instanceof Element ? event.target.closest('[data-edit-drop-target]') : null
}

export default function WorkspaceDrop() {
  const navigate = useNavigate()
  const [dragging, setDragging] = useState<'edit' | 'import' | null>(null)
  const importing = useRef(false)

  useEffect(() => {
    function dragOver(event: DragEvent) {
      if (!event.dataTransfer || !isFileDrag(event.dataTransfer)) return
      event.preventDefault()
      event.dataTransfer.dropEffect = importing.current ? 'none' : 'copy'
      if (!importing.current) {
        const multiple = Array.from(event.dataTransfer.items).filter((item) => item.kind === 'file').length > 1
        setDragging(editTarget(event) && !multiple ? 'edit' : 'import')
      }
    }

    function dragLeave(event: DragEvent) {
      if (!event.relatedTarget) setDragging(null)
    }

    function endDrag() { setDragging(null) }

    async function drop(event: DragEvent) {
      endDrag()
      if (!event.dataTransfer || !isFileDrag(event.dataTransfer)) return
      event.preventDefault()
      // 桌面端拖入的 File 无法读取内容，改由 Wails 原生事件按路径导入。
      if (usesNativeFileDrop()) return
      if (importing.current) return

      importing.current = true
      const initial = useStudioStore.getState()
      const target = editTarget(event)
      const progress = toast.loading('正在读取拖入的文件…', { description: '正在解析文件和文件夹' })
      try {
        const entries = await readDroppedItems(event.dataTransfer)
        await importWorkspaceEntries(entries, {
          navigate,
          progress,
          target,
          initial: { projectId: initial.projectId, upload: initial.upload },
        })
      } finally {
        importing.current = false
      }
    }

    window.addEventListener('dragover', dragOver)
    window.addEventListener('dragleave', dragLeave)
    window.addEventListener('dragend', endDrag)
    window.addEventListener('drop', drop)
    return () => {
      window.removeEventListener('dragover', dragOver)
      window.removeEventListener('dragleave', dragLeave)
      window.removeEventListener('dragend', endDrag)
      window.removeEventListener('drop', drop)
    }
  }, [navigate])

  if (!dragging) return null
  return (
    <div className="pointer-events-none fixed inset-0 z-60 grid place-items-center bg-background/70 p-6 backdrop-blur-xs" aria-hidden="true">
      <div className="grid w-full max-w-md justify-items-center gap-2 rounded-xl border border-dashed border-primary bg-card px-5 py-9 text-center shadow-xl">
        <span className="grid size-10 place-items-center rounded-lg bg-primary/15 text-primary"><Icon name="upload" size={22} /></span>
        <p className="text-sm font-semibold">{dragging === 'edit' ? '松开以用作编辑原图' : '松开以导入'}</p>
        <p className="text-xs text-muted-foreground">{dragging === 'edit' ? '拖入单张 PNG、JPEG 或 WebP 图片' : '图片加入当前项目的导入任务，文件夹创建新项目'}</p>
      </div>
    </div>
  )
}
