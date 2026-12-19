import {defineAsyncComponent, type AsyncComponentLoader, type Component} from 'vue'

// =============== 异步组件与动态模块导入容错 ===============
// 说明：统一识别开发态 Vite 依赖重优化（504 Outdated Optimize Dep）、热重启代理瞬断等瞬态 ESM 导入异常，
//       在 LazyPanel 与 defineAsyncComponent 中静默退避重试，避免偶发模块拉取失败直接暴露为面板报错。
// 边界：仅对网络/动态导入类瞬态错误重试，不掩盖真实的语法错误或运行时逻辑异常。

const TRANSIENT_IMPORT_ERROR_PATTERNS: readonly RegExp[] = [
  /failed to fetch dynamically imported module/i,
  /error loading dynamically imported module/i,
  /importing a module script failed/i,
  /outdated optimize dep/i,
  /\b504\b/,
  /chunkloaderror/i,
  /loading chunk .* failed/i,
  /networkerror/i,
  /load failed/i,
]

export function isTransientModuleImportError(error: unknown): boolean {
  if (!error) return false
  if (error instanceof SyntaxError || error instanceof ReferenceError) return false
  const message = error instanceof Error ? `${error.name}: ${error.message}` : String(error)
  return TRANSIENT_IMPORT_ERROR_PATTERNS.some((pattern) => pattern.test(message))
}

export function formatModuleImportError(error: unknown): string {
  if (error instanceof Error) {
    const raw = error.message.trim()
    if (raw) return raw.length > 160 ? `${raw.slice(0, 157)}…` : raw
  }
  const text = String(error ?? '').trim()
  if (!text || text === '[object Object]') return '模块加载中断，请点击重试'
  return text.length > 160 ? `${text.slice(0, 157)}…` : text
}

export interface RetryDynamicImportOptions {
  /** 瞬态失败最大重试次数（不含首次加载） */
  readonly retries?: number
  /** 基础退避间隔（毫秒），按重试次数递增 */
  readonly baseDelayMs?: number
  /** 可选存续判断，组件卸载后返回 false 立即终止后续重试 */
  readonly shouldContinue?: () => boolean
}

export async function retryDynamicImport<T>(
  loader: () => Promise<T>,
  options: RetryDynamicImportOptions = {},
): Promise<T> {
  const retries = options.retries ?? 2
  const baseDelayMs = options.baseDelayMs ?? 350
  let lastError: unknown

  for (let attempt = 0; attempt <= retries; attempt++) {
    try {
      return await loader()
    } catch (error) {
      lastError = error
      if (attempt >= retries || !isTransientModuleImportError(error) || options.shouldContinue?.() === false) {
        throw error
      }
      await new Promise<void>((resolve) => {
        window.setTimeout(resolve, baseDelayMs * (attempt + 1))
      })
      if (options.shouldContinue?.() === false) {
        throw error
      }
    }
  }
  throw lastError
}

export function defineResilientAsyncComponent<T extends Component = Component>(
  loader: AsyncComponentLoader<T>,
  options: {readonly retries?: number; readonly baseDelayMs?: number} = {},
): T {
  const retries = options.retries ?? 2
  const baseDelayMs = options.baseDelayMs ?? 350
  return defineAsyncComponent({
    loader,
    onError(error, retry, fail, attempts) {
      if (attempts <= retries && isTransientModuleImportError(error)) {
        window.setTimeout(retry, baseDelayMs * attempts)
        return
      }
      fail()
    },
  })
}
