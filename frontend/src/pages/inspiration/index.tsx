import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { ArrowUpRight, Copy, Languages, RefreshCw, Search } from 'lucide-react'
import { useNavigate } from 'react-router-dom'
import { toast } from 'sonner'
import ConfirmDialog from '@/components/ConfirmDialog'
import { Button } from '@/components/ui/button'
import { Card, CardDescription, CardFooter, CardHeader, CardTitle } from '@/components/ui/card'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'
import { useStudioStore, type StudioMode } from '@/store/useStudioStore'
import { cachedCatalog, kindLabels, loadCatalog, sources, type Inspiration, type PromptKind, type SourceId } from './catalog'
import { nativeTranslate, supportsNativeTranslation, translationPair } from './nativeTranslate'

const pageSize = 18
const linkClass = 'inline-flex items-center gap-0.5 text-[#a79eff] hover:underline'

type Catalogs = Partial<Record<SourceId, { items?: Inspiration[]; loading: boolean; failed?: boolean }>>

function SourceLink({ url, children }: { url: string; children: ReactNode }) {
  return <a href={url} target="_blank" rel="noreferrer" className={linkClass}>{children}<ArrowUpRight className="size-3" aria-hidden="true" /></a>
}

function PreviewImage({ item, className, eager = false }: { item: Inspiration; className: string; eager?: boolean }) {
  const [state, setState] = useState<'loading' | 'loaded' | 'failed'>('loading')
  if (!item.imageUrl || state === 'failed') return null
  return <img src={item.imageUrl} alt={`${item.title} · 示例图`} loading={eager ? 'eager' : 'lazy'} decoding="async"
    referrerPolicy="no-referrer" data-loaded={state === 'loaded'} onLoad={() => setState('loaded')} onError={() => setState('failed')}
    className={cn('data-[loaded=false]:opacity-0', className)} />
}

function metadata(item: Inspiration) {
  const values = [item.kind && kindLabels[item.kind], item.model, item.ratio].filter(Boolean)
  return [item.source.name, ...values].join(' · ')
}

function PromptCard({ item, onOpen, onUse }: { item: Inspiration; onOpen: () => void; onUse: () => void }) {
  return (
    <Card role="article" className="min-w-0 gap-0 overflow-hidden py-0 transition-colors hover:border-primary/40">
      <button type="button" onClick={onOpen} aria-label={`查看提示词：${item.title}`}
        className="relative flex h-40 w-full shrink-0 items-center overflow-hidden border-b border-border bg-background text-left focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring">
        <span className="canvas-grid flex h-full w-full items-center bg-linear-to-br from-primary/10 to-transparent px-4">
          <span className="line-clamp-5 text-sm leading-relaxed break-words text-muted-foreground">{item.prompt}</span>
        </span>
        <PreviewImage key={item.imageUrl} item={item} className="absolute inset-0 h-full w-full bg-background object-cover" />
      </button>
      <CardHeader className="px-3.5 pt-3.5 pb-2">
        <CardTitle className="text-sm leading-snug font-medium break-words">
          <h2 className="line-clamp-2">
            <button type="button" onClick={onOpen} className="text-left hover:text-[#b7afff]">{item.title}</button>
          </h2>
        </CardTitle>
        <CardDescription className="truncate text-xs">{metadata(item)}</CardDescription>
      </CardHeader>
      <CardFooter className="mt-auto justify-between gap-2 px-3.5 pt-1 pb-3.5">
        <span className="truncate text-[11px] text-muted-foreground" title={item.tags.join(' · ')}>{item.tags.slice(0, 2).join(' · ')}</span>
        <Button type="button" size="sm" variant="secondary" onClick={onUse}>用到工作台</Button>
      </CardFooter>
    </Card>
  )
}

function PromptText({ prompt, negativePrompt }: Pick<Inspiration, 'prompt' | 'negativePrompt'>) {
  const textClass = 'rounded-lg border border-border bg-background p-3 text-sm leading-relaxed break-words whitespace-pre-wrap'
  return (
    <div className="space-y-3">
      <div>
        <h3 className="mb-1.5 text-xs font-medium text-muted-foreground">提示词</h3>
        <p className={textClass}>{prompt}</p>
      </div>
      {negativePrompt && <div>
        <h3 className="mb-1.5 text-xs font-medium text-muted-foreground">负面提示词</h3>
        <p className={textClass}>{negativePrompt}</p>
      </div>}
    </div>
  )
}

