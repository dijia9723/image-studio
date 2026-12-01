import { toast } from 'sonner'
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

async function clipboardPng(id: number): Promise<Blob> {
  const response = await fetch(imageFileUrl(id))
  if (!response.ok) throw new Error('无法读取图片')
  const blob = await response.blob()
  if (blob.type === 'image/png') return blob

  const image = await createImageBitmap(blob)
  try {
    const canvas = document.createElement('canvas')
    canvas.width = image.width
    canvas.height = image.height
    const context = canvas.getContext('2d')
    if (!context) throw new Error('无法转换图片格式')
    context.drawImage(image, 0, 0)
    return await new Promise<Blob>((resolve, reject) => {
      canvas.toBlob((png) => png ? resolve(png) : reject(new Error('无法转换图片格式')), 'image/png')
    })
  } finally {
    image.close()
  }
}

export async function copyImage(id: number) {
  try {
    if (!navigator.clipboard?.write || typeof ClipboardItem === 'undefined') throw new Error('当前环境无法写入图片剪贴板')
    // 在菜单点击的用户手势内发起写入，图片内容可以随后读完。
    const png = clipboardPng(id)
    void png.catch(() => undefined)
    await navigator.clipboard.write([new ClipboardItem({ 'image/png': png })])
    toast.success('图片已复制')
  } catch (error) {
    toast.error('复制图片失败', { description: error instanceof Error ? error.message : '无法访问剪贴板' })
  }
}
