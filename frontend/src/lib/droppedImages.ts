type DroppedFolder = { name: string; files: File[] }

type DroppedItems = {
  files: File[]
  folders: DroppedFolder[]
  unreadable: number
}

type DesktopWindow = Window & {
  chrome?: { webview?: { postMessageWithAdditionalObjects?: unknown } }
  _wails?: { flags?: { enableFileDrop?: boolean }; handlePlatformFileDrop?: unknown }
}

export function usesNativeFileDrop() {
  const { chrome, _wails } = window as DesktopWindow
  return _wails?.flags?.enableFileDrop === true
    && typeof _wails.handlePlatformFileDrop === 'function'
    && typeof chrome?.webview?.postMessageWithAdditionalObjects === 'function'
}

export function isFileDrag(transfer: DataTransfer): boolean {
  return transfer.types.includes('Files') || Array.from(transfer.items).some((item) => item.kind === 'file')
}

function entryFile(entry: FileSystemFileEntry): Promise<File> {
  return new Promise((resolve, reject) => entry.file(resolve, reject))
}

async function readFolder(directory: FileSystemDirectoryEntry, files: File[]): Promise<number> {
  let unreadable = 0
  try {
    const reader = directory.createReader()
    while (true) {
      // Chromium returns directory entries in batches. Only an empty batch marks the end.
      const entries = await new Promise<FileSystemEntry[]>((resolve, reject) => reader.readEntries(resolve, reject))
      if (entries.length === 0) break
      for (const entry of entries) {
        if (entry.isDirectory) {
          unreadable += await readFolder(entry as FileSystemDirectoryEntry, files)
        } else if (entry.isFile) {
          try {
            files.push(await entryFile(entry as FileSystemFileEntry))
          } catch {
            unreadable++
          }
        }
      }
    }
  } catch {
    unreadable++
  }
  return unreadable
}

export async function readDroppedItems(transfer: DataTransfer): Promise<DroppedItems> {
  // Capture every item while the browser still grants access to the drop event's data.
  const entries = Array.from(transfer.items)
    .filter((item) => item.kind === 'file')
    .map((item) => ({ entry: item.webkitGetAsEntry?.() ?? null, file: item.getAsFile() }))
  const dropped: DroppedItems = { files: [], folders: [], unreadable: 0 }
  const relativeFolders = new Map<string, DroppedFolder>()

  function addFile(file: File) {
    const path = file.webkitRelativePath?.split('/')
    const folderName = path && path.length > 1 ? path[0] : ''
    if (!folderName) {
      dropped.files.push(file)
      return
    }
    let folder = relativeFolders.get(folderName)
    if (!folder) {
      folder = { name: folderName, files: [] }
      relativeFolders.set(folderName, folder)
      dropped.folders.push(folder)
    }
    folder.files.push(file)
  }

  if (entries.length === 0) {
    Array.from(transfer.files).forEach(addFile)
    return dropped
  }

  for (const { entry, file } of entries) {
    if (entry?.isDirectory) {
      const files: File[] = []
      dropped.folders.push({ name: entry.name, files })
      dropped.unreadable += await readFolder(entry as FileSystemDirectoryEntry, files)
    } else if (file) {
      addFile(file)
    } else if (entry?.isFile) {
      try {
        addFile(await entryFile(entry as FileSystemFileEntry))
      } catch {
        dropped.unreadable++
      }
    } else {
      dropped.unreadable++
    }
  }
  return dropped
}