function PromptDetailContent({ item, onUse }: { item: Inspiration; onUse: (item: Inspiration) => void }) {
  const [translation, setTranslation] = useState<Awaited<ReturnType<typeof nativeTranslate>> | null>(null)
  const [view, setView] = useState('original')
  const [status, setStatus] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const request = useRef<AbortController | null>(null)
  const translatedTab = useRef<HTMLButtonElement>(null)
  const pair = translationPair(item.prompt, item.language)
  const supported = supportsNativeTranslation()
  const translated = view === 'translated' && translation
  const visibleText = translated || item
  const withinLimit = visibleText.prompt.length <= 32000

  useEffect(() => () => request.current?.abort(), [])

  useEffect(() => {
    if (translation) translatedTab.current?.focus({ preventScroll: true })
  }, [translation])

  async function translate() {
    if (request.current) return
    const controller = new AbortController()
    request.current = controller
    setBusy(true)
    setError('')
    setStatus('正在准备翻译…')
    try {
      const result = await nativeTranslate(item, pair, controller.signal, (progress) => {
        if (progress === null) setStatus('正在下载语言包…')
        else if (progress < 1) setStatus(`正在下载语言包 ${Math.round(progress * 100)}%`)
        else setStatus('正在翻译…')
      })
      if (controller.signal.aborted) return
      setTranslation(result)
      setView('translated')
    } catch (failure) {
      if (controller.signal.aborted) return
      if (failure instanceof DOMException) {
        setError(failure.name === 'QuotaExceededError' ? '提示词超出原生翻译长度限制'
          : '原生翻译暂时无法完成，请重试')
      } else {
        setError(failure instanceof Error ? failure.message : '翻译失败，请重试')
      }
    } finally {
      if (request.current === controller && !controller.signal.aborted) {
        request.current = null
        setBusy(false)
        setStatus('')
      }
    }
  }

  function cancelTranslation() {
    request.current?.abort()
    request.current = null
    setBusy(false)
    setStatus('')
  }

  async function copyPrompt() {
    try {
      await navigator.clipboard.writeText(visibleText.prompt)
      toast.success(translated ? '已复制译文' : '已复制提示词')
    } catch {
      toast.error('无法访问剪贴板，请选中提示词后复制')
    }
  }

  return (
    <>
      <DialogHeader className="shrink-0 border-b border-border py-4 pr-14 pl-4 sm:pl-5">
        <DialogTitle className="font-medium break-words">{item.title}</DialogTitle>
        <DialogDescription className="text-xs">{metadata(item)}</DialogDescription>
      </DialogHeader>
      <div className="min-h-0 overflow-y-auto p-4 sm:p-5 md:has-[>img[data-loaded=true]]:grid md:grid-cols-[2fr_3fr] md:gap-4">
        <PreviewImage item={item} eager
          className="mb-4 max-h-56 w-full rounded-md bg-background object-contain data-[loaded=false]:absolute data-[loaded=false]:size-px md:mb-0 md:max-h-96" />
        <div className="min-w-0 space-y-3">
          {translation ? (
            <Tabs value={view} onValueChange={setView} className="flex-col">
              <TabsList aria-label="提示词语言">
                <TabsTrigger value="original" className="text-xs">原文</TabsTrigger>
                <TabsTrigger ref={translatedTab} value="translated" className="text-xs">译文</TabsTrigger>
              </TabsList>
              <TabsContent value="original"><PromptText {...item} /></TabsContent>
              <TabsContent value="translated"><PromptText {...translation} /></TabsContent>
            </Tabs>
          ) : <>
            <div className="flex flex-wrap items-center gap-2">
              <Button type="button" size="sm" variant="outline" disabled={!supported || busy} onClick={() => void translate()}>
                <Languages />{pair.targetLanguage === 'zh' ? '译成中文' : '译成英文'}
              </Button>
              {busy && <Button type="button" size="sm" variant="ghost" onClick={cancelTranslation}>取消翻译</Button>}
              {status && <span role="status" className="text-xs text-muted-foreground">{status}</span>}
              {!supported && <span className="text-xs text-muted-foreground">当前环境不支持原生翻译</span>}
            </div>
            {error && <p role="alert" className="text-xs text-destructive">{error}</p>}
            <PromptText {...item} />
          </>}
          {item.tags.length > 0 && <p className="text-xs leading-relaxed text-muted-foreground">{item.tags.join(' · ')}</p>}
          <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs">
            {item.author && <span className="text-muted-foreground">作者 {item.author}</span>}
            <SourceLink url={item.url ?? item.source.url}>查看原始出处</SourceLink>
            <SourceLink url={item.source.licenseUrl}>许可说明</SourceLink>
          </p>
        </div>
      </div>
      <DialogFooter className="shrink-0 items-center border-t border-border p-3 sm:px-5">
        {!withinLimit && <p className="mr-auto text-xs text-muted-foreground">译文超过工作台长度限制，可复制后精简。</p>}
        <Button type="button" size="sm" variant="outline" onClick={() => void copyPrompt()}>
          <Copy />{translated ? '复制译文' : '复制提示词'}
        </Button>
        <Button type="button" size="sm" disabled={!withinLimit} onClick={() => onUse({ ...item, prompt: visibleText.prompt })}>
          {translated ? '用译文到工作台' : '用到工作台'}
        </Button>
      </DialogFooter>
    </>
  )
}

