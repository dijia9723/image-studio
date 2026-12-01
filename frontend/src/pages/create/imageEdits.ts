export type Size = { width: number; height: number }
export type CropRect = { x: number; y: number; w: number; h: number }
export type CropHandle = 'n' | 'ne' | 'e' | 'se' | 's' | 'sw' | 'w' | 'nw'
export type Adjustments = { brightness: number; contrast: number; saturation: number }

export const FULL_CROP: CropRect = { x: 0, y: 0, w: 1, h: 1 }
export const DEFAULT_ADJUSTMENTS: Adjustments = { brightness: 100, contrast: 100, saturation: 100 }
export const MAX_OUTPUT_PIXELS = 64 * 1024 * 1024

export function clamp(value: number, min: number, max: number) {
  return Math.min(max, Math.max(min, value))
}

export function isFullCrop(crop: CropRect) {
  return equalCrop(crop, FULL_CROP)
}

export function equalCrop(a: CropRect, b: CropRect) {
  return Math.abs(a.x - b.x) < 1e-9 && Math.abs(a.y - b.y) < 1e-9 &&
    Math.abs(a.w - b.w) < 1e-9 && Math.abs(a.h - b.h) < 1e-9
}

export function cropPixels(crop: CropRect, { width, height }: Size) {
  const x = clamp(Math.round(crop.x * width), 0, width - 1)
  const y = clamp(Math.round(crop.y * height), 0, height - 1)
  const right = clamp(Math.round((crop.x + crop.w) * width), x + 1, width)
  const bottom = clamp(Math.round((crop.y + crop.h) * height), y + 1, height)
  return { x, y, width: right - x, height: bottom - y }
}

export function fitCrop(ratio: number, { width, height }: Size): CropRect {
  const aspect = width / height
  const w = Math.min(1, ratio / aspect)
  const h = Math.min(1, aspect / ratio)
  return { x: (1 - w) / 2, y: (1 - h) / 2, w, h }
}

export function rotateCrop(crop: CropRect, clockwise: boolean): CropRect {
  return clockwise
    ? { x: 1 - (crop.y + crop.h), y: crop.x, w: crop.h, h: crop.w }
    : { x: crop.y, y: 1 - (crop.x + crop.w), w: crop.h, h: crop.w }
}

export function moveCrop(crop: CropRect, dx: number, dy: number, { width, height }: Size): CropRect {
  return { ...crop, x: clamp(crop.x + dx / width, 0, 1 - crop.w), y: clamp(crop.y + dy / height, 0, 1 - crop.h) }
}

export function resizeCrop(crop: CropRect, handle: CropHandle, dx: number, dy: number, size: Size, ratio: number | null): CropRect {
  const { width, height } = size
  const signX = handle.includes('e') ? 1 : handle.includes('w') ? -1 : 0
  const signY = handle.includes('s') ? 1 : handle.includes('n') ? -1 : 0
  const w = crop.w * width
  const h = crop.h * height
  const anchorX = crop.x * width + w * (1 - signX) / 2
  const anchorY = crop.y * height + h * (1 - signY) / 2
  return resizeFromAnchor(anchorX, anchorY, w + signX * dx, h + signY * dy, signX, signY, size, ratio)
}

export function drawCrop(x: number, y: number, dx: number, dy: number, size: Size, ratio: number | null): CropRect {
  return resizeFromAnchor(x, y, Math.abs(dx), Math.abs(dy), dx < 0 ? -1 : 1, dy < 0 ? -1 : 1, size, ratio)
}

function resizeFromAnchor(x: number, y: number, targetW: number, targetH: number, signX: number, signY: number,
  { width, height }: Size, ratio: number | null): CropRect {
  const maxW = signX === 0 ? 2 * Math.min(x, width - x) : signX > 0 ? width - x : x
  const maxH = signY === 0 ? 2 * Math.min(y, height - y) : signY > 0 ? height - y : y
  let w = clamp(targetW, Math.min(1, maxW), maxW)
  let h = clamp(targetH, Math.min(1, maxH), maxH)
  if (ratio !== null) {
    const maxHeight = Math.min(maxH, maxW / ratio)
    const requestedHeight = signX === 0 ? targetH : signY === 0 ? targetW / ratio
      : (targetW * ratio + targetH) / (ratio * ratio + 1)
    h = clamp(requestedHeight, Math.min(Math.max(1, 1 / ratio), maxHeight), maxHeight)
    w = h * ratio
  }
  return { x: (x - w * (1 - signX) / 2) / width, y: (y - h * (1 - signY) / 2) / height, w: w / width, h: h / height }
}

export function adjustmentFilter({ brightness, contrast, saturation }: Adjustments) {
  if (brightness === 100 && contrast === 100 && saturation === 100) return 'none'
  return `brightness(${brightness}%) contrast(${contrast}%) saturate(${saturation}%)`
}

export function drawEditedImage(image: HTMLImageElement, full: Size, crop: ReturnType<typeof cropPixels>, output: Size,
  rotation: number, flipX: boolean, flipY: boolean, filter: string) {
  if (output.width * output.height > MAX_OUTPUT_PIXELS) throw new Error('图片尺寸过大，请缩小输出尺寸')
  const canvas = document.createElement('canvas')
  canvas.width = output.width
  canvas.height = output.height
  const context = canvas.getContext('2d')
  if (!context) throw new Error('当前环境不支持图片处理')
  context.imageSmoothingQuality = 'high'
  context.filter = filter
  context.scale(output.width / crop.width, output.height / crop.height)
  context.translate(full.width / 2 - crop.x, full.height / 2 - crop.y)
  context.scale(flipX ? -1 : 1, flipY ? -1 : 1)
  context.rotate(rotation * Math.PI / 180)
  context.drawImage(image, -image.naturalWidth / 2, -image.naturalHeight / 2)
  return canvas
}
