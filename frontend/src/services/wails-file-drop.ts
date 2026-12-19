import {CanResolveFilePaths, OnFileDrop, OnFileDropOff} from '../../wailsjs/runtime/runtime'

// =============== Wails 全局文件拖入协调器 ===============
// 说明：Wails v2 运行时的 OnFileDrop 为全局单例注册（重复调用会被忽略，OnFileDropOff 会整体卸载）。
//       本模块通过引用计数统一持有一次 OnFileDrop 注册，既支持页面级订阅（如资源页拖入 Mod），
//       也支持局部拖放区在 DOM drop 阶段认领当次文件拖入，优先接收 Wails 解析的真实磁盘路径，
//       并在无路径解析能力或虚拟文件场景下无缝回退到原始 File 对象。
// 边界：在非 Wails 纯浏览器环境中安全退化为仅依赖 DOM File，不抛运行时异常。

export type WailsFileDropListener = (x: number, y: number, paths: string[]) => void

export interface ResolvedDroppedFiles {
  /** Wails 原生解析出的本机真实文件路径列表（Windows Explorer 等系统拖入优先产出） */
  paths: string[]
  /** DOM drop 事件同步捕获的 File 对象列表（用于无磁盘路径时的内容回退） */
  files: File[]
}

interface PendingDomDropClaim {
  readonly files: File[]
  readonly onResolved: (payload: ResolvedDroppedFiles) => void
  readonly timer: number
}

interface WailsRuntimeBridgeWindow extends Window {
  runtime?: {
    OnFileDrop?: unknown
    OnFileDropOff?: unknown
    CanResolveFilePaths?: () => boolean
  }
}

// 说明：Windows WebView2 经 postMessageWithAdditionalObjects 往返 Go 通常在数毫秒内完成；
//       超过该窗口未收到 wails:file-drop 时视为虚拟/非磁盘文件，立即回退到 File 内容流。
const WAILS_DROP_RESOLVE_TIMEOUT_MS = 260

const globalListeners = new Set<WailsFileDropListener>()
let retainCount = 0
let runtimeAttached = false
let pendingClaim: PendingDomDropClaim | null = null

function hasWailsDropRuntime(): boolean {
  if (typeof window === 'undefined') return false
  const runtime = (window as WailsRuntimeBridgeWindow).runtime
  return typeof runtime?.OnFileDrop === 'function' && typeof runtime?.OnFileDropOff === 'function'
}

function canResolveWailsFilePaths(): boolean {
  if (!hasWailsDropRuntime()) return false
  try {
    return Boolean(CanResolveFilePaths())
  } catch {
    return false
  }
}

function clearPendingClaim(): void {
  if (!pendingClaim) return
  window.clearTimeout(pendingClaim.timer)
  pendingClaim = null
}

function normalizeDroppedPaths(paths: unknown): string[] {
  if (!Array.isArray(paths)) return []
  return paths
    .map((item) => (typeof item === 'string' ? item.trim() : ''))
    .filter((item) => item.length > 0)
}

function handleWailsFileDrop(x: number, y: number, paths: string[]): void {
  const cleanPaths = normalizeDroppedPaths(paths)
  if (pendingClaim) {
    const claim = pendingClaim
    clearPendingClaim()
    claim.onResolved({paths: cleanPaths, files: claim.files})
    return
  }
  for (const listener of Array.from(globalListeners)) {
    listener(x, y, cleanPaths)
  }
}

function acquireRuntimeBridge(): void {
  retainCount += 1
  if (runtimeAttached || !hasWailsDropRuntime()) return
  OnFileDrop(handleWailsFileDrop, false)
  runtimeAttached = true
}

function releaseRuntimeBridge(): void {
  retainCount = Math.max(0, retainCount - 1)
  if (retainCount > 0) return
  clearPendingClaim()
  if (runtimeAttached && hasWailsDropRuntime()) {
    OnFileDropOff()
  }
  runtimeAttached = false
}

// =============== 拖入类型判定与 File 提取 ===============

/** 判断当前 DragEvent 是否携带外部文件，避免误拦截编辑器内部文本或资源块拖拽。 */
export function hasDraggedFiles(event: DragEvent): boolean {
  const types = Array.from(event.dataTransfer?.types ?? [])
  return types.includes('Files')
}

function extractDroppedFiles(event: DragEvent): File[] {
  const transfer = event.dataTransfer
  if (!transfer) return []
  if (transfer.files && transfer.files.length > 0) {
    return Array.from(transfer.files)
  }
  if (transfer.items && transfer.items.length > 0) {
    const extracted: File[] = []
    for (const item of Array.from(transfer.items)) {
      if (item.kind !== 'file') continue
      const file = item.getAsFile()
      if (file) extracted.push(file)
    }
    return extracted
  }
  return []
}

// =============== 对外订阅与局部认领接口 ===============

/**
 * 订阅全局 Wails 文件拖入事件（适用于整页级拖入区域，如资源页 Mod 拖入）。
 * 返回取消订阅函数，应在组件卸载时调用。
 */
export function subscribeWailsFileDrop(listener: WailsFileDropListener): () => void {
  globalListeners.add(listener)
  acquireRuntimeBridge()
  let active = true
  return () => {
    if (!active) return
    active = false
    globalListeners.delete(listener)
    releaseRuntimeBridge()
  }
}

/**
 * 保持 Wails 文件拖入桥接处于活跃状态，确保首次拖入到达局部编辑区时 window drop 路径解析器已就绪。
 * 返回释放函数，应在组件卸载时调用。
 */
export function retainWailsFileDrop(): () => void {
  acquireRuntimeBridge()
  let active = true
  return () => {
    if (!active) return
    active = false
    releaseRuntimeBridge()
  }
}

/**
 * 在局部拖放区的 DOM drop 事件中认领当次文件拖入。
 * 注意：调用方应调用 event.preventDefault()，但不要调用 event.stopPropagation()，
 * 以便事件继续冒泡至 Wails window drop 监听器完成真实磁盘路径解析。
 * 返回取消回调，供组件提前卸载或失活时丢弃未决认领。
 */
export function claimDomFileDrop(
  event: DragEvent,
  onResolved: (payload: ResolvedDroppedFiles) => void,
): () => void {
  const files = extractDroppedFiles(event)
  const hasFiles = files.length > 0 || hasDraggedFiles(event)
  if (!hasFiles) return () => {}

  if (!canResolveWailsFilePaths()) {
    if (files.length > 0) {
      onResolved({paths: [], files})
    }
    return () => {}
  }

  // 若组件挂载期间尚未建立运行时桥接，此处兜底补挂；注意常规流程由 retainWailsFileDrop 提前挂载。
  if (!runtimeAttached && hasWailsDropRuntime()) {
    OnFileDrop(handleWailsFileDrop, false)
    runtimeAttached = true
  }

  clearPendingClaim()
  const claim: PendingDomDropClaim = {
    files,
    onResolved,
    timer: window.setTimeout(() => {
      if (pendingClaim !== claim) return
      pendingClaim = null
      if (claim.files.length > 0) {
        claim.onResolved({paths: [], files: claim.files})
      }
    }, WAILS_DROP_RESOLVE_TIMEOUT_MS),
  }
  pendingClaim = claim

  return () => {
    if (pendingClaim === claim) {
      clearPendingClaim()
    }
  }
}
