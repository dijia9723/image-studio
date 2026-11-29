import { MAX_EDIT_IMAGE_BYTES } from '@/api'

const editTypes = new Set(['image/png', 'image/jpeg', 'image/webp'])

export function isEditInputFormat(file: File) {
  return editTypes.has(file.type) || ((!file.type || file.type === 'application/octet-stream') && /\.(png|jpe?g|webp)$/i.test(file.name))
}

export function editInputError(file: File) {
  if (!isEditInputFormat(file)) return '图片编辑支持 PNG、JPEG 或 WebP 格式'
  if (!file.size) return '无法读取空图片'
  if (file.size > MAX_EDIT_IMAGE_BYTES) return '输入图最大 20 MB'
  return ''
}
