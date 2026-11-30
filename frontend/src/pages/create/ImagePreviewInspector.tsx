import type { ReactNode } from 'react'
import { X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

export default function ImagePreviewInspector({ title, openOnSmallScreens, onClose, children }: {
  title: string
  openOnSmallScreens: boolean
  onClose?: () => void
  children: ReactNode
}) {
  return <aside aria-label={title} className={cn(
    'max-h-[42%] min-w-0 shrink-0 flex-col border-t border-border bg-card md:flex md:max-h-none md:w-64 md:border-t-0 md:border-l',
    openOnSmallScreens ? 'flex' : 'hidden',
  )}>
    <div className="flex min-h-10 shrink-0 items-center justify-between gap-2 border-b border-border px-3.5 py-1">
      <h3 className="text-xs font-medium">{title}</h3>
      {onClose && <Button type="button" size="icon-sm" variant="ghost" className="size-7"
        aria-label={`关闭${title}`} title={`关闭${title}`} onClick={onClose}><X aria-hidden="true" /></Button>}
    </div>
    <div className="min-h-0 overflow-y-auto p-3.5">{children}</div>
  </aside>
}