function PromptDetail({ item, onClose, onUse, restoreFocus }: {
  item: Inspiration | null
  onClose: () => void
  onUse: (item: Inspiration) => void
  restoreFocus: () => void
}) {
  return (
    <Dialog open={item !== null} onOpenChange={(open) => { if (!open) onClose() }}>
      <DialogContent
        closeLabel="关闭提示词详情"
        onCloseAutoFocus={(event) => { event.preventDefault(); restoreFocus() }}
        className="flex max-h-[calc(100dvh-2rem)] w-[calc(100%-1.5rem)] max-w-3xl flex-col gap-0 overflow-hidden p-0"
      >
        {item && <PromptDetailContent key={item.id} item={item} onUse={onUse} />}
      </DialogContent>
    </Dialog>
  )
}

export default function InspirationPage() {
  const navigate = useNavigate()
  const [catalogs, setCatalogs] = useState<Catalogs>(() => Object.fromEntries(
    sources.map((source) => [source.id, { items: cachedCatalog(source), loading: true }]),
  ))
  const [revision, setRevision] = useState(0)
  const [query, setQuery] = useState('')
  const [sourceFilter, setSourceFilter] = useState<SourceId | 'all'>('all')
  const [kindFilter, setKindFilter] = useState<PromptKind | 'all'>('all')
  const [limit, setLimit] = useState(pageSize)
  const [detail, setDetail] = useState<Inspiration | null>(null)
  const [replacement, setReplacement] = useState<{ item: Inspiration; mode: StudioMode } | null>(null)
  const lastDetailTrigger = useRef<HTMLElement | null>(null)
  const loadMoreMarker = useRef<HTMLDivElement>(null)

  useEffect(() => {
    let active = true
    for (const source of sources) {
      void loadCatalog(source, revision > 0).then((items) => {
        if (active) setCatalogs((current) => ({ ...current, [source.id]: { items, loading: false } }))
      }).catch(() => {
        if (active) setCatalogs((current) => ({
          ...current, [source.id]: { items: current[source.id]?.items, loading: false, failed: true },
        }))
      })
    }
    return () => { active = false }
  }, [revision])

  const selectedSources = useMemo(() => sources.filter(({ id }) => sourceFilter === 'all' || id === sourceFilter), [sourceFilter])
  const loading = sources.some(({ id }) => catalogs[id]?.loading)
  const failed = sources.filter(({ id }) => catalogs[id]?.failed)
  const filtered = useMemo(() => {
    const words = query.toLowerCase().trim().split(/\s+/).filter(Boolean)
    const groups = selectedSources.map(({ id }) =>
      (catalogs[id]?.items ?? []).filter((item) =>
        (kindFilter === 'all' || item.kind === kindFilter) && words.every((word) => item.searchText.includes(word))),
    )
    const results: Inspiration[] = []
    const length = Math.max(0, ...groups.map((group) => group.length))
    for (let index = 0; index < length; index++) {
      for (const group of groups) if (group[index]) results.push(group[index])
    }
    return results
  }, [catalogs, query, selectedSources, kindFilter])

  useEffect(() => {
    const marker = loadMoreMarker.current
    if (!marker || limit >= filtered.length) return
    let active = true
    const observer = new IntersectionObserver(([entry]) => {
      if (!active || !entry.isIntersecting) return
      observer.disconnect()
      setLimit((current) => Math.min(current + pageSize, filtered.length))
    }, { rootMargin: '0px 0px 240px' })
    observer.observe(marker)
    return () => {
      active = false
      observer.disconnect()
    }
  }, [filtered.length, limit])

  function refresh() {
    setCatalogs((current) => Object.fromEntries(sources.map(({ id }) =>
      [id, { items: current[id]?.items, loading: true }],
    )))
    setRevision((value) => value + 1)
  }

  function applyPrompt(item: Inspiration, mode: StudioMode) {
    const state = useStudioStore.getState()
    state.setMode(mode)
    state.update({ prompt: item.prompt, canvasView: mode === 'edit' ? 'input' : 'results' })
    navigate('/create', { state: { focusPrompt: true } })
    toast.success('提示词已填入工作台', mode === 'edit' && !state.upload ? { description: '请选择一张原图开始编辑' } : undefined)
  }

  function usePrompt(item: Inspiration) {
    const state = useStudioStore.getState()
    const mode = item.kind === 'edit' || item.kind === 'create' ? item.kind : state.mode
    const current = (mode === state.mode ? state.prompt : state.drafts[mode]?.prompt ?? '').trim()
    if (current && current !== item.prompt) setReplacement({ item, mode })
    else applyPrompt(item, mode)
  }

  return (
    <section className="mx-auto max-w-[1280px] px-4 pt-6 pb-24 sm:px-6 md:pb-8">
      <header className="grid grid-cols-[minmax(0,1fr)_auto] items-start gap-x-4 gap-y-3 border-b border-border pb-4">
        <div>
          <h1 className="text-xl font-medium tracking-tight">灵感中心</h1>
        </div>
        <Button type="button" size="sm" variant="outline" onClick={refresh} disabled={loading}>
          <RefreshCw className={cn(loading && 'motion-safe:animate-spin')} />更新来源
        </Button>
        <nav aria-label="素材来源" className="col-span-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
          <span>素材来源</span>
          {sources.map((source) => <SourceLink key={source.id} url={source.url}>{source.name}</SourceLink>)}
        </nav>
      </header>

      <div className="my-4 grid grid-cols-2 gap-2 sm:grid-cols-[minmax(0,1fr)_10rem_9rem]">
        <div className="relative col-span-2 sm:col-span-1">
          <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
          <Input type="search" aria-label="搜索提示词" placeholder="搜索标题、标签、模型或提示词"
            value={query} onChange={(event) => { setQuery(event.target.value); setLimit(pageSize) }}
            className="h-9 bg-card pl-9 text-xs" />
        </div>
        <Select value={sourceFilter} onValueChange={(value) => { setSourceFilter(value as SourceId | 'all'); setLimit(pageSize) }}>
          <SelectTrigger aria-label="筛选来源" className="min-w-0 bg-card text-xs"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value="all" className="text-xs">全部来源</SelectItem>
            {sources.map((source) => <SelectItem key={source.id} value={source.id} className="text-xs">{source.name}</SelectItem>)}
          </SelectContent>
        </Select>
        <Select value={kindFilter} onValueChange={(value) => { setKindFilter(value as PromptKind | 'all'); setLimit(pageSize) }}>
          <SelectTrigger aria-label="筛选用途" className="min-w-0 bg-card text-xs"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value="all" className="text-xs">全部用途</SelectItem>
            {Object.entries(kindLabels).map(([kind, label]) => <SelectItem key={kind} value={kind} className="text-xs">{label}</SelectItem>)}
          </SelectContent>
        </Select>
      </div>

      {failed.length > 0 && <div role="status" className="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-md border border-border bg-card px-3 py-2 text-xs text-muted-foreground">
        <span>{failed.map(({ name }) => name).join('、')}更新失败{failed.some(({ id }) => catalogs[id]?.items) ? '，已保留上次成功加载的内容。' : '。'}</span>
        <Button type="button" variant="ghost" size="sm" disabled={loading} onClick={refresh}>重试</Button>
      </div>}

      {filtered.length > 0 ? <>
        <p role="status" className="mb-3 text-xs text-muted-foreground">
          显示 {Math.min(limit, filtered.length)} / {filtered.length} 条提示词{selectedSources.some(({ id }) => catalogs[id]?.loading) && ' · 正在加载更多来源'}
        </p>
        <div className="grid grid-cols-1 gap-3 min-[520px]:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
          {filtered.slice(0, limit).map((item) => (
            <PromptCard key={item.id} item={item} onOpen={() => {
              lastDetailTrigger.current = document.activeElement instanceof HTMLElement ? document.activeElement : null
              setDetail(item)
            }} onUse={() => usePrompt(item)} />
          ))}
        </div>
        {limit < filtered.length && <div ref={loadMoreMarker} aria-hidden="true" className="h-px" />}
      </> : <div role="status" className="grid min-h-40 place-items-center rounded-xl border border-dashed border-border p-5 text-center text-sm text-muted-foreground">
        {selectedSources.some(({ id }) => catalogs[id]?.loading) ? '正在加载提示词…'
          : selectedSources.every(({ id }) => !catalogs[id]?.items) ? '暂时无法加载提示词' : '没有符合条件的提示词'}
      </div>}

      <PromptDetail item={detail} onClose={() => setDetail(null)} onUse={usePrompt}
        restoreFocus={() => lastDetailTrigger.current?.focus()} />
      <ConfirmDialog open={replacement !== null} onOpenChange={(open) => { if (!open) setReplacement(null) }}
        title="替换工作台中的提示词？"
        description={`${replacement?.mode === 'edit' ? '图片编辑' : '文生图'}草稿中的提示词将被所选灵感替换。`}
        confirmText="替换并打开工作台" onConfirm={() => { if (replacement) applyPrompt(replacement.item, replacement.mode) }} />
    </section>
  )
}
