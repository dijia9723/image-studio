import { toast } from 'sonner'
import { endpoints, MAX_EDIT_IMAGE_BYTES, type ProjectRecord } from '@/api'
import { isEditInputFormat } from '@/lib/images'
import { useStudioStore } from '@/store/useStudioStore'

export type ImportFolder = { name: string; files: File[] }

export type WorkspaceEntries = {
  files: File[]
  folders: ImportFolder[]
  unreadable: number
}

type ImportOptions = {
  navigate: (path: string, options?: { state?: unknown }) => void
  progress: string | number
  initial: { projectId: number | null; upload: File | null; referenceImages: File[] }
  target?: Element | null
  edit?: boolean
  appendToTaskId?: number
  shouldOpen?: () => boolean
}

export function canImport(file: File) {
  return isEditInputFormat(file) || file.type === 'image/gif'
    || ((!file.type || file.type === 'application/octet-stream') && /\.gif$/i.test(file.name))
}

// importWorkspaceEntries 将文件和文件夹导入工作台。
export async function importWorkspaceEntries(
  { files, folders, unreadable }: WorkspaceEntries,
  { navigate, progress, initial, target, edit, appendToTaskId, shouldOpen }: ImportOptions,
) {
  try {
    if (!files.length && !folders.length) {
      throw new Error(unreadable ? '无法读取文件或文件夹' : '未读取到可导入的文件或文件夹')
    }
    if ((target || edit) && !folders.length) {
      const state = useStudioStore.getState()
      if (state.mode !== 'edit' || state.projectId !== initial.projectId || state.upload !== initial.upload ||
        state.referenceImages !== initial.referenceImages || (target && (!target.isConnected || !target.hasAttribute('data-edit-drop-target')))) {
        toast.dismiss(progress)
        return
      }
      if (unreadable) throw new Error('部分参考图无法读取')
      state.stageEditReferences(files, { append: true })
      toast.success(`已添加 ${files.length} 张参考图`, { id: progress })
      return
    }

    let imported = 0
    let skipped = unreadable
    let firstError = unreadable ? '部分文件或文件夹无法读取' : ''
    let importedFilesTask: { projectId: number; taskId: number } | undefined
    let importedFolderTask: { projectId: number; taskId: number } | undefined
    const createdProjects: ProjectRecord[] = []

    async function importFiles(projectId: number, candidates: File[], name?: string, taskId?: number) {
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

    const activeProjectId = initial.projectId ?? useStudioStore.getState().projectId
    if (files.length) {
      if (activeProjectId) {
        toast.loading('正在导入图片…', { id: progress })
        importedFilesTask = await importFiles(activeProjectId, files, undefined, appendToTaskId)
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
    if (appendToTaskId && taskToOpen?.taskId === appendToTaskId) {
      if (shouldOpen?.() ?? true) state.selectTask(appendToTaskId)
      void state.refresh().catch(() => undefined)
    } else if (projectIdToOpen !== null && (shouldOpen?.() ?? true)) {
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
    toast.error(target || edit ? '读取图片失败' : '导入失败', {
      id: progress,
      description: error instanceof Error ? error.message : '请稍后重试',
    })
  }
}
