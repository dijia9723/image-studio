import type { ReactNode } from 'react'
import Icon from '@/components/Icon'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

export function PageShell({
  label,
  title,
  description,
  children,
  action,
}: {
  label: string
  title: string
  description: string
  children: ReactNode
  action?: ReactNode
}) {
  return (
    <div className="mx-auto max-w-[1280px] p-5 pb-20 md:p-6">
      <div className="mb-5 flex items-end justify-between gap-4 border-b border-border pb-4">
        <div>
          <p className="mb-1 text-[9px] uppercase tracking-[.16em] text-muted-foreground/70">{label}</p>
          <h1 className="text-xl font-medium tracking-tight">{title}</h1>
          <p className="mt-1 text-[11px] text-muted-foreground">{description}</p>
        </div>
        {action}
      </div>
      {children}
    </div>
  )
}

export function Search({
  value,
  onChange,
  placeholder = '搜索',
}: {
  value?: string
  onChange?: (value: string) => void
  placeholder?: string
}) {
  return (
    <div className="relative hidden sm:block">
      <span className="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 text-muted-foreground">
        <Icon name="search" size={14} />
      </span>
      <Input
        value={value}
        onChange={(event) => onChange?.(event.target.value)}
        className="h-8 w-48 pl-8 text-xs"
        placeholder={placeholder}
      />
    </div>
  )
}

export function Field({
  label,
  value,
  onChange,
  type = 'text',
}: {
  label: string
  value: string
  onChange: (value: string) => void
  type?: string
}) {
  return (
    <div className="grid gap-2">
      <Label className="text-[10px] font-normal text-muted-foreground">{label}</Label>
      <Input type={type} value={value} onChange={(event) => onChange(event.target.value)} className="text-xs" />
    </div>
  )
}
