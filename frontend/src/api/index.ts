// 开发环境走 Vite 代理，桌面端直接访问本地 Gin 服务。
export const BASE =
  import.meta.env.VITE_API_BASE ?? (import.meta.env.DEV ? '' : 'http://127.0.0.1:19723')

export type ApiResponse<T> = {
  code: number
  message: string
  data: T
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${BASE}${path}`, {
    ...init,
    headers: {
      ...(init?.body instanceof FormData ? {} : { 'Content-Type': 'application/json' }),
      ...init?.headers,
    },
  })
  const text = await response.text()
  let payload: ApiResponse<T> | null = null
  if (text) {
    try {
      payload = JSON.parse(text) as ApiResponse<T>
    } catch {
      throw new Error(`服务返回了无法解析的响应（HTTP ${response.status}）`)
    }
  }
  if (!response.ok) {
    throw new Error(payload?.message || `请求失败（HTTP ${response.status}）`)
  }
  if (!payload) {
    throw new Error('服务返回了空响应')
  }
  if (payload.code !== 0) {
    throw new Error(payload.message || '请求失败')
  }
  return payload.data
}

export type ProviderProtocol = 'openai' | 'gpt-image' | 'gemini'

export type ProviderConfig = {
  id: number
  name: string
  protocol: ProviderProtocol
  base_url: string
  has_api_key: boolean
  builtin: boolean
  available: boolean
  created_at: string
}

export type ProviderInput = Pick<ProviderConfig, 'name' | 'protocol' | 'base_url'> & { api_key?: string }

export type ModelConfig = {
  id: number
  name: string
  provider_id: number | null
  provider_name: string
  provider: ProviderProtocol
  base_url: string
  remote_model: string
  has_api_key: boolean
  supports_edit: boolean
  supports_gif: boolean
  builtin: boolean
  available: boolean
  visible: boolean
  credit_cost: number
  params: string
  created_at: string
}

export type ModelInput = Pick<ModelConfig, 'name' | 'remote_model' | 'params' | 'supports_edit' | 'supports_gif'> & { provider_id: number }

export type TaskInput = { model_id: number; prompt: string; params: string; project_id?: number | null }
export type TaskStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled'
export type TaskType = 'generation' | 'import'

export type TaskRecord = {
  id: number
  type?: TaskType
  project_id: number | null
  model_id: number
  model_name: string | null
  credits_charged: number | null
  prompt: string
  params: string
  status: TaskStatus
  progress: number
  error: string
  image_id: number | null
  image_ids: number[]
  created_at: string
  updated_at: string
}

export type TaskExchange = {
  url: string
  auth_header?: 'Authorization' | 'x-goog-api-key'
  request_content_type: string
  request_preview: string
  inline_body?: string
  body_filename: string
  response_status?: number
  response_content_type?: string
  response_preview?: string
}

export type ImageRecord = {
  id: number
  task_id: number | null
  file_name: string
  width: number
  height: number
  format: string
  size: number
  prompt: string
  created_at: string
}

export type ExportFormat = 'original' | 'jpg' | 'png' | 'webp'
export type ExportInput = { format: ExportFormat; quality: number }
export type ExportSaveResult = {
  saved: boolean
  canceled?: boolean
  unsupported?: boolean
  path?: string
  format?: string
}

export type CreditAccount = {
  balance: number
  updated_at: string
}

export type CreditLog = {
  id: number
  change: number
  balance: number
  reason: string
  created_at: string
}

export type OrderRecord = {
  id: number
  product: string
  amount: number
  credits: number
  status: 'pending' | 'paid' | string
  created_at: string
}

export type ProjectRecord = {
  id: number
  name: string
  description: string
  image_count: number
  covers: number[]
  created_at: string
  updated_at: string
}

export const imageFileUrl = (id: number) => `${BASE}/api/images/${id}/file`
export const MAX_EDIT_IMAGE_BYTES = 20 * 1024 * 1024

const editImageExtensions = new Map([
  ['image/png', 'png'], ['image/jpeg', 'jpg'], ['image/webp', 'webp'],
])

const requestApi = {
  get: <T>(path: string) => request<T>(path),
  post: <T>(path: string, body?: unknown) =>
    request<T>(path, { method: 'POST', body: JSON.stringify(body ?? {}) }),
  delete: <T>(path: string) => request<T>(path, { method: 'DELETE' }),
}

async function downloadExport(path: string, body: ExportInput & { image_ids?: number[] }, fallbackName: string) {
  const response = await fetch(`${BASE}${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ ...body, save: false }),
  })
  if (!response.ok) {
    let message = '导出失败'
    try {
      const payload = (await response.json()) as ApiResponse<null>
      if (payload.message) message = payload.message
    } catch { /* Keep the default message. */ }
    throw new Error(message)
  }
  const blob = await response.blob()
  const disposition = response.headers.get('Content-Disposition') ?? ''
  const encoded = /filename\*=UTF-8''([^;]+)/i.exec(disposition)?.[1]
  const plain = /filename="?([^";]+)"?/i.exec(disposition)?.[1]
  const name = encoded ? decodeURIComponent(encoded) : plain ?? fallbackName
  saveBlob(blob, name)
}

