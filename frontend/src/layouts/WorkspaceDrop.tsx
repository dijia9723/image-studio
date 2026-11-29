import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { toast } from 'sonner'
import { endpoints, MAX_EDIT_IMAGE_BYTES, type ProjectRecord } from '@/api'
import Icon from '@/components/Icon'
import { isFileDrag, readDroppedItems } from '@/lib/droppedImages'
import { isEditInputFormat } from '@/lib/images'
import { useStudioStore } from '@/store/useStudioStore'

function canImport(file: File) {
  return isEditInputFormat(file) || file.type === 'image/gif'
    || ((!file.type || file.type === 'application/octet-stream') && /\.gif$/i.test(file.name))
}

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
      if (importing.current) return

      importing.current = true
      const initial = useStudioStore.getState()
      const destinationProjectId = initial.projectId
      const target = editTarget(event)
      const progress = toast.loading('正在读取拖入的文件…', { description: '正在解析文件和文件夹' })
      try {
        const { files, folders, unreadable } = await readDroppedItems(event.dataTransfer)
        if (!files.length && !folders.length) {
          throw new Error(unreadable ? '无法读取拖入的文件或文件夹' : '未读取到可导入的文件或文件夹')
        }
        if (target && files.length === 1 && !folders.length && !unreadable) {
          const state = useStudioStore.getState()
          if (!target.isConnected || state.mode !== 'edit' || state.projectId !== initial.projectId ||
            state.upload !== initial.upload || !target.hasAttribute('data-edit-drop-target')) {
            toast.dismiss(progress)
            return
          }
          state.stageEditInput(files[0])
          toast.success('已载入编辑原图', { id: progress })
          return
        }

        let imported = 0
        let skipped = unreadable
        let firstError = unreadable ? '部分文件或文件夹无法读取' : ''
        let importedFilesTask: { projectId: number; taskId: number } | undefined
        let importedFolderTask: { projectId: number; taskId: number } | undefined
        const createdProjects: ProjectRecord[] = []

        async function importFiles(projectId: number, candidates: File[], name?: string) {
          let taskId: number | undefined
          for (const file of candidates) {
            if (!canImport(file)) { skipped++; continue }
            if (!file.size || file.size > MAX_EDIT_IMAGE_BYTES) {
              skipped++
              firstError ||= `「${file.name}」为空或超过 20 MB`
              continue
            }
            try {
              const image = await endpoints.projects.importImage(projectId, file, taskId, taskId ? undefined : name)
              taskId = image.task_id ?? taskId
              imported++
            } catch (error) {
              skipped++
              firstError ||= error instanceof Error ? error.message : `无法导入「${file.name}」`
            }
          }
          return taskId ? { projectId, taskId } : undefined
        }

        const activeProjectId = destinationProjectId ?? useStudioStore.getState().projectId
        if (files.length) {
          if (activeProjectId) {
            toast.loading('正在导入图片…', { id: progress })
            importedFilesTask = await importFiles(activeProjectId, files)
          } else {
            skipped += files.length
            firstError = '请先创建或打开项目'
          }
        }

        for (const folder of folders) {
          toast.loading(`正在导入「${folder.name}」…`, { id: progress })
          try {
            const project = await endpoints.projects.create({ name: folder.name })
            createdProjects.unshift(project)
            importedFolderTask = (await importFiles(project.id, folder.files, folder.name)) ?? importedFolderTask
          } catch (error) {
            firstError ||= error instanceof Error ? error.message : '创建项目失败'
          }
        }

        if (!imported && !createdProjects.length) {
          throw new Error(firstError || '没有可导入的图片，支持 PNG、JPEG、WebP 或 GIF')
        }

        const state = useStudioStore.getState()
        if (createdProjects.length) state.update({ projects: [...createdProjects, ...state.projects] })
        const taskToOpen = importedFolderTask ?? (createdProjects.length ? undefined : importedFilesTask)
        const projectIdToOpen = taskToOpen?.projectId ?? createdProjects[0]?.id ?? activeProjectId
        if (projectIdToOpen !== null) {
          state.openTask(projectIdToOpen, taskToOpen?.taskId)
          navigate('/create', { state: { taskId: taskToOpen?.taskId, projectId: projectIdToOpen } })
        }
        void state.refreshProjects().catch(() => undefined)
        const description = [skipped ? `跳过 ${skipped} 个文件` : '', firstError].filter(Boolean).join(' · ')
        const title = createdProjects.length === 1
          ? `已打开项目「${createdProjects[0].name}」 · 导入 ${imported} 张图片`
          : createdProjects.length ? `已创建 ${createdProjects.length} 个项目 · 导入 ${imported} 张图片` : `已导入 ${imported} 张图片`
        if (description) toast.warning(title, { id: progress, description })
        else toast.success(title, { id: progress })
      } catch (error) {
        toast.error(target ? '读取图片失败' : '导入失败', { id: progress, description: error instanceof Error ? error.message : '请稍后重试' })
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
