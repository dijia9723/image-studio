import { useEffect, useRef, useState, type MouseEvent, type PointerEvent, type RefObject } from 'react'

const dragThreshold = 4
const controls = 'button, a, input, textarea, select, [role="menuitem"], [contenteditable]:not([contenteditable="false"])'

type MoveBy = (x: number, y: number) => void
type BeginItemDrag = (target: Element) => MoveBy | undefined
type Gesture = { pointerId: number; x: number; y: number; dragging: boolean; target: Element; move?: MoveBy }

export function useCanvasPan(viewportRef: RefObject<HTMLDivElement | null>, enabled: boolean, moveBy: MoveBy, beginItemDrag?: BeginItemDrag, touchPan?: boolean) {
  const gesture = useRef<Gesture | null>(null)
  const space = useRef(false)
  const spaceDrag = useRef(false)
  const suppressClick = useRef(false)
  const pendingMove = useRef<{ frame: number; x: number; y: number; move: MoveBy } | null>(null)
  const [panning, setPanning] = useState(false)
  const [spaceHeld, setSpaceHeld] = useState(false)

  useEffect(() => () => {
    if (pendingMove.current) cancelAnimationFrame(pendingMove.current.frame)
    pendingMove.current = null
  }, [])

  function flushMove() {
    const pending = pendingMove.current
    if (!pending) return
    pendingMove.current = null
    pending.move(pending.x, pending.y)
  }

  useEffect(() => {
    if (!enabled) return

    function keyDown(event: KeyboardEvent) {
      if (event.code !== 'Space' || event.ctrlKey || event.altKey || event.metaKey || event.defaultPrevented) return
      const target = event.target instanceof HTMLElement ? event.target : null
      if (target?.isContentEditable || target?.closest('input, textarea, select')) return
      space.current = true
      setSpaceHeld(true)
      if (viewportRef.current?.matches(':hover') && !target?.closest(controls)) event.preventDefault()
    }

    function keyUp(event: KeyboardEvent) {
      if (event.code !== 'Space') return
      if (spaceDrag.current) event.preventDefault()
      clearSpace()
    }

    function clearSpace() {
      space.current = false
      spaceDrag.current = false
      setSpaceHeld(false)
    }

    window.addEventListener('keydown', keyDown)
    window.addEventListener('keyup', keyUp)
    window.addEventListener('blur', clearSpace)
    return () => {
      window.removeEventListener('keydown', keyDown)
      window.removeEventListener('keyup', keyUp)
      window.removeEventListener('blur', clearSpace)
      clearSpace()
    }
  }, [enabled, viewportRef])

  function pointerDown(event: PointerEvent<HTMLDivElement>) {
    if (!enabled || (event.pointerType !== 'mouse' && !(touchPan && event.pointerType === 'touch')) || !event.isPrimary || gesture.current) return
    const target = event.target as Element
    const viewport = event.currentTarget
    if (!viewport.contains(target)) return
    suppressClick.current = false
    if (event.button !== 0 && event.button !== 1) return

    const forced = event.button === 1 || space.current
    if (!forced && (target.closest('[data-canvas-brush], [data-canvas-interactive]') || (target.closest(controls) && !target.closest('[data-canvas-pan]')))) return
    gesture.current = { pointerId: event.pointerId, x: event.clientX, y: event.clientY, dragging: forced, target }

    if (forced) {
      if (event.button === 0) spaceDrag.current = true
      suppressClick.current = true
      viewport.setPointerCapture(event.pointerId)
      setPanning(true)
      event.preventDefault()
      event.stopPropagation()
    }
  }

  function pointerMove(event: PointerEvent<HTMLDivElement>) {
    const active = gesture.current
    if (!active || active.pointerId !== event.pointerId) return
    const x = event.clientX - active.x
    const y = event.clientY - active.y
    if (!active.dragging) {
      if (Math.hypot(x, y) < dragThreshold) return
      active.dragging = true
      active.move = beginItemDrag?.(active.target)
      suppressClick.current = true
      event.currentTarget.setPointerCapture(event.pointerId)
      setPanning(true)
    }
    active.x = event.clientX
    active.y = event.clientY
    const pending = pendingMove.current
    if (pending) {
      pending.x += x
      pending.y += y
    } else {
      pendingMove.current = { frame: requestAnimationFrame(flushMove), x, y, move: active.move ?? moveBy }
    }
    event.preventDefault()
  }

  function finish(event: PointerEvent<HTMLDivElement>) {
    if (gesture.current?.pointerId !== event.pointerId) return
    if (pendingMove.current) {
      cancelAnimationFrame(pendingMove.current.frame)
      flushMove()
    }
    gesture.current = null
    setPanning(false)
  }

  function preventDragClick(event: MouseEvent<HTMLDivElement>) {
    if (suppressClick.current && event.detail > 0 && event.currentTarget.contains(event.target as Node)) {
      event.preventDefault()
      event.stopPropagation()
    }
  }

  return {
    panning, spaceHeld,
    bindings: {
      onPointerDownCapture: pointerDown,
      onPointerMoveCapture: pointerMove,
      onPointerUpCapture: finish,
      onPointerCancelCapture: finish,
      onLostPointerCapture: finish,
      onPointerLeave: (event: PointerEvent<HTMLDivElement>) => { if (!gesture.current?.dragging) finish(event) },
      onClickCapture: preventDragClick,
      onDoubleClickCapture: preventDragClick,
    },
  }
}
