import { useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { GripVertical } from 'lucide-react'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'
import ConfirmDialog from '@/components/ConfirmDialog'
import { endpoints, type ModelConfig, type ModelInput, type ProviderConfig, type ProviderInput } from '@/api'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { useStudioStore } from '@/store/useStudioStore'

const protocols = {
  'gpt-image': { name: 'OpenAI GPT Image', model: 'gpt-image-2.6-flare', url: 'https://api.openai.com/v1' },
  openai: { name: 'OpenAI 兼容接口', model: '上游模型 ID', url: 'http://127.0.0.1:8000/v1' },
  gemini: { name: 'Gemini · Nano Banana', model: 'gemini-3.1-flash-image', url: 'https://generativelanguage.googleapis.com/v1beta' },
  dashscope: { name: 'DashScope 原生（Qwen / 万相）', model: 'qwen-image-3.0-pro', url: 'https://dashscope.aliyuncs.com/api/v1' },
  codex: { name: '本地 Codex', model: 'gpt-image-2', url: '' },
}

const panelClass = 'gap-4 p-4'
const fieldLabel = 'text-[11px] font-normal text-muted-foreground'
const blankProvider: ProviderInput = { name: '', protocol: 'gpt-image', base_url: '' }
const localProvider: ProviderInput = { name: '本地 Codex', protocol: 'codex', base_url: '', image_api_base_url: '' }

type PendingDelete =
  | { kind: 'provider'; provider: ProviderConfig }
  | { kind: 'model'; model: ModelConfig }

function FormField({ label, children, className }: { label: string; children: ReactNode; className?: string }) {
  return (
    <div className={cn('grid gap-1.5', className)}>
      <Label className={fieldLabel}>{label}</Label>
      {children}
    </div>
  )
}

export default function ModelsPanel() {
  const { models, refreshModels, update } = useStudioStore()
  const [providers, setProviders] = useState<ProviderConfig[]>([])
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [providerForm, setProviderForm] = useState<ProviderInput | null>(null)
  const [providerEditId, setProviderEditId] = useState<number | null>(null)
  const [clearKey, setClearKey] = useState(false)
  const [modelForm, setModelForm] = useState<ModelInput | null>(null)
  const [modelEditId, setModelEditId] = useState<number | null>(null)
  const [busy, setBusy] = useState(false)
  const [syncingModels, setSyncingModels] = useState(false)
  const [pendingDelete, setPendingDelete] = useState<PendingDelete | null>(null)
  const [draggingProviderId, setDraggingProviderId] = useState<number | null>(null)
  const [dragOverProviderId, setDragOverProviderId] = useState<number | null>(null)
  const [draggingModelId, setDraggingModelId] = useState<number | null>(null)
  const [dragOverModelId, setDragOverModelId] = useState<number | null>(null)
  const selected = providers.find((item) => item.id === selectedId) ?? providers[0]
  const editedProvider = providers.find((item) => item.id === providerEditId)
  const hasSavedKey = editedProvider?.has_api_key && !editedProvider.image_api_automatic
  const modelProvider = providers.find((item) => item.id === modelForm?.provider_id)
  const related = models.filter((item) => item.provider_id === selected?.id)
  const localForm = providerForm?.protocol === 'codex'
  const selectedLocal = selected?.protocol === 'codex'
  const editingLocalModel = modelProvider?.protocol === 'codex'
  const editingNativeModel = editingLocalModel && !modelProvider.image_api_base_url

  useEffect(() => {
    let current = true
    void Promise.all([endpoints.providers.list(), refreshModels()]).then(([items]) => {
      if (!current) return
      setProviders(items)
      if (!items.some((item) => !item.builtin)) setProviderForm(blankProvider)
    }).catch((err: Error) => { if (current) toast.error(err.message) })
    return () => { current = false }
  }, [refreshModels])

  function editProvider(item?: ProviderConfig, local = false) {
    setProviderEditId(item?.id ?? null)
    setProviderForm(item ? {
      name: item.name, protocol: item.protocol, base_url: item.base_url,
      image_api_base_url: item.protocol === 'codex' ? (item.image_api_automatic ? '' : item.image_api_base_url ?? '') : undefined,
    } : local ? localProvider : blankProvider)
    setClearKey(false)
    setModelForm(null)
  }

  function editModel(provider: ProviderConfig, item?: ModelConfig) {
    const defaultLocal = provider.protocol === 'codex' &&
      !models.some((model) => model.provider_id === provider.id && model.remote_model === protocols.codex.model)
    setModelEditId(item?.id ?? null)
    setModelForm({
      provider_id: provider.id, name: item?.name ?? (defaultLocal ? 'GPT Image 2' : ''),
      remote_model: item?.remote_model ?? (defaultLocal ? protocols.codex.model : ''),
      params: item?.params ?? '', supports_edit: item?.supports_edit ?? provider.protocol !== 'openai',
      supports_gif: item?.supports_gif ?? false,
    })
    setProviderForm(null)
  }

  async function perform(action: () => Promise<void>) {
    if (busy) return
    setBusy(true)
    try { await action() }
    catch (err) { toast.error(err instanceof Error ? err.message : '保存失败') }
    finally { setBusy(false) }
  }

  function reorderProviders(sourceId: number, targetId: number) {
    if (busy || sourceId === targetId) return
    const ids = providers.map((item) => item.id)
    const from = ids.indexOf(sourceId)
    const to = ids.indexOf(targetId)
    if (from < 0 || to < 0) return
    ids.splice(from, 1)
    ids.splice(to, 0, sourceId)
    const byId = new Map(providers.map((item) => [item.id, item]))
    setProviders(ids.map((id) => byId.get(id)).filter((item): item is ProviderConfig => Boolean(item)))
    void perform(async () => {
      try {
        await endpoints.providers.order(ids)
        await refreshModels()
      } catch (err) {
        setProviders(await endpoints.providers.list())
        await refreshModels()
        throw err
      }
      toast.success('服务商顺序已保存')
    })
  }

  function reorderModels(sourceId: number, targetId: number) {
    if (busy || !selected || sourceId === targetId) return
    const relatedIds = related.map((item) => item.id)
    const from = relatedIds.indexOf(sourceId)
    const to = relatedIds.indexOf(targetId)
    if (from < 0 || to < 0) return
    relatedIds.splice(from, 1)
    relatedIds.splice(to, 0, sourceId)

    const relatedSet = new Set(relatedIds)
    const order = models.map((item) => item.id)
    let cursor = 0
    for (let index = 0; index < order.length; index += 1) {
      if (relatedSet.has(order[index])) order[index] = relatedIds[cursor++]
    }
    const byId = new Map(models.map((item) => [item.id, item]))
    update({ models: order.map((id) => byId.get(id)).filter((item): item is ModelConfig => Boolean(item)) })
    void perform(async () => {
      try {
        await endpoints.models.order(order)
        await refreshModels()
      } catch (err) {
        await refreshModels()
        throw err
      }
      toast.success('模型顺序已保存')
    })
  }

  function saveProvider(event: FormEvent, form: ProviderInput) {
    event.preventDefault()
    void perform(async () => {
      const input = { ...form, api_key: clearKey ? '' : form.api_key?.trim() || undefined }
      const item = providerEditId === null ? await endpoints.providers.create(input) : await endpoints.providers.update(providerEditId, input)
      setProviders((items) => providerEditId === null ? [item, ...items] : items.map((p) => p.id === item.id ? item : p))
      setSelectedId(item.id)
      setProviderForm(null)
      if (providerEditId === null && item.protocol !== 'codex') editModel(item)
      toast.success('服务商已保存')
      await refreshModels()
      if (providerEditId === null && item.protocol === 'codex') {
        const model = useStudioStore.getState().models.find((model) => model.provider_id === item.id && model.available)
        if (model) update({ modelId: model.id })
      }
    })
  }

  function toggleVisibility(item: ModelConfig, visible: boolean) {
    void perform(async () => {
      await endpoints.models.setVisibility(item.id, visible)
      await refreshModels()
      toast.success(visible ? '模型已显示' : '模型已隐藏')
    })
  }

  function syncModels(provider: ProviderConfig) {
    void perform(async () => {
      setSyncingModels(true)
      try {
        const { added } = await endpoints.providers.syncModels(provider.id)
        await refreshModels()
        toast.success(added ? `同步完成，新增 ${added} 个模型` : '同步完成，暂无新增模型')
      } finally {
        setSyncingModels(false)
      }
    })
  }

  function saveModel(event: FormEvent, form: ModelInput) {
    event.preventDefault()
    void perform(async () => {
      const item = modelEditId === null ? await endpoints.models.create(form) : await endpoints.models.update(modelEditId, form)
      setSelectedId(form.provider_id)
      setModelForm(null)
      toast.success('模型已保存')
      await refreshModels()
      if (item.available) update({ modelId: item.id })
    })
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-base font-semibold">服务商与模型</h2>
          <p className="mt-1 text-xs text-muted-foreground">连接 API 服务商，或使用本机 Codex 生图。</p>
        </div>
        <Link to="/create" className="text-xs text-primary">返回工作台</Link>
      </div>
      <div className="grid items-start gap-4 xl:grid-cols-[220px_minmax(0,1fr)]">
        <Card aria-label="服务商列表" className={panelClass}>
          <div className="flex items-center justify-between gap-2">
            <h3 className="text-xs font-semibold">服务商</h3>
            <Button type="button" size="sm" className="text-xs" disabled={busy} onClick={() => editProvider()}>添加服务商</Button>
          </div>
          {!providers.some((item) => item.protocol === 'codex') && (
            <Button type="button" variant="outline" size="sm" className="text-xs" disabled={busy} onClick={() => editProvider(undefined, true)}>
              添加本地服务
            </Button>
          )}
          <div className="grid gap-2">
            {providers.map((item) => {
              const active = item.id === selected?.id && !providerForm
              return (
                <Button key={item.id} disabled={busy} type="button" variant="outline" aria-pressed={active}
                  draggable={!busy} title="拖拽排序"
                  onDragStart={(event) => { event.dataTransfer.effectAllowed = 'move'; setDraggingProviderId(item.id) }}
                  onDragOver={(event) => {
                    if (draggingProviderId === null || draggingProviderId === item.id) return
                    event.preventDefault()
                    setDragOverProviderId(item.id)
                  }}
                  onDragLeave={(event) => {
                    if (event.currentTarget.contains(event.relatedTarget as Node | null)) return
                    setDragOverProviderId((current) => current === item.id ? null : current)
                  }}
                  onDrop={(event) => {
                    event.preventDefault()
                    const sourceId = draggingProviderId
                    setDraggingProviderId(null)
                    setDragOverProviderId(null)
                    if (sourceId !== null) reorderProviders(sourceId, item.id)
                  }}
                  onDragEnd={() => { setDraggingProviderId(null); setDragOverProviderId(null) }}
                  onClick={() => { setSelectedId(item.id); setProviderForm(null); setModelForm(null) }}
                  className={cn('h-auto w-full flex-col items-start justify-start gap-0 p-2.5 text-left whitespace-normal', !busy && 'cursor-grab active:cursor-grabbing', active && 'border-primary bg-primary/10', draggingProviderId === item.id && 'opacity-60', dragOverProviderId === item.id && 'border-primary')}>
                  <span className="flex min-w-0 items-center gap-1.5">
                    <GripVertical className="size-3 shrink-0 text-muted-foreground" />
                    <span className="block truncate text-xs font-medium">{item.name}</span>
                  </span>
                  <span className="mt-1 block truncate text-[11px] font-normal text-muted-foreground">{models.filter((model) => model.provider_id === item.id).length} 个模型 · {item.builtin ? '内置' : item.protocol === 'codex' && item.available && !item.image_api_base_url ? '已检测到 CLI' : item.available ? '已配置' : '待配置'}</span>
                </Button>
              )
            })}
          </div>
        </Card>

        <div className="min-w-0 space-y-4">
          {providerForm ? (
            <Card className={panelClass}>
              <form className="space-y-4" onSubmit={(e) => saveProvider(e, providerForm)}>
                <h3 className="text-sm font-medium">{editedProvider ? '编辑服务商' : localForm ? '添加本地服务' : '添加服务商'}</h3>
                <fieldset disabled={busy} className="grid gap-3 sm:grid-cols-2">
                  <FormField label="服务商名称">
                    <Input required value={providerForm.name} onChange={(e) => setProviderForm({ ...providerForm, name: e.target.value })} className="h-9 text-xs" />
                  </FormField>
                  {localForm ? (
                    <FormField label="本地服务">
                      <Input value="Codex CLI" readOnly className="h-9 text-xs" />
                    </FormField>
                  ) : (
                    <FormField label="接口协议">
                      <Select value={providerForm.protocol} onValueChange={(protocol) => setProviderForm({ ...providerForm, protocol: protocol as ProviderInput['protocol'], base_url: '' })}>
                        <SelectTrigger className="h-9 w-full text-xs">
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          {Object.entries(protocols).filter(([key]) => key !== 'codex').map(([key, item]) => <SelectItem key={key} value={key} className="text-xs">{item.name}</SelectItem>)}
                        </SelectContent>
                      </Select>
                    </FormField>
                  )}
                  <FormField label={localForm ? 'GPT Image API Base URL（可选）' : 'Base URL'} className="sm:col-span-2">
                    <Input aria-label={localForm ? 'GPT Image API Base URL' : 'Base URL'} required={providerForm.protocol === 'openai'} type="url"
                      value={localForm ? providerForm.image_api_base_url ?? '' : providerForm.base_url}
                      onChange={(e) => setProviderForm({ ...providerForm, [localForm ? 'image_api_base_url' : 'base_url']: e.target.value })}
                      placeholder={localForm ? protocols['gpt-image'].url : protocols[providerForm.protocol].url} className="h-9 text-xs" />
                    {localForm && <p className="text-xs text-muted-foreground">留空自动复用本机 Codex 已配置的 API 网关。也可填写支持所选模型的上游图像接口。</p>}
                  </FormField>
                  {(!localForm || providerForm.image_api_base_url?.trim()) && <FormField label="API Key" className="sm:col-span-2">
                    <Input aria-label="API Key" type="password" autoComplete="new-password" value={providerForm.api_key ?? ''} disabled={clearKey} onChange={(e) => setProviderForm({ ...providerForm, api_key: e.target.value })} placeholder={hasSavedKey ? '已保存，留空保留原密钥' : '本地无鉴权网关可留空'} className="h-9 text-xs" />
                  </FormField>}
                  {hasSavedKey && (!localForm || providerForm.image_api_base_url?.trim()) && (
                    <div className="flex items-center gap-2 sm:col-span-2">
                      <Checkbox id="clear-key" checked={clearKey} onCheckedChange={(checked) => setClearKey(checked === true)} />
                      <Label htmlFor="clear-key" className="text-xs font-normal">清除已保存密钥</Label>
                    </div>
                  )}
                </fieldset>
                {editedProvider && !localForm && <p className="text-xs text-muted-foreground">连接配置生效后，该服务商下的模型会使用新的地址或密钥。</p>}
                <div className="flex gap-2">
                  <Button size="sm" className="text-xs" disabled={busy}>保存服务商</Button>
                  <Button type="button" variant="outline" size="sm" className="text-xs" disabled={busy} onClick={() => setProviderForm(null)}>取消</Button>
                </div>
              </form>
            </Card>
          ) : selected && (
            <Card className={panelClass}>
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="min-w-0">
                  <h3 className="break-words text-sm font-medium">{selected.name}</h3>
                  {selectedLocal ? (
                    <p className="mt-1 break-all text-xs text-muted-foreground">{selected.base_url ? <code className="select-text">POST {selected.base_url}/images/generations</code> : '需要监听本机回环地址'}</p>
                  ) : (
                    <p className="mt-1 break-all text-xs text-muted-foreground">{protocols[selected.protocol]?.name ?? selected.protocol} · {selected.base_url || '待配置 Base URL'}</p>
                  )}
                  <p className="mt-1 text-xs text-muted-foreground">{selected.builtin ? '由服务配置管理 · GIF 需要上游预览权限' : selectedLocal && !selected.image_api_base_url ? '0 工作台积分 · 使用本机 Codex 的额度或计费方式' : '0 工作台积分 · 上游独立计费'}</p>
                  {selectedLocal && selected.image_api_base_url && <p className="mt-1 break-all text-xs text-muted-foreground">{selected.image_api_automatic ? '复用本机 Codex 网关' : '上游 GPT Image API'} · {selected.image_api_base_url}</p>}
                  {selectedLocal && selected.base_url && !selected.available && <p className="mt-1 text-xs text-muted-foreground">{selected.image_api_base_url ? '请检查 GPT Image API 地址和凭证。' : '未检测到 Codex CLI。请安装并登录 Codex，然后重新打开 Image Studio。'}</p>}
                </div>
                {!selected.builtin && <div className="flex flex-wrap gap-2">
                  {selectedLocal && <Button type="button" variant="outline" size="sm" className="text-xs" disabled={busy} onClick={() => syncModels(selected)}>{syncingModels ? '同步中…' : '同步模型'}</Button>}
                  <Button variant="outline" size="sm" className="text-xs" disabled={busy} onClick={() => editProvider(selected)}>编辑服务商</Button>
                  {related.length === 0 && <Button variant="outline" size="sm" className="text-xs text-destructive hover:bg-destructive/10 hover:text-destructive" disabled={busy} onClick={() => setPendingDelete({ kind: 'provider', provider: selected })}>删除服务商</Button>}
                  <Button size="sm" className="text-xs" disabled={busy} onClick={() => editModel(selected)}>添加模型</Button>
                </div>}
              </div>

              <div className="space-y-2">
                {related.length === 0 && <p className="rounded-md border border-dashed border-border p-3 text-xs text-muted-foreground">该服务商下还没有模型</p>}
                {related.map((item) => (
                  <div key={item.id}
                    onDragOver={(event) => {
                      if (draggingModelId === null || draggingModelId === item.id) return
                      event.preventDefault()
                      setDragOverModelId(item.id)
                    }}
                    onDragLeave={(event) => {
                      if (event.currentTarget.contains(event.relatedTarget as Node | null)) return
                      setDragOverModelId((current) => current === item.id ? null : current)
                    }}
                    onDrop={(event) => {
                      event.preventDefault()
                      const sourceId = draggingModelId
                      setDraggingModelId(null)
                      setDragOverModelId(null)
                      if (sourceId !== null) reorderModels(sourceId, item.id)
                    }}
                    className={cn('flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border bg-secondary/30 p-3', item.visible === false && 'opacity-60', draggingModelId === item.id && 'opacity-40', dragOverModelId === item.id && 'border-primary')}>
                    <div className="flex min-w-0 items-start gap-2">
                      <span aria-label="拖拽排序" title="拖拽排序" draggable={!busy}
                        onDragStart={(event) => { event.dataTransfer.effectAllowed = 'move'; setDraggingModelId(item.id) }}
                        onDragEnd={() => { setDraggingModelId(null); setDragOverModelId(null) }}
                        className={cn('mt-0.5 inline-flex shrink-0 text-muted-foreground', !busy && 'cursor-grab active:cursor-grabbing')}>
                        <GripVertical className="size-3.5" />
                      </span>
                      <div className="min-w-0">
                        <p className="break-words text-xs font-medium">{item.name}{item.visible === false && <span className="ml-2 text-[10px] font-normal text-muted-foreground">已隐藏</span>}</p>
                        <p className="mt-1 break-all text-[11px] text-muted-foreground">{item.remote_model} · {item.credit_cost} 积分/张{item.supports_edit ? ' · 可编辑' : ''}{item.supports_gif ? ' · GIF' : ''}</p>
                        {selectedLocal && !selected.image_api_base_url && item.remote_model !== protocols.codex.model && <p className="mt-1 text-[11px] text-muted-foreground">配置支持此型号的 GPT Image API 后可在工作台使用</p>}
                      </div>
                    </div>
                    <div className="flex flex-wrap items-center gap-3">
                      <div className="flex items-center gap-1.5">
                        <Switch id={`model-visible-${item.id}`} checked={item.visible !== false} disabled={busy} onCheckedChange={(checked) => toggleVisibility(item, checked)} />
                        <Label htmlFor={`model-visible-${item.id}`} className="text-[11px] font-normal text-muted-foreground">{item.visible === false ? '已隐藏' : '显示中'}</Label>
                      </div>
                      {!item.builtin && <div className="flex gap-2">
                        <Button variant="outline" size="sm" className="text-xs" disabled={busy} onClick={() => editModel(selected, item)}>编辑模型</Button>
                        <Button variant="outline" size="sm" className="text-xs text-destructive hover:bg-destructive/10 hover:text-destructive" disabled={busy} onClick={() => setPendingDelete({ kind: 'model', model: item })}>删除模型</Button>
                      </div>}
                    </div>
                  </div>
                ))}
              </div>
            </Card>
          )}

          {modelForm && modelProvider && <Card className={panelClass}>
            <form className="space-y-4" onSubmit={(e) => saveModel(e, modelForm)}>
              <h3 className="text-sm font-medium">{modelEditId === null ? '添加模型' : '编辑模型'}</h3>
              <fieldset disabled={busy} className="grid gap-3 sm:grid-cols-2">
                <FormField label="显示名称">
                  <Input required value={modelForm.name} onChange={(e) => setModelForm({ ...modelForm, name: e.target.value })} className="h-9 text-xs" />
                </FormField>
                <FormField label="所属服务商">
                  <Select value={String(modelForm.provider_id)} onValueChange={(value) => {
                    const next = providers.find((item) => item.id === Number(value))
                    if (!next) return
                    const fixedEdit = next.protocol === 'gemini' || next.protocol === 'dashscope'
                    const noGif = next.protocol === 'gemini' || next.protocol === 'dashscope'
                    setModelForm({ ...modelForm, provider_id: next.id, supports_edit: fixedEdit || modelForm.supports_edit, supports_gif: !noGif && modelForm.supports_gif })
                  }}>
                    <SelectTrigger className="h-9 w-full text-xs" aria-label="所属服务商">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {providers.filter((item) => !item.builtin && (item.protocol !== 'codex' || item.id === modelProvider.id)).map((item) => <SelectItem key={item.id} value={String(item.id)} className="text-xs">{item.name}</SelectItem>)}
                    </SelectContent>
                  </Select>
                </FormField>
                <FormField label={editingLocalModel ? '图像模型 ID' : '上游模型 ID'} className="sm:col-span-2">
                  <Input required aria-label={editingLocalModel ? '图像模型 ID' : '上游模型 ID'} value={modelForm.remote_model} onChange={(e) => setModelForm({ ...modelForm, remote_model: e.target.value })} placeholder={protocols[modelProvider.protocol]?.model ?? '上游模型 ID'} className="h-9 text-xs" />
                  {editingLocalModel && <p className="text-xs text-muted-foreground">填写以 gpt-image- 开头的模型 ID。</p>}
                </FormField>
                {modelProvider.protocol !== 'gemini' && modelProvider.protocol !== 'dashscope' && <div className="flex flex-wrap gap-4 sm:col-span-2">
                  <div className="flex items-center gap-2">
                    <Checkbox id="supports-edit" checked={modelForm.supports_edit} onCheckedChange={(checked) => setModelForm({ ...modelForm, supports_edit: checked === true })} />
                    <Label htmlFor="supports-edit" className="text-xs font-normal">启用图片编辑</Label>
                  </div>
                  {!editingNativeModel && <div className="flex items-center gap-2">
                    <Checkbox id="supports-gif" checked={modelForm.supports_gif} onCheckedChange={(checked) => setModelForm({ ...modelForm, supports_gif: checked === true })} />
                    <Label htmlFor="supports-gif" className="text-xs font-normal">启用 GIF 输出</Label>
                  </div>}
                </div>}
                {!editingNativeModel && <FormField label="模型默认参数（JSON）" className="sm:col-span-2">
                  <Textarea aria-label="模型默认参数（JSON）" value={modelForm.params} onChange={(e) => setModelForm({ ...modelForm, params: e.target.value })} placeholder={modelProvider.protocol === 'gemini' ? '{"generationConfig":{"imageConfig":{"aspectRatio":"1:1"}}}' : '{}'} rows={3} spellCheck={false} className="font-mono text-xs" />
                </FormField>}
              </fieldset>
              <div className="flex gap-2">
                <Button size="sm" className="text-xs" disabled={busy}>保存模型</Button>
                <Button type="button" variant="outline" size="sm" className="text-xs" disabled={busy} onClick={() => setModelForm(null)}>取消</Button>
              </div>
            </form>
          </Card>}
        </div>
      </div>
      <ConfirmDialog
        open={pendingDelete !== null}
        onOpenChange={(open) => { if (!open) setPendingDelete(null) }}
        title={pendingDelete?.kind === 'provider' ? '删除服务商' : '删除模型'}
        description={pendingDelete?.kind === 'provider'
          ? `确定删除「${pendingDelete.provider.name}」？其下模型会一并删除，历史任务和素材会保留。`
          : pendingDelete?.kind === 'model'
            ? `确定删除「${pendingDelete.model.name}」？历史任务和素材会保留。`
            : ''}
        confirmText="删除"
        destructive
        onConfirm={() => {
          const pending = pendingDelete
          setPendingDelete(null)
          if (!pending) return
          if (pending.kind === 'provider') {
            void perform(async () => {
              await endpoints.providers.remove(pending.provider.id)
              setProviders((items) => items.filter((item) => item.id !== pending.provider.id))
              setSelectedId(null)
              setModelForm(null)
              toast.success('服务商已删除')
            })
            return
          }
          void perform(async () => {
            await endpoints.models.remove(pending.model.id)
            if (modelEditId === pending.model.id) setModelForm(null)
            await refreshModels()
            toast.success('模型已删除')
          })
        }}
      />
    </div>
  )
}
