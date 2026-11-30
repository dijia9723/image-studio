import { useRef, useState, type PointerEvent } from 'react'
import LoadingImage from '@/components/LoadingImage'
import { Button } from '@/components/ui/button'
import { useStudioStore } from '@/store/useStudioStore'

export default function MaskCanvas({ src, enableMask }: { src: string; enableMask: boolean }) {
  const { update, mask } = useStudioStore()
  const canvasRef = useRef<HTMLCanvasElement>(null)
  const previous = useRef<{ x: number; y: number } | null>(null)
  const changed = useRef(false)
  const [drawn, setDrawn] = useState(false)
  const [erasing, setErasing] = useState(false)
  const [saving, setSaving] = useState(false)

  function draw(event: PointerEvent<HTMLCanvasElement>) {
    const canvas = event.currentTarget
    const context = canvas.getContext('2d')
    if (!context) return
    const bounds = canvas.getBoundingClientRect()
    const scaleX = canvas.width / bounds.width
    const scaleY = canvas.height / bounds.height
    const point = { x: (event.clientX - bounds.left) * scaleX, y: (event.clientY - bounds.top) * scaleY }
    const last = previous.current ?? { x: point.x - 0.01, y: point.y }
    context.globalCompositeOperation = erasing ? 'destination-out' : 'source-over'
    context.strokeStyle = '#aa7fff'
    context.lineWidth = 36 * scaleX
    context.lineCap = 'round'
    context.beginPath()
    context.moveTo(last.x, last.y)
    context.lineTo(point.x, point.y)
    context.stroke()
    previous.current = point
    changed.current = true
    setDrawn(true)
    if (mask) update({ mask: null })
  }

  async function loadOverlay(image: HTMLImageElement) {
    const canvas = canvasRef.current
    if (!canvas) return
    canvas.width = image.naturalWidth
    canvas.height = image.naturalHeight
    const saved = useStudioStore.getState().mask
    if (!saved) return

    const bitmap = await createImageBitmap(saved).catch(() => null)
    if (!bitmap) return
    try {
      if (canvas !== canvasRef.current || changed.current || useStudioStore.getState().mask !== saved) return
      const context = canvas.getContext('2d')
      if (!context) return
      context.fillStyle = '#aa7fff'
      context.fillRect(0, 0, canvas.width, canvas.height)
      context.globalCompositeOperation = 'destination-out'
      context.drawImage(bitmap, 0, 0)
      context.globalCompositeOperation = 'source-over'
      setDrawn(true)
    } finally {
      bitmap.close()
    }
  }

  function apply() {
    const preview = canvasRef.current
    if (!preview) return
    const output = document.createElement('canvas')
    output.width = preview.width
    output.height = preview.height
    const context = output.getContext('2d')
    if (!context) return
    context.fillStyle = 'black'
    context.fillRect(0, 0, output.width, output.height)
    context.globalCompositeOperation = 'destination-out'
    context.drawImage(preview, 0, 0)
    setSaving(true)
    output.toBlob((blob) => {
      if (canvasRef.current !== preview) return
      if (blob && blob.size < 4 * 1024 * 1024) {
        update({ mask: new File([blob], 'mask.png', { type: 'image/png' }), error: '' })
      } else {
        update({ error: '蒙版无法保存或超过 4 MB，可缩小输入图后重试' })
      }
      setSaving(false)
    })
  }

  return (
    <div className="mx-auto flex w-fit max-w-full flex-col items-center gap-3">
      <div className="relative">
        <LoadingImage src={src} alt="待编辑图片" draggable={false}
          className="peer rounded-lg data-[image-state=loading]:aspect-square data-[image-state=loading]:w-[min(56vw,24rem)] data-[image-state=failed]:h-32 data-[image-state=failed]:w-48"
          imageClassName="max-h-[55vh] max-w-full object-contain"
          onLoad={(event) => { void loadOverlay(event.currentTarget) }} />
        <canvas ref={canvasRef} data-canvas-brush="" hidden={!enableMask}
          onPointerDown={(e) => { if (!saving && e.button === 0) { e.currentTarget.setPointerCapture(e.pointerId); draw(e) } }}
          onPointerMove={(e) => { if (previous.current) draw(e) }}
          onLostPointerCapture={() => { previous.current = null }}
          className="absolute inset-0 size-full touch-none cursor-crosshair opacity-60 peer-data-[image-state=loading]:hidden peer-data-[image-state=failed]:hidden"
          aria-label="涂抹要编辑的区域" />
      </div>
      {enableMask && <div className="flex flex-wrap items-center justify-center gap-2">
        <Button size="sm" variant={!erasing ? 'secondary' : 'outline'} onClick={() => setErasing(false)} aria-pressed={!erasing} className={!erasing ? 'text-primary' : ''}>画笔</Button>
        <Button size="sm" variant={erasing ? 'secondary' : 'outline'} onClick={() => setErasing(true)} aria-pressed={erasing} className={erasing ? 'text-primary' : ''}>擦除</Button>
        <Button size="sm" variant="outline" disabled={saving} onClick={() => {
          const canvas = canvasRef.current
          if (canvas) canvas.getContext('2d')?.clearRect(0, 0, canvas.width, canvas.height)
          changed.current = true
          update({ mask: null })
          setDrawn(false)
        }}>清除</Button>
        <Button size="sm" variant="outline" disabled={!drawn || saving || Boolean(mask)} onClick={apply}>{mask ? '蒙版已应用' : '应用蒙版'}</Button>
      </div>}
    </div>
  )
}

