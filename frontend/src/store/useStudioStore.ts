import { create } from 'zustand'
import { endpoints, MAX_REFERENCE_BYTES, MAX_REFERENCE_IMAGES, type ModelConfig, type ProjectRecord, type TaskRecord } from '@/api'
import { editInputError } from '@/lib/images'

type Preferences = { size: string; quality: string; format: string }
export const PREFERENCES_KEY = 'image-studio:preferences'
const defaults: Preferences = { size: '2048×2048', quality: '自动', format: 'PNG' }

function readPreferences(): Preferences {
  try {
    const stored = { ...defaults, ...JSON.parse(localStorage.getItem(PREFERENCES_KEY) || '{}') } as Preferences
    const legacy: Record<string, string> = {
      '1024×1024': '2048×2048',
      '1024×1536': '1536×2048',
      '1536×1024': '2048×1536',
    }
    if (!stored.size || stored.size === '自动') stored.size = defaults.size
    else if (legacy[stored.size]) stored.size = legacy[stored.size]
    return stored
  } catch {
    return defaults
  }
}

export type StudioMode = 'create' | 'edit'

type BatchInput = { id: number; file: File; mask: File | null }

type ComposerDraft = Preferences & {
  prompt: string
  modelId: number | null
  count: number
  background: string
  compression: number
  moderation: string
  complexity: string
  frameCount: number
  frameDuration: number
}

type StudioState = ComposerDraft & {
  mode: StudioMode
  canvasView: 'results' | 'input'
  drafts: Partial<Record<StudioMode, ComposerDraft>>
  upload: File | null
  referenceImages: File[]
  mask: File | null
  batchInputs: BatchInput[]
  models: ModelConfig[]
  projects: ProjectRecord[]
  projectId: number | null
  tasks: TaskRecord[]
  selectedTask: number | null
  balance: number
  ready: boolean
  submitting: boolean
  error: string
  update: (patch: Partial<StudioState>) => void
  setMode: (mode: StudioMode) => void
  selectModel: (id: number) => void
  selectTask: (id: number) => void
  setProject: (id: number) => void
  openTask: (projectId: number, taskId?: number) => void
  stageEditInput: (file: File, preferredModelId?: number) => ModelConfig | undefined
  stageEditReferences: (files: File[], options?: { append?: boolean; preferredModelId?: number }) => ModelConfig | undefined
  stageEditBatch: (inputs: Omit<BatchInput, 'mask'>[], preferredModelId?: number) => ModelConfig | undefined
  selectBatchInput: (id: number) => void
  removeEditInput: () => void
  removeReferenceImage: (index: number) => void
  init: () => Promise<void>
  refresh: () => Promise<void>
  refreshModels: () => Promise<void>
  createProject: (name: string) => Promise<ProjectRecord>
  refreshProjects: () => Promise<void>
  removeImage: (id: number) => Promise<void>
  generate: () => Promise<void>
}

let refreshSequence = 0
let projectRefreshSequence = 0

function defaultDraft(): ComposerDraft {
  return {
    ...readPreferences(),
    prompt: '', modelId: null, count: 1, background: '自动', compression: 90,
    moderation: '自动', complexity: '', frameCount: 9, frameDuration: 200,
  }
}

function saveDraft({
  prompt, modelId, size, quality, format, count, background, compression, moderation, complexity, frameCount, frameDuration,
}: ComposerDraft): ComposerDraft {
  return { prompt, modelId, size, quality, format, count, background, compression, moderation, complexity, frameCount, frameDuration }
}

function availableModels(models: ModelConfig[], mode: StudioMode) {
  return models.filter((model) => model.available && model.visible !== false && (mode === 'create' || model.supports_edit))
}

function modelSettings(draft: ComposerDraft, model: ModelConfig | undefined) {
  const advanced = model?.provider === 'gpt-image' && /^gpt-image-2\.[56]-/.test(model.remote_model)
  return {
    modelId: model?.id ?? null,
    format: model && !model.supports_gif && draft.format === 'GIF' ? 'PNG' : draft.format,
    quality: model && !advanced && ['xhigh', 'max'].includes(draft.quality) ? '自动' : draft.quality,
  }
}

function switchDraft(state: StudioState, mode: StudioMode, preferredModelId?: number) {
  const draft = mode === state.mode ? saveDraft(state) : state.drafts[mode] ?? defaultDraft()
  const available = availableModels(state.models, mode)
  const model = available.find((item) => item.id === draft.modelId)
    ?? available.find((item) => item.id === preferredModelId)
    ?? available.find((item) => item.id === state.modelId)
    ?? available[0]
  return {
    model,
    patch: {
      ...draft, ...modelSettings(draft, model), mode,
      drafts: mode === state.mode ? state.drafts : { ...state.drafts, [state.mode]: saveDraft(state) },
    },
  }
}

