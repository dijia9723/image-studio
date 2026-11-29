import type { TaskRecord } from '@/api'

export const isImportTask = (task: TaskRecord) => task.type === 'import'
export const activeTask = (task: TaskRecord) => !isImportTask(task) && (task.status === 'queued' || task.status === 'running')

export const taskStatus = {
  queued: '排队中',
  running: '生成中',
  succeeded: '已完成',
  failed: '生成失败',
  canceled: '已取消',
}

