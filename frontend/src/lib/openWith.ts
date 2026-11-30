import { endpoints, type OpenWithFile, type OpenWithPending } from '@/api'
import type { WorkspaceEntries } from '@/lib/workspaceImport'

async function toFile(file: OpenWithFile) {
  const blob = await endpoints.openWith.read(file.path)
  return new File([blob], file.name, { type: blob.type })
}

// loadOpenWithEntries 把“打开方式”传入的路径读取为浏览器 File，交给统一导入逻辑。
export async function loadOpenWithEntries({ entries, unreadable }: OpenWithPending): Promise<WorkspaceEntries> {
  const result: WorkspaceEntries = { files: [], folders: [], unreadable }
  for (const entry of entries) {
    if (entry.kind === 'dir') {
      const folder = { name: entry.name, files: [] as File[] }
      for (const file of entry.files ?? []) {
        try { folder.files.push(await toFile(file)) } catch { result.unreadable++ }
      }
      result.folders.push(folder)
      continue
    }
    try {
      result.files.push(await toFile({ path: entry.path, name: entry.name, size: entry.size ?? 0 }))
    } catch {
      result.unreadable++
    }
  }
  return result
}
