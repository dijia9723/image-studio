import * as DropdownMenu from '@radix-ui/react-dropdown-menu'
import { CopyPlus, Download, Ellipsis, RefreshCcw, Save } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

export const previewMenuClass = 'z-[60] min-w-40 rounded-lg border border-border bg-popover p-1 text-popover-foreground shadow-xl'
export const previewMenuItemClass = 'flex cursor-pointer items-center gap-2 rounded-md px-2.5 py-2 text-xs outline-none data-highlighted:bg-accent data-disabled:pointer-events-none data-disabled:opacity-45'

export default function ImagePreviewActions({ onExport, onAddToCanvas, onOverwrite, onReset, disabled, saveDisabled, overwriteDisabled, resetDisabled }: {
  onExport: () => void
  onAddToCanvas: () => void
  onOverwrite?: () => void
  onReset?: () => void
  disabled?: boolean
  saveDisabled?: boolean
  overwriteDisabled?: boolean
  resetDisabled?: boolean
}) {
  const cannotSave = disabled || saveDisabled
  return <div role="group" aria-label="图片文件操作" className="flex shrink-0 items-center gap-1.5">
    <Button type="button" variant="outline" size="sm" className="hidden lg:inline-flex" disabled={cannotSave} onClick={onExport}>
      <Download aria-hidden="true" />导出
    </Button>
    <Button type="button" size="sm" className="hidden lg:inline-flex" disabled={cannotSave} onClick={onAddToCanvas}>
      <CopyPlus aria-hidden="true" />添加到画布
    </Button>
    <DropdownMenu.Root modal={false}>
      <DropdownMenu.Trigger asChild>
        <Button type="button" variant="ghost" size="icon-sm" className={cn(!onOverwrite && !onReset && 'lg:hidden')}
          title="更多操作" aria-label="更多操作" disabled={disabled}><Ellipsis aria-hidden="true" /></Button>
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content align="end" sideOffset={6} collisionPadding={8} className={previewMenuClass} aria-label="图片文件操作">
          <DropdownMenu.Item className={cn(previewMenuItemClass, 'lg:hidden')} disabled={cannotSave} onSelect={onExport}>
            <Download size={14} aria-hidden="true" />导出
          </DropdownMenu.Item>
          <DropdownMenu.Item className={cn(previewMenuItemClass, 'lg:hidden')} disabled={cannotSave} onSelect={onAddToCanvas}>
            <CopyPlus size={14} aria-hidden="true" />添加到画布
          </DropdownMenu.Item>
          {(onOverwrite || onReset) && <DropdownMenu.Separator className="my-1 h-px bg-border lg:hidden" />}
          {onReset && <DropdownMenu.Item className={previewMenuItemClass} disabled={resetDisabled} onSelect={onReset}>
            <RefreshCcw size={14} aria-hidden="true" />重置全部
          </DropdownMenu.Item>}
          {onOverwrite && <DropdownMenu.Item className={cn(previewMenuItemClass, 'text-destructive data-highlighted:bg-destructive/10')}
            disabled={cannotSave || overwriteDisabled} onSelect={onOverwrite}>
            <Save size={14} aria-hidden="true" />覆盖原图
          </DropdownMenu.Item>}
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  </div>
}
