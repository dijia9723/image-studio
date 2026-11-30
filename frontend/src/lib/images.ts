import { imageFileUrl, MAX_EDIT_IMAGE_BYTES } from '@/api'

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

export async function imageFileFromResult(id: number, fileName?: string) {
  const response = await fetch(imageFileUrl(id))
  if (!response.ok) throw new Error('无法读取图片')
  const blob = await response.blob()
  if (blob.size > MAX_EDIT_IMAGE_BYTES) throw new Error('图片超过 20 MB，无法导入')
  const mime = blob.type.split(';')[0].trim().toLowerCase()
  const extension = mime === 'image/jpeg' ? 'jpg' : mime === 'image/webp' ? 'webp' : mime === 'image/gif' ? 'gif' : 'png'
  return new File([blob], fileName || `image-${id}.${extension}`, { type: mime || 'image/png' })
}
