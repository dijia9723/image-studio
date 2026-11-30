import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import Icon from '@/components/Icon'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { Slider } from '@/components/ui/slider'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { endpoints, type ExportFormat } from '@/api'
import { isDesktopWebview } from '@/lib/desktopRuntime'

const FORMATS: { value: ExportFormat; label: string }[] = [
  { value: 'original', label: '原格式' },
  { value: 'jpg', label: 'JPG' },
  { value: 'png', label: 'PNG' },
  { value: 'webp', label: 'WebP' },
]

type EditedSource = {
  format: Exclude<ExportFormat, 'original'>
  render: () => Promise<File>
}

type SavePickerWindow = Window & {
  showSaveFilePicker?: (options: { suggestedName: string }) => Promise<FileSystemFileHandle>
}

export default function ExportDialog({
  open,
  imageId = null,
  imageIds,
  fileName,
  editedSource,
  onOpenChange,
}: {
  open: boolean
  imageId?: number | null
  imageIds?: number[]
  fileName?: string
  editedSource?: EditedSource
  onOpenChange: (open: boolean) => void
}) {
  const [format, setFormat] = useState<ExportFormat>('original')
  const [quality, setQuality] = useState(92)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (!open) return
    setFormat('original')
    setQuality(92)
    setBusy(false)
  }, [open, imageId, imageIds])

  const batch = imageIds && imageIds.length > 1 ? imageIds : undefined
  const single = imageId ?? imageIds?.[0]
  if (!open || (!batch && single === undefined)) return null
  const exportFormat = format === 'original' ? editedSource?.format ?? format : format

  async function save() {
    if (busy || single === undefined) return
    const id = single
    setBusy(true)
    try {
      const sourceName = fileName || `image-${id}`
      const base = sourceName.replace(/\.[^.]+$/, '')
      const suggestedName = batch ? 'image-studio-export.zip'
        : exportFormat === 'original' ? fileName
          : `${base}${editedSource ? '-编辑' : ''}.${exportFormat}`
      const picker = window as SavePickerWindow
      let destination: FileSystemFileHandle | undefined
      if (!isDesktopWebview && suggestedName && picker.showSaveFilePicker) {
        try {
          destination = await picker.showSaveFilePicker({ suggestedName })
        } catch (error) {
          if (error instanceof DOMException && error.name === 'AbortError') return
          if (!(error instanceof DOMException) || error.name !== 'SecurityError') throw error
        }
      }

      const options = { format: exportFormat, quality }
      const rendered = await editedSource?.render()
      const saveTo = destination && (async (blob: Blob) => {
        const stream = await destination.createWritable()
        await blob.stream().pipeTo(stream)
      })
      function download() {
        if (batch) return endpoints.images.downloadBatch(batch, options, saveTo)
        if (rendered) return endpoints.images.downloadPreview(rendered, options, saveTo)
        return endpoints.images.download(id, options, saveTo)
      }
      if (destination) {
        await download()
        toast.success('导出成功', { description: destination.name })
        onOpenChange(false)
        return
      }

      const result = batch ? await endpoints.images.exportBatch(batch, options)
        : rendered ? await endpoints.images.exportPreview(rendered, options)
          : await endpoints.images.export(id, options)
      if (result.saved) {
        toast.success('导出成功', { description: `已保存到 ${result.path}` })
        onOpenChange(false)
      } else if (result.unsupported) {
        await download()
        toast.success('导出成功', { description: '已交给浏览器下载' })
        onOpenChange(false)
      } else if (result.canceled) {
        onOpenChange(false)
      }
    } catch (error) {
      toast.error('导出失败', { description: error instanceof Error ? error.message : '请稍后重试' })
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={(value) => { if (!busy) onOpenChange(value) }}>
      <DialogContent className="max-w-sm border-border bg-card p-4">
        <div className="pr-7">
          <DialogTitle className="text-sm">导出图片</DialogTitle>
          <DialogDescription className="mt-1 text-[11px]">
            {batch ? `将 ${batch.length} 张图片按所选格式打包为一个 ZIP。` : '选择格式后，在系统窗口中指定保存位置。'}
          </DialogDescription>
        </div>

        <div className="grid gap-1.5">
          <span className="text-[11px] text-muted-foreground">导出格式</span>
          <ToggleGroup
            type="single"
            value={format}
            onValueChange={(value) => { if (value) setFormat(value as ExportFormat) }}
            className="grid grid-cols-4 gap-1"
          >
            {FORMATS.map((item) => (
              <ToggleGroupItem
                key={item.value}
                value={item.value}
                variant="outline"
                size="sm"
                disabled={busy}
                className="h-8 text-[11px] font-normal data-[state=on]:border-primary data-[state=on]:bg-primary/10 data-[state=on]:text-primary"
              >
                {item.label}
              </ToggleGroupItem>
            ))}
          </ToggleGroup>
        </div>

        {exportFormat === 'jpg' && (
          <div className="grid gap-2">
            <div className="flex items-center justify-between text-[11px] text-muted-foreground">
              <span>JPEG 质量</span>
              <span>{quality}%</span>
            </div>
            <Slider value={[quality]} min={40} max={100} step={1} disabled={busy} onValueChange={([value]) => setQuality(value ?? 92)} />
          </div>
        )}
        {format === 'webp' && <p className="text-[10px] text-muted-foreground">WebP 使用无损压缩，透明背景会保留。</p>}
        {format === 'original' && <p className="text-[10px] text-muted-foreground">
          {editedSource ? '以原图格式导出当前编辑结果。' : '保留原文件格式，不做重新编码。'}
        </p>}

        <div className="flex justify-end gap-2">
          <Button variant="outline" size="sm" className="text-xs" disabled={busy} onClick={() => onOpenChange(false)}>
            取消
          </Button>
          <Button size="sm" className="text-xs" disabled={busy} onClick={() => void save()}>
            <Icon name="download" size={13} />
            {busy ? '处理中…' : '选择保存位置'}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  )
}