function saveBlob(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = name
  document.body.appendChild(link)
  link.click()
  link.remove()
  setTimeout(() => URL.revokeObjectURL(url), 0)
}

export const endpoints = {
  providers: {
    list: () => requestApi.get<ProviderConfig[]>('/api/providers'),
    create: (body: ProviderInput) => requestApi.post<ProviderConfig>('/api/providers', body),
    update: (id: number, body: ProviderInput) => request<ProviderConfig>(`/api/providers/${id}`, { method: 'PUT', body: JSON.stringify(body) }),
    remove: (id: number) => requestApi.delete<null>(`/api/providers/${id}`),
  },
  models: {
    list: () => requestApi.get<ModelConfig[]>('/api/models'),
    create: (body: ModelInput) => requestApi.post<ModelConfig>('/api/models', body),
    update: (id: number, body: ModelInput) => request<ModelConfig>(`/api/models/${id}`, { method: 'PUT', body: JSON.stringify(body) }),
    setVisibility: (id: number, visible: boolean) => request<ModelConfig>(`/api/models/${id}/visibility`, { method: 'PATCH', body: JSON.stringify({ visible }) }),
    remove: (id: number) => requestApi.delete<null>(`/api/models/${id}`),
  },
  tasks: {
    list: (query?: { projectId?: number | null; before?: number; limit?: number }) => {
      const params = new URLSearchParams()
      if (query?.projectId) params.set('project_id', String(query.projectId))
      if (query?.before) params.set('before', String(query.before))
      if (query?.limit) params.set('limit', String(query.limit))
      const search = params.toString()
      return requestApi.get<TaskRecord[]>(`/api/tasks${search ? `?${search}` : ''}`)
    },
    get: (id: number) => requestApi.get<TaskRecord>(`/api/tasks/${id}`),
    exchange: (id: number, signal?: AbortSignal) =>
      request<TaskExchange | null>(`/api/tasks/${id}/exchange`, { signal }),
    downloadRequestBody: async (id: number, filename: string) => {
      const response = await fetch(`${BASE}/api/tasks/${id}/exchange/request-body`)
      if (!response.ok) throw new Error('无法下载原始请求体')
      saveBlob(await response.blob(), filename)
    },
    create: (body: TaskInput, image?: File, mask?: File) => {
      if (!image) return requestApi.post<TaskRecord>('/api/tasks', body)
      const form = new FormData()
      if (body.project_id) form.set('project_id', String(body.project_id))
      form.set('model_id', String(body.model_id))
      form.set('prompt', body.prompt)
      form.set('params', body.params)
      form.set('image', image)
      if (mask) form.set('mask', mask)
      return request<TaskRecord>('/api/tasks', { method: 'POST', body: form })
    },
    batchEdit: (body: TaskInput, images: { id: number; mask?: File | null }[]) => {
      const form = new FormData()
      if (body.project_id) form.set('project_id', String(body.project_id))
      form.set('model_id', String(body.model_id))
      form.set('prompt', body.prompt)
      form.set('params', body.params)
      form.set('image_ids', JSON.stringify(images.map(({ id }) => id)))
      for (const { id, mask } of images) if (mask) form.set(`mask_${id}`, mask)
      return request<TaskRecord[]>('/api/tasks/batch-edit', { method: 'POST', body: form })
    },
    cancel: (id: number) => requestApi.post<null>(`/api/tasks/${id}/cancel`),
    retry: (id: number) => requestApi.post<TaskRecord>(`/api/tasks/${id}/retry`),
    remove: (id: number) => requestApi.delete<null>(`/api/tasks/${id}`),
  },
  images: {
    list: (query?: { before?: number; limit?: number }) => {
      const params = new URLSearchParams()
      if (query?.before) params.set('before', String(query.before))
      if (query?.limit) params.set('limit', String(query.limit))
      const search = params.toString()
      return requestApi.get<ImageRecord[]>(`/api/images${search ? `?${search}` : ''}`)
    },
    get: (id: number, signal?: AbortSignal) => request<ImageRecord>(`/api/images/${id}`, { signal }),
    remove: (id: number) => requestApi.delete<null>(`/api/images/${id}`),
    editInput: async (id: number, signal: AbortSignal) => {
      const response = await fetch(imageFileUrl(id), { signal })
      if (!response.ok) throw new Error('无法读取图片，请刷新后重试')
      const mime = response.headers.get('Content-Type')?.split(';')[0].trim().toLowerCase() ?? ''
      const extension = editImageExtensions.get(mime)
      if (!extension) throw new Error('图片编辑支持 PNG、JPEG 或 WebP 格式')
      if (Number(response.headers.get('Content-Length')) > MAX_EDIT_IMAGE_BYTES) {
        throw new Error('输入图最大 20 MB')
      }
      const blob = await response.blob()
      if (blob.size > MAX_EDIT_IMAGE_BYTES) throw new Error('输入图最大 20 MB')
      return new File([blob], `image-${id}.${extension}`, { type: mime })
    },
    export: (id: number, body: ExportInput) =>
      requestApi.post<ExportSaveResult>(`/api/images/${id}/export`, { ...body, save: true }),
    download: (id: number, body: ExportInput) => downloadExport(`/api/images/${id}/export`, body, `image-${id}`),
    exportBatch: (ids: number[], body: ExportInput) =>
      requestApi.post<ExportSaveResult>('/api/images/export-batch', { ...body, image_ids: ids, save: true }),
    downloadBatch: (ids: number[], body: ExportInput) =>
      downloadExport('/api/images/export-batch', { ...body, image_ids: ids }, 'image-studio-export.zip'),
  },
  credits: {
    balance: () => requestApi.get<CreditAccount>('/api/credits'),
    logs: (limit = 20) => requestApi.get<CreditLog[]>(`/api/credits/logs?limit=${limit}`),
    redeem: (code: string) => requestApi.post<CreditAccount>('/api/credits/redeem', { code }),
  },
  orders: {
    list: () => requestApi.get<OrderRecord[]>('/api/orders'),
  },
  translate: (text: string, from: string, to: string, signal?: AbortSignal) =>
    request<{ text: string }>('/api/translate', {
      method: 'POST',
      body: JSON.stringify({ text, from, to }),
      signal,
    }),
  projects: {
    list: () => requestApi.get<ProjectRecord[]>('/api/projects'),
    create: (body: { name: string; description?: string }) =>
      requestApi.post<ProjectRecord>('/api/projects', body),
    remove: (id: number) => requestApi.delete<null>(`/api/projects/${id}`),
    images: (id: number, before?: number, limit?: number) => {
      const params = new URLSearchParams()
      if (before) params.set('before', String(before))
      if (limit) params.set('limit', String(limit))
      const search = params.toString()
      return requestApi.get<ImageRecord[]>(`/api/projects/${id}/images${search ? `?${search}` : ''}`)
    },
    importImage: (id: number, file: File, taskId?: number, name?: string) => {
      const form = new FormData()
      form.set('image', file)
      if (taskId) form.set('task_id', String(taskId))
      else if (name) form.set('name', name)
      return request<ImageRecord>(`/api/projects/${id}/images/import`, { method: 'POST', body: form })
    },
    addImage: (id: number, imageId: number) =>
      requestApi.post<null>(`/api/projects/${id}/images`, { image_id: imageId }),
    removeImage: (id: number, imageId: number) =>
      requestApi.delete<null>(`/api/projects/${id}/images/${imageId}`),
  },
}
