import { endpoints } from '@/api'

type LanguagePair = { sourceLanguage: string; targetLanguage: 'zh' | 'en' }
type PromptText = { prompt: string; negativePrompt?: string }

type TranslatorAPI = {
  availability(pair: LanguagePair): Promise<'available' | 'downloadable' | 'downloading' | 'unavailable'>
  create(options: LanguagePair & { signal: AbortSignal; monitor: (target: EventTarget) => void }): Promise<{
    translate(text: string, options: { signal: AbortSignal }): Promise<string>
    destroy(): void
  }>
}

function getTranslator() {
  return (globalThis as typeof globalThis & { Translator?: TranslatorAPI }).Translator
}

export function translationPair(prompt: string, language?: string): LanguagePair {
  const known = language?.match(/^[a-z]{2,3}(?:-[a-z0-9]{2,8})*$/i)?.[0]
  const source = known ?? (
    /[\p{Script=Hiragana}\p{Script=Katakana}]/u.test(prompt) ? 'ja'
      : /\p{Script=Hangul}/u.test(prompt) ? 'ko'
      : /\p{Script=Han}/u.test(prompt) ? 'zh' : 'en'
  )
  return { sourceLanguage: source, targetLanguage: /^zh(?:-|$)/i.test(source) ? 'en' : 'zh' }
}

async function onlineTranslate(
  text: PromptText,
  pair: LanguagePair,
  signal: AbortSignal,
  onDownload: (progress: number | null) => void,
): Promise<PromptText> {
  onDownload(1)
  const [prompt, negativePrompt] = await Promise.all([
    endpoints.translate(text.prompt, pair.sourceLanguage, pair.targetLanguage, signal),
    text.negativePrompt
      ? endpoints.translate(text.negativePrompt, pair.sourceLanguage, pair.targetLanguage, signal)
      : Promise.resolve(null),
  ])
  signal.throwIfAborted()
  const translated = prompt.text.trim()
  const negative = negativePrompt?.text.trim()
  if (!translated || (text.negativePrompt && !negative)) throw new Error('翻译结果为空，请重试')
  return { prompt: translated, negativePrompt: negative }
}

export async function nativeTranslate(
  text: PromptText,
  pair: LanguagePair,
  signal: AbortSignal,
  onDownload: (progress: number | null) => void,
): Promise<PromptText> {
  const translator = getTranslator()
  // WebView2 不提供系统本地翻译模型，退回服务端在线翻译。
  if (!translator) return onlineTranslate(text, pair, signal, onDownload)

  const availability = await translator.availability(pair)
  signal.throwIfAborted()
  if (availability === 'unavailable') return onlineTranslate(text, pair, signal, onDownload)
  if (availability !== 'available') onDownload(null)

  let session
  try {
    session = await translator.create({
      ...pair,
      signal,
      monitor(target) {
        target.addEventListener('downloadprogress', (event) => {
          const { loaded, total } = event as ProgressEvent
          if (!signal.aborted && total > 0 && Number.isFinite(loaded)) onDownload(Math.min(1, loaded / total))
        }, { signal })
      },
    })
  } catch (error) {
    if (signal.aborted) throw error
    return onlineTranslate(text, pair, signal, onDownload)
  }

  try {
    signal.throwIfAborted()
    onDownload(1)
    const prompt = (await session.translate(text.prompt, { signal })).trim()
    const negativePrompt = text.negativePrompt
      ? (await session.translate(text.negativePrompt, { signal })).trim()
      : undefined
    if (!prompt || (text.negativePrompt && !negativePrompt)) throw new Error('翻译结果为空，请重试')
    return { prompt, negativePrompt }
  } finally {
    session.destroy()
  }
}
