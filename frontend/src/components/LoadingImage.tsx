import { useState, type ComponentPropsWithoutRef, type CSSProperties, type ReactNode } from 'react'
import { ImageOff } from 'lucide-react'
import { cn } from '@/lib/utils'

export function ImageLoading({ className, style }: { className?: string; style?: CSSProperties }) {
  return <span aria-hidden="true" className={cn('skeleton-img block', className)} style={style} />
}

type LoadingImageProps = Omit<ComponentPropsWithoutRef<'img'>, 'src' | 'alt'> & {
  src: string
  alt: string
  imageClassName?: string
  fallback?: ReactNode
}

function ImageSource({ src, alt, className, imageClassName, fallback, decoding = 'async', onLoad, onError, ...props }: LoadingImageProps) {
  const [state, setState] = useState<'loading' | 'loaded' | 'failed'>('loading')

  return (
    <span data-image-state={state} aria-busy={state === 'loading' || undefined}
      className={cn('relative block min-w-0 overflow-hidden', className)}>
      <img {...props} src={src} alt={alt} decoding={decoding}
        className={cn('block', imageClassName, state !== 'loaded' && 'invisible')}
        onLoad={(event) => {
          setState('loaded')
          onLoad?.(event)
        }}
        onError={(event) => {
          setState('failed')
          onError?.(event)
        }} />
      {state === 'loading' && <ImageLoading className="pointer-events-none absolute inset-0" />}
      {state === 'failed' && fallback !== null && <span className="absolute inset-0 grid place-items-center bg-secondary text-muted-foreground">
        {fallback === undefined ? <ImageOff role={alt ? 'img' : undefined} aria-label={alt ? '图片加载失败' : undefined} aria-hidden={!alt} className="size-4" /> : fallback}
      </span>}
    </span>
  )
}

export default function LoadingImage(props: LoadingImageProps) {
  return <ImageSource key={props.src} {...props} />
}
