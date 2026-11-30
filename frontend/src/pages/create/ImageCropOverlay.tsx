import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from 'react'
import { cn } from '@/lib/utils'
import { clamp, drawCrop, equalCrop, isFullCrop, moveCrop, resizeCrop, type CropHandle, type CropRect, type Size } from './imageEdits'

const handles: { id: CropHandle; label: string; position: string; mark: string }[] = [
  { id: 'nw', label: '左上角', position: 'top-0 left-0 cursor-nwse-resize', mark: 'size-3 rounded-tl-[3px] border-t-2 border-l-2' },
  { id: 'n', label: '上边', position: 'top-0 left-1/2 cursor-ns-resize', mark: 'h-1 w-5 rounded-full bg-white' },
  { id: 'ne', label: '右上角', position: 'top-0 left-full cursor-nesw-resize', mark: 'size-3 rounded-tr-[3px] border-t-2 border-r-2' },
  { id: 'e', label: '右边', position: 'top-1/2 left-full cursor-ew-resize', mark: 'h-5 w-1 rounded-full bg-white' },
  { id: 'se', label: '右下角', position: 'top-full left-full cursor-nwse-resize', mark: 'size-3 rounded-br-[3px] border-r-2 border-b-2' },
  { id: 's', label: '下边', position: 'top-full left-1/2 cursor-ns-resize', mark: 'h-1 w-5 rounded-full bg-white' },
  { id: 'sw', label: '左下角', position: 'top-full left-0 cursor-nesw-resize', mark: 'size-3 rounded-bl-[3px] border-b-2 border-l-2' },
  { id: 'w', label: '左边', position: 'top-1/2 left-0 cursor-ew-resize', mark: 'h-5 w-1 rounded-full bg-white' },
]

type Gesture = {
  id: number
  bounds: DOMRect
  startX: number
  startY: number
  mode: 'draw' | 'move' | CropHandle
  crop: CropRect
}

export default function ImageCropOverlay({ crop, source, ratio, onCommit, onDraggingChange }: {
  crop: CropRect
  source: Size
  ratio: number | null
  onCommit: (crop: CropRect) => void
  onDraggingChange: (dragging: boolean) => void
}) {
  const gesture = useRef<Gesture | null>(null)
  const overlay = useRef<HTMLDivElement>(null)
  const [draft, setDraft] = useState<CropRect | null>(null)
  const current = draft ?? crop
  const full = isFullCrop(current)
  const rect = { left: `${current.x * 100}%`, top: `${current.y * 100}%`, width: `${current.w * 100}%`, height: `${current.h * 100}%` }

  function clearGesture() {
    const id = gesture.current?.id
    if (id === undefined) return
    gesture.current = null
    const node = overlay.current
    if (node?.hasPointerCapture(id)) node.releasePointerCapture(id)
    setDraft(null)
    onDraggingChange(false)
  }

  useEffect(() => {
    window.addEventListener('blur', clearGesture)
    return () => window.removeEventListener('blur', clearGesture)
  }, [onDraggingChange])

  function start(event: PointerEvent<HTMLDivElement>) {
    if (!event.isPrimary || event.button !== 0 || gesture.current || !(event.target instanceof Element)) return
    const bounds = event.currentTarget.getBoundingClientRect()
    if (!bounds.width || !bounds.height) return
    const handle = event.target.closest<HTMLElement>('[data-crop-handle]')?.dataset.cropHandle as CropHandle | undefined
    const mode = handle ?? (!full && event.target.closest('[data-crop-selection]') ? 'move' : 'draw')
    event.preventDefault()
    event.stopPropagation()
    event.currentTarget.setPointerCapture(event.pointerId)
    gesture.current = { id: event.pointerId, bounds, startX: event.clientX, startY: event.clientY, mode, crop }
    onDraggingChange(true)
  }

  function update(event: PointerEvent<HTMLDivElement>) {
    const drag = gesture.current
    if (!drag || drag.id !== event.pointerId) return
    const clientX = event.clientX - drag.startX
    const clientY = event.clientY - drag.startY
    if (drag.mode === 'draw' && Math.hypot(clientX, clientY) < 3) return drag.crop
    const dx = clientX * source.width / drag.bounds.width
    const dy = clientY * source.height / drag.bounds.height
    if (drag.mode === 'move') return moveCrop(drag.crop, dx, dy, source)
    if (drag.mode !== 'draw') return resizeCrop(drag.crop, drag.mode, dx, dy, source, ratio)
    const x = clamp((drag.startX - drag.bounds.left) * source.width / drag.bounds.width, 0.5, source.width - 0.5)
    const y = clamp((drag.startY - drag.bounds.top) * source.height / drag.bounds.height, 0.5, source.height - 0.5)
    return drawCrop(x, y, dx, dy, source, ratio)
  }

  function nudge(event: KeyboardEvent<HTMLButtonElement>, handle: CropHandle) {
    const step = event.shiftKey ? 10 : 1
    const dx = event.key === 'ArrowLeft' ? -step : event.key === 'ArrowRight' ? step : 0
    const dy = event.key === 'ArrowUp' ? -step : event.key === 'ArrowDown' ? step : 0
    if ((!dx && !dy) || gesture.current) return
    event.preventDefault()
    const next = resizeCrop(crop, handle, dx, dy, source, ratio)
    if (!equalCrop(crop, next)) onCommit(next)
  }

  return (
    <div ref={overlay} data-canvas-interactive="" role="group" aria-label="裁剪区域"
      className="absolute inset-0 touch-none cursor-crosshair"
      onPointerDown={start}
      onPointerMove={(event) => { const next = update(event); if (next) setDraft(next) }}
      onPointerUp={(event) => {
        if (gesture.current?.id !== event.pointerId) return
        const next = update(event)
        clearGesture()
        if (next && !equalCrop(crop, next)) onCommit(next)
      }}
      onPointerCancel={(event) => { if (gesture.current?.id === event.pointerId) clearGesture() }}
      onLostPointerCapture={(event) => { if (gesture.current?.id === event.pointerId) clearGesture() }}>
      <div className="pointer-events-none absolute inset-0 overflow-hidden" aria-hidden="true">
        <div style={rect} className="absolute shadow-[0_0_0_100vmax_rgb(0_0_0/0.6)]" />
      </div>
      <div data-crop-selection="" style={rect} className={cn('absolute border border-white/90', !full && 'cursor-move')}>
        <div className="pointer-events-none absolute inset-0 grid grid-cols-3 grid-rows-3" aria-hidden="true">
          {Array.from({ length: 9 }, (_, index) => <span key={index} className="border border-white/20" />)}
        </div>
        {handles.map(({ id, label, position, mark }) => (
          <button key={id} type="button" data-crop-handle={id} aria-label={`调整裁剪${label}`} title={label}
            onKeyDown={(event) => nudge(event, id)}
            className={cn('absolute z-10 grid size-6 -translate-x-1/2 -translate-y-1/2 place-items-center rounded-sm focus-visible:outline-2 focus-visible:outline-ring', position)}>
            <span aria-hidden="true" className={cn('pointer-events-none border-white drop-shadow-[0_0_2px_black]', mark)} />
          </button>
        ))}
      </div>
    </div>
  )
}
