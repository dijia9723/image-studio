const params = new URLSearchParams(window.location.search)
const webview = (window as Window & { chrome?: { webview?: { postMessage?: unknown } } }).chrome?.webview

export const isDesktopWebview =
  (window.location.hostname === 'wails.localhost' && typeof webview?.postMessage === 'function') ||
  (window.location.protocol === 'wails:' && window.location.hostname === 'localhost')

export const isDevelopment = isDesktopWebview ? params.get('app-dev') === '1' : import.meta.env.MODE === 'development'
export const appName = isDevelopment ? 'Image Studio dev' : 'Image Studio'

const apiPort = Number(params.get('api-port'))
export const desktopApiBase = isDesktopWebview && Number.isInteger(apiPort) && apiPort > 0 && apiPort <= 65535
  ? `http://127.0.0.1:${apiPort}`
  : undefined

export function loadDesktopRuntime() {
  if (!isDesktopWebview) return

  // 由 Wails 提供运行时，以便窗口收发原生事件并处理 Windows 拖放。
  const runtimeURL = '/wails/runtime.js'
  void import(/* @vite-ignore */ runtimeURL).catch((error: unknown) => {
    console.warn('无法加载 Wails 运行时', error)
  })
}
