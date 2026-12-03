import { useEffect, useState, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import Icon from '@/components/Icon'
import LoadingImage, { ImageLoading } from '@/components/LoadingImage'
import { MAX_REFERENCE_IMAGES, type ModelConfig } from '@/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectGroup, SelectItem, SelectLabel, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Separator } from '@/components/ui/separator'
import { Slider } from '@/components/ui/slider'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { ASPECT_RATIOS, RESOLUTIONS, ratioFromSize, resolutionFromSize, sizeFor } from '@/lib/sizes'
import { cn } from '@/lib/utils'
import { useStudioStore } from '@/store/useStudioStore'

const labelClass = 'text-[10px] font-normal text-muted-foreground'
const rowLabel = 'text-[11px] text-muted-foreground'

function Segmented({ options, value, onChange, className }: {
  options: string[]; value: string; onChange: (value: string) => void; className?: string
}) {
  return <ToggleGroup
    type="single"
    value={value}
    onValueChange={(next) => { if (next) onChange(next) }}
    className={cn('grid w-full gap-2', className)}
  >
    {options.map((option) => <ToggleGroupItem
      key={option}
      value={option}
      variant="outline"
      size="sm"
      className="h-8 w-full rounded-md border-input bg-transparent text-xs font-normal text-muted-foreground hover:bg-white/[0.04] hover:text-foreground data-[state=on]:border-primary data-[state=on]:bg-primary/10 data-[state=on]:text-primary data-[state=on]:hover:bg-primary/10"
    >
      {option}
    </ToggleGroupItem>)}
  </ToggleGroup>
}

function CompactSegmented({ options, value, onChange }: {
  options: string[]; value: string; onChange: (value: string) => void
}) {
  return <ToggleGroup
    type="single"
    value={value}
    onValueChange={(next) => { if (next) onChange(next) }}
    className="gap-0.5 rounded-md bg-secondary/60 p-0.5"
  >
    {options.map((option) => <ToggleGroupItem
      key={option}
      value={option}
      className="h-6 min-w-0 rounded-[5px] px-2.5 text-[10px] font-normal text-muted-foreground hover:bg-white/[0.04] hover:text-foreground data-[state=on]:bg-[#35333f] data-[state=on]:text-foreground data-[state=on]:shadow-none"
    >
      {option}
    </ToggleGroupItem>)}
  </ToggleGroup>
}

function Stepper({ value, min, max, onChange }: {
  value: number; min: number; max: number; onChange: (value: number) => void
}) {
  return <div className="flex h-7 items-center rounded-md border border-input bg-secondary/40">
    <Button type="button" variant="ghost" size="icon-sm" aria-label="减少" disabled={value <= min}
      onClick={() => onChange(Math.max(min, value - 1))}
      className="h-full w-7 rounded-none text-sm text-muted-foreground hover:bg-transparent hover:text-foreground">−</Button>
    <span className="min-w-5 text-center text-xs tabular-nums">{value}</span>
    <Button type="button" variant="ghost" size="icon-sm" aria-label="增加" disabled={value >= max}
      onClick={() => onChange(Math.min(max, value + 1))}
      className="h-full w-7 rounded-none text-sm text-muted-foreground hover:bg-transparent hover:text-foreground">+</Button>
  </div>
}

function ConfigRow({ label, children }: { label: string; children: ReactNode }) {
  return <div className="flex min-h-8 items-center justify-between gap-3">
    <span className={rowLabel}>{label}</span>
    {children}
  </div>
}

function ReferenceThumbnail({ file }: { file: File }) {
  const [preview, setPreview] = useState<{ file: File; url: string }>()
  useEffect(() => {
    const url = URL.createObjectURL(file)
    setPreview({ file, url })
    return () => URL.revokeObjectURL(url)
  }, [file])
  if (preview?.file !== file) return <ImageLoading className="size-9 shrink-0 rounded" />
  return <LoadingImage src={preview.url} alt="" className="size-9 shrink-0 rounded" imageClassName="size-full object-cover" draggable={false} />
}

export default function ControlPanel({ inputUrl, onChooseInput }: { inputUrl?: string; onChooseInput: (append?: boolean) => void }) {
  const state = useStudioStore()
  const set = state.update
  const editing = state.mode === 'edit'
  const [streamPreview, setStreamPreview] = useState(true)
  const [previewRange, setPreviewRange] = useState(2)
  const visibleModels = state.models.filter((model) => model.visible !== false && (!editing || model.supports_edit))
  const selected = visibleModels.find((model) => model.id === state.modelId && model.available)
  const modelGroups = new Map<number | null, ModelConfig[]>()
  for (const model of visibleModels) {
    const group = modelGroups.get(model.provider_id)
    if (group) group.push(model)
    else modelGroups.set(model.provider_id, [model])
  }
  const gpt = selected?.provider === 'gpt-image'
  const gemini = selected?.provider === 'gemini'
  const codex = selected?.provider === 'codex'
  const dashscope = selected?.provider === 'dashscope'
  const advanced = gpt && /^gpt-image-2\.[56]-/.test(selected.remote_model)
  const gif = Boolean(selected?.supports_gif && state.format === 'GIF')
  const formats = gpt ? ['PNG', 'JPEG', 'WebP', 'Base64'] : codex ? ['PNG', 'Base64'] : ['上游默认', 'Base64']
  if (selected?.supports_gif) formats.push('GIF')
  const format = formats.includes(state.format) ? state.format : formats[0]
  const count = gemini ? 1 : state.count
  const batchSize = editing ? state.batchInputs.length : 0
  const referenceCount = state.upload ? 1 + state.referenceImages.length : 0
  const activeInput = state.batchInputs.find((item) => item.file === state.upload)
  const cost = (selected?.credit_cost ?? 0) * count * Math.max(1, batchSize)
  const incompatible = gpt && !gif && state.format === 'JPEG' && state.background === '透明'
  const canSubmit = Boolean(selected && state.prompt.trim() && !state.submitting &&
    (!editing || (selected.supports_edit && state.upload)) && !incompatible && cost <= state.balance)
  const sizeApplicable = Boolean(selected)
  const ratio = ratioFromSize(state.size)
  const resolution = resolutionFromSize(state.size)
  const presetSize = sizeFor(ratio, resolution) === state.size
  const resolutions = dashscope ? RESOLUTIONS.filter((item) => item !== '4K') : [...RESOLUTIONS]
  useEffect(() => {
    if (dashscope && resolution === '4K') set({ size: sizeFor(ratio, '2K') })
  }, [dashscope, ratio, resolution, set])
  const qualities = ['自动', '低', '中', '高', ...(advanced ? ['xhigh', 'max'] : [])]

  return (
    <aside id="generation-settings" className="min-h-0 min-w-0 scroll-mt-11 border-t border-border bg-card lg:flex lg:h-full lg:flex-col lg:overflow-hidden lg:border-t-0 lg:border-l">
      <form onSubmit={(event) => {
        event.preventDefault()
        if (canSubmit) void state.generate()
      }} className="flex min-h-0 flex-col lg:h-full">
        <div className="relative space-y-4 p-4 lg:min-h-0 lg:flex-1 lg:overflow-y-auto lg:overscroll-contain">
          <div className="flex items-center justify-between gap-2">
            <h2 className="text-sm font-semibold">{editing ? '编辑设置' : '生成设置'}</h2>
            <Link to="/settings?tab=models" className="text-xs text-primary">管理模型</Link>
          </div>
          {editing && <div className="grid gap-1.5" data-edit-drop-target="" data-file-drop-target="">
            <span className={labelClass}>{batchSize > 1 ? `批量编辑 · ${batchSize} 张原图` : `参考图 · ${referenceCount}/${MAX_REFERENCE_IMAGES}`}</span>
            {batchSize > 1 && <Select value={activeInput ? String(activeInput.id) : ''} onValueChange={(value) => state.selectBatchInput(Number(value))}>
              <SelectTrigger size="sm" className="w-full text-xs" aria-label="当前编辑原图"><SelectValue /></SelectTrigger>
              <SelectContent>
                {state.batchInputs.map(({ id, file }, index) => <SelectItem key={id} value={String(id)} className="text-xs">
                  {index + 1} · {file.name}
                </SelectItem>)}
              </SelectContent>
            </Select>}
            {state.upload ? (
              <div className="flex min-w-0 items-center gap-2 rounded-md border border-input bg-background p-2">
                {inputUrl && <LoadingImage src={inputUrl} alt="编辑输入预览" className="size-9 shrink-0 rounded" imageClassName="size-full object-cover" draggable={false} />}
                <span className="min-w-0 flex-1 truncate text-xs" title={state.upload.name}>{referenceCount > 1 && '1 · '}{state.upload.name}</span>
                <Button type="button" variant="ghost" size="sm" onClick={() => onChooseInput(false)}>{batchSize > 1 ? '改用参考图' : referenceCount > 1 ? '替换整组' : '更换图片'}</Button>
                <Button type="button" variant="ghost" size="icon-sm" aria-label="移除输入图片"
                  onClick={state.removeEditInput}>
                  <Icon name="trash" size={14} />
                </Button>
              </div>
            ) : null}
            {state.referenceImages.map((file, index) => (
              <div key={`${index}:${file.name}`} className="flex min-w-0 items-center gap-2 rounded-md border border-input bg-background p-2">
                <ReferenceThumbnail file={file} />
                <span className="min-w-0 flex-1 truncate text-xs" title={file.name}>{index + 2} · {file.name}</span>
                <Button type="button" variant="ghost" size="icon-sm" aria-label={`移除参考图 ${index + 2} ${file.name}`} onClick={() => state.removeReferenceImage(index)}>
                  <Icon name="trash" size={14} />
                </Button>
              </div>
            ))}
            {batchSize === 0 && referenceCount < MAX_REFERENCE_IMAGES && (
              <Button type="button" variant="outline" size="sm" className="justify-start border-dashed text-muted-foreground" onClick={() => onChooseInput()}>
                <Icon name="upload" size={15} />{referenceCount ? '添加参考图' : '选择或拖入参考图'}
              </Button>
            )}
            {referenceCount > 1 && <p className="text-xs text-muted-foreground">
              多张参考图用于同一个任务。{!gemini && !codex && !dashscope && !gif && '蒙版仅应用于首张图。'}
            </p>}
          </div>}

          <div className="grid gap-1.5">
            <Label className={labelClass}>模型</Label>
            <Select
              value={selected ? String(selected.id) : ''}
              onValueChange={(value) => state.selectModel(Number(value))}
            >
              <SelectTrigger size="sm" className="w-full text-xs" aria-label="模型" disabled={visibleModels.length === 0}>
                <SelectValue placeholder={state.ready ? editing && !selected ? '暂无可用的编辑模型' : '请选择可用模型' : '加载模型中…'} />
              </SelectTrigger>
              <SelectContent>
                {[...modelGroups].map(([id, models]) => (
                  <SelectGroup key={id ?? 'unassigned'}>
                    <SelectLabel>{models[0].provider_name || '服务商待配置'}</SelectLabel>
                    {models.map((item) => (
                      <SelectItem key={item.id} value={String(item.id)} disabled={!item.available} className="text-xs">
                        {item.name} · {item.available ? item.credit_cost + ' 积分/张' : '待配置'}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                ))}
              </SelectContent>
            </Select>
          </div>

          <div className="grid gap-1.5">
            <div className="flex items-center justify-between gap-2">
              <Label htmlFor="prompt" className={labelClass}>提示词</Label>
              <Link to="/inspiration" className="inline-flex items-center gap-1 text-xs text-[#a79eff] hover:underline">
                <Icon name="lightbulb" size={13} />灵感中心
              </Link>
            </div>
            <Textarea id="prompt" aria-label="提示词" className="min-h-24 resize-y text-xs leading-relaxed" value={state.prompt} maxLength={32000}
              placeholder={editing ? '描述需要修改的区域和效果' : gif ? '描述对象、动作和循环方式' : '描述想生成的画面'}
              onChange={(e) => set({ prompt: e.target.value })}
              onKeyDown={(event) => {
                if ((event.ctrlKey || event.metaKey) && event.key === 'Enter') {
                  event.preventDefault()
                  event.currentTarget.form?.requestSubmit()
                }
              }} />
          </div>
          <Separator />
            <div className="flex items-center justify-between">
              <h2 className="text-xs font-medium">输出配置</h2>
              <span className="text-[10px] text-muted-foreground">{sizeApplicable ? state.size : '上游默认'}</span>
            </div>

            {sizeApplicable && <div className="space-y-2">
              <Label className={labelClass}>画面比例</Label>
              <Segmented options={[...ASPECT_RATIOS]} value={presetSize ? ratio : ''} onChange={(value) => set({ size: sizeFor(value, resolution) })} className="grid-cols-5" />
            </div>}

            {sizeApplicable && !codex && <div className="space-y-2">
              <Label className={labelClass}>清晰度</Label>
              <Segmented options={resolutions} value={presetSize ? resolution : ''} onChange={(value) => set({ size: sizeFor(ratio, value) })} className={resolutions.length > 2 ? 'grid-cols-3' : 'grid-cols-2'} />
            </div>}
            {codex && <p className="text-[11px] text-muted-foreground">画面比例作为提示，由 Codex 决定最终尺寸。</p>}

            {gpt && <div className="space-y-2">
              <Label className={labelClass}>生成质量</Label>
              <Segmented options={qualities} value={state.quality} onChange={(quality) => set({ quality })} className="grid-cols-4" />
            </div>}

            <Separator />

            {!gemini && <ConfigRow label="生成数量">
              <Stepper value={count} min={1} max={4} onChange={(value) => set({ count: value })} />
            </ConfigRow>}

            {(gpt || codex) && !gif && <ConfigRow label="背景">
              <CompactSegmented options={['自动', '透明', '不透明']} value={state.background} onChange={(background) => set({ background })} />
            </ConfigRow>}

            {(gpt || codex || selected?.supports_gif) && <ConfigRow label="输出格式">
              <CompactSegmented options={formats} value={format} onChange={(value) => set({ format: value, ...(value === 'GIF' ? { size: '自动' } : {}) })} />
            </ConfigRow>}

            {!codex && <div className="overflow-hidden rounded-lg border border-border">
              <div className="px-3 py-2.5 text-xs font-medium">高级配置</div>
              {gpt && <div className="flex items-center justify-between gap-3 border-t border-border px-3 py-2">
                <span className={rowLabel}>内容审核</span>
                <CompactSegmented options={['自动', '宽松']} value={state.moderation} onChange={(moderation) => set({ moderation })} />
              </div>}
              {advanced && <div className="flex items-center justify-between gap-3 border-t border-border px-3 py-2">
                <span className={rowLabel}>构图复杂度</span>
                <CompactSegmented options={['默认', 'low', 'medium', 'high']} value={state.complexity || '默认'} onChange={(complexity) => set({ complexity: complexity === '默认' ? '' : complexity })} />
              </div>}
              {gpt && (format === 'JPEG' || format === 'WebP') && <div className="flex items-center gap-3 border-t border-border px-3 py-2">
                <span className={cn(rowLabel, 'shrink-0')}>压缩质量</span>
                <Slider className="flex-1" value={[state.compression]} min={0} max={100} step={1} onValueChange={([value]) => set({ compression: value ?? 0 })} />
                <span className="w-8 text-right text-[10px] text-muted-foreground">{state.compression}%</span>
              </div>}
              <div className="flex items-center justify-between gap-3 border-t border-border px-3 py-2">
                <span className={rowLabel}>流式预览</span>
                <Switch checked={streamPreview} onCheckedChange={setStreamPreview} aria-label="流式预览" />
              </div>
              <div className="flex items-center justify-between gap-3 border-t border-border px-3 py-2">
                <span className={rowLabel}>局部预览范围</span>
                <Stepper value={previewRange} min={1} max={9} onChange={setPreviewRange} />
              </div>
            </div>}

            {gif && <p className="text-[11px] text-muted-foreground">建议使用自动尺寸。若上游返回静态图片，工作台会按原格式保存。</p>}
            {gif && <div className="grid grid-cols-2 gap-3">
              <div className="grid gap-1.5">
                <Label htmlFor="frame-count" className={labelClass}>帧数</Label>
                <Input id="frame-count" className="h-8 text-xs" type="number" required min={2} max={16} value={state.frameCount} onChange={(e) => set({ frameCount: e.target.valueAsNumber || 0 })} />
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor="frame-duration" className={labelClass}>帧间隔（毫秒）</Label>
                <Input id="frame-duration" className="h-8 text-xs" type="number" required min={20} max={2000} value={state.frameDuration} onChange={(e) => set({ frameDuration: e.target.valueAsNumber || 0 })} />
              </div>
            </div>}
        </div>

        <div className="shrink-0 space-y-2 border-t border-border p-4">
          {(state.error || incompatible) && <p role="alert" className="break-words text-xs text-destructive">{state.error || '透明背景请选择 PNG 或 WebP'}</p>}
          <Button type="submit" className="w-full text-xs" disabled={!canSubmit}>
            <Icon name="plus" size={14} />{state.submitting ? '正在提交…' : batchSize > 1 ? `提交 ${batchSize} 个编辑任务` : editing && referenceCount < 2 ? '提交编辑任务' : '提交生成任务'}
          </Button>
          {selected && <p className="text-center text-[11px] text-muted-foreground">{cost > state.balance ? '积分不足 · ' : ''}本次 {cost} 积分 · 余额 {state.balance}{selected.builtin ? '' : ' · 上游独立计费'}</p>}
        </div>
      </form>
    </aside>
  )
}
