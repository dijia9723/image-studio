import { useCallback, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { Minus, Plus } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { useCanvasPan } from './useCanvasPan'

const MIN_ZOOM = 0.25
const MAX_ZOOM = 4
const ZOOM_STEP = 1.2
type ZoomPoint = { clientX: number; clientY: number }

export default function CanvasViewport({ canZoom, children, onItemDrag, onBackgroundClick, onReset, interactionLocked, touchPan, className }: {
  canZoom: boolean
  children: ReactNode
  onItemDrag?: (target: Element) => ((x: number, y: number) => void) | undefined
  onBackgroundClick?: () => void
  onReset?: () => void
  interactionLocked?: boolean
  touchPan?: boolean
  className?: string
}) {
  const rootRef = useRef<HTMLDivElement>(null)
  const viewportRef = useRef<HTMLDivElement>(null)
  const stageRef = useRef<HTMLDivElement>(null)
  const contentRef = useRef<HTMLDivElement>(null)
  const anchorRef = useRef<{ x: number; y: number; clientX: number; clientY: number } | null>(null)
  const zoomRef = useRef({ displayed: 1, requested: 1 })
  const wheel = useRef<{ frame: number; delta: number; point?: ZoomPoint } | null>(null)
  const translation = useRef({ x: 0, y: 0 })
  const [zoom, setZoom] = useState(1)
  const [size, setSize] = useState({ width: 1, height: 0 })

  const moveContent = useCallback((x: number, y: number) => {
    const viewport = viewportRef.current
    const content = contentRef.current
    if (!viewport || !content) return
    const left = viewport.scrollLeft
    const top = viewport.scrollTop
    viewport.scrollTo(left - x, top - y)

    // Native scrolling stops at the edges, including when the image fits the viewport.
    const offset = translation.current
    offset.x += x + viewport.scrollLeft - left
    offset.y += y + viewport.scrollTop - top
    content.style.translate = `${offset.x}px ${offset.y}px`
  }, [])

  const { panning, spaceHeld, bindings } = useCanvasPan(viewportRef, canZoom && !interactionLocked, moveContent, (target) => {
    const move = onItemDrag?.(target)
    if (move) return (x, y) => move(x / zoomRef.current.displayed, y / zoomRef.current.displayed)
  }, touchPan)

  useLayoutEffect(() => {
    const viewport = viewportRef.current
    const stage = stageRef.current
    const content = contentRef.current
    if (!viewport || !stage || !content) return

    const measure = () => {
      const padding = getComputedStyle(stage)
      const width = Math.max(1, viewport.clientWidth - parseFloat(padding.paddingLeft) - parseFloat(padding.paddingRight))
      const height = content.offsetHeight
      setSize((current) => current.width === width && current.height === height ? current : { width, height })
    }

    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(viewport)
    observer.observe(content)
    return () => observer.disconnect()
  }, [])

  const changeZoom = useCallback((getNext: (current: number) => number, point?: ZoomPoint) => {
    if (interactionLocked) return
    const viewport = viewportRef.current
    const content = contentRef.current
    if (!viewport || !content) return
    const { displayed, requested } = zoomRef.current
    const next = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, getNext(requested)))
    if (next === requested) return

    const frame = viewport.getBoundingClientRect()
    const bounds = content.getBoundingClientRect()
    const clientX = point?.clientX ?? frame.left + viewport.clientWidth / 2
    const clientY = point?.clientY ?? frame.top + viewport.clientHeight / 2
    anchorRef.current = { x: (clientX - bounds.left) / displayed, y: (clientY - bounds.top) / displayed, clientX, clientY }
    zoomRef.current.requested = next
    setZoom(next)
  }, [interactionLocked])

  useLayoutEffect(() => {
    zoomRef.current.displayed = zoom
    const content = contentRef.current
    const anchor = anchorRef.current
    anchorRef.current = null
    if (!content || !anchor) return
    const bounds = content.getBoundingClientRect()
    moveContent(anchor.clientX - bounds.left - anchor.x * zoom, anchor.clientY - bounds.top - anchor.y * zoom)
  }, [moveContent, zoom])

  function resetView() {
    if (wheel.current) cancelAnimationFrame(wheel.current.frame)
    wheel.current = null
    anchorRef.current = null
    zoomRef.current.requested = 1
    translation.current = { x: 0, y: 0 }
    if (contentRef.current) contentRef.current.style.translate = ''
    viewportRef.current?.scrollTo(0, 0)
    setZoom(1)
    onReset?.()
  }

  useEffect(() => {
    const root = rootRef.current
    const viewport = viewportRef.current
    if (!root || !viewport) return

    const handleWheel = (event: WheelEvent) => {
      if (!event.ctrlKey && !interactionLocked) return
      event.preventDefault()
      event.stopPropagation()
      if (!canZoom || interactionLocked || event.deltaY === 0) return
      const unit = event.deltaMode === WheelEvent.DOM_DELTA_LINE ? 16
        : event.deltaMode === WheelEvent.DOM_DELTA_PAGE ? viewport.clientHeight : 1
      const point = event.target instanceof Node && viewport.contains(event.target)
        ? { clientX: event.clientX, clientY: event.clientY } : undefined
      const pending = wheel.current
      if (pending) {
        pending.delta += event.deltaY * unit
        pending.point = point
      } else {
        const frame = requestAnimationFrame(() => {
          const next = wheel.current
          wheel.current = null
          if (next) changeZoom((current) => current * Math.exp(-next.delta * 0.0018), next.point)
        })
        wheel.current = { frame, delta: event.deltaY * unit, point }
      }
    }

    root.addEventListener('wheel', handleWheel, { passive: false })
    return () => {
      root.removeEventListener('wheel', handleWheel)
      if (wheel.current) cancelAnimationFrame(wheel.current.frame)
      wheel.current = null
    }
  }, [canZoom, changeZoom, interactionLocked])

  return (
    <div ref={rootRef} className={cn('relative isolate flex min-h-80 flex-1 flex-col lg:min-h-0', className)}>
      <div ref={viewportRef} {...bindings} onClick={(event) => {
        const target = event.target
        if (target instanceof Element && event.currentTarget.contains(target) && !target.closest('[data-result-card], button, a')) {
          onBackgroundClick?.()
        }
      }} className={cn('canvas-grid min-h-0 max-h-[75dvh] flex-1 overflow-auto bg-muted/20 [overflow-anchor:none] lg:max-h-none lg:overscroll-contain',
        canZoom && 'cursor-grab select-none [&_[data-canvas-pan]]:cursor-grab',
        touchPan && 'touch-none',
        spaceHeld && '[&_*]:cursor-grab!',
        panning && 'cursor-grabbing! [&_*]:cursor-grabbing!')}>
        <div ref={stageRef} className="flex min-h-full w-max min-w-full items-center justify-center overflow-clip p-4">
          <div className="relative shrink-0" style={{ width: size.width * zoom, height: size.height * zoom }}>
            <div ref={contentRef} className="absolute top-0 left-0 origin-top-left" style={{ width: size.width, transform: `scale(${zoom})` }}>
              {children}
            </div>
          </div>
        </div>
      </div>
      {canZoom && <div role="group" aria-label="画布缩放" className="absolute right-3 bottom-3 z-20 flex items-center gap-0.5 rounded-lg border border-border bg-card/95 p-1 shadow-md">
        <Button type="button" variant="ghost" size="icon-sm" className="size-7" aria-label="缩小画布" disabled={interactionLocked || zoom <= MIN_ZOOM}
          onClick={() => changeZoom((current) => current / ZOOM_STEP)}><Minus aria-hidden="true" /></Button>
        <Button type="button" variant="ghost" size="sm" className="h-7 min-w-15 px-2 tabular-nums" aria-label="重置画布缩放"
          title="恢复到 100% 并居中" disabled={interactionLocked} onClick={resetView}>{Math.round(zoom * 100)}%</Button>
        <Button type="button" variant="ghost" size="icon-sm" className="size-7" aria-label="放大画布" disabled={interactionLocked || zoom >= MAX_ZOOM}
          onClick={() => changeZoom((current) => current * ZOOM_STEP)}><Plus aria-hidden="true" /></Button>
      </div>}
    </div>
  )
}
