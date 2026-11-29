import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import Icon from '@/components/Icon'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Slider } from '@/components/ui/slider'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { endpoints, type ExportFormat } from '@/api'

const FORMATS: { value: ExportFormat; label: string }[] = [
  { value: 'original', label: '原格式' },
  { value: 'jpg', label: 'JPG' },
  { value: 'png', label: 'PNG' },
  { value: 'webp', label: 'WebP' },
]

export default function ExportDialog({
  open,
  imageId = null,
  imageIds,
  onOpenChange,
}: {
  open: boolean
  imageId?: number | null
  imageIds?: number[]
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

  async function save() {
    if (busy || single === undefined) return
    setBusy(true)
    try {
      const options = { format, quality }
      const result = batch ? await endpoints.images.exportBatch(batch, options) : await endpoints.images.export(single, options)
      if (result.saved) {
        toast.success('导出成功', { description: `已保存到 ${result.path}` })
        onOpenChange(false)
      } else if (result.unsupported) {
        if (batch) await endpoints.images.downloadBatch(batch, options)
        else await endpoints.images.download(single, options)
        toast.success('导出成功', { description: '已下载到默认下载目录' })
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
    <div
      className="fixed inset-0 z-50 grid place-items-center bg-black/60 p-4 backdrop-blur-sm"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget && !busy) onOpenChange(false)
      }}
    >
      <Card className="w-full max-w-sm gap-4 p-4" role="dialog" aria-modal="true" aria-label="导出图片">
        <div>
          <h2 className="text-sm font-semibold">导出图片</h2>
          <p className="mt-1 text-[11px] text-muted-foreground">
            {batch ? `将 ${batch.length} 张图片按所选格式打包为一个 ZIP。` : '选择格式后，在系统窗口中指定保存位置。'}
          </p>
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
                className="h-8 text-[11px] font-normal data-[state=on]:border-primary data-[state=on]:bg-primary/10 data-[state=on]:text-primary"
              >
                {item.label}
              </ToggleGroupItem>
            ))}
          </ToggleGroup>
        </div>

        {format === 'jpg' && (
          <div className="grid gap-2">
            <div className="flex items-center justify-between text-[11px] text-muted-foreground">
              <span>JPEG 质量</span>
              <span>{quality}%</span>
            </div>
            <Slider value={[quality]} min={40} max={100} step={1} onValueChange={([value]) => setQuality(value ?? 92)} />
          </div>
        )}
        {format === 'webp' && <p className="text-[10px] text-muted-foreground">WebP 使用无损压缩，透明背景会保留。</p>}
        {format === 'original' && <p className="text-[10px] text-muted-foreground">保留原文件格式，不做重新编码。</p>}

        <div className="flex justify-end gap-2">
          <Button variant="outline" size="sm" className="text-xs" disabled={busy} onClick={() => onOpenChange(false)}>
            取消
          </Button>
          <Button size="sm" className="text-xs" disabled={busy} onClick={() => void save()}>
            <Icon name="download" size={13} />
            {busy ? '处理中…' : '选择保存位置'}
          </Button>
        </div>
      </Card>
    </div>
  )
}