export const useStudioStore = create<StudioState>((set, get) => ({
  ...defaultDraft(),
  mode: 'create',
  canvasView: 'results',
  drafts: {},
  upload: null,
  referenceImages: [],
  mask: null,
  batchInputs: [],
  models: [],
  projects: [],
  projectId: null,
  tasks: [],
  selectedTask: null,
  balance: 0,
  ready: false,
  submitting: false,
  error: '',
  update: (patch) => set(patch),
  setMode: (mode) => set((state) => state.mode === mode ? state : {
    ...switchDraft(state, mode).patch,
    canvasView: mode === 'edit' ? 'input' : 'results',
    error: '',
  }),
  selectModel: (id) => set((state) => {
    const model = availableModels(state.models, state.mode).find((item) => item.id === id)
    return model ? { ...modelSettings(state, model), error: '' } : state
  }),
  selectTask: (id) => set({ selectedTask: id, canvasView: 'results' }),
  setProject: (id) => {
    if (get().projectId !== id) get().openTask(id)
  },
  openTask: (projectId, taskId) => {
    set((state) => {
      const switching = state.projectId !== projectId
      return {
        ...(switching && state.mode === 'edit' ? switchDraft(state, 'create').patch : {}),
        projectId, selectedTask: taskId ?? null, canvasView: 'results',
        ...(switching ? { tasks: [], error: '' } : {}),
      }
    })
    void get().refresh().catch((error) => {
      if (get().projectId === projectId) set({ error: error instanceof Error ? error.message : '加载项目任务失败' })
    })
  },
  stageEditInput: (file, preferredModelId) => get().stageEditReferences([file], { preferredModelId }),
  stageEditReferences: (files, { append = false, preferredModelId } = {}) => {
    const state = get()
    const original = append && state.batchInputs.length === 0 ? state.upload : null
    const images = original ? [original, ...state.referenceImages, ...files] : files
    if (images.length > MAX_REFERENCE_IMAGES) throw new Error(`最多可上传 ${MAX_REFERENCE_IMAGES} 张参考图`)
    for (const file of files) {
      const error = editInputError(file)
      if (error) throw new Error(files.length > 1 ? `${file.name}：${error}` : error)
    }
    if (images.reduce((total, image) => total + image.size, 0) > MAX_REFERENCE_BYTES) {
      throw new Error('参考图总大小最大 40 MB')
    }
    const { model, patch } = switchDraft(state, 'edit', preferredModelId)
    set({
      ...patch, canvasView: 'input', upload: images[0] ?? null, referenceImages: images.slice(1),
      mask: original ? state.mask : null, batchInputs: [], error: '',
    })
    return model
  },
  stageEditBatch: (inputs, preferredModelId) => {
    if (inputs.length < 2) throw new Error('请选择至少两张图片')
    for (const { file } of inputs) {
      const error = editInputError(file)
      if (error) throw new Error(`${file.name}：${error}`)
    }
    const { model, patch } = switchDraft(get(), 'edit', preferredModelId)
    set({
      ...patch, canvasView: 'input', upload: inputs[0].file, mask: null,
      batchInputs: inputs.map((input) => ({ ...input, mask: null })), referenceImages: [], error: '',
    })
    return model
  },
  selectBatchInput: (id) => set((state) => {
    const next = state.batchInputs.find((item) => item.id === id)
    if (!next || next.file === state.upload) return state
    return {
      batchInputs: state.batchInputs.map((item) => item.file === state.upload ? { ...item, mask: state.mask } : item),
      upload: next.file, mask: next.mask, canvasView: 'input', error: '',
    }
  }),
  removeEditInput: () => set((state) => {
    if (state.referenceImages.length > 0) {
      const [upload, ...referenceImages] = state.referenceImages
      return { upload, referenceImages, mask: null, canvasView: 'input', error: '' }
    }
    const remaining = state.batchInputs.filter(({ file }) => file !== state.upload)
    return {
      batchInputs: remaining.length > 1 ? remaining : [],
      upload: remaining[0]?.file ?? null,
      mask: remaining[0]?.mask ?? null,
      canvasView: 'input', error: '',
    }
  }),
  removeReferenceImage: (index) => set((state) => ({
    referenceImages: state.referenceImages.filter((_, position) => position !== index), error: '',
  })),
  init: async () => {
    try {
      await get().refreshModels()
      await get().refreshProjects()
      await get().refresh()
    } catch (error) {
      set({ error: error instanceof Error ? error.message : '初始化失败' })
    } finally {
      set({ ready: true })
    }
  },
  refresh: async () => {
    const seq = ++refreshSequence
    const projectId = get().projectId
    const [tasks, account] = await Promise.all([endpoints.tasks.list({ projectId }), endpoints.credits.balance()])
    if (seq !== refreshSequence) return
    const selectedTask = get().selectedTask
    if (projectId !== null && selectedTask !== null && !tasks.some((task) => task.id === selectedTask)) {
      const focused = await endpoints.tasks.get(selectedTask).catch(() => undefined)
      if (focused?.project_id === projectId && get().selectedTask === selectedTask) tasks.push(focused)
    }
    if (seq === refreshSequence) set({ tasks, balance: account.balance })
  },
  createProject: async (name) => {
    const project = await endpoints.projects.create({ name })
    set((state) => ({ projects: [project, ...state.projects.filter(({ id }) => id !== project.id)] }))
    get().setProject(project.id)
    void get().refreshProjects().catch(() => undefined)
    return project
  },
  refreshProjects: async () => {
    const sequence = ++projectRefreshSequence
    let projects = await endpoints.projects.list()
    if (sequence !== projectRefreshSequence) return
    if (projects.length === 0) {
      projects = [await endpoints.projects.create({ name: '默认项目' })]
    }
    if (sequence !== projectRefreshSequence) return
    set((state) => ({
      projects,
      projectId: projects.some((item) => item.id === state.projectId) ? state.projectId : projects[0].id,
    }))
  },
  removeImage: async (id) => {
    await endpoints.images.remove(id)
    set((state) => ({ tasks: state.tasks.map((task) => {
      if (task.image_id !== id && !task.image_ids.includes(id)) return task
      const imageIds = task.image_ids.filter((imageId) => imageId !== id)
      return { ...task, image_ids: imageIds, image_id: task.image_id === id ? imageIds[0] ?? null : task.image_id }
    }) }))
    void get().refresh().catch(() => undefined)
    void get().refreshProjects().catch(() => undefined)
  },
  refreshModels: async () => {
    const models = await endpoints.models.list()
    set((state) => {
      const available = availableModels(models, state.mode)
      return {
        models,
        ...modelSettings(state, available.find((item) => item.id === state.modelId) ?? available[0]),
      }
    })
  },
  generate: async () => {
    const state = get()
    const model = state.models.find((item) => item.id === state.modelId && item.available && item.visible !== false)
    if (!model || !state.prompt.trim() || state.submitting) return
    if (state.mode === 'edit' && (!state.upload || !model.supports_edit)) return
    set({ submitting: true, error: '' })
    try {
      const gpt = model.provider === 'gpt-image'
      const codex = model.provider === 'codex'
      const advanced = gpt && /^gpt-image-2\.[56]-/.test(model.remote_model)
      const gif = state.format === 'GIF' && model.supports_gif
      const format = gif ? 'gif' : state.format === 'Base64' ? 'base64' : codex ? 'png' : gpt ? (state.format === 'GIF' ? 'png' : state.format.toLowerCase()) : undefined
      const params = JSON.stringify({
        count: model.provider === 'gemini' ? 1 : state.count,
        size: state.size,
        quality: gpt ? (!advanced && ['xhigh', 'max'].includes(state.quality) ? '自动' : state.quality) : undefined,
        background: (gpt || codex) && !gif ? state.background : undefined,
        format,
        compression: format === 'jpeg' || format === 'webp' ? state.compression : undefined,
        moderation: gpt ? state.moderation : undefined,
        complexity: advanced ? state.complexity || undefined : undefined,
        frame_count: gif ? state.frameCount : undefined,
        frame_duration_ms: gif ? state.frameDuration : undefined,
      })
      const editing = state.mode === 'edit'
      const includeMask = editing && !gif && model.provider !== 'gemini' && model.provider !== 'dashscope' && !codex
      const body = { model_id: model.id, prompt: state.prompt.trim(), params, project_id: state.projectId }
      const batch = editing && state.batchInputs.length > 1
      const tasks = batch
        ? await endpoints.tasks.batchEdit(body, state.batchInputs.map(({ id, file, mask }) => ({
          id, mask: includeMask ? (file === state.upload ? state.mask : mask) : null,
        })))
        : [await endpoints.tasks.create(body, editing && state.upload ? [state.upload, ...state.referenceImages] : [],
          includeMask ? state.mask ?? undefined : undefined)]
      const ids = new Set(tasks.map(({ id }) => id))
      refreshSequence++
      set((current) => current.projectId !== state.projectId ? current : {
        tasks: [...tasks].reverse().concat(current.tasks.filter((item) => !ids.has(item.id))),
        balance: current.balance - tasks.reduce((sum, task) => sum + (task.credits_charged ?? 0), 0),
        ...(current.mode === state.mode && current.canvasView === state.canvasView &&
          current.selectedTask === state.selectedTask && current.upload === state.upload && current.referenceImages === state.referenceImages
          ? { selectedTask: tasks[0]?.id ?? null, canvasView: 'results' } : {}),
      })
      void get().refreshProjects().catch(() => undefined)
      void get().refresh().catch(() => undefined)
    } catch (error) {
      set({ error: error instanceof Error ? error.message : '创建任务失败' })
    } finally {
      set({ submitting: false })
    }
  },
}))

