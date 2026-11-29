const pictCraftRepo = 'https://github.com/vicmini/awesome-image-to-image-prompts'
const pictCraftRaw = 'https://raw.githubusercontent.com/vicmini/awesome-image-to-image-prompts/main'
const aigcRepo = 'https://github.com/AIGC-Hackers/awesome-ai-image-prompts-claude'
const ccBy = 'https://creativecommons.org/licenses/by/4.0/'

export const sources = [
  {
    id: 'promptkoi',
    name: 'Promptkoi',
    url: 'https://promptkoi.com/developers/',
    dataUrl: 'https://promptkoi.com/data/prompts.json',
    licenseUrl: ccBy,
  },
  {
    id: 'aigc',
    name: 'AIGC Hackers',
    url: aigcRepo,
    dataUrl: 'https://raw.githubusercontent.com/AIGC-Hackers/awesome-ai-image-prompts-claude/main/data/prompts.json',
    licenseUrl: aigcRepo + '#license',
  },
  {
    id: 'pictcraft',
    name: 'PictCraft',
    url: pictCraftRepo,
    dataUrl: pictCraftRaw + '/prompts.json',
    licenseUrl: ccBy,
  },
] as const

export type Source = typeof sources[number]
export type SourceId = Source['id']
export type PromptKind = 'create' | 'edit' | 'reference'

export type Inspiration = {
  id: string
  source: Source
  title: string
  prompt: string
  negativePrompt?: string
  language?: string
  model?: string
  ratio?: string
  kind?: PromptKind
  tags: string[]
  author?: string
  url?: string
  imageUrl?: string
  searchText: string
}

export const kindLabels: Record<PromptKind, string> = { create: '文生图', edit: '图片编辑', reference: '参考图' }

const modelNames: Record<string, string> = {
  'nano-banana-pro': 'Nano Banana Pro',
  'nano-banana': 'Nano Banana',
  'gpt-image-1': 'GPT Image 1',
  'seedream-4': 'Seedream 4.5',
  'seedream-4.5': 'Seedream 4.5',
  'flux-kontext': 'FLUX Kontext',
}

const tagNames: Record<string, string> = {
  portrait: '人像',
  photorealistic: '写实摄影',
  'photo-realistic': '写实摄影',
  illustration: '插画',
  anime: '动漫',
  cinematic: '电影感',
  minimalist: '极简',
  landscape: '风景',
  product: '产品',
  architecture: '建筑',
  character: '角色',
  food: '美食',
  wallpaper: '壁纸',
  poster: '海报',
  'style-transfer': '风格转换',
}

// These examples are paired with the first prompt of their category in PictCraft's README.
const pictCraftExamples: Record<string, string> = {
  'image-to-image/background/1': 'background',
  'image-to-image/headshot-portrait/1': 'headshot',
  'image-to-image/interior-real-estate/1': 'room',
  'image-to-image/product-photo/1': 'product',
  'image-to-image/restore-colorize/1': 'restore',
  'image-to-image/style-transfer/1': 'style',
}

const record = (value: unknown) =>
  value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, unknown> : undefined
const text = (value: unknown) => typeof value === 'string' ? value.trim() : ''
const list = (value: unknown): unknown[] => Array.isArray(value) ? value : []
const strings = (value: unknown) => list(value).map(text).filter(Boolean)

function httpsUrl(value: unknown) {
  try {
    const url = new URL(text(value))
    if (url.protocol === 'https:' && !url.username && !url.password) return url.href
  } catch {
    // Some upstream entries omit the URL or only provide a local path.
  }
}

function pictCraftCategoryUrl(value: string) {
  const path = /^(image-to-image|text-to-image)\/([\w-]+)\/\d+$/.exec(value)
  return path ? `${pictCraftRepo}/blob/main/prompts/${path[1]}/${path[2]}.md` : undefined
}

