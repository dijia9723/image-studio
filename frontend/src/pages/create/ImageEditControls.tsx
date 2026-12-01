import { useEffect, useState, type FormEvent } from 'react'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Slider } from '@/components/ui/slider'
import { DEFAULT_ADJUSTMENTS, MAX_OUTPUT_PIXELS, type Adjustments, type Size } from './imageEdits'

export function ResizeControls({ size, onApply, disabled }: { size: Size; onApply: (size: Size) => void; disabled: boolean }) {
  const [width, setWidth] = useState(String(size.width))
  const [height, setHeight] = useState(String(size.height))
  const [locked, setLocked] = useState(true)
  const next = { width: Number(width), height: Number(height) }
  const valid = Number.isSafeInteger(next.width) && Number.isSafeInteger(next.height) && next.width > 0 && next.height > 0
  const tooLarge = next.width * next.height > MAX_OUTPUT_PIXELS
  const unchanged = next.width === size.width && next.height === size.height

  useEffect(() => {
    setWidth(String(size.width))
    setHeight(String(size.height))
  }, [size.width, size.height])

  function change(axis: keyof Size, value: string) {
    const pixels = Number(value)
    if (axis === 'width') {
      setWidth(value)
      if (locked && pixels > 0) setHeight(String(Math.max(1, Math.round(pixels * size.height / size.width))))
    } else {
      setHeight(value)
      if (locked && pixels > 0) setWidth(String(Math.max(1, Math.round(pixels * size.width / size.height))))
    }
  }

  function apply(event: FormEvent) {
    event.preventDefault()
    if (!disabled && valid && !tooLarge && !unchanged) onApply(next)
  }

  return <form onSubmit={apply} className="grid gap-3" aria-label="调整图片尺寸">
    <div className="grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-end gap-2">
      <label className="grid gap-1.5 text-xs text-muted-foreground">
        宽度 <Input type="number" min={1} step={1} required disabled={disabled} value={width} onChange={(event) => change('width', event.target.value)} className="h-8 text-xs tabular-nums text-foreground" />
      </label>
      <span aria-hidden="true" className="grid h-8 place-items-center text-xs text-muted-foreground">×</span>
      <label className="grid gap-1.5 text-xs text-muted-foreground">
        高度 <Input type="number" min={1} step={1} required disabled={disabled} value={height} onChange={(event) => change('height', event.target.value)} className="h-8 text-xs tabular-nums text-foreground" />
      </label>
    </div>
    <div className="flex flex-wrap items-center justify-between gap-2">
      <label className="flex cursor-pointer items-center gap-2 text-xs">
        <Checkbox checked={locked} disabled={disabled} onCheckedChange={(value) => setLocked(value === true)} />保持比例
      </label>
      <Button type="submit" size="sm" variant="secondary" disabled={disabled || !valid || tooLarge || unchanged}>应用尺寸</Button>
    </div>
    {tooLarge && <span role="alert" className="text-xs text-destructive">像素总数超出导出上限</span>}
  </form>
}

const adjustments = [
  { id: 'brightness', label: '亮度', min: 25, max: 200 },
  { id: 'contrast', label: '对比度', min: 25, max: 200 },
  { id: 'saturation', label: '饱和度', min: 0, max: 200 },
] as const

export function AdjustmentControls({ value, onPreview, onCommit, onCancel, disabled }: {
  value: Adjustments
  onPreview: (value: Adjustments) => void
  onCommit: (value: Adjustments) => void
  onCancel: () => void
  disabled: boolean
}) {
  return <div className="grid grid-cols-2 items-end gap-4 md:grid-cols-1" role="group" aria-label="图片调整">
    {adjustments.map(({ id, label, min, max }) => (
      <div key={id} className="grid min-w-0 gap-2">
        <div className="flex justify-between gap-2 text-xs text-muted-foreground">
          <span aria-hidden="true">{label}</span><span className="tabular-nums">{value[id]}%</span>
        </div>
        <Slider aria-label={label} value={[value[id]]} min={min} max={max} disabled={disabled} onPointerCancel={onCancel}
          onValueChange={([next]) => onPreview({ ...value, [id]: next })}
          onValueCommit={([next]) => onCommit({ ...value, [id]: next })} />
      </div>
    ))}
    <div className="flex flex-wrap items-center gap-1 md:justify-between">
      <Button type="button" size="sm" variant="outline" disabled={disabled || value.saturation === 0}
        onClick={() => onCommit({ ...value, saturation: 0 })}>黑白</Button>
      <Button type="button" size="sm" variant="ghost" disabled={disabled} onClick={() => onCommit(DEFAULT_ADJUSTMENTS)}>重置调整</Button>
    </div>
  </div>
}
