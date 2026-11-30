import { useEffect, useState, type ReactElement } from 'react'
import * as ContextMenu from '@radix-ui/react-context-menu'
import { CodeXml, Copy, Download, RotateCcw, Settings2, Trash2, WandSparkles } from 'lucide-react'
import { toast } from 'sonner'
import { endpoints, type TaskExchange, type TaskRecord } from '@/api'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { copyImage } from '@/lib/images'
import { activeTask, isImportTask, taskStatus } from '@/lib/tasks'

const isWindows = /Windows/i.test(navigator.userAgent)
const previewClass = 'max-h-[44dvh] min-h-24 overflow-auto whitespace-pre-wrap break-all rounded-lg border border-border bg-background p-3 text-xs leading-relaxed'
const tableClass = 'max-h-[44dvh] min-w-0 overflow-auto rounded-lg border border-border bg-background p-2'
const cellClass = 'border-b border-border/60 px-2 py-1.5 align-top break-all font-mono text-xs'
const headClass = 'border-b border-border bg-secondary/50 px-2 py-1.5 text-left font-medium text-[11px] text-muted-foreground'

type PreviewMode = 'table' | 'json'

function parseJSON(text: string): unknown {
  if (!text) return undefined
  try {
    return JSON.parse(text) as unknown
  } catch {
    return undefined
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function scalarText(value: unknown) {
  if (value === null) return 'null'
  return typeof value === 'string' ? value : String(value)
}

function JsonValue({ value }: { value: unknown }) {
  if (Array.isArray(value)) {
    if (value.length === 0) return <span className="text-xs text-muted-foreground">[]</span>
    if (value.every(isRecord)) return <JsonTable rows={value} />
    if (value.every((item) => !isRecord(item) && !Array.isArray(item))) {
      return <JsonTable rows={value.map((item, index) => ({ '#': index, value: item }))} />
    }
    return <pre className="whitespace-pre-wrap break-all font-mono text-xs">{JSON.stringify(value, null, 2)}</pre>
  }
  if (isRecord(value)) return <JsonTable rows={[value]} />
  return <span className="whitespace-pre-wrap break-all font-mono text-xs">{scalarText(value)}</span>
}

function JsonTable({ rows }: { rows: Record<string, unknown>[] }) {
  const columns: string[] = []
  for (const row of rows) {
    for (const key of Object.keys(row)) if (!columns.includes(key)) columns.push(key)
  }
  if (columns.length === 0) return <span className="text-xs text-muted-foreground">空对象</span>
  if (rows.length === 1) {
    return <table className="w-full border-collapse">
      <tbody>
        {columns.map((column) => <tr key={column}>
          <th className="w-32 border-b border-border/60 px-2 py-1.5 text-left align-top font-normal text-muted-foreground">{column}</th>
          <td className={cellClass}><JsonValue value={rows[0][column]} /></td>
        </tr>)}
      </tbody>
    </table>
  }
  return <table className="w-full border-collapse">
    <thead><tr>{columns.map((column) => <th key={column} className={headClass}>{column}</th>)}</tr></thead>
    <tbody>
      {rows.map((row, index) => <tr key={index}>
        {columns.map((column) => <td key={column} className={cellClass}>
          {column in row ? <JsonValue value={row[column]} /> : <span className="text-muted-foreground">—</span>}
        </td>)}
      </tr>)}
    </tbody>
  </table>
}

function JsonPreview({ text, empty, mode }: { text: string; empty: string; mode: PreviewMode }) {
  const data = parseJSON(text)
  if (!text) return <pre className={previewClass}>{empty}</pre>
  if (mode === 'json' || data === undefined) return <pre className={previewClass}>{text}</pre>
  return <div className={tableClass}><JsonValue value={data} /></div>
}

function PreviewSwitch({ value, onChange }: { value: PreviewMode; onChange: (mode: PreviewMode) => void }) {
  return <ToggleGroup type="single" value={value} aria-label="预览格式" onValueChange={(next) => {
    if (next === 'table' || next === 'json') onChange(next)
  }} className="shrink-0 gap-0.5 rounded-md border border-border bg-background p-0.5">
    <ToggleGroupItem value="table" className="h-6 rounded px-2 text-[11px] data-[state=on]:bg-secondary data-[state=on]:text-foreground">表格</ToggleGroupItem>
    <ToggleGroupItem value="json" className="h-6 rounded px-2 text-[11px] data-[state=on]:bg-secondary data-[state=on]:text-foreground">JSON</ToggleGroupItem>
  </ToggleGroup>
}

function requestCurl(exchange: TaskExchange) {
  const quote = isWindows
    ? (value: string) => "'" + value.replace(/'/g, "''") + "'"
    : (value: string) => "'" + value.replace(/'/g, "'\"'\"'") + "'"
  const headers = ['Accept: application/json', `Content-Type: ${exchange.request_content_type}`]
  if (exchange.auth_header) {
    const token = exchange.auth_header === 'Authorization' ? 'Bearer YOUR_API_KEY' : 'YOUR_API_KEY'
    headers.push(`${exchange.auth_header}: ${token}`)
  }
  const command = [
    isWindows ? 'curl.exe' : 'curl',
    '--globoff --request POST',
    '--url ' + quote(exchange.url),
    ...headers.map((header) => '--header ' + quote(header)),
  ].join(' ')
  if (!exchange.inline_body) return command + ' --data-binary ' + quote('@' + exchange.body_filename)
  if (!isWindows) return command + ' --data-binary ' + quote(exchange.inline_body)

  // Keep UTF-8 and JSON quotes intact when Windows PowerShell invokes curl.exe.
  const body = btoa(Array.from(new TextEncoder().encode(exchange.inline_body), (byte) => String.fromCharCode(byte)).join(''))
  return [
    '& {',
    '  $requestBodyFile = New-TemporaryFile',
    '  try {',
    `    [IO.File]::WriteAllBytes($requestBodyFile.FullName, [Convert]::FromBase64String('${body}'))`,
    `    ${command} --data-binary ('@' + $requestBodyFile.FullName)`,
    '  } finally {',
    '    Remove-Item -LiteralPath $requestBodyFile.FullName',
    '  }',
    '}',
  ].join('\n')
}

export async function copyRequestCurl(exchange: TaskExchange) {
  await navigator.clipboard.writeText(requestCurl(exchange))
  toast.success('已复制 cURL')
}

export function RecentTaskMenu({ children, onInspect, onCopy, onCopyPrompt, onReuse, onUseAsInput, onRetry, onDeleteImage, onDelete, task }: {
  children: ReactElement
  onInspect: () => void
  onCopy: () => void
  onCopyPrompt: () => void
  onReuse: () => void
  onUseAsInput: () => void
  onRetry: () => void
  onDeleteImage: (id: number) => void
  onDelete: () => void
  task: TaskRecord
}) {
  const itemClass = 'flex cursor-pointer items-center gap-2 rounded-md px-2.5 py-2 text-xs outline-none data-highlighted:bg-accent data-disabled:pointer-events-none data-disabled:opacity-45'
  const imported = isImportTask(task)
  const imageId = task.image_id
  const retryable = !imported && (task.status === 'failed' || task.status === 'canceled')
  return (
    <ContextMenu.Root modal={false}>
      <ContextMenu.Trigger asChild>{children}</ContextMenu.Trigger>
      <ContextMenu.Portal>
        <ContextMenu.Content collisionPadding={8} className="z-50 min-w-40 rounded-lg border border-border bg-popover p-1 text-popover-foreground shadow-xl">
          <ContextMenu.Item className={itemClass} disabled={imported} onSelect={onReuse}>
            <Settings2 size={14} aria-hidden="true" />复用生成设置
          </ContextMenu.Item>
          <ContextMenu.Item className={itemClass} disabled={!task.image_id} onSelect={onUseAsInput}>
            <WandSparkles size={14} aria-hidden="true" />用作编辑原图
          </ContextMenu.Item>
          {imageId !== null && <ContextMenu.Item className={itemClass} onSelect={() => void copyImage(imageId)}>
            <Copy size={14} aria-hidden="true" />复制图片
          </ContextMenu.Item>}
          <ContextMenu.Item className={itemClass} disabled={!task.prompt} onSelect={onCopyPrompt}>
            <Copy size={14} aria-hidden="true" />复制提示词
          </ContextMenu.Item>
          {retryable && <ContextMenu.Item className={itemClass} onSelect={onRetry}>
            <RotateCcw size={14} aria-hidden="true" />重试任务
          </ContextMenu.Item>}
          <ContextMenu.Separator className="my-1 h-px bg-border" />
          <ContextMenu.Item className={itemClass} onSelect={onInspect}>
            <CodeXml size={14} aria-hidden="true" />查看请求与返回
          </ContextMenu.Item>
          <ContextMenu.Item className={itemClass} disabled={imported} onSelect={onCopy}>
            <Copy size={14} aria-hidden="true" />复制 cURL
          </ContextMenu.Item>
          <ContextMenu.Separator className="my-1 h-px bg-border" />
          {imageId !== null && <ContextMenu.Item className={itemClass + ' text-destructive data-highlighted:bg-destructive/10'} onSelect={() => onDeleteImage(imageId)}>
            <Trash2 size={14} aria-hidden="true" />删除图片
          </ContextMenu.Item>}
          <ContextMenu.Item className={itemClass + ' text-destructive data-highlighted:bg-destructive/10'} disabled={activeTask(task)} onSelect={onDelete}>
            <Trash2 size={14} aria-hidden="true" />删除任务
          </ContextMenu.Item>
        </ContextMenu.Content>
      </ContextMenu.Portal>
    </ContextMenu.Root>
  )
}

export function TaskExchangeDialog({ task, initialTab, initialExchange, onClose }: {
  task: TaskRecord
  initialTab: 'request' | 'curl'
  initialExchange?: TaskExchange
  onClose: () => void
}) {
  const [result, setResult] = useState<{ exchange: TaskExchange | null } | { error: string } | undefined>(
    initialExchange && { exchange: initialExchange },
  )
  const [tab, setTab] = useState<string>(initialTab)
  const [view, setView] = useState<PreviewMode>('table')
  const [downloading, setDownloading] = useState(false)
  const { id, status } = task
  useEffect(() => {
    const controller = new AbortController()
    void endpoints.tasks.exchange(id, controller.signal).then((exchange) => {
      if (!controller.signal.aborted) setResult({ exchange })
    }).catch((error: Error) => {
      if (!controller.signal.aborted) setResult({ error: error.message })
    })
    return () => controller.abort()
  }, [id, status])

  const exchange = result && 'exchange' in result ? result.exchange : undefined
  const error = result && 'error' in result ? result.error : undefined
  const note = !result ? '正在读取上游记录…'
    : error ? '读取上游记录失败。' + error
    : exchange ? ''
    : isImportTask(task) ? '这是本地导入任务，没有上游请求。'
    : activeTask(task) ? '上游请求记录尚未生成。'
    : '此任务没有保存上游请求与返回记录。'
  const missing = !result ? '正在读取上游记录…' : '没有保存上游请求与返回记录。'
  const requestJSON = parseJSON(exchange?.request_preview ?? '') !== undefined
  const responseJSON = parseJSON(exchange?.response_preview ?? '') !== undefined
  const command = exchange ? requestCurl(exchange) : ''

  async function downloadBody() {
    if (!exchange || downloading) return
    setDownloading(true)
    try {
      await endpoints.tasks.downloadRequestBody(id, exchange.body_filename)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '无法下载原始请求体')
    } finally {
      setDownloading(false)
    }
  }

  return (
    <Dialog open onOpenChange={(open) => { if (!open) onClose() }}>
      <DialogContent className="max-w-3xl">
        <DialogHeader className="pr-8">
          <DialogTitle>任务请求详情</DialogTitle>
          <DialogDescription>任务 #{id} · {taskStatus[status]}{task.model_name ? ` · ${task.model_name}` : ''}</DialogDescription>
        </DialogHeader>
        {note && <p role="status" className="text-xs text-muted-foreground">{note}</p>}
        <Tabs value={tab} onValueChange={setTab} className="min-w-0 flex-col">
          <TabsList>
            <TabsTrigger value="request">请求入参</TabsTrigger>
            <TabsTrigger value="response">返回值</TabsTrigger>
            {exchange && <TabsTrigger value="curl">cURL</TabsTrigger>}
          </TabsList>
          <TabsContent value="request" className="min-w-0 space-y-2">
            {exchange ? <>
              <div className="flex min-w-0 items-center gap-2">
                <p className="min-w-0 flex-1 break-all font-mono text-xs">POST {exchange.url}</p>
                {requestJSON && <PreviewSwitch value={view} onChange={setView} />}
              </div>
              <JsonPreview text={exchange.request_preview} empty="上游请求体为空" mode={requestJSON ? view : 'json'} />
            </> : <p className="text-xs text-muted-foreground">{missing}</p>}
          </TabsContent>
          <TabsContent value="response" className="min-w-0 space-y-2">
            <div className="flex min-w-0 items-center gap-2">
              {exchange?.response_status
                ? <p className="min-w-0 flex-1 break-all font-mono text-xs">HTTP {exchange.response_status}{exchange.response_content_type ? ` · ${exchange.response_content_type}` : ''}</p>
                : <span className="flex-1" />}
              {exchange && responseJSON && <PreviewSwitch value={view} onChange={setView} />}
            </div>
            {task.error && <p className="break-all text-xs text-destructive">{task.error}</p>}
            {exchange ? <JsonPreview text={exchange.response_preview ?? ''} empty="暂无上游响应正文" mode={responseJSON ? view : 'json'} />
              : !task.error && <p className="text-xs text-muted-foreground">{missing}</p>}
          </TabsContent>
          {exchange && <TabsContent value="curl" className="min-w-0 space-y-2">
            <p className="text-xs text-muted-foreground">
              {isWindows ? '在 PowerShell 中运行。' : '在 Bash 中运行。'}
              {exchange.auth_header ? '将 YOUR_API_KEY 替换为服务商密钥。' : ''}
              {exchange.inline_body ? '' : `先下载 ${exchange.body_filename}，再在该文件所在目录运行。`}
            </p>
            <pre className={previewClass}>{command}</pre>
          </TabsContent>}
        </Tabs>
        {exchange && <DialogFooter>
          {!exchange.inline_body && <Button type="button" size="sm" variant="outline" disabled={downloading} onClick={() => void downloadBody()}>
            <Download size={14} />{downloading ? '正在下载…' : '下载请求体'}
          </Button>}
          <Button type="button" size="sm" onClick={() => {
            void copyRequestCurl(exchange).catch(() => {
              setTab('curl')
              toast.error('无法访问剪贴板，可选中命令手动复制')
            })
          }}>
            <Copy size={14} />复制 cURL
          </Button>
        </DialogFooter>}
      </DialogContent>
    </Dialog>
  )
}
