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

export function supportsNativeTranslation() {
  return typeof getTranslator()?.create === 'function'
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

export async function nativeTranslate(
  text: PromptText,
  pair: LanguagePair,
  signal: AbortSignal,
  onDownload: (progress: number | null) => void,
): Promise<PromptText> {
  const translator = getTranslator()
  if (!translator) throw new Error('当前浏览器或桌面运行环境不支持原生翻译')

  const availability = await translator.availability(pair)
  signal.throwIfAborted()
  if (availability === 'unavailable') throw new Error('当前设备无法使用此语言组合的原生翻译')
  if (availability !== 'available') onDownload(null)

  const session = await translator.create({
    ...pair,
    signal,
    monitor(target) {
      target.addEventListener('downloadprogress', (event) => {
        const { loaded, total } = event as ProgressEvent
        if (!signal.aborted && total > 0 && Number.isFinite(loaded)) onDownload(Math.min(1, loaded / total))
      }, { signal })
    },
  })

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
