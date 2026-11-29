import type { CSSProperties } from 'react'
import { Toaster as Sonner, type ToasterProps } from 'sonner'

function Toaster(props: ToasterProps) {
  return (
    <Sonner
      theme="dark"
      position="top-right"
      duration={3600}
      closeButton
      richColors
      className="toaster group"
      style={{
        '--normal-bg': 'var(--popover)',
        '--normal-text': 'var(--popover-foreground)',
        '--normal-border': 'var(--border)',
      } as CSSProperties}
      toastOptions={{
        classNames: {
          toast: 'rounded-xl px-4 py-3 shadow-2xl backdrop-blur-sm',
          title: 'text-xs font-semibold leading-snug',
          description: 'mt-0.5 text-[11px] leading-relaxed opacity-80',
          actionButton: 'h-7 rounded-md px-2.5 text-[11px] font-medium',
          cancelButton: 'h-7 rounded-md px-2.5 text-[11px] font-medium',
          closeButton: 'size-6 rounded-md',
          icon: 'mt-0.5 size-4',
        },
      }}
      {...props}
    />
  )
}

export { Toaster }
