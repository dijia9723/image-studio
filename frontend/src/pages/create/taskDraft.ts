import type { ModelConfig, TaskRecord } from '@/api'

function options(raw: string): Record<string, unknown> {
  try {
    const parsed: unknown = JSON.parse(raw)
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) return parsed as Record<string, unknown>
  } catch {
    // Older tasks may not have saved options.
  }
  return {}
}

export function taskDraft(task: TaskRecord, model: ModelConfig | undefined) {
  const params = options(task.params)
  const value = (key: string) => typeof params[key] === 'string' ? params[key].trim().toLowerCase() : ''
  function number(key: string, min: number, max: number, fallback: number) {
    const entry = params[key]
    return typeof entry === 'number' && Number.isInteger(entry) && entry >= min && entry <= max ? entry : fallback
  }

  const gpt = model?.provider === 'gpt-image'
  const advanced = gpt && /^gpt-image-2\.[56]-/.test(model.remote_model)
  const qualityLabels = new Map([
    ['low', '低'], ['medium', '中'], ['high', '高'], ['低', '低'], ['中', '中'], ['高', '高'],
    ...(advanced ? [['xhigh', 'xhigh'], ['max', 'max']] as const : []),
  ])
  const rawFormat = value('format')
  const format = rawFormat === 'base64' ? 'Base64'
    : rawFormat === 'gif' && model?.supports_gif ? 'GIF'
      : gpt && (rawFormat === 'jpeg' || rawFormat === 'jpg') ? 'JPEG'
        : gpt && rawFormat === 'webp' ? 'WebP' : 'PNG'
  const rawSize = value('size').replace('x', '×')
  const rawBackground = value('background')
  const transparent = ['transparent', '透明'].includes(rawBackground)
  const opaque = ['opaque', '不透明'].includes(rawBackground)
  const complexity = value('complexity')

  return {
    modelId: model?.id ?? null,
    prompt: task.prompt,
    size: /^([1-9][0-9]{0,4})×([1-9][0-9]{0,4})$/.test(rawSize) ? rawSize : '自动',
    count: model?.provider === 'gemini' ? 1 : number('count', 1, 4, 1),
    quality: qualityLabels.get(value('quality')) ?? '自动',
    background: opaque ? '不透明' : transparent && format !== 'JPEG' && format !== 'GIF' ? '透明' : '自动',
    format,
    compression: number('compression', 0, 100, 90),
    moderation: ['low', '宽松'].includes(value('moderation')) ? '宽松' : '自动',
    complexity: advanced && ['low', 'medium', 'high'].includes(complexity) ? complexity : '',
    frameCount: number('frame_count', 2, 16, 9),
    frameDuration: number('frame_duration_ms', 20, 2000, 200),
    error: '',
  }
}