export function normalizeCatalog(source: Source, payload: unknown): Inspiration[] {
  const items = Array.isArray(payload) ? payload : record(payload)?.prompts
  if (!Array.isArray(items)) throw new Error('数据源格式已变化')
  const normalized = new Map<string, Inspiration>()

  for (const value of items) {
    const item = record(value)
    const title = text(item?.title)
    const prompt = text(item?.prompt)
    if (!item || !title || !prompt || prompt.length > 32000) continue

    const url = httpsUrl(item.url)
    const key = text(item.id) || url || title
    const id = `${source.id}:${key}`
    if (normalized.has(id)) continue

    const result: Inspiration = { id, source, title, prompt, tags: [], searchText: '' }
    let tags: string[]
    if (source.id === 'promptkoi') {
      result.url = url
      result.model = text(item.model_version) || text(item.model)
      result.negativePrompt = text(item.negative_prompt)
      result.ratio = text(record(item.settings)?.aspect_ratio)
      tags = [...strings(item.style_tags), ...strings(item.use_case_tags)]
    } else if (source.id === 'aigc') {
      const task = text(item.taskType)
      if (task === 'video') continue
      const original = list(item.sources).map(record).find((entry) => httpsUrl(entry?.url))
      const author = record(item.author)
      result.author = text(author?.name) || text(author?.handle)
      result.language = text(item.language)
      result.url = httpsUrl(original?.url)
      result.imageUrl = httpsUrl(item.coverImage)
      result.model = strings(item.models).map((model) => modelNames[model] ?? model).join(' / ')
      result.kind = task === 'generation' ? 'create' : task === 'editing' ? 'edit'
        : task === 'reference' || task === 'multi-image' ? 'reference' : undefined
      tags = strings(item.categories)
    } else {
      const type = text(item.type)
      result.kind = type === 'image-to-image' ? 'edit' : type === 'text-to-image' ? 'create' : undefined
      result.url = pictCraftCategoryUrl(key)
      const example = pictCraftExamples[key]
      if (example) result.imageUrl = `${pictCraftRaw}/assets/${example}-after.jpg`
      tags = [text(item.category_title), ...strings(item.tags)].filter(Boolean)
    }

    result.tags = [...new Set(tags.map((tag) => tagNames[tag] ?? tag))]
    result.searchText = [
      title, text(item.titleEn), prompt, source.name, text(item.model), result.model, result.author,
      result.kind && kindLabels[result.kind], ...tags, ...result.tags,
    ].join(' ').toLowerCase()
    normalized.set(id, result)
  }

  if (!normalized.size) throw new Error('数据源暂时没有可用的提示词')
  const results = [...normalized.values()]
  if (source.id === 'pictcraft') results.sort((a, b) => Number(Boolean(b.imageUrl)) - Number(Boolean(a.imageUrl)))
  return results
}

const cache = new Map<SourceId, { until: number; items: Inspiration[] }>()
const pending = new Map<SourceId, Promise<Inspiration[]>>()

export function cachedCatalog(source: Source) {
  return cache.get(source.id)?.items
}

export function loadCatalog(source: Source, refresh = false): Promise<Inspiration[]> {
  const inFlight = pending.get(source.id)
  if (inFlight) return inFlight
  const cached = cache.get(source.id)
  if (!refresh && cached && Date.now() < cached.until) return Promise.resolve(cached.items)

  const request = fetch(source.dataUrl, {
    credentials: 'omit',
    referrerPolicy: 'no-referrer',
    cache: refresh ? 'reload' : 'default',
    signal: AbortSignal.timeout(45_000),
  }).then(async (response) => {
    if (!response.ok) throw new Error(`HTTP ${response.status}`)
    const items = normalizeCatalog(source, await response.json())
    cache.set(source.id, { until: Date.now() + 15 * 60_000, items })
    return items
  }).finally(() => pending.delete(source.id))
  pending.set(source.id, request)
  return request
}
