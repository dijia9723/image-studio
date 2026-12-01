import type { ReactElement } from 'react'
import * as ContextMenu from '@radix-ui/react-context-menu'
import { Copy, Trash2 } from 'lucide-react'
import { copyImage } from '@/lib/images'

const itemClass = 'flex cursor-pointer items-center gap-2 rounded-md px-2.5 py-2 text-xs outline-none data-highlighted:bg-accent'

export default function ImageContextMenu({ children, imageId, onDelete, disabled }: {
  children: ReactElement
  imageId: number
  onDelete: (id: number) => void
  disabled?: boolean
}) {
  return (
    <ContextMenu.Root modal={false}>
      <ContextMenu.Trigger asChild disabled={disabled}>{children}</ContextMenu.Trigger>
      <ContextMenu.Portal>
        <ContextMenu.Content collisionPadding={8} className="z-50 min-w-40 rounded-lg border border-border bg-popover p-1 text-popover-foreground shadow-xl">
          <ContextMenu.Item className={itemClass} onSelect={() => void copyImage(imageId)}>
            <Copy size={14} aria-hidden="true" />复制图片
          </ContextMenu.Item>
          <ContextMenu.Separator className="my-1 h-px bg-border" />
          <ContextMenu.Item className={`${itemClass} text-destructive data-highlighted:bg-destructive/10`} onSelect={() => onDelete(imageId)}>
            <Trash2 size={14} aria-hidden="true" />删除图片
          </ContextMenu.Item>
        </ContextMenu.Content>
      </ContextMenu.Portal>
    </ContextMenu.Root>
  )
}
